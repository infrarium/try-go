package script

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// testEnv returns a copy of the environment with dir first on PATH, any
// inherited TRY_PATH removed, and TRY_PATH set to tryPath when it is non-nil.
// A developer's own TRY_PATH would otherwise decide what these tests assert.
func testEnv(dir string, tryPath *string) []string {
	env := make([]string, 0, len(os.Environ())+2)
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "PATH=") || strings.HasPrefix(kv, "TRY_PATH=") {
			continue
		}
		env = append(env, kv)
	}
	env = append(env, "PATH="+dir+":"+os.Getenv("PATH"))
	if tryPath != nil {
		env = append(env, "TRY_PATH="+*tryPath)
	}
	return env
}

// fakeTryGo writes an executable named try-go into a fresh bin directory. It
// records its argv, one argument per line, then prints body and exits with
// code -- the shape the wrapper expects from the real program.
func fakeTryGo(t *testing.T, dir, body string, code int) (binDir, argvFile string) {
	t.Helper()

	binDir = filepath.Join(dir, "bin")
	argvFile = filepath.Join(dir, "argv")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("creating the fake bin directory: %v", err)
	}

	script := "#!/bin/sh\n" +
		"printf '%s\\n' \"$@\" > " + Quote(argvFile) + "\n" +
		body + "\n" +
		"exit " + strconv.Itoa(code) + "\n"
	if err := os.WriteFile(filepath.Join(binDir, "try-go"), []byte(script), 0o755); err != nil {
		t.Fatalf("writing the fake try-go: %v", err)
	}
	return binDir, argvFile
}

// usableShell resolves bin on PATH and proves it can actually run. A mise shim
// for a shell that is not installed is on PATH yet fails on every invocation;
// that is an environment gap, not a defective wrapper, so it is reported and
// treated like an absent shell.
func usableShell(t *testing.T, bin string, args ...string) (string, bool) {
	t.Helper()

	path, err := exec.LookPath(bin)
	if err != nil {
		t.Logf("%s is not on PATH", bin)
		return "", false
	}
	if err := exec.Command(path, args...).Run(); err != nil {
		t.Logf("%s is on PATH at %s but will not run (%v)", bin, path, err)
		return "", false
	}
	return path, true
}

// runShell writes body to a script in dir and runs it with bin. The script's
// working directory is dir, so pwd and relative assertions are predictable.
func runShell(t *testing.T, bin, dir, body string, env []string) (string, error) {
	t.Helper()

	name := filepath.Join(dir, "driver.sh")
	if err := os.WriteFile(name, []byte(body), 0o700); err != nil {
		t.Fatalf("writing the driver script: %v", err)
	}

	cmd := exec.Command(bin, name)
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// bashDriver renders the bash wrapper in a form a test process can run. The
// generated snippet sends the program's stderr to /dev/tty so the full-screen
// selector reaches the user's terminal; a test has no controlling terminal, so
// opening it fails and the capture would come back empty. Swapping in
// /dev/null leaves every other byte of the wrapper exactly as generated.
func bashDriver(bucket string) string {
	return strings.ReplaceAll(InitSnippet(Bash, "try-go", bucket), "2>/dev/tty", "2>/dev/null")
}

// TestWrapperParsesInItsShell feeds each generated snippet to the parser of
// the shell it targets: a wrapper that does not parse breaks every new shell
// the user opens.
func TestWrapperParsesInItsShell(t *testing.T) {
	cases := []struct {
		name string
		sh   Shell
		bin  string
	}{
		{"bash", Bash, "bash"},
		// Zsh gets the same snippet as bash, so bash's parser covers the
		// syntax; zsh itself is not assumed to be installed.
		{"zsh", Zsh, "bash"},
		{"fish", Fish, "fish"},
	}

	// A path with an apostrophe, a dollar and a space is what makes a broken
	// quoting scheme visible to the parser as well as at runtime.
	const bucket = "/home/u/it's a $BUCKET"

	for _, c := range cases {
		bin, ok := usableShell(t, c.bin, "-c", "true")
		if !ok {
			t.Logf("nothing to parse the %s snippet with", c.name)
			continue
		}

		snippet := InitSnippet(c.sh, "try-go", bucket)
		file := filepath.Join(t.TempDir(), "snippet."+c.name)
		if err := os.WriteFile(file, []byte(snippet), 0o600); err != nil {
			t.Fatalf("%s: writing the snippet: %v", c.name, err)
		}

		if out, err := exec.Command(bin, "-n", file).CombinedOutput(); err != nil {
			t.Errorf("%s: %s -n rejected the generated wrapper: %v\n%s\nsnippet:\n%s",
				c.name, c.bin, err, out, snippet)
		}
	}
}

// TestWrapperPassesTheBucketThroughIntact is the regression for interpolating
// the default bucket raw inside "${TRY_PATH:-...}": the default was still
// subject to parameter and command expansion, so a bucket containing "$(...)"
// ran as a command on every call, and one containing a space or a "$" silently
// pointed at the wrong directory.
func TestWrapperPassesTheBucketThroughIntact(t *testing.T) {
	bashBin, err := exec.LookPath("bash")
	if err != nil {
		t.Log("bash is not on PATH; the generated wrapper cannot be executed here")
		return
	}

	dir := t.TempDir()
	payload := filepath.Join(dir, "pwned")
	bucket := filepath.Join(dir, "tries it's a $DOLLAR `tick` $(touch "+payload+")")
	override := filepath.Join(dir, "override a $DOLLAR `tick`")

	cases := []struct {
		name    string
		tryPath *string
		want    string
	}{
		{"default bucket", nil, bucket},
		{"empty TRY_PATH falls back to the bucket", new(""), bucket},
		{"TRY_PATH wins when non-empty", new(override), override},
	}

	driver := bashDriver(bucket) + "\ntry\n"

	for _, c := range cases {
		binDir, argvFile := fakeTryGo(t, t.TempDir(), "", 0)
		out, err := runShell(t, bashBin, dir, driver, testEnv(binDir, c.tryPath))
		if err != nil {
			t.Fatalf("%s: wrapper failed: %v\n%s", c.name, err, out)
		}

		recorded, err := os.ReadFile(argvFile)
		if err != nil {
			t.Fatalf("%s: the wrapper never ran try-go: %v\n%s", c.name, err, out)
		}
		lines := strings.Split(strings.TrimSuffix(string(recorded), "\n"), "\n")
		if len(lines) != 2 || lines[0] != "--path" {
			t.Errorf("%s: try-go argv = %q, want --path and the bucket", c.name, lines)
			continue
		}
		// Byte for byte: no expansion, no word splitting, no truncation.
		if lines[1] != c.want {
			t.Errorf("%s: --path argument = %q, want %q", c.name, lines[1], c.want)
		}

		if _, err := os.Stat(payload); err == nil {
			t.Errorf("%s: the bucket's $(...) payload executed; it must stay inert", c.name)
		}
	}
}

// TestWrapperSurvivesSetE is the regression for the bare command
// substitution: under set -e in the caller's shell a failed capture aborted
// the shell before the rc guard was reached, so a cancelled selector closed
// the user's terminal.
func TestWrapperSurvivesSetE(t *testing.T) {
	bashBin, err := exec.LookPath("bash")
	if err != nil {
		t.Log("bash is not on PATH; the generated wrapper cannot be executed here")
		return
	}

	for _, code := range []int{1, 2} {
		dir := t.TempDir()
		marker := filepath.Join(dir, "evaluated")
		// A command-shaped fallback: if the wrapper evaluated it rather than
		// printing it, the marker would appear.
		fallback := "mkdir -p " + Quote(marker)

		binDir, _ := fakeTryGo(t, dir, "printf '%s' "+Quote(fallback), code)
		driver := "set -e\n" + bashDriver(filepath.Join(dir, "tries")) +
			"\ntry\nprintf 'SURVIVED\\n'\n"

		out, err := runShell(t, bashBin, dir, driver, testEnv(binDir, nil))
		if err != nil {
			t.Errorf("exit %d: set -e killed the caller: %v\n%s", code, err, out)
			continue
		}
		if !strings.Contains(out, "SURVIVED") {
			t.Errorf("exit %d: the caller did not survive the wrapper:\n%s", code, out)
		}
		if !strings.Contains(out, fallback) {
			t.Errorf("exit %d: the wrapper did not print the fallback %q:\n%s", code, fallback, out)
		}
		if _, err := os.Stat(marker); err == nil {
			t.Errorf("exit %d: the fallback was evaluated instead of printed", code)
		}
	}
}

// TestPowerShellSnippetDoublesApostrophes is the regression for reusing the
// POSIX quoter in PowerShell: inside a PowerShell single-quoted string an
// apostrophe is escaped by doubling it, so the POSIX escaping produced a
// profile that would not parse.
func TestPowerShellSnippetDoublesApostrophes(t *testing.T) {
	const bucket = "/home/u/it's here"
	const self = "/opt/it's/try-go"

	got := InitSnippet(PowerShell, self, bucket)

	if strings.Contains(got, `'\''`) {
		t.Errorf("powershell snippet carries the POSIX escape sequence:\n%s", got)
	}
	for _, want := range []string{
		"else { '/home/u/it''s here' }",
		"$psi.FileName = '/opt/it''s/try-go'",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("powershell snippet missing %q:\n%s", want, got)
		}
	}

	// PowerShell is not assumed to be installed; when it is, let its own
	// parser confirm the apostrophes are spelled the way it expects.
	pwsh, ok := usableShell(t, "pwsh", "-NoProfile", "-NonInteractive", "-Command", "true")
	if !ok {
		t.Log("no working pwsh; the snippet was checked as text only")
		return
	}
	file := filepath.Join(t.TempDir(), "profile.ps1")
	if err := os.WriteFile(file, []byte(got), 0o600); err != nil {
		t.Fatalf("writing the snippet: %v", err)
	}
	cmd := exec.Command(pwsh, "-NoProfile", "-NonInteractive", "-Command",
		`$null = [scriptblock]::Create((Get-Content -Raw 'profile.ps1'))`)
	cmd.Dir = filepath.Dir(file)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("pwsh rejected the generated snippet: %v\n%s\nsnippet:\n%s", err, out, got)
	}
}

// TestGuidanceUsesTheShellsOwnSource pins the reload hint. "source" does not
// exist in PowerShell, so the guidance sent those users a command their shell
// rejects.
func TestGuidanceUsesTheShellsOwnSource(t *testing.T) {
	cases := []struct {
		name    string
		setup   Setup
		want    string
		notWant string
	}{
		{
			name: "powershell",
			setup: Setup{
				Self: "try-go", Path: "/p", Shell: PowerShell,
				RCFile: "/home/u/.config/powershell/Microsoft.PowerShell_profile.ps1",
			},
			want:    "or run:  . /home/u/.config/powershell/Microsoft.PowerShell_profile.ps1",
			notWant: "source ",
		},
		{
			name:  "bash",
			setup: Setup{Self: "try-go", Path: "/p", Shell: Bash, RCFile: "/home/u/.bashrc"},
			want:  "or run:  source /home/u/.bashrc",
			// The dot-source form belongs to PowerShell alone.
			notWant: "or run:  . ",
		},
	}

	for _, c := range cases {
		var b strings.Builder
		c.setup.PrintGuidance(&b)
		got := b.String()

		if !strings.Contains(got, c.want) {
			t.Errorf("%s: guidance missing %q\n%s", c.name, c.want, got)
		}
		if strings.Contains(got, c.notWant) {
			t.Errorf("%s: guidance should not contain %q\n%s", c.name, c.notWant, got)
		}
	}
}
