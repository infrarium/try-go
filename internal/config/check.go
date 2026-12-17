package config

import (
	"fmt"
	"os"
)

// BucketProblem describes a tries bucket that cannot be used.
type BucketProblem struct {
	// Path is the bucket that was resolved but does not exist.
	Path string
}

// Error satisfies error. The rendered text is the full explanation, so a
// caller can print err and be done.
func (p *BucketProblem) Error() string { return p.Explain() }

// CheckBucket reports whether the resolved tries bucket exists and is a
// directory.
//
// Almost every command needs the bucket, and running against a path that is
// not there produces confusing downstream failures — an empty list, a
// clone into nowhere. Failing here, with an explanation and the ways out, is
// far more useful than a silent empty state.
func CheckBucket(cfg Config) error {
	if cfg.Path == "" {
		return &BucketProblem{Path: ""}
	}

	info, err := os.Stat(cfg.Path)
	if err != nil {
		return &BucketProblem{Path: cfg.Path}
	}
	if !info.IsDir() {
		return &BucketProblem{Path: cfg.Path}
	}
	return nil
}

// Explain renders a problem as an error message: what went wrong, and the
// three ways to fix it.
func (p *BucketProblem) Explain() string {
	path := p.Path
	if path == "" {
		path = "(unset)"
	}

	return fmt.Sprintf(`no tries directory at %s

Fix it whichever way suits you:

  create it              mkdir -p %s
  use another location   try-go --path ~/somewhere/else
  set it for every shell  export TRY_PATH=~/somewhere/else

Then add the shell wrapper so try-go can change your directory.
Run "try-go init" and paste the function it prints into your shell rc file.`, path, path)
}
