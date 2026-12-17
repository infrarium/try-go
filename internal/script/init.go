package script

import (
	"os"
	"path/filepath"
	"strings"
)

// Sentinel marks the block install writes into a shell rc file. Its presence
// is how install knows it has already run.
const Sentinel = "# try shell integration"

// Shell identifies a shell we know how to integrate with.
type Shell string

const (
	Bash       Shell = "bash"
	Zsh        Shell = "zsh"
	Fish       Shell = "fish"
	PowerShell Shell = "pwsh"
)

// InitSnippet renders the shell function definition for a shell.
//
// The tries bucket is baked in as an overridable default, the way try.rb
// bakes it in: the wrapper then works with nothing configured, but TRY_PATH
// still wins when it is set. Baking the path in also makes the wrapper
// self-documenting -- you can read what it targets straight out of it.
func InitSnippet(sh Shell, self, bucket string) string {
	// quoted forms, for the shells that need the path in quotes
	qBucket := Quote(bucket)
	// PowerShell escapes a quote by doubling it, so it cannot share the POSIX
	// forms above.
	psSelf, psBucket := quotePowerShell(self), quotePowerShell(bucket)
	switch sh {
	case Fish:
		lines := []string{
			"function try",
			"    set -l bucket " + qBucket,
			"    if test -n \"$TRY_PATH\"",
			"        set bucket \"$TRY_PATH\"",
			"    end",
			"    set -l out (" + self + " --path $bucket $argv 2>/dev/tty | string collect)",
			"    switch $out",
			"        case 'cd *' 'mkdir *' 'git *' 'mv *' 'ln *' 'rm *'",
			"            eval $out",
			"        case '*'",
			"            printf '%s' $out",
			"    end",
			"end",
		}
		// The examples are part of the snippet, but not of the wrapper:
		// they go after it, separated by a blank line, so that a user who
		// uncomments nothing gets exactly the function above.
		lines = append(lines, "")
		lines = append(lines, aliasExamples(sh)...)
		return strings.Join(lines, "\n")

	case PowerShell:
		// The interface is drawn on stderr, so the wrapper must leave the
		// program's stderr on the console: the call operator folds it into
		// PowerShell's error stream, where a full-screen selector does not
		// survive. Starting the process directly leaves stderr inherited
		// from this shell and captures stdout, which is where the command
		// to evaluate comes from.
		lines := []string{
			"function try {",
			"    $bucket = if ($env:TRY_PATH) { $env:TRY_PATH } else { " + psBucket + " }",
			"    $psi = [System.Diagnostics.ProcessStartInfo]::new()",
			"    $psi.FileName = " + psSelf,
			"    $psi.UseShellExecute = $false",
			"    $psi.RedirectStandardOutput = $true",
			"    $psi.RedirectStandardError = $false",
			"    $psi.Arguments = (@('--path', $bucket) + $args | ForEach-Object {",
			"        $a = $_ -replace '(\\\\*)\"', '$1$1\\\"'",
			"        $a = $a -replace '(\\\\+)$', '$1$1'",
			"        '\"' + $a + '\"'",
			"    }) -join ' '",
			"    $p = [System.Diagnostics.Process]::Start($psi)",
			"    $out = $p.StandardOutput.ReadToEnd()",
			"    $p.WaitForExit()",
			"    $cmd = ($out -join \"`n\")",
			"    if ($p.ExitCode -eq 0 -and $cmd -match '^\\s*(cd|mkdir|git|mv|ln|rm)\\s') {",
			"        Invoke-Expression $cmd",
			"    }",
			"    elseif ($out) { Write-Output $out }",
			"}",
			"# 'try' is a reserved word in PowerShell: a statement that starts",
			"# with it is parsed as a try block, so the function cannot be",
			"# called bare. The alias gives a name that can be.",
			"Set-Alias -Name t -Value try",
		}
		lines = append(lines, "")
		lines = append(lines, aliasExamples(sh)...)
		return strings.Join(lines, "\n")

	default: // Bash and Zsh share a syntax close enough to be identical.
		lines := []string{
			"try() {",
			"    local out rc",
			// The bucket is its own quoted word. Spliced into the expansion
			// below as "${TRY_PATH:-<bucket>}" it would still undergo
			// parameter and command expansion, so a directory whose name held
			// "$(...)" ran as a command on every call, and one holding a space
			// or a "$" silently targeted a different directory.
			"    local bucket=" + qBucket,
			"    if [ -n \"${TRY_PATH:-}\" ]; then",
			"        bucket=\"$TRY_PATH\"",
			"    fi",
			"    rc=0",
			// A bare capture here would abort the caller's shell under set -e
			// before rc could record the status. As part of an || list it
			// cannot, and $? still carries the program's own status.
			"    out=$(" + self + " --path \"$bucket\" \"$@\" 2>/dev/tty) || rc=$?",
			"    # Only a command is ever evaluated. try-go writes the command",
			"    # it wants run to stdout and nothing else, but the guard is",
			"    # what keeps a stray line of text from being run as shell.",
			"    if [ $rc -eq 0 ]; then",
			"        case \"$out\" in",
			"            cd\\ *|mkdir\\ *|git\\ *|mv\\ *|ln\\ *|rm\\ *) eval \"$out\" ;;",
			"            *) printf '%s' \"$out\" ;;",
			"        esac",
			"    else",
			"        printf '%s' \"$out\"",
			"    fi",
			"}",
		}
		lines = append(lines, "")
		lines = append(lines, aliasExamples(sh)...)
		return strings.Join(lines, "\n")
	}
}

// aliasExamples returns the commented-out alias examples for a shell, in
// that shell's own syntax.
//
// They are examples, not part of the wrapper: every line is a comment, so
// nothing is installed until the user uncomments what they want and points
// the paths at their own directories.
func aliasExamples(sh Shell) []string {
	header := []string{
		"# Custom aliases for specific directories. Uncomment the ones you want and",
		"# adjust the paths to point at the buckets you actually use.",
	}

	switch sh {
	case Fish:
		// fish takes the name and the body as two arguments, rather than
		// bash's name=body spelling.
		return append(header,
			"# alias tw 'try --path \"$HOME/Work/tries\"'",
			"# alias tp 'try --path \"$HOME/Projects/tries\"'",
		)

	case PowerShell:
		// An alias cannot carry arguments, so a name that points at a
		// specific bucket has to be a function. "try" is reserved there,
		// so the function reaches the wrapper through the call operator.
		return append(header,
			"# function tw { & try --path \"$HOME/Work/tries\" @args }",
			"# function tp { & try --path \"$HOME/Projects/tries\" @args }",
		)

	default: // Bash and Zsh.
		// --path is the wrapper's own per-invocation override, and it is
		// spelled the same in every shell. A TRY_PATH=... prefix on the
		// call would be worse: in zsh an assignment prefixed to a function
		// call outlives the call, leaking that bucket into every later try.
		return append(header,
			"# alias tw='try --path \"$HOME/Work/tries\"'",
			"# alias tp='try --path \"$HOME/Projects/tries\"'",
		)
	}
}

// Block wraps a snippet in the sentinel markers the rc file carries.
func Block(sh Shell, snippet string) string {
	return Sentinel + "\n" + snippet + "\n"
}

// DetectShell guesses the user's shell from the environment, falling back
// through progressively weaker signals.
func DetectShell(getenv func(string) string) Shell {
	if s := getenv("PSModulePath"); s != "" {
		return PowerShell
	}
	if s := getenv("SHELL"); s != "" {
		switch filepath.Base(s) {
		case "fish":
			return Fish
		case "zsh":
			return Zsh
		case "bash":
			return Bash
		case "pwsh", "powershell":
			return PowerShell
		}
	}
	return Bash
}

// RCFile returns the path the wrapper belongs in for a shell, given a home
// directory. ok is false for shells we have no rc file for.
func RCFile(sh Shell, home string) (string, bool) {
	switch sh {
	case Fish:
		return filepath.Join(home, ".config", "fish", "config.fish"), true
	case Zsh:
		return filepath.Join(home, ".zshrc"), true
	case Bash:
		primary := filepath.Join(home, ".bashrc")
		if _, err := os.Stat(primary); err == nil {
			return primary, true
		}
		return filepath.Join(home, ".bash_profile"), true
	case PowerShell:
		return filepath.Join(home, ".config", "powershell", "Microsoft.PowerShell_profile.ps1"), true
	}
	return "", false
}
