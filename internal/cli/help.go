package cli

import (
	"fmt"
	"io"
	"runtime/debug"
	"strings"
	"sync"
)

// version is stamped at link time from the VERSION file at the repository
// root, so it cannot drift from the release it was cut from. The "dev"
// fallback appears for a build that did not go through the Makefile, and
// when the embedded build info carries no usable version either, and is
// deliberately obvious when it does.
var version = "dev"

// resolvedVersion computes the reported version once per process.
var resolvedVersion = sync.OnceValue(func() string {
	return resolveVersion(version, buildInfoVersion())
})

// Version returns the build version string.
func Version() string { return resolvedVersion() }

// resolveVersion picks the version to report. The link-time stamp wins when
// it is set; otherwise the module version from the embedded build info is
// used, because `go install` builds carry one and no ldflags stamp.
func resolveVersion(stamped, buildInfo string) string {
	if stamped != "dev" {
		return stamped
	}
	if buildInfo == "" || buildInfo == "(devel)" {
		return stamped
	}
	return buildInfo
}

// buildInfoVersion returns the main module version recorded in the binary's
// build info, or "" when the build info cannot be read.
func buildInfoVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	return info.Main.Version
}

// UsageString returns the help text as a string.
//
// It exists because the help is also a payload the program has to place on
// a specific stream, and a caller that cannot choose a writer would have
// to build one to get the text.
func UsageString() string {
	var b strings.Builder
	Usage(&b)
	return b.String()
}

// Usage writes the help text.
func Usage(w io.Writer) {
	// The header carries the version, so the help and --version can never
	// disagree about which build you are looking at.
	fmt.Fprintf(w, "try-go %s - ephemeral workspace manager\n\n", Version())
	fmt.Fprint(w, `Usage:
  try-go [query]                open the selector, print the command
  try-go clone <url> [name]     clone into a dated directory
  try-go worktree [name]        worktree of the current repo, dated
  try-go worktree <dir> [name]  worktree of another repo, dated
  try-go pr <number>            check out a PR of the repo you are in,
                                in a worktree; your branch is untouched
  try-go pr <pr-url>            clone the repo and check out a PR
  try-go rename <old> <new>     rename a directory
  try-go delete <name>...       delete entries from the bucket
  try-go init [path]            print the shell wrapper to paste into your rc
                                file (writes nothing)

Flags:
  --path DIR      tries bucket (default: $TRY_PATH, else ~/Projects/tries)
  --no-colors     disable text attributes
  --print-frame   render one frame and exit, for debugging
  -h, --help      show this help
  -v, --version   show the version

Environment:
  TRY_PATH        tries bucket (default ~/Projects/tries)
  TRY_GRADUATE    where graduated directories go (default: parent of TRY_PATH)
  TRY_WIDTH       force a render width, for screenshots
  TRY_HEIGHT      force a render height, for screenshots
  NO_COLOR        strip all text attributes
  TRY_NO_COLORS   strip all text attributes, like NO_COLOR

worktree and pr:
  worktree runs "git worktree add" against the repo you are in, so the new
  worktree shares its object store instead of re-downloading. Run it from
  inside a repo, with or without a name:

      try-go worktree              -> <bucket>/YYYY-MM-DD-<repo-name>
      try-go worktree fix-parser   -> <bucket>/YYYY-MM-DD-fix-parser

  pr checks out a pull request without touching your current branch.

  Inside a repository, it fetches the pull ref and adds a worktree, so your
  checkout, index and working tree are left exactly as they were:

      cd ~/dev/some-repo
      try-go pr 123              -> $TRY_PATH/YYYY-MM-DD-pr-123

  Anywhere else, it clones first and checks out there:

      try-go pr https://github.com/owner/repo/pull/123
      try-go pr owner/repo#123

  Unlike the selector, these three run the git themselves -- running them is
  the whole point. Only the trailing "cd" is printed, for the reason below.

try-go prints; your shell acts:
  Selecting a directory means running "cd", and a child process cannot
  change its parent's working directory. So try-go writes the command to
  stdout and a small wrapper evaluates it in your shell.

  Run "try-go init" and paste the function it prints into your rc file.
  Until you do, "try-go" shows you what it would do but cannot do it.

delete:
  "try-go delete" takes names inside the bucket, never paths: a name with a
  separator or ".." in it is refused rather than normalised, and a real
  directory has to resolve inside the bucket. A graduated entry is a symlink
  to its graduate target, so deleting it removes the link and leaves the
  target it points at untouched -- that is what makes graduating safe to undo.

  In the selector, ctrl+d stages entries instead of removing them, enter asks
  for an exact "YES", and the staged paths are removed with "rm -rf --".

Keys:
  up, down, ctrl+p, ctrl+n, ctrl+j    move
  pgup, pgdown                        move a screen
  ctrl+k                              up, unless the caret is mid-query,
                                      where it deletes to end of line
  enter                               select, or create what you typed
  ctrl+r                              rename
  ctrl+g                              graduate to a directory
  ctrl+d                              mark for deletion
  ctrl+a, ctrl+e, home, end           start / end of line
  ctrl+u, ctrl+w, backspace           edit the query
  esc, ctrl+c                         cancel

The query is a fuzzy subsequence: "cctv" matches
"2026-10-14-cctv-viewer". Matched characters are emphasised. Typing a name
adds a create row below the last match, showing the directory it would make,
including any -2 suffix needed to avoid a collision.

Created by teral (https://github.com/infrarium).
`)
}
