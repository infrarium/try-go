// Command try-go is an ephemeral workspace manager: a fuzzy directory
// selector that hands your shell a snippet to evaluate.
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/infrarium/try-go/internal/cli"
	"github.com/infrarium/try-go/internal/config"
	"github.com/infrarium/try-go/internal/gituri"
	"github.com/infrarium/try-go/internal/script"
	"github.com/infrarium/try-go/internal/ui"
	"github.com/infrarium/try-go/internal/workspace"
)

// nowFunc is a variable so that date-prefixed names can be computed from a
// single place. Nothing in the program is time-sensitive except naming.
var nowFunc = time.Now

// Exit codes. Distinct codes let a calling shell react differently to
// "nothing happened" versus "you asked for something impossible".
const (
	exitOK      = 0
	exitCancel  = 1
	exitUsage   = 2
	exitFailure = 3
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	// --help and --version are answered before flag parsing so they work
	// regardless of what else is on the line.
	if text, ok := diagnostic(args); ok {
		fmt.Fprint(os.Stderr, text)
		return exitOK
	}

	cmd, err := cli.Parse(args, os.Stderr)
	if err != nil {
		return exitUsage
	}

	cfg := config.Load(os.Getenv, config.Overrides{
		Path:     cmd.Path,
		NoColors: cmd.NoColors,
	})

	// Everything except the bootstrap and diagnostic commands needs a
	// bucket that actually exists. Failing here beats an empty list.
	if needsBucket(cmd.Name) {
		if err := config.CheckBucket(cfg); err != nil {
			fmt.Fprintln(os.Stderr, "try-go: "+err.Error())
			fmt.Fprintln(os.Stderr)
			cli.Usage(os.Stderr)
			return exitFailure
		}
	}

	switch cmd.Name {
	case "init":
		return runInit(cfg, cmd)
	case "clone":
		return runClone(cfg, cmd)
	case "pr":
		return runPR(cfg, cmd)
	case "worktree":
		return runWorktree(cfg, cmd)
	case "rename":
		return runRename(cfg, cmd)
	case "delete":
		return runDelete(cfg, cmd)
	default:
		return runSelector(cfg, cmd)
	}
}

// diagnostic answers --help and --version, which are handled before flag
// parsing so they work regardless of what else is on the line.
//
// The answer is written to stderr and stdout is left empty. stdout is the
// channel the wrapper evaluates: text there, under a success code, is run
// as shell, so "try --help" would hand the help text to eval and run its
// first line as a command and its second as another.
//
// Only the flag spellings are answered. A bare "help" or "version" is a
// search query like any other word, and a directory in the bucket may
// well be called "help" -- "try-go delete help" has to delete it.
func diagnostic(args []string) (string, bool) {
	for _, a := range args {
		switch a {
		case "-h", "--help":
			return cli.UsageString(), true
		case "-v", "--version":
			return "try-go " + cli.Version() + "\n", true
		}
	}
	return "", false
}

// runSelector opens the interactive picker and prints what to do about the
// choice.
//
// It always prints. A child process cannot change its parent's working
// directory, so running the snippet here could never accomplish a "cd" — it
// would only look like it worked. Emitting it and letting the calling shell
// eval it is both the honest behaviour and the only one that works, which is
// what the wrapper from "try-go init" is for:
//
//	try() { eval "$(try-go "$@")"; }
//
// There is no exec mode. The bare binary already emits, so a second spelling
// of the same thing would only invite the question of which one to use.
func runSelector(cfg config.Config, cmd cli.Command) int {
	if cmd.PrintFrame {
		frame, err := ui.RenderOnce(cfg, cmd.Query())
		if err != nil {
			return failure(err)
		}
		// stdout is reserved for the wrapper's payload.
		fmt.Fprint(os.Stderr, frame)
		return exitCancel
	}

	result, err := ui.Run(cfg, cmd.Query())
	if err != nil {
		return failure(err)
	}
	if result.Cancelled || result.Selection == nil || result.Selection.Kind == script.KindNone {
		fmt.Fprintln(os.Stderr, "Cancelled.")
		return exitCancel
	}

	snippet := script.Emit(*result.Selection)
	if snippet == "" {
		return exitCancel
	}

	fmt.Println(snippet)
	return exitOK
}

// runInit prints the shell wrapper and where to put it. It writes nothing:
// appending to a user's rc file is the user's decision, not the tool's.
//
// The wrapper goes to stdout and the explanation to stderr, so that
// eval "$(try-go init)" captures only the thing meant to be eval'd.
func runInit(cfg config.Config, cmd cli.Command) int {
	sh := script.DetectShell(os.Getenv)

	// An explicit path argument overrides the resolved one, so the wrapper
	// can be generated for a bucket other than the current default.
	path := cfg.Path
	if len(cmd.Args) > 0 {
		if abs, err := filepath.Abs(cmd.Args[0]); err == nil {
			path = abs
		} else {
			path = cmd.Args[0]
		}
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return failure(err)
	}

	rc, _ := script.RCFile(sh, home)
	_, installed := script.WrapperActiveIn(rc)

	setup := script.Setup{
		Self:             selfName(),
		Path:             path,
		Shell:            sh,
		RCFile:           rc,
		AlreadyInstalled: installed,
	}

	// stdout is the eval-able snippet and nothing else, so that
	// eval "$(try-go init)" captures only shell. Guidance goes to stderr.
	fmt.Println(setup.Snippet())
	setup.PrintGuidance(os.Stderr)

	return exitOK
}

func runClone(cfg config.Config, cmd cli.Command) int {
	if len(cmd.Args) == 0 {
		return usage("clone requires a repository url")
	}
	uri := cmd.Args[0]

	repo, isRepo := gituri.Parse(uri)
	if !isRepo {
		return usage(fmt.Sprintf("%q is not a repository url", uri))
	}

	name := workspace.DateName(workspace.DatePrefix(nowFunc()), repo.Slug())
	if len(cmd.Args) > 1 {
		if custom := workspace.Slugify(cmd.Args[1]); custom != "" {
			name = workspace.DateName(workspace.DatePrefix(nowFunc()), custom)
		}
	}
	name = workspace.UniqueName(cfg.Path, name)

	path := filepath.Join(cfg.Path, name)

	if err := git("git", "clone", repo.String(), path); err != nil {
		return failure(fmt.Errorf("clone failed: %w", err))
	}

	return emit(script.Selection{Kind: script.KindCd, Path: path})
}

// runPR checks out a pull request, in whichever of two ways suits.
//
//	try pr 123            in the repository you are in
//	try pr owner/repo#123 from anywhere, cloning first
//
// The first form exists because re-cloning a repository to look at one pull
// request is wasteful when you are already standing in it. It fetches the
// pull ref and adds a worktree, so the checkout happens somewhere else
// entirely: your current branch, index and working tree are not touched,
// and you can delete the worktree afterwards with "git worktree remove".
func runPR(cfg config.Config, cmd cli.Command) int {
	if len(cmd.Args) == 0 {
		return usage("pr requires a pull request number or url")
	}
	arg := cmd.Args[0]

	if number, ok := barePRNumber(arg); ok {
		return runLocalPR(cfg, number)
	}

	return runRemotePR(cfg, arg)
}

// runLocalPR works inside the current repository, leaving the current branch
// alone.
func runLocalPR(cfg config.Config, number int) int {
	repo, err := gitToplevel(".")
	if err != nil {
		return failure(fmt.Errorf("pr %d needs a git repository: run it inside one, or give a url", number))
	}

	branch := fmt.Sprintf("pr-%d", number)
	path := filepath.Join(cfg.Path,
		workspace.UniqueName(cfg.Path,
			workspace.DateName(workspace.DatePrefix(nowFunc()), branch)))

	// Fetching into a named branch, then adding a worktree for it, is what
	// keeps the current branch untouched. Checking out pr-N directly would
	// move the user's HEAD and dirty whatever they had in progress.
	steps := [][]string{
		{"-C", repo, "fetch", "origin", fmt.Sprintf("pull/%d/head:%s", number, branch)},
		{"-C", repo, "worktree", "add", path, branch},
	}
	for _, step := range steps {
		if err := git("git", step...); err != nil {
			return failure(fmt.Errorf("git %s failed: %w", step[0], err))
		}
	}

	return emit(script.Selection{Kind: script.KindCd, Path: path})
}

// runRemotePR clones the base repository and checks out the pull request in
// it. Used when you are not in the repository, or want a clean copy.
func runRemotePR(cfg config.Config, uri string) int {
	repo, number, ok := gituri.ResolvePR(uri)
	if !ok {
		return usage(fmt.Sprintf("%q is neither a pull request number nor a pull request url", uri))
	}

	path := filepath.Join(cfg.Path,
		workspace.UniqueName(cfg.Path,
			workspace.DateName(workspace.DatePrefix(nowFunc()),
				repo.Slug()+"-pr-"+strconv.Itoa(number))))

	branch := fmt.Sprintf("pr-%d", number)

	steps := [][]string{
		{"clone", repo.String(), path},
		{"-C", path, "fetch", "origin", fmt.Sprintf("pull/%d/head:%s", number, branch)},
		{"-C", path, "checkout", branch},
	}
	for _, step := range steps {
		if err := git("git", step...); err != nil {
			return failure(fmt.Errorf("git %s failed: %w", step[0], err))
		}
	}

	return emit(script.Selection{Kind: script.KindCd, Path: path})
}

// barePRNumber reports whether arg is a plain pull request number, as
// opposed to a url or the owner/repo#number shorthand.
func barePRNumber(arg string) (int, bool) {
	if arg == "" {
		return 0, false
	}
	for _, r := range arg {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(arg)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

func runWorktree(cfg config.Config, cmd cli.Command) int {
	base, name := ".", ""

	switch {
	case len(cmd.Args) >= 2:
		base, name = cmd.Args[0], cmd.Args[1]

	case len(cmd.Args) == 1:
		if isDir(cmd.Args[0]) {
			base = cmd.Args[0]
		} else {
			name = cmd.Args[0]
		}
	}

	repo, err := gitToplevel(base)
	if err != nil {
		return failure(fmt.Errorf("not a git repository: %s", base))
	}

	if name == "" {
		name = filepath.Base(repo)
	}
	if custom := workspace.Slugify(name); custom != "" {
		name = custom
	}

	path := filepath.Join(cfg.Path,
		workspace.UniqueName(cfg.Path, workspace.DateName(workspace.DatePrefix(nowFunc()), name)))

	if err := git("git", "-C", repo, "worktree", "add", path); err != nil {
		return failure(fmt.Errorf("git worktree add failed: %w", err))
	}

	return emit(script.Selection{Kind: script.KindCd, Path: path})
}

// isDir reports whether path is an existing directory.
func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// bucketName validates a command-line argument that is meant to name a
// directory inside the tries bucket. The argument is used verbatim
// because a bucket entry's name *is* its on-disk name — normalising it
// would address a directory that does not exist. We refuse anything
// that could escape the bucket or is not a usable filesystem name
// rather than transforming it.
func bucketName(arg string) (string, error) {
	if arg == "" {
		return "", errors.New("empty directory name")
	}
	if strings.ContainsAny(arg, "/\\") || strings.Contains(arg, "..") || arg == "." {
		return "", fmt.Errorf("%q is not a name inside the bucket", arg)
	}
	return arg, nil
}

func runRename(cfg config.Config, cmd cli.Command) int {
	if len(cmd.Args) < 2 {
		return usage("rename requires <old> <new>")
	}
	old, err := bucketName(cmd.Args[0])
	if err != nil {
		return usage(err.Error())
	}
	new := workspace.SlugName(cmd.Args[1])
	if new == "" {
		return usage("new name must contain letters or digits")
	}
	if !workspace.Exists(cfg.Path, old) {
		return usage(fmt.Sprintf("%s does not exist", old))
	}
	if workspace.Exists(cfg.Path, new) {
		return usage(fmt.Sprintf("a directory named %s already exists", new))
	}

	return emit(script.Selection{
		Kind: script.KindRename,
		Path: filepath.Join(cfg.Path, old),
		Old:  old,
		New:  new,
	})
}

func runDelete(cfg config.Config, cmd cli.Command) int {
	if len(cmd.Args) == 0 {
		return usage("delete requires at least one directory name")
	}

	root, err := filepath.EvalSymlinks(cfg.Path)
	if err != nil {
		return failure(err)
	}

	paths, err := deleteTargets(root, cfg.Path, cmd.Args)
	if err != nil {
		return usage(err.Error())
	}

	return emit(script.Selection{Kind: script.KindDelete, Paths: paths})
}

// deleteTargets resolves each argument to the path that should be removed.
//
// The bucket holds two kinds of entry: real directories, and symlinks that
// point at a directory which graduated out of the bucket. A symlink is deleted
// as the link itself — rm -rf does not follow it — so it is returned
// unresolved. A real directory is resolved, and must still stay inside the
// bucket.
func deleteTargets(root, bucket string, args []string) ([]string, error) {
	paths := make([]string, 0, len(args))
	for _, arg := range args {
		name, err := bucketName(arg)
		if err != nil {
			return nil, err
		}

		target := filepath.Join(bucket, name)

		// A symlink entry lives inside the bucket, and rm -rf removes the
		// link rather than following it. Resolve-and-check applies to real
		// directories.
		if info, err := os.Lstat(target); err == nil && info.Mode()&os.ModeSymlink != 0 {
			paths = append(paths, target)
			continue
		}

		// Resolve before deleting, so a non-symlink inside the bucket cannot
		// be used to reach something outside it.
		real, err := filepath.EvalSymlinks(target)
		if err != nil {
			return nil, fmt.Errorf("%s does not exist", name)
		}
		if real == root || !strings.HasPrefix(real, root+string(os.PathSeparator)) {
			return nil, fmt.Errorf("%s resolves outside %s", name, bucket)
		}
		paths = append(paths, real)
	}
	return paths, nil
}

// emit prints the shell snippet for a selection that has already happened.
//
// The git commands are run here rather than printed, because running them is
// the entire point of the command; only "cd" needs the caller's shell. This
// is the split try-rs uses, and it means clone, worktree and pr actually do
// something when invoked without the wrapper, instead of printing a recipe.
func emit(sel script.Selection) int {
	snippet := script.Emit(sel)
	if snippet == "" {
		return failure(errors.New("nothing to do"))
	}
	fmt.Println(snippet)
	return exitOK
}

// git runs a command, sending its chatter to stderr so stdout stays clean
// for the snippet the shell will evaluate.
func git(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.Stdout = os.Stderr
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// gitToplevel resolves a directory to the root of its git repository.
func gitToplevel(dir string) (string, error) {
	out, err := exec.Command("git", "-C", dir, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// needsBucket reports whether a command operates on the tries bucket and so
// requires it to exist.
//
// "init" is exempt, because it is exactly what you run before a bucket
// exists: it has to work with nothing to manage yet. Everything else,
// including rename, acts on real directories and should fail loudly rather
// than silently.
func needsBucket(name string) bool {
	return name != "init"
}

func usage(msg string) int {
	fmt.Fprintln(os.Stderr, "try-go: "+msg)
	cli.Usage(os.Stderr)
	return exitUsage
}

func failure(err error) int {
	fmt.Fprintln(os.Stderr, "try-go: "+err.Error())
	return exitFailure
}

// selfName is how the generated wrapper invokes this program: by the name it
// has on PATH, not by the absolute path it happens to run from.
//
// The absolute path would be wrong the moment the binary is moved, and it
// would bake a development build directory into a user's dotfiles. The
// basename is what they will actually type, so it is what the wrapper calls.
func selfName() string {
	self, err := os.Executable()
	if err != nil {
		return "try-go"
	}
	return filepath.Base(self)
}
