package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// env builds a getenv over a fixed map.
func env(pairs map[string]string) func(string) string {
	return func(k string) string { return pairs[k] }
}

// home creates a temporary home with the given relative directories in it.
func home(t *testing.T, dirs ...string) string {
	t.Helper()
	h := t.TempDir()
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(h, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return h
}

// There is one default, and it does not depend on what is on disk. A
// ~/src/tries directory existing must not change the answer.
func TestDefaultBucketIsProjectsTriesRegardlessOfDisk(t *testing.T) {
	h := home(t, "Projects/tries", "src/tries")
	cfg := Load(env(map[string]string{"HOME": h}), Overrides{})

	if want := filepath.Join(h, "Projects", "tries"); cfg.Path != want {
		t.Errorf("Path = %q, want %q", cfg.Path, want)
	}

	// Same answer when only the alternative exists.
	h2 := home(t, "src/tries")
	cfg2 := Load(env(map[string]string{"HOME": h2}), Overrides{})

	if want := filepath.Join(h2, "Projects", "tries"); cfg2.Path != want {
		t.Errorf("with only src/tries present: Path = %q, want %q", cfg2.Path, want)
	}
}

func TestPrecedenceFlagThenEnv(t *testing.T) {
	h := home(t, "Projects/tries")

	fromEnv := Load(env(map[string]string{"HOME": h, "TRY_PATH": "/from/env"}), Overrides{})
	if fromEnv.Path != "/from/env" {
		t.Errorf("env ignored: %q", fromEnv.Path)
	}

	fromFlag := Load(
		env(map[string]string{"HOME": h, "TRY_PATH": "/from/env"}),
		Overrides{Path: "/from/flag"},
	)
	if fromFlag.Path != "/from/flag" {
		t.Errorf("flag did not win: %q", fromFlag.Path)
	}
}

func TestGraduateDefaultsToBucketParent(t *testing.T) {
	h := home(t, "Projects/tries")
	cfg := Load(env(map[string]string{"HOME": h}), Overrides{})

	if want := filepath.Join(h, "Projects"); cfg.Graduate != want {
		t.Errorf("Graduate = %q, want %q", cfg.Graduate, want)
	}

	explicit := Load(
		env(map[string]string{"HOME": h, "TRY_GRADUATE": "/elsewhere"}),
		Overrides{},
	)
	if explicit.Graduate != "/elsewhere" {
		t.Errorf("Graduate = %q, want /elsewhere", explicit.Graduate)
	}
}

func TestCheckBucket(t *testing.T) {
	h := home(t, "Projects/tries")
	good := Config{Path: filepath.Join(h, "Projects", "tries")}

	if err := CheckBucket(good); err != nil {
		t.Fatalf("existing bucket reported as a problem: %v", err)
	}

	missing := Config{Path: filepath.Join(h, "nope")}
	err := CheckBucket(missing)
	if err == nil {
		t.Fatal("missing bucket should be reported")
	}

	// The message has to say what went wrong and how to fix it; a bare
	// error string leaves the user guessing.
	for _, want := range []string{"nope", "mkdir -p", "TRY_PATH", "init"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error message missing %q:\n%s", want, err.Error())
		}
	}

	// A file where a directory belongs is also a problem.
	file := filepath.Join(h, "afile")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := CheckBucket(Config{Path: file}); err == nil {
		t.Error("a plain file should not pass as a bucket")
	}
}

// The environment is resolved once, at startup. NO_COLOR and TRY_NO_COLORS
// both mean "no attributes".
func TestNoColorEnvironmentDisablesAttributes(t *testing.T) {
	for _, pairs := range []map[string]string{
		{"NO_COLOR": "1"},
		{"TRY_NO_COLORS": "1"},
		{"TRY_NO_COLORS": "true"},
	} {
		cfg := Load(env(pairs), Overrides{})
		if !cfg.NoColors {
			t.Errorf("Load(%v).NoColors = false, want true", pairs)
		}
	}
}
