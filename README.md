# try-go

An ephemeral workspace manager. A fuzzy directory selector that hands your
shell a command to evaluate, plus the verbs that go with it: create, clone,
worktree, pull request, rename, delete, graduate.

Built on [bubbletea](https://github.com/charmbracelet/bubbletea).

## Install

```sh
go install github.com/infrarium/try-go@v0.1.0   # requires Go >= 1.27
```

Or build from a checkout:

```sh
make build            # produces ./try-go
```

Put it wherever you want it on `PATH` — `/usr/bin` for a system-wide
install, `~/.local/bin` for a per-user one, or anywhere else. That part is
yours; there is no `make install`, because the right location is a
per-machine decision and a build tool guessing at it is sometimes wrong and
always surprising.

Then add the wrapper to your shell:

```sh
try-go init
```

It prints a complete `try()` function with the tries path baked in as an
overridable default, and tells you which rc file it belongs in. **Paste it.**
Nothing is ever written for you — deciding what goes in your dotfiles is your
call.

The two paths report different versions. A binary installed with `go install`
reports `v0.1.0`, because the Go toolchain embeds the module version in the
binary. A `make build` binary reports `0.1.0`, because that is the `VERSION`
file stamped in at link time. The numbers differ only by the `v` prefix, and
they come from two different places.

## Command line

```sh
try-go [query]                open the selector, print the command
try-go cd [query]             the same thing, spelled out
try-go clone <url> [name]     clone into a dated directory
try-go worktree [name]        worktree of the repository you are in
try-go worktree <dir> [name]  worktree of another repository
try-go pr <number>            pull request of the repository you are in
try-go pr <url>               clone a repository and check out its pull request
try-go rename <old> <new>     rename a directory in the bucket
try-go delete <name>...       delete entries in the bucket
try-go init [path]            print the shell wrapper to paste into your rc file
```

| Flag | |
|---|---|
| `--path DIR` | the tries bucket, overriding `TRY_PATH` |
| `--no-colors` | drop every text attribute |
| `--print-frame` | render one frame and exit, for screenshots and debugging |
| `-h`, `--help` | the help text |
| `-v`, `--version` | the version |

A first argument that is not one of those verbs is a search query, so
`try-go alpha` opens the selector pre-filtered. A query that happens to
spell a verb is taken as the verb: `try-go delete` is the delete command,
not a search for a directory called `delete`.

Flags may sit before or after the verb, so `try-go clone --path ~/else
<url>` does what it looks like.

Exit codes: `0` the command succeeded, `1` cancelled, `2` a usage error,
`3` it failed. The wrapper uses that to tell "do this" from "there was
nothing to do".

## The selector

![the selector](demos/selector.gif)

The query is a fuzzy subsequence: every character of the query has to
appear in the name, in order. So `cctv` matches `2026-10-19-cctv-viewer`,
and `bl` matches `2026-10-11-youtube-dl`. It runs one way only — the name
has to contain the query, not the other round about. Matched characters are
emphasised, results are ranked by score then recency, and the whole thing
re-filters as you type.

```sh
try-go                  # open it
try-go cctv             # open it pre-filtered
```

| Key | |
|---|---|
| `↑` `↓` `ctrl+p` `ctrl+n` `ctrl+j` | move |
| `pgup` `pgdown` | move a screen |
| `ctrl+k` | up — unless the caret is inside the query, where it deletes to end of line |
| `enter` | select, or create whatever you typed — or confirm a staged deletion |
| `ctrl+r` | rename |
| `ctrl+g` | graduate to a directory, leaving a `🔗` symlink behind |
| `ctrl+d` | mark for deletion, or unmark it |
| `ctrl+a` `ctrl+e` `home` `end` | start or end of the query |
| `ctrl+u` `ctrl+w` `backspace` | edit the query |
| `esc` `ctrl+c` | cancel |

`ctrl+k` is genuinely two things — the vi binding for "up" and the readline
binding for "kill to end of line". It resolves by caret position: strictly
inside the query the field wins, at either end you move up.

The right-hand column shows how old a directory is and how well it matched:
`5d ago, 12.7`. Ages read `just now`, `5m ago`, `3h ago`, `2d ago`,
`2w ago`, and anything past a month falls back to a date.

An empty bucket says `no directories yet — type a name to create one`. A
query that matches nothing says `nothing matches that` — unless it is
usable as a directory name, in which case you get the create row instead.

Graduated entries stay in the list, marked `🔗` rather than `📁`, so an
entry that has graduated is obvious at a glance. `ctrl+g` on one is
refused — it says `already graduated — enter opens it` — because
graduating it again would only leave a chain of links behind and never
move the directory.

## Create

![create](demos/create.gif)

Typing anything adds a **create row** below the last match, one blank line
under it — attached to the list it qualifies rather than pinned to the bottom
of the screen, so it is easy to find and reach. The row is a proposal, not a
warning: it appears whatever you typed, and the `-2`, `-3` suffix it shows
when the name is taken is the answer, not a reason to hide it. It is
labelled `✨ Create:` and shows the exact directory name it would make, with
`Enter: Create` on the right. Enter creates it and moves there.

Your input is slugified: `My Cool  Thing!` becomes `2026-10-20-my-cool-thing`.
Letters and digits survive, runs of spaces, dashes and underscores collapse
to a single dash, and punctuation is dropped rather than replaced — `foo.bar`
becomes `foobar`. A `YYYY-MM-DD-` prefix is stripped first, so re-typing a
dated name does not double it up; a bare date is not a prefix, so
`2026-10-20` on its own comes out as `<today>-2026-10-20`.

## Rename

![rename](demos/rename.gif)

`ctrl+r` prefills the slug with the date prefix removed. Typing **replaces**
the prefill rather than appending to it — without that, opening rename on
`foo-bar` and typing `bar` would give you `foo-barbar`, which is never what
anyone wanted.

The new name is sanitized with the same slug rules the create flow uses:
letters are lowercased, runs of spaces, dashes and underscores collapse to a
single dash, anything that is not a letter or digit is dropped, and leading
and trailing dashes are trimmed. Unlike creation, a leading date prefix is
kept — it is part of the name you typed, and no fresh date is stamped on.
`try-go rename my-dir "My New Dir"` renames `my-dir` to `my-new-dir`, and
renaming `2026-10-14-cctv-viewer` to `2026-10-19-renamed` lands on
`2026-10-19-renamed`. The interactive dialog (`ctrl+r`) applies the same
rules.

It refuses a name that sanitizes to nothing, a name that is unchanged, and a
name that already exists, each with the reason shown in place: `Name cannot
be empty`, `Name must contain letters or digits`, `Name is unchanged`, and
`Something already exists at <name>`.

## Graduate

![graduate](demos/graduate.gif)

`ctrl+g` moves a directory out of the bucket into `TRY_GRADUATE` and leaves
a symlink behind in its place, so the name still resolves from your shell.

```sh
mkdir -p ~/Projects
mv  ~/Projects/tries/2026-10-20-blog  ~/Projects/blog
ln -s ~/Projects/blog               ~/Projects/tries/2026-10-20-blog
cd  ~/Projects/blog
```

Graduating lands you in the graduated directory, not back in the
old tries entry — by now that is only a link to it.

The default destination is `TRY_GRADUATE/<name>`, or the parent of the
bucket if that is unset. The field comes up prefilled, and the first thing
you type **replaces the whole path** — the same rule rename follows — so
type the path you want rather than editing the one you are given. The
destination must be a non-empty absolute path, must not be the source
itself, must not land inside the tries bucket, and must not already exist —
a file, a symlink or a dangling symlink all count as taken. Each refusal is
shown in place: `Destination cannot be empty`, `Destination must be an
absolute path`, `Destination matches the source`, `Destination must not be
inside <bucket>`, and `Something already exists at <destination>`.

## Delete

![delete](demos/delete.gif)

`ctrl+d` stages rows rather than removing them immediately — press it again
on a staged row to unstage it. Stage several, then `enter` for one
confirmation that requires typing `YES` exactly; anything else is refused
with `Type YES exactly to confirm`. Opening the confirmation clears the
staging, so cancelling it with `esc` throws the selection away and says
`Delete cancelled`.

The staged paths are removed with `rm -rf --`, which takes the link itself
rather than what it points at. That is what makes a graduated entry safe to
remove: deleting it takes the link out of the bucket and leaves the
graduated directory behind it alone.

The stricter checks belong to the command, which is given names rather than
staged rows:

```sh
try-go delete 2026-10-14-cctv-viewer
```

There, expect names rather than paths: one containing `/` or `\`, any `..`,
or `.` on its own, is refused outright rather than quietly normalised into
something else. A symlink is deleted as the link itself, exactly as above. A
real directory is resolved with `EvalSymlinks` and must still resolve inside
the bucket — belt-and-braces for a direct child of the bucket, since that
resolution cannot leave it, and the one mistake worth spending a check on
anyway.

## Clone

![clone](demos/clone.gif)

```sh
try-go clone https://github.com/octocat/Hello-World
try-go clone git@github.com:owner/repo.git my-name
```

Clones into `$TRY_PATH/YYYY-MM-DD-owner-repo`, uniquified with `-2`, `-3`
if the name is taken. A name of your own is slugified and dated the same
way, so `my-name` becomes `YYYY-MM-DD-my-name`. The URL is rewritten to
its canonical form before the clone — `https://` stays `https://`, an
`ssh://` or `git@host:` form stays ssh, and a missing `.git` suffix is
added.

## Worktree

![worktree](demos/worktree.gif)

Runs `git worktree add` against the repository you are in, so the worktree
shares its object store rather than re-downloading history.

```sh
cd ~/dev/some-repo
try-go worktree                # -> $TRY_PATH/YYYY-MM-DD-some-repo
try-go worktree fix-parser     # -> $TRY_PATH/YYYY-MM-DD-fix-parser
try-go worktree ../other v2    # -> $TRY_PATH/YYYY-MM-DD-v2
```

A single argument is the worktree name unless it names an existing directory,
in which case it is the repository to work from — so the two-argument form is
only needed when you are somewhere else.

The name is slugified, and when you give none it is the repository's own
name.

## Pull requests

![pr](demos/pr.gif)

```sh
try-go pr https://github.com/owner/repo/pull/123
try-go pr owner/repo#123
```

Clones the base repository and fetches the pull ref into a local `pr-<n>`
branch, then checks it out. You get the contributor's commits on a real
branch, without merging anything or fetching the fork. Fetching into a named
branch rather than checking out the detached ref is what keeps `git log` and
`git diff main` behaving normally afterwards.

Inside a repository you already have, a bare number does the same thing
without the clone:

```sh
cd ~/dev/some-repo
try-go pr 123              # -> $TRY_PATH/YYYY-MM-DD-pr-123
```

It fetches the pull ref into a `pr-123` branch and adds a worktree for it,
so your branch, index and working tree are left exactly as they were. Remove
it afterwards with `git worktree remove`.

## The shell wrapper

`try-go init` prints the wrapper to stdout and the guidance to stderr, so
`eval "$(try-go init)"` captures only the shell. For bash and zsh it looks
like this:

```bash
# try shell integration
try() {
    local out rc
    local bucket='/home/you/Projects/tries'
    if [ -n "${TRY_PATH:-}" ]; then
        bucket="$TRY_PATH"
    fi
    rc=0
    out=$(try-go --path "$bucket" "$@" 2>/dev/tty) || rc=$?
    # Only a command is ever evaluated. try-go writes the command
    # it wants run to stdout and nothing else, but the guard is
    # what keeps a stray line of text from being run as shell.
    if [ $rc -eq 0 ]; then
        case "$out" in
            cd\ *|mkdir\ *|git\ *|mv\ *|ln\ *|rm\ *) eval "$out" ;;
            *) printf '%s' "$out" ;;
        esac
    else
        printf '%s' "$out"
    fi
}

# Custom aliases for specific directories. Uncomment the ones you want and
# adjust the paths to point at the buckets you actually use.
# alias tw='try --path "$HOME/Work/tries"'
# alias tp='try --path "$HOME/Projects/tries"'
```

The snippet ends with two aliases, `tw` and `tp`, shown commented out as
examples of custom aliases for specific directories — a work bucket here, a
projects bucket there. They stay commented out until you uncomment them and
point the paths at the buckets you actually use; until then the wrapper is
exactly the function above. Each shell spells them its own way, and in
PowerShell they are functions rather than aliases, because `Set-Alias` cannot
carry arguments and `try` is reserved there, so they call `& try`.

The wrapper is called `try`, so it replaces any other command of that name —
check with `type -a try` first. `try-go init` notices an existing wrapper
and says so, and correctly ignores one you have commented out.

PowerShell is the exception: `try` is a reserved word there, so a statement
that starts with it is parsed as a try block and the wrapper cannot be called
bare. The PowerShell snippet installs an alias, so use `t <query>` there
(`& try <query>` works as well). The alias replaces any other command named
`t`; check with `Get-Command try, t`.

The path baked in is the bucket as it resolves at the moment you run
`try-go init` — an absolute path, not `$HOME/...` — so read it to see what
the wrapper targets. `try-go init ~/somewhere/else` bakes in a different
one. Fish and PowerShell get their own spellings; the shell is detected
from the environment, and `try-go init` names the rc file to paste it into.

## Why try-go only prints

Selecting a directory means running `cd`, and a child process cannot change
its parent's working directory. There is no way around that from inside the
program, so `try-go` writes the command to stdout and your shell evaluates
it. That is the whole reason the wrapper exists.

Run without the wrapper, `try-go` still opens the selector and prints what it
would have done:

```sh
$ try-go alpha
cd '/home/you/Projects/tries/2026-10-01-alpha'
```

With the wrapper in place, nothing is printed — you simply end up there.

The git commands are the exception — `clone`, `worktree` and `pr` run those
directly, since running them is the entire point of the command. Only the
trailing `cd` is printed.

## Environment

| | |
|---|---|
| `TRY_PATH` | the tries bucket. Defaults to `~/Projects/tries` |
| `TRY_GRADUATE` | where graduated directories go. Defaults to the parent of `TRY_PATH` |
| `TRY_WIDTH` `TRY_HEIGHT` | force a render size, for screenshots |
| `NO_COLOR` | strip all text attributes |
| `TRY_NO_COLORS` | strip all text attributes, like `NO_COLOR` (set it to `1`, `true`, `yes` or `on`) |

## Design notes

**It sets no colours.** No foreground, no background, no palette. Only the
attributes a terminal renders consistently: bold for emphasis, faint for
secondary information, reverse video for the cursor row, strikethrough for a
row staged for deletion, and bold underline for a refusal. Foreground and
background belong to the terminal, so the program looks right on whatever
palette you run. `--no-colors`, `NO_COLOR` and `TRY_NO_COLORS` remove even
those, and the decision is made once at startup rather than per frame.

**The model is pure.** `Model.Update` and `Model.View` read nothing from the
process. The clock, the filesystem, and the terminal size all arrive by
injection. That is what makes the test suite possible without a PTY.

**Frame height is a contract.** The rendered frame is exactly as many lines
as the terminal has rows. A frame one line too tall scrolls itself and pushes
the header off the top — invisible in a unit test, obvious in a terminal.
There is a test for it at every size.

**It prints; it never edits.** No `~/.bashrc` is touched and no binary is
moved. Both are your call.

**A missing bucket is an error, not an empty list.** Running against a path
that is not there would give you a blank selector and no idea why. It tells
you the path, how to create it, how to point elsewhere, and where to get the
wrapper.

## Version

`VERSION` at the repository root is the single source. It is stamped into the
binary at link time, so `--version`, the help header and the release
artifacts cannot drift apart:

```sh
make version                # print it
make build VERSION=1.2.3    # cut a release with a different number
```

A build installed with `go install` reports the module version taken from the
embedded build info instead, so it says `v0.1.0` where `make build` says
`0.1.0`. A plain `go build` skips the Makefile and reports `dev`, which is
deliberately obvious.

A release is the signed tag `vX.Y.Z` plus the artifacts from `make dist`
(`try-go-{linux,darwin}-{amd64,arm64}` and `SHA256SUMS`) attached to the
release on both hosts — GitHub and GitLab. The step-by-step is in
[CONTRIBUTING.md](CONTRIBUTING.md#releasing).

## Develop

```sh
make help                                     # list the targets (the default)
make test                                     # go test ./...
make vet                                      # go vet ./...
make fmt                                      # gofmt the sources
make build                                    # ./try-go
make dist                                     # cross-compile, static
make run                                      # build and open the selector
make demos                                    # regenerate and record the tapes
make version                                  # print the version
make clean                                    # remove the binary and dist/
```

**Recording the demos needs a couple of tools.** [mise](https://mise.jdx.dev)
provides them: after cloning, `mise install` fetches what `mise.toml` pins,
and the recording runs them through mise, so you do not have to activate it
in your shell.

The pins are the point. `vhs 0.12.1` turns each `demos/*.tape` into a GIF;
`ttyd 1.7.2` is the web terminal vhs drives, and vhs 0.12.1 will not run
against anything older. Pinning them is what makes a fresh clone record the
same demos, instead of drifting with whatever version happens to be
installed.

`python3` is needed too — it is what runs `demos/gen.py`, which generates
the tapes. `ffmpeg` has to be on `PATH` as well, and it is deliberately not
pinned: every distro ships it, and the mise registry has no small linux
binary for it. `demos/record.sh` checks for it up front and tells you if it
is missing.

Update the golden frames after an intentional layout change:

```sh
go test ./internal/ui/ -update
```

**The PowerShell snippet is not tested for real.** The suite asserts its text
(quote doubling, the alias name, the `t` fallback) and parses it with `pwsh`
when one is on `PATH`, but nothing executes it, and that gap is deliberate:
the author does not use PowerShell. Treat the PowerShell wrapper as
best-effort — a fix that works for bash, zsh and fish is not evidence about
it, so a PowerShell user hitting a problem is testing new ground.

`demos/gen.py` generates the tapes, one per feature. Each stages its own
scratch bucket under `/tmp`, so recording never reads or writes a real tries
directory. Edit that script, not the tapes.

`PLAN-try-go.md` is the design document, including the reasoning behind the
decisions and the defects the tests caught.

## Credits

Created by [teral](https://github.com/infrarium).

## Licence

try-go is released under the [MIT licence](LICENSE).

A release binary links the Go modules listed in
[THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md), each under its own licence;
that file carries the full licence text of every one of them, which is what
redistributing a compiled binary obliges you to pass along.

Copyright (c) 2026 teral
