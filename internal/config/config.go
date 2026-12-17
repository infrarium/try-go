// Package config resolves runtime configuration from flags and the
// environment. It performs no I/O beyond reading environment variables, so
// it is safe to call from tests with a synthetic getter.
package config

import (
	"path/filepath"
)

// Config holds everything the rest of the program needs to know about where
// it is running. Resolved once at startup and then passed around as a value.
type Config struct {
	// Path is the tries bucket: the directory holding date-prefixed scratch
	// directories. This is the root of everything the selector lists.
	Path string

	// Graduate is the graduate destination. Directories "graduated" out of
	// the bucket land here.
	Graduate string

	// NoColors strips every text attribute from the interface, leaving plain
	// layout. The interface sets no colours of its own, so this is about
	// emphasis rather than palette.
	NoColors bool
}

// Overrides are the values supplied on the command line. Empty fields mean
// "not specified" and fall through to the environment.
type Overrides struct {
	Path     string
	NoColors bool
}

// Load resolves configuration. getenv is normally os.Getenv; tests pass a
// synthetic function. Precedence is flag, then environment, then default.
func Load(getenv func(string) string, ov Overrides) Config {
	cfg := Config{
		NoColors: ov.NoColors || truthy(getenv("TRY_NO_COLORS")) || getenv("NO_COLOR") != "",
	}

	cfg.Path = firstNonEmpty(ov.Path, getenv("TRY_PATH"), defaultBucket(getenv))
	cfg.Path = absOr(cfg.Path)

	// Graduate defaults to the parent of the bucket, so graduating "up" is
	// the default gesture and matches the common ~/Projects/tries layout.
	if p := getenv("TRY_GRADUATE"); p != "" {
		cfg.Graduate = absOr(p)
	} else {
		cfg.Graduate = filepath.Dir(cfg.Path)
	}

	return cfg
}

// defaultBucket picks a tries directory when TRY_PATH is unset.
//
// There is exactly one default: ~/Projects/tries. It is not chosen by
// looking at what happens to exist on disk, because an answer that depends
// on which directories are present is an answer you cannot predict or
// explain. If the bucket is somewhere else, TRY_PATH or --path says so.
func defaultBucket(getenv func(string) string) string {
	home := getenv("HOME")
	if home == "" {
		return "tries"
	}
	return filepath.Join(home, "Projects", "tries")
}

func absOr(p string) string {
	if p == "" {
		return p
	}
	if a, err := filepath.Abs(p); err == nil {
		return a
	}
	return p
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func truthy(s string) bool {
	switch s {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}
