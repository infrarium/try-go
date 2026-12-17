# Plan: `try-go` — ephemeral workspace selector, native Go on bubbletea

**Status:** implemented. Kept as the design record: §5 is the behavior spec, §9 the
build log, §10.1 the deviations from that spec and why, §10.2 the defects the
tests caught. Where §5 and the code disagree, §10.1 is the one to read.
**Doc audience:** a fresh agent picking this up after a context wipe. Everything needed is below or in §8.
**Location:** `~/Projects/try-go/` — this file and the app live together.

Greenfield. No prior code, no upstream source, no vendored reference implementation. This is written from the behavior spec in §5 and implemented natively in Go.

---

## 1. Decisions already locked

| Decision | Value | Why |
|---|---|---|
| Module path | `github.com/infrarium/try-go` | matches the binary name, so repo and installed command agree |
| Binary | `try-go` | `~/.local/bin/try-go` already wired into `~/.bashrc:84` |
| Git | local only, no remote | no CI, no release workflow, no `flake.nix` |
| Rendering | bubbletea's renderer, not hand-rolled | the reason to use the library |
| Scope | full surface, one pass | user decision |
| Tests | Go tests + golden frames + headless key driver | user decision |
| Collision suffix | `-2`, `-3`, … | user decision |

**Dependencies** (current latest, verified against proxy.golang.org):

```
github.com/charmbracelet/bubbletea   v1.3.10
github.com/charmbracelet/bubbles     v1.0.0     ← major bump from the v0.20 line
github.com/charmbracelet/lipgloss    v1.1.0
```

Note bubbles is at **v1.0.0**, not v0.20.x. Read its `textinput` API before assuming v0 semantics.

**Toolchain present:** go 1.27.3 (mise), git, make, tmux, rg. **nix absent** — no flake, no `nix run`.

---

## 2. Goal

A TUI that lists date-prefixed scratch directories, filters them as you type, and gives you a shell snippet to `eval`. Plus the surrounding verbs: create, clone, worktree, PR checkout, rename, delete, graduate.

## 3. Non-goals

- No plugin system, no JSON output mode, no multi-select create.
- No fsnotify live refresh.
- No byte-level compatibility with any prior implementation.
- No themes beyond `default` / `dark` / `light` for the first cut.
- No Windows support beyond "it should compile."

---

## 4. Layout

```
try-go/
  go.mod                     module github.com/infrarium/try-go
  Makefile                   build test vet dist install run
  .gitignore                 dist/ *.tmp
  main.go                    dispatch, exit codes
  internal/
    cli/       args.go  help.go  cli_test.go     flag extraction, subcommand parse
    config/    config.go  check.go  config_test.go   env + flag resolution
    fuzzy/     fuzzy.go  fuzzy_test.go   scoring, subsequence match
    workspace/ workspace.go  workspace_test.go   dated-dir listing, collision naming
    gituri/    gituri.go  gituri_test.go   SSH/HTTPS/SCP URIs, PR detection
    script/    emit.go  init.go  setup.go  script_test.go   shell emission
    ui/        model.go  update.go  view.go  theme.go  dialogs.go  run.go  + tests
```

`internal/` because this is an application, not a library.

### 4.1 Purity rules

These are what make the thing testable. Enforce them from step 1.

1. **`Model.Update` and `Model.View` are pure.** No I/O, no clock reads, no `os` calls. Everything they need arrives in a message.
2. **No logic in `Run()`.** `Run()` is a `tea.Program` wrapper. All behavior is reachable by constructing a bare `Model` and sending it messages.
3. **Clock and filesystem are injected.** `workspace.Now func() time.Time`, and listing takes an `fs.FS` or a slice. Nothing calls `time.Now()` or `os.ReadDir` from inside `ui`.

Violate these and the golden tests become flaky.

---

## 5. Behavior spec

### 5.1 CLI surface

```
try-go [query]                    open the selector, print the command
try-go cd [query]                 same as bare
try-go clone <uri> [name]         clone into YYYY-MM-DD-<slug>
try-go worktree [dir|<repo>] [name]
try-go pr <number>                check out a pull request of the repo you are in
try-go pr <url>                   clone the repository and check out its pull request
try-go pr owner/repo#123          clone the repository and check out its pull request
try-go rename <old> <new>         rename a directory in the bucket
try-go delete <name>...           delete directories in the bucket
try-go init [path]                print the shell wrapper to paste into your rc file
```

A first argument that is not one of those verbs is a search query, so
`try-go alpha` opens the selector pre-filtered.

Flags: `--help`/`-h`, `--version`/`-v`, `--path DIR`, `--no-colors`, `--print-frame` (dev: render one frame to stdout and exit). There is no `--theme`: theming was dropped (§5.7, §10.1), so the flag went with it.

The selector exits 0 on selection, 1 on cancel. A usage error exits 2; a
failure — no bucket, a failed git command — exits 3.

### 5.2 Environment

```
TRY_PATH        tries bucket        (default: ~/Projects/tries)
TRY_GRADUATE    graduate target     (default: parent of TRY_PATH)
TRY_WIDTH       force a render width, for screenshots
TRY_HEIGHT      force a render height, for screenshots
NO_COLOR        strip all text attributes
TRY_NO_COLORS   same as NO_COLOR
SHELL, HOME, PATH, TERM, COLORTERM
```

Precedence: explicit flag > `TRY_PATH` > default.

### 5.3 Selector UX

**Layout** — header, search line, rule, list, rule, footer hint.

**Rows** — `📁` marker, date prefix dimmed, slug normal, right-aligned `relative-time, score`.

**Ordering** — fuzzy score desc, then mtime desc, then name asc. Stable and total, so goldens don't wobble.

**Scoring** (ours, not copied):

```
score = 1.0
  + 10.0   exact name match
  +  4.0   date-prefix (YYYY-MM-DD) match
  +  3.0   first matched rune at a boundary (index 0, or after - _ / space)
  +  1.5   per extra rune in a consecutive run
  +  1.0   case matches exactly
  -  0.15  per position of the first match
  +  up to 2.0   recency term, linear decay over ~90 days
```

Non-subsequence → filtered out entirely.

**Keys**

| Key | Action |
|---|---|
| `↑` `Ctrl-P` `Ctrl-K` | up |
| `↓` `Ctrl-N` `Ctrl-J` | down |
| `Enter` | select, or create if on the new row |
| `Esc` `Ctrl-C` | cancel, exit 1 |
| `Ctrl-D` | toggle delete mark; on single: confirm dialog |
| `Ctrl-R` | rename dialog |
| `Ctrl-G` | graduate dialog |
| `Ctrl-A` `Home` | start of line |
| `Ctrl-E` `End` | end of line |
| `←` `Ctrl-B` / `→` `Ctrl-F` | move cursor |
| `Ctrl-U` `Ctrl-K` | kill to start — **see conflict below** |
| `Ctrl-W` | kill word back |
| `Backspace` `Ctrl-H` | delete before cursor |
| `Delete` | delete after cursor |
| printable | insert, re-filter |

**`Ctrl-K` conflict.** It's both "up" and "kill-to-EOL", which is what the spec harness of the world expects but it's genuinely ambiguous. Resolution: `Ctrl-K` = kill to end of line when the caret is mid-buffer; up otherwise. If that proves unworkable in practice, drop the `Ctrl-K` nav alias and keep `Ctrl-J`/`Ctrl-N` down + `Ctrl-P` up. **Write this down during implementation** — it's the one keybinding likely to need a late change.

### 5.4 The `[new]` row

**Appears** when the search buffer is non-empty *and* its slugified form isn't already a directory. Empty buffer → no row (nothing to name it). Exact existing match → no row (the real entry is already selectable). So it never renders as a dead row.

**Creates** a date-prefixed path, not the raw buffer. The row displays the *resolved* name, so there's never a surprise at Enter time:

```
search buffer:  My Cool  Thing!
row displays:   ✨ 2026-10-20-my-cool-thing          Enter: Create
creates:        $TRY_PATH/2026-10-20-my-cool-thing
```

**Slugify** — lowercase → spaces/underscores collapse to `-` → strip anything outside `[a-z0-9-]` → trim leading/trailing `-`. Strip an existing `YYYY-MM-DD-` prefix first, so typing `2026-09-21-foo` doesn't yield `2026-09-21-2026-09-21-foo`.

**Degenerate input** — a buffer of only punctuation (`!!!`, spaces) slugs to empty. Row doesn't render at all. No disabled state, no error text; it simply isn't there.

**Collision** — resolved against the filesystem for display, so an existing `2026-10-20-zzz` shows as `2026-10-20-zzz-2`. Re-resolved on Enter; if the target vanished, take the next suffix rather than erroring.

**Shape** — same geometry as a real entry, so the layout math never special-cases it. `✨` instead of `📁` for scanning. Date prefix styled identically to real rows, so it reads as a future entry and not as chrome. Right-hand slot shows the fixed `Enter: Create` hint instead of time + score. The icon is followed by a fixed `Create:` label, so the row still says what it is when a narrow terminal truncates the name.

**Keys** — Enter creates and cds. Up returns to the last real entry. `Ctrl-D`/`Ctrl-R`/`Ctrl-G` are no-ops; there's no directory to act on. Silently ignored, no error flash.

**Attached to the list, not pinned.** *Reversed.* The row renders directly below the last fuzzy match, separated by one blank line. The earlier call was to pin it to the last visible slot — the viewport reserves its final row for it and the real list scrolls in `height-1` rows — which kept it on screen on a long list. But a short fuzzy-matched list left a large confusing gap between the matches and the row at the bottom of the screen. Keeping the row attached to the list it qualifies proved better: it is easy to find and easy to reach, and the empty space falls below the row instead of above it.

**Empty buffer + Enter** — no new row, so Enter selects the entry at the cursor. Unchanged.

**Result** — `Selected{Kind: Mkdir, Path: resolved}`, emitted as `mkdir -p <path> && cd <path>`. Nothing downstream changes.

**Tests** — golden frames for all four display states (empty buffer / no match / exact match / collision-suffixed); a slugify table test for the normalization rules; two headless sequences, `TYPE=zzz, ENTER` asserting `Selected{Mkdir}`, and the same with the target pre-created asserting the `-2` path.

### 5.5 Dialogs

Each is a sub-model; the parent swaps it in and takes a result back.

**Delete** — marks accumulate with `Ctrl-D`. Footer switches to `DELETE MODE | N marked | Ctrl-D: Toggle | Enter: Confirm | Esc: Cancel`. Enter opens a confirm dialog requiring exactly `YES` (case-sensitive). Cancel → footer reads `Delete cancelled`, marks cleared. Confirm → verify realpath is under `TRY_PATH`, `cd` out if cwd is inside, then remove.

**Rename** — prefill the slug with the date prefix stripped. Validate: non-empty, no `/`, target not already present. Errors render under the input and the dialog stays open.

**Graduate** — prefill `$TRY_GRADUATE` (or parent of `TRY_PATH` + slug). Validate destination doesn't exist and parent does. On confirm: move the directory, leave a symlink behind in its place.

### 5.6 Shell emission

`script/` owns every emitted byte. Pure functions, no TUI dependency.

- **bash/zsh**: capture stdout, `eval` on rc 0, print on rc 1.
- **fish**: `set -l out (... | string collect)`. The `case` patterns are quoted whole: an unquoted wildcard is expanded against the filesystem instead of matched against the string.
- **PowerShell**: the program is started with `System.Diagnostics.Process`, stdout captured and stderr left inherited, because the interface is drawn on stderr and the call operator would fold it into PowerShell's error stream. `Invoke-Expression` on exit code 0. `try` is a reserved word in PowerShell, so the snippet installs the alias `t` and the wrapper is called as `t` (or `& try`).
- `<self>` is `os.Executable()`. `<default>` is the resolved absolute tries path at init time.

`init` detects the shell from `PSModulePath`, then `SHELL`. It names the rc
file to paste the wrapper into, and says so when a wrapper is already
installed there. It writes nothing itself: the snippet goes to stdout and the
guidance to stderr, so `eval "$(try-go init)"` captures only the shell.

### 5.7 Styling

**No palette.** The interface sets no foreground or background colours of its
own. A hardcoded palette fights the user's terminal configuration: the same
binary that looks right on one setup looks wrong on the next, and there is no
value that is correct everywhere. So the interface uses only the attributes a
terminal is expected to render consistently, and lets the terminal supply
everything else.

```
Bold          current state, emphasis, headings, matched runes
Faint         secondary information: rules, date prefixes, metadata, hints
Reverse       the row the cursor is on
Strikethrough a row staged for deletion, which is literally its fate
```

Reverse video is the one highlight that reads correctly in any terminal
palette, so it carries the cursor row. Strikethrough says what is about to
happen to a staged row more directly than any colour could.

`--no-colors` / `NO_COLOR` removes every attribute, leaving plain layout.

Two consequences worth remembering:

- **bubbles ships its own colours.** `textinput.New()` hardcodes a 256-colour
  grey for the placeholder and completion. Both are overridden, and a test
  asserts that no field style carries a foreground.
- **Style the runs, not the runes.** Wrapping every character in its own
  escape pair bloats every redrawn frame. Contiguous characters sharing a
  style are emitted as one span.

---

## 6. Testing architecture

### 6.1 Three levels

**Unit** — pure functions. `fuzzy`, `slugify`, `gituri.Parse`, `script.Emit`, `workspace.UniqueName`. Table tests, no fixtures beyond literals.

**Model** — construct a `Model` with a fixed `now` and a fixed entry slice, send `tea.KeyMsg`, assert on `View()` output and on resulting state. This is where most tests live.

**Integration** — a real `tea.Program` fed byte-level input:

```go
p := tea.NewProgram(m,
    tea.WithInput(bytes.NewReader(seq)),
    tea.WithOutput(&buf),
    tea.WithoutSignalHandler())
final, err := p.Run()
```

`seq` is the raw byte stream a terminal would send (arrow = `\x1b[A`, Ctrl-R = `\x12`). Assert on `final.(ui.Model)` and on `buf.String()`.

Two requirements: the sequence must end with a key that quits, because EOF alone is not a documented quit path in v1.3.10. And wrap in `tea.WithContext` with a timeout as a backstop so a broken test fails instead of hanging.

### 6.2 Determinism

Goldens are worthless if they wobble. Pin all three:

- **Size** — force `width=80 height=24` in test setup. Never let it read the real terminal.
- **Color profile** — the render target is a `bytes.Buffer`, so termenv degrades to `Ascii`. Verify this holds; if lipgloss ever queries the real TTY during `View()`, force `termenv.EnvNoColor()` in test init.
- **Clock** — inject `Now func() time.Time`, fixed per test. Relative timestamps like `5d ago` must never come from `time.Now()`.

Golden files live in `internal/ui/testdata/*.golden`. `-update` flag on the test rewrites them.

---

## 7. Build order

Ten steps. Everything compiles and tests pass at each boundary, even though it's one pass.

1. **Scaffold** — `go mod init`, `go get` the three deps, `Makefile`, `.gitignore`, `git init`. Bare `main.go` with `--help`/`--version`.
2. **config + cli** — env resolution, flag extraction, help text.
3. **workspace + fuzzy** — listing, ordering, scoring, collision naming. Table tests. No UI.
4. **script** — `emit.go` and `init.go`, goldens per shell.
5. **ui.Model** — entries, search buffer, cursor, viewport, marks, dialog slot. `Update` wired for search + navigation only.
6. **ui.View + theme** — lipgloss layout, `tea.WithAltScreen()`, first golden frames.
7. **keys** — full keymap, readline bindings, the new row. Note the `Ctrl-K` outcome here.
8. **dialogs** — delete, rename, graduate.
9. **git** — URI parse, clone, worktree, PR, and main dispatch.
10. **sweep** — fill in goldens, add integration tests, `make dist`.

Steps 3 and 4 are pure logic and independently testable; if context runs short, they can be finished and committed on their own.

---

## 8. Acceptance criteria

1. `eval "$(try-go init ~/src/tries)"` then `try-go` opens the selector; typing filters; arrows move; Enter cds; Esc exits 1.
2. `try-go <exact-dir-name>` emits a single `cd` line, exit 0.
3. Typing a novel name and pressing Enter creates a date-prefixed dir and cds into it.
4. `try-go install` is idempotent — second run refuses with a clear message.
5. `Ctrl-D` on a marked row, `YES`, removes the directory.
6. `Ctrl-R` validates and renames; `Ctrl-G` moves the dir and leaves a symlink.
7. `try-go clone https://…`, `…/pull/123`, and `try-go worktree` each produce a dated directory.
8. `make test` green; `make dist` produces linux and darwin binaries for amd64 and arm64, static, under 12 MB stripped.
9. No `time.Now()` or filesystem call inside `ui.Update`/`ui.View` — verifiable by reading the package.
10. No SGR colour parameter appears anywhere in the rendered output.
11. The frame is exactly as many lines as the terminal has rows, at every
    size, so the header is never scrolled off the top.
12. No rendered line exceeds the terminal width, so long names never wrap.

---

## 9. Execution log

```
[x] 1  scaffold           go.mod, deps, Makefile, --help/--version
[x] 2  config + cli       env/flag resolution, help text
[x] 3  workspace + fuzzy  listing, scoring, naming
[x] 4  script             emit.go, init.go, per-shell goldens
[x] 5  ui.Model           state machine, search + nav
[x] 6  ui.View + styles   layout, alt screen, first goldens
[x] 7  keys               full keymap, new row
[x] 8  dialogs            delete, rename, graduate
[x] 9  git                uri, clone, worktree, pr, dispatch
[x] 10 sweep              goldens, integration tests, dist
```

## 10.1 Deviations from the plan, and why

**Theming was dropped entirely.** §5.7 originally specified two palettes and a
`TRY_THEME` autodetect. It now specifies no colours at all, for the reason in
§5.7. The flags and environment variables went with it rather than being left
as dead configuration.

**Dialogs live in `ui/dialogs.go` rather than `ui/dialog/`.** A subpackage
would need to import the styles from its parent, which is circular. The three
dialogs share one small interface with the model, so keeping them in the
package is simpler than inventing a dependency inversion for three types.

**The `ui.KeyMap` table from §3.3 was not built.** Key dispatch reads more
clearly as one ordered switch in `Update`, where the precedence between modal,
mode, and navigation keys is visible in a single place. A declarative keymap
would have hidden the `Ctrl-K` decision that §5.3 flags as the fragile one.

**`Ctrl-K` is resolved by caret position**, as §5.3 proposed: it kills to end
of line when the caret is mid-buffer and navigates otherwise. Both behaviours
are tested. If it proves annoying in practice, dropping the navigation alias
is a one-line change.

**A `--print-frame` flag was added** beyond the §5.1 surface, to render one
frame and exit. It is how layout regressions get caught without a PTY, and it
backs the `TRY_WIDTH`/`TRY_HEIGHT` overrides.

**The create row carries a `Create:` label.** §5.4 originally had the row
announce itself only through the `✨` icon and the right-hand `Enter: Create`
hint. On a narrow terminal the resolved name is clipped from the right, and
a row that reads `✨ 2026-10-20-reading…` looks like an ordinary entry. The
label sits between the icon and the name, so it survives the clipping and
says what the row is.

**The PowerShell wrapper starts the program directly instead of calling it.**
§5.6 originally had `& <self> @args`. The interface is drawn on stderr, and
the call operator folds a child's stderr into PowerShell's error stream,
where a full-screen selector does not survive — so `try` in PowerShell
showed nothing and looked hung. Starting the process with
`System.Diagnostics.Process` leaves stderr inherited from the shell (the
selector lands on the console) and captures stdout (the command to
evaluate). The wrapper also stopped writing `TRY_PATH` into the user's
environment: it reads the variable and falls back to the baked-in bucket,
like the bash and fish wrappers.

**PowerShell users call the wrapper `t`, not `try`.** `try` is a reserved
word, so a statement that starts with it is parsed as a try block and the
function cannot be called bare — `try <query>` is a parse error, not a
command. The snippet installs `Set-Alias -Name t -Value try`, so `t <query>`
works and `& try <query>` still does. The init guidance says so, because a
PowerShell user cannot work it out from the parse error.

**The clone, worktree and pull-request paths emit `cd` and nothing else.**
They run git themselves, so the emitted script is just the directory to
enter. The `KindClone`, `KindClonePR` and `KindWorktree` kinds, and the
`URI`, `PR`, `Repo` and `Base` selection fields, were constructed nowhere
and were removed rather than left as dead configuration.

**The graduate-target environment variable was renamed.** It had been named
after "projects", which stopped describing what it configures: the bucket is
already chosen with `TRY_PATH`/`--path` (work, tasks, bau, …), so the
variable's only job is to name the directory a workspace is graduated into.
It is now `TRY_GRADUATE`, a clean cutover with no alias, no compatibility
shim and no dual read — the retired name is inert.

## 10.2 Defects the tests caught

Recorded because each was invisible to unit tests alone:

- A committed selection set the quitting flag but never issued `tea.Quit`, so
  Enter wedged the program in its event loop. Only the integration tests, which
  drive a real `tea.Program`, could see it.
- The frame was exactly as tall as the terminal and ended in a newline, which
  scrolled it by one line and pushed the header off the top. Only a real
  terminal could show it.
- `lipgloss.Width` arithmetic let long names wrap, adding a line and
  re-triggering the scroll.
- bubbles' hardcoded 256-colour placeholder silently reintroduced the colour
  the styling decision removed.
- The fish wrapper's `case` patterns were written as `'cd '* 'mkdir '*` —
  a quoted string with an unquoted wildcard beside it. Fish expands that
  against the filesystem, so every call failed with "No matches for
  wildcard" and the wrapper never evaluated anything. The patterns have to
  be quoted whole: `case 'cd *' 'mkdir *'`. Only running fish showed it;
  no Go test could.