package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/infrarium/try-go/internal/cli"
	"github.com/infrarium/try-go/internal/config"
	"github.com/infrarium/try-go/internal/script"
	"github.com/infrarium/try-go/internal/workspace"
)

// captureStdout runs fn with os.Stdout redirected, and returns whatever was
// written to it.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	old := os.Stdout
	os.Stdout = w
	fn()
	w.Close()
	os.Stdout = old
	b, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	return string(b)
}

// TestDiagnosticsNeverReachStdout guards the one channel the wrapper
// evaluates. The wrapper runs what try-go prints on stdout, so a help text
// printed there under a success code is executed as shell: "try --help"
// would run the first line of the help as a command and the second as
// another.
func TestDiagnosticsNeverReachStdout(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"-h"}, {"--version"}, {"-v"}} {
		var code int
		out := captureStdout(t, func() { code = run(args) })
		if out != "" {
			t.Errorf("%v wrote %d bytes to stdout, which the wrapper evaluates:\n%s",
				args, len(out), out)
		}
		if code != exitOK {
			t.Errorf("%v returned %d, want %d (ok)", args, code, exitOK)
		}
	}
}

// TestBareHelpIsAQueryNotADiagnostic pins that "help" and "version" are
// ordinary words. A directory in the bucket may be called "help", and
// "try-go delete help" has to delete it rather than print the help text.
func TestBareHelpIsAQueryNotADiagnostic(t *testing.T) {
	for _, args := range [][]string{
		{"help"},
		{"version"},
		{"delete", "help"},
		{"rename", "old", "version"},
	} {
		if text, ok := diagnostic(args); ok {
			t.Errorf("%v should be a search query or a verb argument, not a diagnostic; got:\n%s",
				args, text)
		}
	}
}

// barePRNumber decides whether an argument is a plain pull request number,
// which selects the in-repo form, rather than a url or shorthand.
func TestBarePRNumber(t *testing.T) {
	cases := []struct {
		in   string
		want int
		ok   bool
	}{
		{"1", 1, true},
		{"123", 123, true},
		{"0", 0, false},
		{"", 0, false},
		{"-1", 0, false},
		{"12a", 0, false},
		{"owner/repo#12", 0, false},
		{"https://github.com/o/r/pull/12", 0, false},
		{" 12", 0, false},
	}
	for _, c := range cases {
		got, ok := barePRNumber(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("barePRNumber(%q) = (%d, %v), want (%d, %v)",
				c.in, got, ok, c.want, c.ok)
		}
	}
}

// TestBucketNameKeepsDatePrefix checks that a bucket argument is used
// verbatim. A bucket entry's name is its on-disk name, so a date prefix
// must survive: renaming "2026-09-21-foo" must address that directory,
// not a slugified "foo".
func TestBucketNameKeepsDatePrefix(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"2026-09-21-foo", "2026-09-21-foo", true},
		{"foo", "foo", true},
		{"My Cool Thing", "My Cool Thing", true},
		{"", "", false},
		{".", ".", false},
		{"..", "..", false},
		{"a/b", "a/b", false},
		{"a\\b", "a\\b", false},
	}
	for _, c := range cases {
		got, err := bucketName(c.in)
		if c.ok {
			if err != nil {
				t.Errorf("bucketName(%q) returned error %v, want success", c.in, err)
				continue
			}
			if got != c.want {
				t.Errorf("bucketName(%q) = %q, want %q", c.in, got, c.want)
			}
			continue
		}
		if err == nil {
			t.Errorf("bucketName(%q) = %q, want error", c.in, got)
		}
	}
}

// TestRunDeleteRemovesSymlinkNotTarget checks that a graduated entry — a
// symlink in the bucket pointing at a directory outside it — is deleted as the
// link, not as the directory it points at. rm -rf removes the link itself, so
// the path handed to it must be the unresolved bucket path. A real directory
// still resolves to itself, and a target outside the bucket is still
// rejected.
func TestRunDeleteRemovesSymlinkNotTarget(t *testing.T) {
	bucket := t.TempDir()
	graduateDir := t.TempDir()

	link := filepath.Join(bucket, "2026-10-19-cctv-viewer")
	if err := os.Symlink(graduateDir, link); err != nil {
		t.Fatalf("symlink: %v", err)
	}

	root, err := filepath.EvalSymlinks(bucket)
	if err != nil {
		t.Fatalf("EvalSymlinks(%q): %v", bucket, err)
	}

	paths, err := deleteTargets(root, bucket, []string{"2026-10-19-cctv-viewer"})
	if err != nil {
		t.Fatalf("deleteTargets returned error %v, want success", err)
	}
	if len(paths) != 1 {
		t.Fatalf("deleteTargets returned %d paths (%v), want 1", len(paths), paths)
	}
	if paths[0] != link {
		t.Errorf("deleteTargets returned %q, want the bucket link %q", paths[0], link)
	}
	if paths[0] == graduateDir {
		t.Errorf("deleteTargets returned the link target %q, want the link itself", graduateDir)
	}

	// A real directory inside the bucket still resolves to itself.
	real := filepath.Join(bucket, "2026-10-20-real")
	if err := os.Mkdir(real, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	paths, err = deleteTargets(root, bucket, []string{"2026-10-20-real"})
	if err != nil {
		t.Fatalf("deleteTargets returned error %v, want success", err)
	}
	if len(paths) != 1 || paths[0] != real {
		t.Errorf("deleteTargets returned %v, want [%q]", paths, real)
	}

	// A target that resolves outside the bucket is still rejected: the
	// guard is untouched for non-symlinks.
	elsewhere := t.TempDir()
	paths, err = deleteTargets(elsewhere, bucket, []string{"2026-10-20-real"})
	if err == nil {
		t.Errorf("deleteTargets returned %v, want an error for a target outside the bucket", paths)
	}
}

// captureStreams runs fn with os.Stdout and os.Stderr redirected, and
// returns the exit code together with what each stream carried.
//
// try-go splits its output: the shell snippet goes to stdout, every
// diagnostic goes to stderr. A test that asserts on either has to capture
// both, or the streams bleed into the test log.
func captureStreams(t *testing.T, fn func() int) (code int, stdout, stderr string) {
	t.Helper()

	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}

	origOut, origErr := os.Stdout, os.Stderr
	t.Cleanup(func() {
		os.Stdout, os.Stderr = origOut, origErr
	})
	os.Stdout, os.Stderr = outW, errW

	var outBuf, errBuf bytes.Buffer
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); _, _ = io.Copy(&outBuf, outR) }()
	go func() { defer wg.Done(); _, _ = io.Copy(&errBuf, errR) }()

	code = fn()

	os.Stdout, os.Stderr = origOut, origErr
	_ = outW.Close()
	_ = errW.Close()
	wg.Wait()
	_ = outR.Close()
	_ = errR.Close()

	return code, outBuf.String(), errBuf.String()
}

// TestRunRenameSourceMustExist pins the existence check on the rename
// source.
//
// Renaming something that is not in the bucket is refused, and the message
// names the source the user typed. A real directory is allowed. So is a
// graduated entry — a symlink in the bucket pointing at a directory that has
// left it — because the link is still an entry of the bucket: mv renames
// the link itself and leaves the graduated directory untouched.
//
// The source name is used verbatim, so a date prefix is part of the
// directory's name rather than something to be stripped: the check looks for
// "2026-10-19-x", not for "x".
func TestRunRenameSourceMustExist(t *testing.T) {
	bucket := t.TempDir()
	cfg := config.Config{Path: bucket}

	rename := func(c config.Config, old, new string) (int, string, string) {
		return captureStreams(t, func() int {
			return runRename(c, cli.Command{Name: "rename", Args: []string{old, new}})
		})
	}

	// A source that is not in the bucket is refused, and the refusal
	// names the source the user typed.
	code, stdout, stderr := rename(cfg, "nope", "whatever")
	if code != exitUsage {
		t.Errorf("renaming a missing source returned %d, want %d (usage)", code, exitUsage)
	}
	if !strings.Contains(stderr, "try-go: nope does not exist") {
		t.Errorf("refusal should name the missing source, got:\n%s", stderr)
	}
	if stdout != "" {
		t.Errorf("a refused rename should print no snippet, got:\n%s", stdout)
	}

	// A real directory in the bucket may be renamed.
	real := filepath.Join(bucket, "2026-10-19-real")
	if err := os.Mkdir(real, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	renamed := filepath.Join(bucket, "2026-10-19-renamed")
	code, stdout, stderr = rename(cfg, "2026-10-19-real", "2026-10-19-renamed")
	if code != exitOK {
		t.Errorf("renaming a real directory returned %d, want %d (ok); stderr:\n%s", code, exitOK, stderr)
	}
	want := "mv " + script.Quote(real) + " " + script.Quote(renamed)
	if !strings.Contains(stdout, want) {
		t.Errorf("snippet should be %q, got:\n%s", want, stdout)
	}

	// A graduated entry is a symlink pointing at a directory outside the
	// bucket. It counts as present — the link is what the bucket holds —
	// so renaming it is allowed, and the mv must move the link rather
	// than the directory behind it.
	graduateDir := t.TempDir()
	link := filepath.Join(bucket, "2026-10-19-graduated")
	if err := os.Symlink(graduateDir, link); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	if !workspace.Exists(bucket, "2026-10-19-graduated") {
		t.Errorf("a graduated symlink to a live directory should count as present")
	}
	graduatedNew := filepath.Join(bucket, "2026-10-19-graduated-renamed")
	code, stdout, stderr = rename(cfg, "2026-10-19-graduated", "2026-10-19-graduated-renamed")
	if code != exitOK {
		t.Errorf("renaming a graduated symlink returned %d, want %d (ok); stderr:\n%s", code, exitOK, stderr)
	}
	want = "mv " + script.Quote(link) + " " + script.Quote(graduatedNew)
	if !strings.Contains(stdout, want) {
		t.Errorf("snippet should rename the link %q, got:\n%s", want, stdout)
	}
	if strings.Contains(stdout, script.Quote(graduateDir)) {
		t.Errorf("snippet must not touch the graduated directory %q, got:\n%s", graduateDir, stdout)
	}
	if _, err := os.Stat(graduateDir); err != nil {
		t.Errorf("the graduated directory should be untouched: %v", err)
	}

	// The date prefix is part of the directory's name: the check sees
	// "2026-10-19-x", not a stripped "x".
	dated := filepath.Join(bucket, "2026-10-19-x")
	if err := os.Mkdir(dated, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	code, stdout, stderr = rename(cfg, "2026-10-19-x", "2026-10-19-y")
	if code != exitOK {
		t.Errorf("renaming the dated directory returned %d, want %d (ok); stderr:\n%s", code, exitOK, stderr)
	}
	want = "mv " + script.Quote(dated) + " " + script.Quote(filepath.Join(bucket, "2026-10-19-y"))
	if !strings.Contains(stdout, want) {
		t.Errorf("snippet should be %q, got:\n%s", want, stdout)
	}

	// A bucket holding only "x" does not hold "2026-10-19-x", so the
	// dated name is refused — and refused by its full name.
	other := t.TempDir()
	if err := os.Mkdir(filepath.Join(other, "x"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	code, stdout, stderr = rename(config.Config{Path: other}, "2026-10-19-x", "2026-10-19-y")
	if code != exitUsage {
		t.Errorf("renaming a missing dated source returned %d, want %d (usage)", code, exitUsage)
	}
	if !strings.Contains(stderr, "try-go: 2026-10-19-x does not exist") {
		t.Errorf("refusal should name the dated source verbatim, got:\n%s", stderr)
	}
	if stdout != "" {
		t.Errorf("a refused rename should print no snippet, got:\n%s", stdout)
	}
}
