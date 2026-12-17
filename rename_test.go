package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/infrarium/try-go/internal/cli"
	"github.com/infrarium/try-go/internal/config"
	"github.com/infrarium/try-go/internal/script"
)

// renameIn runs the rename verb against bucket and reports the exit code and
// both streams. The streams are captured together because the contract is a
// split one: stdout carries only the snippet the shell will evaluate, every
// diagnostic goes to stderr.
func renameIn(t *testing.T, bucket, old, new string) (code int, stdout, stderr string) {
	t.Helper()
	return captureStreams(t, func() int {
		return runRename(config.Config{Path: bucket}, cli.Command{
			Name: "rename",
			Args: []string{old, new},
		})
	})
}

// mkdirs creates the named directories inside bucket.
func mkdirs(t *testing.T, bucket string, names ...string) {
	t.Helper()
	for _, name := range names {
		if err := os.MkdirAll(filepath.Join(bucket, name), 0o755); err != nil {
			t.Fatalf("mkdir %q: %v", name, err)
		}
	}
}

// TestRenameSanitizesTarget pins that the new name goes through
// workspace.SlugName, the same slug rules the create flow uses, except that
// a leading date prefix is kept: the date is part of the name the user
// typed. Whatever else the user types, the emitted snippet renames to the
// slug.
func TestRenameSanitizesTarget(t *testing.T) {
	bucket := t.TempDir()
	mkdirs(t, bucket, "src")
	src := filepath.Join(bucket, "src")

	for _, tc := range []struct {
		raw  string
		slug string
	}{
		{"My New Dir", "my-new-dir"},
		{"  spaced  ", "spaced"},
		{"snake_case", "snake-case"},
		{"a.b", "ab"},
		{"a/b", "ab"},
		{"Ünïcodé", "ünïcodé"},
		{"MyDir!!", "mydir"},
		{"2026-10-19-renamed", "2026-10-19-renamed"},
		{"2026-10-14", "2026-10-14"},
	} {
		code, stdout, stderr := renameIn(t, bucket, "src", tc.raw)
		want := "mv " + script.Quote(src) + " " + script.Quote(filepath.Join(bucket, tc.slug)) + "\n"
		if code != exitOK {
			t.Errorf("rename to %q returned %d, want %d (ok); stderr:\n%s", tc.raw, code, exitOK, stderr)
		}
		if stdout != want {
			t.Errorf("rename to %q printed:\n%q\nwant:\n%q", tc.raw, stdout, want)
		}
		if stderr != "" {
			t.Errorf("rename to %q wrote to stderr, which should stay quiet on success:\n%s", tc.raw, stderr)
		}
	}
}

// TestRenameRejectsEmptySanitizedTarget pins that a new name with nothing
// usable in it is refused as a usage error, before any filesystem check, and
// that nothing lands on stdout.
func TestRenameRejectsEmptySanitizedTarget(t *testing.T) {
	bucket := t.TempDir()
	mkdirs(t, bucket, "src")

	for _, raw := range []string{"!!!", "   ", ".."} {
		code, stdout, stderr := renameIn(t, bucket, "src", raw)
		if code != exitUsage {
			t.Errorf("rename to %q returned %d, want %d (usage)", raw, code, exitUsage)
		}
		if stdout != "" {
			t.Errorf("refused rename to %q printed a snippet:\n%s", raw, stdout)
		}
		if !strings.Contains(stderr, "try-go: new name must contain letters or digits") {
			t.Errorf("refusal for %q should name the reason, got:\n%s", raw, stderr)
		}
	}
}

// TestRenameRejectsExistingSanitizedTarget pins that the collision check runs
// on the sanitized name and names it, not the raw input the user typed.
func TestRenameRejectsExistingSanitizedTarget(t *testing.T) {
	bucket := t.TempDir()
	mkdirs(t, bucket, "src", "taken")

	code, stdout, stderr := renameIn(t, bucket, "src", "TaKeN")
	if code != exitUsage {
		t.Errorf("rename colliding with an existing directory returned %d, want %d (usage)", code, exitUsage)
	}
	if stdout != "" {
		t.Errorf("a refused rename should print no snippet, got:\n%s", stdout)
	}
	if !strings.Contains(stderr, "try-go: a directory named taken already exists") {
		t.Errorf("refusal should name the sanitized target, got:\n%s", stderr)
	}
}

// TestRenameOldNameIsVerbatim pins that the source is matched and emitted
// exactly as typed. A bucket entry's name is its on-disk name, so it must
// never be slugified: doing so would address a directory that does not exist.
func TestRenameOldNameIsVerbatim(t *testing.T) {
	bucket := t.TempDir()
	mkdirs(t, bucket, "My Dir", "2026-10-19-literal")
	spaced := filepath.Join(bucket, "My Dir")

	// A directory literally named with a space is found by that exact name,
	// while the target is still sanitized.
	code, stdout, stderr := renameIn(t, bucket, "My Dir", "New Name")
	want := "mv " + script.Quote(spaced) + " " + script.Quote(filepath.Join(bucket, "new-name")) + "\n"
	if code != exitOK {
		t.Errorf("renaming a source with a space returned %d, want %d (ok); stderr:\n%s", code, exitOK, stderr)
	}
	if stdout != want {
		t.Errorf("snippet should be:\n%q\ngot:\n%q", want, stdout)
	}

	// The source lookup is case- and space-sensitive: "my dir" is not
	// "My Dir", and the refusal quotes it unchanged.
	code, stdout, stderr = renameIn(t, bucket, "my dir", "whatever")
	if code != exitUsage {
		t.Errorf("renaming a missing source returned %d, want %d (usage)", code, exitUsage)
	}
	if stdout != "" {
		t.Errorf("a refused rename should print no snippet, got:\n%s", stdout)
	}
	if !strings.Contains(stderr, "try-go: my dir does not exist") {
		t.Errorf("refusal should name the source verbatim, got:\n%s", stderr)
	}

	// A dated source is likewise looked up whole, not as its slug.
	code, stdout, stderr = renameIn(t, bucket, "2026-10-19-literal", "Renamed")
	want = "mv " + script.Quote(filepath.Join(bucket, "2026-10-19-literal")) +
		" " + script.Quote(filepath.Join(bucket, "renamed")) + "\n"
	if code != exitOK {
		t.Errorf("renaming a dated source returned %d, want %d (ok); stderr:\n%s", code, exitOK, stderr)
	}
	if stdout != want {
		t.Errorf("snippet should be:\n%q\ngot:\n%q", want, stdout)
	}
}
