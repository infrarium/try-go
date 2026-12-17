package script

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestQuote(t *testing.T) {
	cases := []struct{ in, want string }{
		{"/tmp/plain", `'/tmp/plain'`},
		{"/tmp/it's here", `'/tmp/it'\''s here'`},
		{"/tmp/a b; rm -rf /", `'/tmp/a b; rm -rf /'`},
	}
	for _, c := range cases {
		if got := Quote(c.in); got != c.want {
			t.Errorf("Quote(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestEmit(t *testing.T) {
	cases := []struct {
		name string
		sel  Selection
		want string
	}{
		{"cd", Selection{Kind: KindCd, Path: "/t/a"}, `cd '/t/a'`},
		{"mkdir", Selection{Kind: KindMkdir, Path: "/t/a"}, `mkdir -p '/t/a' && cd '/t/a'`},
		{"delete", Selection{Kind: KindDelete, Paths: []string{"/t/a", "/t/b"}}, "rm -rf -- '/t/a'\nrm -rf -- '/t/b'"},
		{"none", Selection{}, ""},
	}
	for _, c := range cases {
		if got := Emit(c.sel); got != c.want {
			t.Errorf("%s: Emit = %q, want %q", c.name, got, c.want)
		}
	}
}

// TestEmitDeleteEndsOptions guards a delete target whose name begins with a
// hyphen. Without the "--" marker, rm parses the name as an option cluster
// and refuses to remove anything.
func TestEmitDeleteEndsOptions(t *testing.T) {
	got := Emit(Selection{Kind: KindDelete, Paths: []string{"/t/-rf"}})

	if !strings.Contains(got, "rm -rf -- '/t/-rf'") {
		t.Errorf("delete script should end option parsing with --, got:\n%s", got)
	}
	if strings.Contains(got, "rm -rf '/t/-rf'") {
		t.Errorf("delete script should not emit a bare rm -rf for a hyphenated path, got:\n%s", got)
	}
}

func TestEmitGraduateLeavesSymlink(t *testing.T) {
	got := Emit(Selection{Kind: KindGraduate, Src: "/tries/x", Dest: "/proj/x"})
	for _, want := range []string{"mkdir -p '/proj'", "mv '/tries/x' '/proj/x'", "ln -s '/proj/x' '/tries/x'"} {
		if !strings.Contains(got, want) {
			t.Errorf("graduate script missing %q\ngot:\n%s", want, got)
		}
	}
}

// TestEmitGraduateLandsInDestination pins the whole graduate command list: the
// stages are chained with "&&" so a failed one stops the rest, and the list
// still ends with the cd that lands the user in the destination.
func TestEmitGraduateLandsInDestination(t *testing.T) {
	got := Emit(Selection{Kind: KindGraduate, Src: "/tries/x", Dest: "/proj/x"})
	want := "mkdir -p '/proj' && mv '/tries/x' '/proj/x' && " +
		"ln -s '/proj/x' '/tries/x' && cd '/proj/x'"
	if got != want {
		t.Errorf("graduate script = %q, want %q", got, want)
	}
}

// TestParentOf pins the directory a graduate destination lives in. The
// graduate script runs "mkdir -p" on that parent, so a destination at the
// root -- "/x" -- must yield "/", not the relative ".".
func TestParentOf(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"/proj/x", "/proj"},
		{"/x", "/"},
		{"x", "."},
		{"", "."},
		{"/a/b/c", "/a/b"},
		{"a/b", "a"},
	}
	for _, c := range cases {
		if got := parentOf(c.in); got != c.want {
			t.Errorf("parentOf(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestInitSnippetShape(t *testing.T) {
	bash := InitSnippet(Bash, "try-go", "/home/u/Projects/tries")
	if !strings.Contains(bash, "try() {") {
		t.Error("bash snippet should define try()")
	}
	if !strings.Contains(bash, "/home/u/Projects/tries") {
		t.Error("bash snippet should bake in the default path")
	}

	fish := InitSnippet(Fish, "try-go", "/home/u/Projects/tries")
	if !strings.HasPrefix(fish, "function try") {
		t.Error("fish snippet should open with 'function try'")
	}
	if strings.Contains(fish, "try() {") {
		t.Error("fish must not use bash syntax")
	}

	pwsh := InitSnippet(PowerShell, "try-go", "/home/u/Projects/tries")
	if !strings.Contains(pwsh, "Invoke-Expression") {
		t.Error("powershell snippet should eval via Invoke-Expression")
	}
	if strings.Contains(pwsh, "2>$null") {
		t.Error("powershell snippet must not discard stderr: the selector is drawn there")
	}
	if !strings.Contains(pwsh, "RedirectStandardError = $false") {
		t.Error("powershell snippet must leave stderr on the console")
	}
	if !strings.Contains(pwsh, "RedirectStandardOutput = $true") {
		t.Error("powershell snippet must capture stdout")
	}
	// "try" is a reserved word in PowerShell, so the snippet has to leave
	// a name the user can actually type.
	if !strings.Contains(pwsh, "Set-Alias -Name t -Value try") {
		t.Error("powershell snippet should install an alias for the reserved word")
	}
	// The alias is a PowerShell problem alone: the other shells keep the
	// command named try.
	for _, snip := range []string{bash, fish} {
		if strings.Contains(snip, "Set-Alias") {
			t.Errorf("only the powershell snippet should install an alias:\n%s", snip)
		}
	}
}

// TestInitSnippetCarriesExampleAliases pins the alias examples the snippet
// ends with. They exist to show what a per-directory alias looks like, so
// every one of them is commented out: pasting the snippet must not
// redirect anything. An uncommented alias here would quietly send every
// try invocation to one bucket, and the user would have no reason to
// suspect the rc file they just pasted.
func TestInitSnippetCarriesExampleAliases(t *testing.T) {
	cases := []struct {
		name  string
		sh    Shell
		alias []string // the exact alias lines, in order
		def   string   // the line that opens the wrapper definition
		guard string   // what the wrapper body still checks
	}{
		{
			name: "bash",
			sh:   Bash,
			alias: []string{
				`# alias tw='try --path "$HOME/Work/tries"'`,
				`# alias tp='try --path "$HOME/Projects/tries"'`,
			},
			def:   "try() {",
			guard: `case "$out" in`,
		},
		{
			name: "zsh",
			sh:   Zsh,
			alias: []string{
				`# alias tw='try --path "$HOME/Work/tries"'`,
				`# alias tp='try --path "$HOME/Projects/tries"'`,
			},
			def:   "try() {",
			guard: `case "$out" in`,
		},
		{
			name: "fish",
			sh:   Fish,
			alias: []string{
				`# alias tw 'try --path "$HOME/Work/tries"'`,
				`# alias tp 'try --path "$HOME/Projects/tries"'`,
			},
			def:   "function try",
			guard: "switch $out",
		},
		{
			name: "powershell",
			sh:   PowerShell,
			alias: []string{
				`# function tw { & try --path "$HOME/Work/tries" @args }`,
				`# function tp { & try --path "$HOME/Projects/tries" @args }`,
			},
			def:   "function try {",
			guard: "-match",
		},
	}

	for _, c := range cases {
		snip := InitSnippet(c.sh, "try-go", "/home/u/Projects/tries")

		// The header has to say what these are, or the user reads them as
		// part of the wrapper and wonders where the paths came from.
		if !strings.Contains(snip, "Custom aliases for specific directories") {
			t.Errorf("%s: snippet should explain the example aliases:\n%s", c.name, snip)
		}

		for _, want := range c.alias {
			if !strings.Contains(snip, want) {
				t.Errorf("%s: snippet should show %q:\n%s", c.name, want, snip)
			}
		}

		// Anything that would install an alias has to be a comment.
		// "Set-Alias" is deliberately not matched: the PowerShell
		// wrapper's own alias for the reserved word is live.
		for _, line := range strings.Split(snip, "\n") {
			for _, marker := range []string{"alias tw", "alias tp", "function tw", "function tp"} {
				if !strings.Contains(line, marker) {
					continue
				}
				if !strings.HasPrefix(strings.TrimSpace(line), "#") {
					t.Errorf("%s: %q must stay commented out:\n%s", c.name, line, snip)
				}
			}
		}

		// The examples follow the wrapper, so the snippet a user pastes
		// still opens with the function definition.
		defAt := strings.Index(snip, c.def)
		aliasAt := strings.Index(snip, c.alias[0])
		if defAt < 0 || aliasAt < 0 {
			t.Errorf("%s: snippet should define the wrapper and show the aliases:\n%s", c.name, snip)
			continue
		}
		if aliasAt < defAt {
			t.Errorf("%s: aliases should come after the wrapper definition:\n%s", c.name, snip)
		}

		// The wrapper itself is untouched by the examples: it still guards
		// on what it captured before evaluating anything.
		if !strings.Contains(snip, c.guard) {
			t.Errorf("%s: wrapper should still check %q:\n%s", c.name, c.guard, snip)
		}
	}
}

// TestWrapperOnlyEvaluatesCommands pins the guard on what the wrapper runs.
// The wrapper evaluates what try-go prints, so anything that is not a
// command has to be printed rather than executed: a stray line of text on
// stdout would otherwise be run as shell.
func TestWrapperOnlyEvaluatesCommands(t *testing.T) {
	bash := InitSnippet(Bash, "try-go", "/home/u/Projects/tries")
	if !strings.Contains(bash, `case "$out" in`) {
		t.Errorf("bash wrapper should switch on what it captured:\n%s", bash)
	}
	for _, verb := range []string{"cd", "mkdir", "git", "mv", "ln", "rm"} {
		if !strings.Contains(bash, verb+`\ *`) {
			t.Errorf("bash wrapper should only evaluate %q commands:\n%s", verb, bash)
		}
	}

	fish := InitSnippet(Fish, "try-go", "/home/u/Projects/tries")
	if !strings.Contains(fish, "switch $out") {
		t.Errorf("fish wrapper should switch on what it captured:\n%s", fish)
	}
	if !strings.Contains(fish, "eval $out") {
		t.Errorf("fish wrapper should still evaluate a command:\n%s", fish)
	}
	// A fish case pattern has to be quoted whole. An unquoted wildcard is
	// expanded against the filesystem, and "cd " matching nothing is an
	// error that stops the wrapper before it ever evaluates anything.
	if !strings.Contains(fish, "case 'cd *'") {
		t.Errorf("fish wrapper should quote the case pattern whole:\n%s", fish)
	}
	for _, verb := range []string{"cd", "mkdir", "git", "mv", "ln", "rm"} {
		if strings.Contains(fish, "'"+verb+" '*") {
			t.Errorf("fish wrapper should not leave the %q wildcard unquoted:\n%s", verb, fish)
		}
	}

	pwsh := InitSnippet(PowerShell, "try-go", "/home/u/Projects/tries")
	if !strings.Contains(pwsh, "-match") {
		t.Errorf("powershell wrapper should check what it captured:\n%s", pwsh)
	}
}

// TestFishWrapperPassesTheBucketAsAPath guards a bug that shipped once:
// the fish wrapper handed the bucket to the program as a positional
// argument, so the bucket path became the search query and the query the
// user typed was ignored.
func TestFishWrapperPassesTheBucketAsAPath(t *testing.T) {
	const bucket = "/home/u/Projects/tries"
	fish := InitSnippet(Fish, "try-go", bucket)

	if !strings.Contains(fish, "--path $bucket") {
		t.Errorf("fish wrapper should pass the bucket with --path:\n%s", fish)
	}
	if strings.Contains(fish, "try-go '"+bucket+"'") {
		t.Errorf("fish wrapper must not pass the bucket as a positional argument:\n%s", fish)
	}
}

func TestDetectShell(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want Shell
	}{
		{"zsh", map[string]string{"SHELL": "/bin/zsh"}, Zsh},
		{"bash", map[string]string{"SHELL": "/usr/bin/bash"}, Bash},
		{"fish", map[string]string{"SHELL": "/usr/bin/fish"}, Fish},
		{"pwsh via PSModulePath", map[string]string{"PSModulePath": "C:\\m", "SHELL": "/bin/bash"}, PowerShell},
		{"unset", map[string]string{}, Bash},
	}
	for _, c := range cases {
		getenv := func(k string) string { return c.env[k] }
		if got := DetectShell(getenv); got != c.want {
			t.Errorf("%s: DetectShell = %q, want %q", c.name, got, c.want)
		}
	}
}

// TestSetupSnippetIsEvalSafe is the important one: stdout must carry the
// snippet and nothing else, so that eval "$(try-go init)" does not try to
// evaluate the guidance as shell.
func TestSetupSnippetIsEvalSafe(t *testing.T) {
	setup := Setup{
		Self:   "try-go",
		Path:   "/home/u/Projects/tries",
		Shell:  Bash,
		RCFile: "/home/u/.bashrc",
	}

	got := setup.Snippet()
	if !strings.HasPrefix(got, Sentinel+"\ntry() {") {
		t.Errorf("snippet should open with the sentinel and the function:\n%s", got)
	}

	// Nothing but shell: no prose lines.
	for _, line := range strings.Split(got, "\n") {
		for _, bad := range []string{"Add this", "Nothing has been written", "Check what you already have"} {
			if strings.Contains(line, bad) {
				t.Errorf("snippet contains guidance %q:\n%s", bad, got)
			}
		}
	}
}

// TestSetupGuidanceGoesToStderr pins the split. Guidance is useful to a
// person and fatal inside an eval, so it is never written to stdout.
func TestSetupGuidanceGoesToStderr(t *testing.T) {
	var b strings.Builder

	setup := Setup{
		Self:   "try-go",
		Path:   "/home/u/Projects/tries",
		Shell:  Bash,
		RCFile: "/home/u/.bashrc",
	}
	setup.PrintGuidance(&b)
	out := b.String()

	for _, want := range []string{
		"/home/u/.bashrc",
		"the function above goes here",
		"Nothing has been written for you",
		"/home/u/Projects/tries",
		"TRY_PATH",
		"type -a try",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("guidance missing %q\n%s", want, out)
		}
	}

	// The guidance must not contain a function definition either, or it
	// would fail if a user piped both streams together.
	if strings.Contains(out, "try() {") {
		t.Errorf("guidance should not carry the function definition:\n%s", out)
	}
}

// TestPowerShellGuidanceNamesTheAlias covers the one thing a PowerShell
// user cannot work out on their own: "try" is a reserved word, so the
// wrapper is reached through the alias the snippet installs.
func TestPowerShellGuidanceNamesTheAlias(t *testing.T) {
	var b strings.Builder
	Setup{
		Self:   "try-go",
		Path:   "/home/u/Projects/tries",
		Shell:  PowerShell,
		RCFile: "/home/u/.config/powershell/Microsoft.PowerShell_profile.ps1",
	}.PrintGuidance(&b)
	out := b.String()

	for _, want := range []string{"t <query>", "& try <query>", "Get-Command", "reserves the word try"} {
		if !strings.Contains(out, want) {
			t.Errorf("powershell guidance missing %q\n%s", want, out)
		}
	}
	if strings.Contains(out, "type -a try") {
		t.Errorf("powershell guidance should not use the bash way to list commands:\n%s", out)
	}
}

func TestSetupMentionsExistingWrapper(t *testing.T) {
	var b strings.Builder
	Setup{
		Self: "try-go", Path: "/p", Shell: Bash,
		RCFile: "/home/u/.bashrc", AlreadyInstalled: true,
	}.PrintGuidance(&b)

	if !strings.Contains(b.String(), "already active") {
		t.Errorf("expected an already-installed note:\n%s", b.String())
	}
}

func TestWrapperActiveIn(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}

	live := write("live", Sentinel+"\ntry() {\n  eval \"$(try-go)\"\n}\n")
	disabled := write("disabled", "# "+Sentinel+"\n# try() {\n#   eval x\n# }\n")

	// A try() that has nothing to do with try-go -- the Ruby original, for
	// instance. It must not be reported as a try-go install.
	foreign := write("foreign", "if command -v try; then\n  try() {\n    eval ruby-thing\n  }\nfi\n")

	if _, ok := WrapperActiveIn(live); !ok {
		t.Error("live wrapper not detected")
	}
	if f, ok := WrapperActiveIn(disabled); ok {
		t.Errorf("commented-out wrapper reported as installed (%s)", f)
	}
	if f, ok := WrapperActiveIn(foreign); ok {
		t.Errorf("an unrelated try() reported as a try-go install (%s)", f)
	}
	if f, ok := WrapperActiveIn(filepath.Join(dir, "absent")); ok {
		t.Errorf("unexpected match in %s", f)
	}
	if f, ok := WrapperActiveIn(""); ok {
		t.Errorf("an empty path should not match (%s)", f)
	}

	// The live one is still found when a disabled block precedes it, since
	// a file can accumulate several.
	write("mixed", "# "+Sentinel+"\n# try() {\n# }\n\n"+Sentinel+"\ntry() { :; }\n")
	if _, ok := WrapperActiveIn(filepath.Join(dir, "mixed")); !ok {
		t.Error("expected the live block in a mixed file to be found")
	}
}

// TestInitSnippetInvokesProgramByName checks the generated wrapper calls the
// program the way a user will type it. Baking in an absolute path would be
// wrong the moment the binary moves, and would put a build directory into
// someone's dotfiles.
func TestInitSnippetInvokesProgramByName(t *testing.T) {
	const (
		bin    = "try-go"
		bucket = "/home/u/Projects/tries"
	)

	for _, sh := range []Shell{Bash, Zsh, Fish, PowerShell} {
		got := InitSnippet(sh, bin, bucket)

		// PowerShell quotes the command, so compare without quotes.
		bare := strings.NewReplacer("'", "", `"`, "").Replace(got)
		if !regexp.MustCompile(`\b` + regexp.QuoteMeta(bin) + `\b`).MatchString(bare) {
			t.Errorf("%s: snippet does not invoke %q by name:\n%s", sh, bin, got)
		}
		if strings.Contains(bare, "/"+bin) {
			t.Errorf("%s: snippet hard-codes a path to the binary:\n%s", sh, got)
		}
		// The bare binary already emits the script, so asking it for "exec"
		// would name a mode that no longer means anything different.
		if strings.Contains(bare, bin+" exec") {
			t.Errorf("%s: snippet should call the bare binary, not an exec mode:\n%s", sh, got)
		}
		if !strings.Contains(got, bucket) {
			t.Errorf("%s: snippet does not carry the bucket path:\n%s", sh, got)
		}
	}
}

// TestPowerShellFallbackIsTheBucket guards a bug that shipped once: the
// PowerShell fallback branch used the program name where the tries bucket
// belonged, pointing users at a directory named after the binary.
//
// The fallback is a local variable now, not an assignment to the user's
// environment: the wrapper reads TRY_PATH when it is set and otherwise
// uses the baked-in bucket, without leaving anything behind.
func TestPowerShellFallbackIsTheBucket(t *testing.T) {
	got := InitSnippet(PowerShell, "try-go", "/home/u/Projects/tries")

	if !strings.Contains(got, "else { '/home/u/Projects/tries' }") {
		t.Errorf("powershell fallback should be the bucket, got:\n%s", got)
	}
	if !strings.Contains(got, "$env:TRY_PATH") {
		t.Errorf("powershell wrapper should read TRY_PATH:\n%s", got)
	}
	if strings.Contains(got, "$env:TRY_PATH =") {
		t.Errorf("powershell wrapper must not write to the user's environment:\n%s", got)
	}
	if strings.Contains(got, "else { 'try-go' }") {
		t.Errorf("powershell fallback should never be the program name:\n%s", got)
	}
}
