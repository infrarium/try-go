# Repository Guidelines

## Project Overview

**try-go** is an ephemeral workspace manager: a fuzzy selector over a "tries" bucket of dated scratch directories (`~/Projects/tries` by default) that **prints a shell snippet for the calling wrapper to `eval`**, plus non-interactive verbs for the same lifecycle (`clone`, `worktree`, `pr`, `rename`, `delete`, `init`). Graduating a directory out of the bucket is TUI-only (`ctrl+g`) — there is no `try-go graduate` verb. Built on bubbletea; module `github.com/infrarium/try-go`, Go 1.27.

The binary never changes the parent shell's directory — it only emits. That single idea drives most of the conventions below.

## Architecture & Data Flow

```mermaid
flowchart LR
    A[main.go: run args] --> B[cli.Parse]
    B --> C[config.Load + CheckBucket]
    C --> D{command}
    D -->|init/clone/pr/worktree/rename/delete| E[verb handler<br/>git runs inline<br/>emits snippet]
    D -->|default| F[ui.Run<br/>bubbletea TUI on stderr]
    F --> G[script.Selection]
    G --> H[script.Emit → stdout]
    E --> H
```

- **Exit codes are a contract** (`main.go`): `0` success, `1` cancelled, `2` usage, `3` failure. The wrapper relies on them.
- **stdout/stderr split is the load-bearing invariant**: stdout carries *only* the eval-able snippet (help, version, TUI, git chatter → stderr). Printing anything else to stdout gets `eval`'d by the wrapper. Guarded by `TestDiagnosticsNeverReachStdout`.
- **Elm/TEA loop**: `Model` implements `Init`/`Update`/`View` (`internal/ui/model.go`, `update.go`, `view.go`). Key dispatch precedence is documented in `update.go` (open dialog → esc/ctrl+c cancel → mode keys → nav keys intercepted *before* the text field → input + refilter).
- **UI produces data, main renders it**: the UI never touches the shell; it yields `script.Selection{Kind, Path, …}` (`internal/script/emit.go`) and `main` renders via `script.Emit`. Kinds: `KindCd`, `KindMkdir`, `KindDelete`, `KindRename`, `KindGraduate`.
- **Split of responsibility**: interactive rename/delete/graduate *emit* shell (`mv`/`rm -rf --`/`ln`); clone/worktree/pr *execute git themselves* and only emit the trailing `cd`.

## Key Directories

| Path | Purpose |
|---|---|
| `main.go` | Entry, verb handlers, exit-code plumbing, `git()` helper |
| `internal/ui/` | Bubbletea selector: `model.go`, `update.go`, `view.go`, `dialogs.go`, `theme.go`, `run.go`, `frame_test.go`, `golden_test.go` |
| `internal/script/` | Everything the shell evaluates — `emit.go`, `init.go` (wrapper generation), `setup.go`; zero TUI deps |
| `internal/cli/` | Pure arg parsing (`args.go`), help/version (`help.go`, holds link-time `version` var) |
| `internal/config/` | `Load(getenv, Overrides)`, `CheckBucket`; resolves `NO_COLOR`/`TRY_NO_COLORS`/`--no-colors` once |
| `internal/workspace/` | Bucket listing, `Slugify`, `DateName`, `UniqueName`, symlink semantics |
| `internal/fuzzy/` | Hand-rolled subsequence scoring (no external fuzzy lib) |
| `internal/gituri/` | Canonical URL parsing, PR ref resolution |
| `demos/` | VHS demo pipeline: `gen.py` → `*.tape` → `record.sh` → `*.gif` (all generated) |

## Development Commands

```sh
make help          # default target — list targets
make test          # go test ./...
make vet           # go vet ./...
make fmt           # gofmt -l -w .
make build         # ./try-go, version stamped from VERSION
make run           # build + open the selector
make dist          # static cross-compile → dist/ (linux/darwin × amd64/arm64)
make demos         # regenerate tapes + record gifs (needs ffmpeg, mise, network)
make version       # cat VERSION
```

Golden frames after an intentional UI change:

```sh
go test ./internal/ui/ -update   # -update exists ONLY on this package's test binary
```

`go test ./... -update` fails everywhere else ("flag provided but not defined"). Scope it.

## Code Conventions & Common Patterns

- **Purity by injection** (`PLAN-try-go.md` §4.1): `Model.Update` and `Model.View` are pure — no I/O, no `os` calls, **no `time.Now` inside `ui`**. Environment arrives via `Options`:

  ```go
  // internal/ui/model.go
  type Options struct {
      Query    string
      Entries  []workspace.Entry
      Now      func() time.Time
      Exists   func(name string) bool
      ExistsAt func(path string) bool
      Unique   func(name string) string
  }
  ```
  Adding `time.Now`/`os.` inside `Update`/`View` breaks golden reproducibility.
- **DI over globals**: `config.Load(os.Getenv, …)`, `script.DetectShell(os.Getenv)`. Only mutable package vars are test seams (`nowFunc`) and the ldflags-stamped `var version = "dev"` (`internal/cli/help.go`).
- **Receiver split** — getting this wrong breaks compilation: key handlers and commit paths are **value receivers** returning `(Model, tea.Cmd)`/`Model` (`handleKey`, `handleModeKey`, `handleNavKey`, `handleDialogKey`, `dialogUpdate`, `commit`, `commitDialog`) — `Update`'s `m, cmd = m.handleDialogKey(msg)` depends on that. Only in-place mutators take `*Model` (`refilter`, `createRow`, `toggleMark`, `clampCursor`, `moveCursor`, `scrollIntoView`, `openDialog`, `closeDialog`). `Update`/`View` themselves are value receivers. Any handler that produced a selection **must set `m.quit`** — otherwise the program loops forever.
- **Error handling**: user-facing errors funnel through `usage(msg) int` and `failure(err error) int` in `main.go`, prefixed `try-go: `. Wrap command failures with context: `fmt.Errorf("clone failed: %w", err)`.
- **Styling is attribute-only by policy**: `internal/ui/theme.go` defines its own `Style{Bold, Faint, …}` with no colour fields; lipgloss is used only for width measurement. No `--theme` flag (deliberately dropped). `NO_COLOR`/`TRY_NO_COLORS`/`--no-colors` collapse to `Config.NoColors` in `config.Load` — the `ui` package never reads the env.
- **Truncate plain text before styling**: rows are built as `[]segment{text, style}` (`layoutRow`, `view.go`) — measuring a styled string and clipping it slices escape sequences in half.
- **Frame contract**: the frame must be exactly terminal-height lines (when height ≥ `chromeLines = 6`) and **must not end in a newline** (a trailing `\n` scrolls the header off).
- **Concurrency: none.** Single-goroutine event loop; git runs synchronously via `exec.Command` before emitting. Don't introduce goroutines/channels without cause.
- **CLI flag parsing is hand-rolled**: `cli.splitFlags` pre-splits because `flag` stops at the first positional; flags work anywhere, lone `-` is positional, `--path` followed by a flag is refused. Don't "simplify" to `flag.Parse`.
- **PowerShell wrapper**: the generated wrapper aliases `t` (`try` is reserved) — keep both bare `t` and `& try <query>` working; never rename the command itself.

## Important Files

| File | Why |
|---|---|
| `main.go` | Entry, verb dispatch, exit codes, stdout/stderr contract |
| `internal/ui/update.go` | Key dispatch precedence (documented at top) |
| `internal/ui/view.go` | Frame assembly, segment rendering, no-trailing-newline rule |
| `internal/script/emit.go` + `init.go` | Shell snippet emission; wrapper generation incl. eval guard `case "$out" in cd\ *|…` |
| `Makefile` | All build/test/dist logic; ldflags `-X github.com/infrarium/try-go/internal/cli.version` |
| `VERSION` | Single source of truth (currently `0.1.0`); bare `go build` reports `dev` |
| `README.md` | Living user doc — CLI, keybindings, env vars, develop commands |
| `PLAN-try-go.md` | Design record, status: implemented. **§10.1 (deviations) overrides §5 (spec)** on conflict |
| `mise.toml` | Pins demo tooling only: vhs 0.12.1, ttyd 1.7.2 |

## Runtime/Tooling Preferences

- **Go ≥ 1.27** (`go.mod` directive); toolchain pinned globally in `~/.config/mise/config.toml`, not in-repo.
- **Package manager**: Go modules only. Direct deps: `bubbletea v1.3.10`, `bubbles v1.0.0` (note: **v1, not v0.20** — read its `textinput` API before assuming old semantics), `lipgloss v1.1.0`.
- **Demo tooling** (dev-only): `mise install` for pinned vhs/ttyd; `ffmpeg` (unpinned) and `python3` must be on PATH; recording needs network (clones `octocat/Hello-World`).
- **No CI, no linter config** — no `.github/`, no golangci-lint, no `.editorconfig`. The only mechanical gates are `gofmt` and `go vet`.
- `make` with no args prints help; it does not build. No `make install` — deliberate.

## Testing & QA

- **Stdlib `testing` only** — no testify/go-cmp, no `TestMain`. Table-driven is the dominant style; helpers everywhere, all `t.Helper()`.
- **White-box**: tests live in the package under test and assert on unexported fields (`m.cursor`, `m.marks`, `m.dialog.input`).
- **Run**: `make test` (`go test ./...`). Verify with `make vet` + `make fmt`. No `-race`/`-cover` conventions exist — don't document them as such.
- **Golden frames** (`internal/ui/golden_test.go`): 11 pinned frames in `internal/ui/testdata/*.golden`, exact string compare, plain-text (no SGR escapes — enforced by `TestGoldenFramesAreSanitised`). Terminal size simulated via `tea.WindowSizeMsg`, no PTY. Regenerate: `go test ./internal/ui/ -update`, then review the diff.
- **Integration tests** (`internal/ui/integration_test.go`): real `tea.Program` with `strings.NewReader` input / `bytes.Buffer` output, 10s timeout, no PTY, no real filesystem/git. **Input must end with a key that quits** — end-of-input hangs the program rather than stopping it.
- **No `t.Parallel`, no `t.Skip`, no build tags** anywhere — `main_test.go` rebinds `os.Stdout`/`os.Stderr` globally, so adding `t.Parallel` there corrupts the log.
- **Frame-height contract** (`internal/ui/frame_test.go`): frame must match terminal rows exactly and no line may exceed width; `frameLines` is a production helper reused by tests.
- **Fixed clock**: shared `ref = 2026-10-20 12:00 UTC` (`internal/ui/ui_test.go`); inject `Now:` in tests, never call the real clock.
- Key DSL in tests: `key(t, m, "enter"|"esc"|"up"|…|"ctrl+r"|single rune)` — anything else `t.Fatalf`s; `typeText` sends one rune per keystroke.
