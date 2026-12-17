package script

import (
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
)

// Setup is what "try-go init" produces.
//
// The wrapper itself goes to stdout and the explanation goes to stderr. That
// split is what lets `eval "$(try-go init)"` work: stdout carries only the
// thing you would eval, and a human still sees the guidance. It is the same
// reason the interface renders on stderr.
type Setup struct {
	// Self is the name the wrapper invokes this program by.
	Self string

	// Path is the resolved tries bucket, baked in as the fallback.
	Path string

	// Shell is the detected shell.
	Shell Shell

	// RCFile is where the snippet belongs. Empty when unknown.
	RCFile string

	// AlreadyInstalled reports that a live try-go wrapper was found in
	// RCFile.
	AlreadyInstalled bool
}

// Snippet is the wrapper alone, suitable for eval.
//
// It is wrapped in the sentinel because that is what a later run reads to
// tell an installed wrapper from an absent one. Emitting the marker with
// the code is what makes detection work on whatever the user actually
// pasted into their rc file.
func (s Setup) Snippet() string {
	return Block(s.Shell, InitSnippet(s.Shell, s.Self, s.Path))
}

// PrintGuidance writes the explanation, to stderr so it never reaches an
// eval.
func (s Setup) PrintGuidance(w io.Writer) {
	if s.AlreadyInstalled && s.RCFile != "" {
		fmt.Fprintf(w, "try-go: a wrapper is already active in %s\n\n", s.RCFile)
		fmt.Fprintln(w, "Here is what it should look like, in case it has drifted:")
	} else if s.RCFile != "" {
		fmt.Fprintf(w, "Add this to %s:\n\n", s.RCFile)
	} else {
		fmt.Fprintln(w, "Add this to your shell's rc file:")
	}

	fmt.Fprintln(w, "  ...the function above goes here.")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Nothing has been written for you. Paste it, then start a new shell")
	// PowerShell has no "source"; it dot-sources a script, and the shell
	// rejects anything else.
	if s.Shell == PowerShell {
		fmt.Fprintln(w, "or run:  . "+s.RCFileHint())
	} else {
		fmt.Fprintln(w, "or run:  source "+s.RCFileHint())
	}

	if s.Path != "" {
		fmt.Fprintln(w)
		fmt.Fprintf(w, "That wrapper targets %s.\n", s.Path)
		fmt.Fprintln(w, "TRY_PATH overrides it; --path overrides it per invocation.")
	}

	fmt.Fprintln(w)
	if s.Shell == PowerShell {
		fmt.Fprintln(w, "PowerShell reserves the word try: a statement that starts with it is")
		fmt.Fprintln(w, "parsed as a try block, so the wrapper cannot be called bare. Call it")
		fmt.Fprintln(w, "through the alias it installs:")
		fmt.Fprintln(w)
		fmt.Fprintln(w, "    t <query>          (or:  & try <query>)")
		fmt.Fprintln(w)
		fmt.Fprintln(w, "The alias replaces any other command named t. Check what you already")
		fmt.Fprintln(w, "have with:  Get-Command try, t")
	} else {
		fmt.Fprintln(w, "The wrapper is named try, so it replaces any other command of that name.")
		fmt.Fprintln(w, "Check what you already have with:  type -a try")
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Without a wrapper, try-go still creates, clones, renames and deletes, but")
	fmt.Fprintln(w, "it cannot change your working directory: a child process cannot move its")
	fmt.Fprintln(w, "parent's directory. The wrapper's eval is what does that.")
}

// RCFileHint is the shell command that reloads the rc file.
func (s Setup) RCFileHint() string {
	if s.RCFile == "" {
		return "your rc file"
	}
	return s.RCFile
}

// tryDef matches a shell-function definition for try, active or commented.
var tryDef = regexp.MustCompile(`^\s*#?\s*(function\s+)?try\s*(\(\s*\))?\s*\{`)

// WrapperActiveIn reports the first file holding a live try-go wrapper, and
// whether there was one.
//
// Detection needs two things together, because neither is sufficient alone:
//
//   - the sentinel, which is specific to try-go. A bare "try()" is not: the
//     Ruby try also defines one, and reporting that as a try-go install
//     would be actively misleading.
//   - a function definition that is not commented out. The sentinel is
//     itself a comment, so its own line can never say whether the block is
//     live; the definition right after it can.
//
// A commented-out wrapper is a normal state — people keep one around to
// paste back later — and treating it as installed would tell the user to
// skip a step they have not actually taken.
func WrapperActiveIn(files ...string) (string, bool) {
	for _, f := range files {
		if f == "" {
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}

		lines := strings.Split(string(data), "\n")
		for i, line := range lines {
			if !strings.Contains(line, Sentinel) {
				continue
			}
			if blockIsLive(lines[i+1:]) {
				return f, true
			}
		}
	}
	return "", false
}

// blockIsLive reports whether the lines following a sentinel define a
// function rather than commenting one out.
func blockIsLive(after []string) bool {
	for _, line := range after {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if !tryDef.MatchString(trimmed) {
			// The sentinel is followed by something that is not a
			// definition, so there is nothing here to be live or dead.
			return false
		}
		return !strings.HasPrefix(trimmed, "#")
	}
	return false
}
