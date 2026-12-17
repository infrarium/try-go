// Package script renders the shell snippets that try-go hands back to the
// user's shell. Everything the user ends up evaluating is produced here, so
// this package is deliberately free of any TUI dependency.
package script

import (
	"strings"
)

// Kind classifies what the selector decided the user wants to happen.
type Kind int

const (
	// KindNone is the zero value and produces no output.
	KindNone Kind = iota
	KindCd
	KindMkdir
	KindDelete
	KindRename
	KindGraduate
)

// Selection is the outcome of an interactive or non-interactive pick.
type Selection struct {
	Kind Kind

	// Path is the directory the action applies to: where to cd, what to
	// delete, what to rename.
	Path string

	// Old and New are the before and after names for KindRename.
	Old, New string

	// Src and Dest are the endpoints for KindGraduate.
	Src, Dest string

	// Paths is the set to remove for KindDelete.
	Paths []string
}

// Quote wraps s in single quotes, escaping any it contains. This is the only
// sanctioned way to interpolate a path into a POSIX-family snippet; PowerShell
// needs quotePowerShell instead.
func Quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// quotePowerShell wraps s in single quotes the way PowerShell escapes them:
// an apostrophe is doubled. Reusing Quote there is not merely different, it is
// invalid -- nothing in a PowerShell single-quoted string starts an escape --
// so the POSIX form produced a profile that would not parse.
func quotePowerShell(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// Emit renders a selection as a shell script. The result is a single command
// list suitable for eval.
func Emit(s Selection) string {
	switch s.Kind {
	case KindCd:
		return "cd " + Quote(s.Path)
	case KindMkdir:
		return "mkdir -p " + Quote(s.Path) + " && cd " + Quote(s.Path)
	case KindDelete:
		// "--" ends option parsing, so a directory whose name begins with
		// "-" is not mistaken for a flag.
		parts := make([]string, 0, len(s.Paths))
		for _, p := range s.Paths {
			parts = append(parts, "rm -rf -- "+Quote(p))
		}
		if len(parts) == 0 {
			return ""
		}
		return strings.Join(parts, "\n")
	case KindRename:
		return "mv " + Quote(s.Path) + " " + Quote(s.Path[:strings.LastIndex(s.Path, "/")+1]+s.New)
	case KindGraduate:
		// Graduating ends with a cd into the destination, so the user lands
		// in the graduated directory rather than in the old tries entry, which
		// by now is a symlink back to it.
		//
		// The stages are chained, not merely newline-separated: independent
		// lines keep running after a failure, so an unwritable destination
		// parent left the source in place and "ln -s" then created a link
		// inside it instead of a link to it.
		return strings.Join([]string{
			"mkdir -p " + Quote(parentOf(s.Dest)),
			"mv " + Quote(s.Src) + " " + Quote(s.Dest),
			"ln -s " + Quote(s.Dest) + " " + Quote(s.Src),
			"cd " + Quote(s.Dest),
		}, " && ")
	}
	return ""
}

func parentOf(p string) string {
	if i := strings.LastIndex(p, "/"); i >= 0 {
		if i == 0 {
			// A leading separator sits at index 0, so the parent of
			// "/x" is the root itself. Slicing to i would give "", and
			// "mkdir -p ''" is an error.
			return "/"
		}
		return p[:i]
	}
	return "."
}
