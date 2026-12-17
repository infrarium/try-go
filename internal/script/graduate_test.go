package script

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// TestGraduateChainsStages is the regression for the newline-joined graduate
// script: with every stage independent, a failed one did not stop the rest, so
// an unwritable destination parent left the source in place and "ln -s" then
// created a link inside it instead of a link to it.
func TestGraduateChainsStages(t *testing.T) {
	got := Emit(Selection{Kind: KindGraduate, Src: "/tries/x", Dest: "/proj/x"})
	want := "mkdir -p '/proj' && mv '/tries/x' '/proj/x' && " +
		"ln -s '/proj/x' '/tries/x' && cd '/proj/x'"

	if got != want {
		t.Errorf("graduate script = %q, want %q", got, want)
	}
	if strings.Contains(got, "\n") {
		t.Errorf("graduate script must be one command list, got:\n%s", got)
	}

	// Both wrappers decide whether to evaluate by looking at the first word.
	// A chained list still starts with "mkdir ", which is what keeps it
	// eval-able in bash and PowerShell alike.
	bashGuard := regexp.MustCompile(`^mkdir `)
	pwshGuard := regexp.MustCompile(`^\s*(cd|mkdir|git|mv|ln|rm)\s`)
	if !bashGuard.MatchString(got) {
		t.Errorf("bash eval guard would not recognise %q", got)
	}
	if !pwshGuard.MatchString(got) {
		t.Errorf("powershell eval guard would not recognise %q", got)
	}
}

// TestGraduateStopsAtTheFirstFailure proves the chaining has an effect: with
// "mv" failing, neither the symlink nor the cd may run.
func TestGraduateStopsAtTheFirstFailure(t *testing.T) {
	shBin, err := exec.LookPath("sh")
	if err != nil {
		t.Log("sh is not on PATH; the graduate script cannot be executed here")
		return
	}

	dir := t.TempDir()
	markers := filepath.Join(dir, "markers")
	stubs := filepath.Join(dir, "stubs")
	if err := os.MkdirAll(stubs, 0o755); err != nil {
		t.Fatalf("creating the stub directory: %v", err)
	}

	// mkdir, mv and ln are programs, so PATH stubs intercept them. cd is a
	// regular builtin in every POSIX shell, and a function of that name takes
	// precedence over a builtin, so it is stubbed in the driver instead.
	writeStub := func(name string, code int) {
		t.Helper()
		body := "#!/bin/sh\n" +
			"printf '%s\\n' " + Quote(name) + " >> " + Quote(markers) + "\n" +
			"exit " + strconv.Itoa(code) + "\n"
		if err := os.WriteFile(filepath.Join(stubs, name), []byte(body), 0o755); err != nil {
			t.Fatalf("writing the %s stub: %v", name, err)
		}
	}
	writeStub("mkdir", 0)
	writeStub("mv", 1)
	writeStub("ln", 0)

	snippet := Emit(Selection{Kind: KindGraduate, Src: "/tries/x", Dest: "/proj/x"})
	driver := "cd() { printf '%s\\n' cd >> " + Quote(markers) + "; }\n" + snippet + "\n"

	// The script is expected to fail once mv does; the interesting result is
	// which stages ran, not the exit status.
	out, err := runShell(t, shBin, dir, driver, testEnv(stubs, nil))
	if err == nil {
		t.Errorf("expected the chain to stop at the failing mv:\n%s", out)
	}

	recorded, err := os.ReadFile(markers)
	if err != nil {
		t.Fatalf("no stage ran: %v\n%s", err, out)
	}
	const want = "mkdir\nmv\n"
	if string(recorded) != want {
		t.Errorf("stages run = %q, want %q: a failing stage must stop the rest\n%s",
			recorded, want, out)
	}
}

// TestGraduateSnippetSatisfiesTheWrapperGuard runs the generated bash wrapper
// against a fake that prints the graduate script. The wrapper evaluates it
// rather than printing it, which is what proves a "&&"-joined single line is
// still recognised by the guard.
func TestGraduateSnippetSatisfiesTheWrapperGuard(t *testing.T) {
	bashBin, err := exec.LookPath("bash")
	if err != nil {
		t.Log("bash is not on PATH; the generated wrapper cannot be executed here")
		return
	}

	dir := t.TempDir()
	src := filepath.Join(dir, "tries", "x")
	dest := filepath.Join(dir, "proj", "x")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatalf("creating the source directory: %v", err)
	}

	snippet := Emit(Selection{Kind: KindGraduate, Src: src, Dest: dest})
	binDir, _ := fakeTryGo(t, dir, "printf '%s' "+Quote(snippet), 0)

	driver := bashDriver(filepath.Join(dir, "tries")) + "\ntry\npwd\n"
	out, err := runShell(t, bashBin, dir, driver, testEnv(binDir, nil))
	if err != nil {
		t.Fatalf("wrapper failed: %v\n%s", err, out)
	}

	if strings.Contains(out, "mkdir -p") {
		t.Errorf("the wrapper printed the graduate script instead of evaluating it:\n%s", out)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if got := lines[len(lines)-1]; got != dest {
		t.Errorf("working directory after the wrapper = %q, want %q\n%s", got, dest, out)
	}
}
