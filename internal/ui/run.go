package ui

import (
	"os"
	"path/filepath"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/infrarium/try-go/internal/config"
	"github.com/infrarium/try-go/internal/script"
	"github.com/infrarium/try-go/internal/workspace"
)

// Result is the outcome of a selector session.
type Result struct {
	// Selection is nil when the user cancelled.
	Selection *script.Selection

	// Cancelled is true when the user pressed Escape or Ctrl-C.
	Cancelled bool
}

// Run shows the selector and blocks until the user makes a choice or quits.
//
// All the interesting work happens in New, Update, and View. This function
// only resolves the real filesystem and clock, hands them to the model, and
// runs the program loop — which is what keeps the model testable without a
// terminal.
func Run(cfg config.Config, query string) (Result, error) {
	entries, err := workspace.List(cfg.Path)
	if err != nil {
		// A missing or unreadable bucket is not fatal: the selector is
		// perfectly usable for creating the first directory.
		entries = nil
	}

	model := New(cfg, Options{
		Query:    query,
		Entries:  entries,
		Now:      time.Now,
		Exists:   func(name string) bool { return workspace.Exists(cfg.Path, name) },
		ExistsAt: func(p string) bool { _, err := os.Lstat(p); return err == nil },
		Resolve:  resolvePath,
		Unique:   func(name string) string { return workspace.UniqueName(cfg.Path, name) },
	})

	// The interface goes to stderr, never stdout.
	//
	// stdout belongs to the shell wrapper: it captures the binary's stdout
	// and evals it as the chosen action. If the TUI were written there, the
	// wrapper would eval a screenful of escape sequences instead of a "cd".
	// This is not hypothetical: try.rb and try-rs both render on stderr for
	// exactly this reason.
	p := tea.NewProgram(model,
		tea.WithAltScreen(),
		tea.WithOutput(os.Stderr),
	)

	final, err := p.Run()
	if err != nil {
		return Result{}, err
	}

	fm, ok := final.(Model)
	if !ok {
		return Result{}, nil
	}
	if !fm.Quitting() {
		return Result{Cancelled: true}, nil
	}
	return Result{Selection: fm.Selection()}, nil
}

// RenderOnce draws a single frame to stdout and returns without entering the
// program loop. It backs the --print-frame flag, which is how you inspect
// the interface from a script or a screenshot tool.
func RenderOnce(cfg config.Config, query string) (string, error) {
	entries, err := workspace.List(cfg.Path)
	if err != nil {
		entries = nil
	}

	model := New(cfg, Options{
		Query:    query,
		Entries:  entries,
		Now:      time.Now,
		Exists:   func(name string) bool { return workspace.Exists(cfg.Path, name) },
		ExistsAt: func(p string) bool { _, err := os.Lstat(p); return err == nil },
		Resolve:  resolvePath,
		Unique:   func(name string) string { return workspace.UniqueName(cfg.Path, name) },
	})

	// Ask the model to adopt a size rather than measuring the terminal, so
	// the same code path is exercised in both cases.
	updated, _ := model.Update(tea.WindowSizeMsg{Width: terminalWidth(), Height: terminalHeight()})
	return updated.(Model).View(), nil
}

// resolvePath expands symlinks in the longest existing prefix of p and
// re-appends the components that do not exist yet.
//
// A graduate destination normally does not exist, so filepath.EvalSymlinks on
// the whole path would fail even when the directories leading to it already
// redirect through a link. Walking up to the nearest existing ancestor and
// resolving that is what lets the inside-bucket rule see through a symlinked
// parent. If nothing at all can be resolved the path is returned unchanged,
// so the caller still compares something.
func resolvePath(p string) string {
	if p == "" {
		return ""
	}
	p = filepath.Clean(p)

	tail := ""
	for cur := p; ; {
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			if tail == "" {
				return resolved
			}
			return filepath.Join(resolved, tail)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return p
		}
		tail = filepath.Join(filepath.Base(cur), tail)
		cur = parent
	}
}

// terminalWidth and terminalHeight report the current terminal size, with
// sane fallbacks for when there is no terminal to ask.
func terminalWidth() int {
	if w := os.Getenv("TRY_WIDTH"); w != "" {
		if n := atoi(w); n > 0 {
			return n
		}
	}
	return 80
}

func terminalHeight() int {
	if h := os.Getenv("TRY_HEIGHT"); h != "" {
		if n := atoi(h); n > 0 {
			return n
		}
	}
	return 24
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
	}
	return n
}
