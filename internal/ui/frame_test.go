package ui

import (
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/infrarium/try-go/internal/config"
	"github.com/infrarium/try-go/internal/workspace"
)

// TestFrameFitsTerminal guards a subtle failure: a frame taller than the
// terminal scrolls itself, pushing the header off the top and leaving the
// footer blank. Every size has to produce exactly as many lines as it has
// rows.
func TestFrameFitsTerminal(t *testing.T) {
	sizes := []struct{ w, h int }{
		{80, 24}, {92, 26}, {120, 40}, {100, 12}, {40, 10}, {80, 8}, {80, 7}, {80, 6}, {80, 5},
	}
	for _, s := range sizes {
		m, _ := newTestModel(t, "")
		m = sized(t, m, s.w, s.h)
		m = typeText(t, m, "cctv")

		lines := frameLines(m.View())

		// Never taller than the screen: an overflow scrolls the header away.
		if len(lines) > s.h {
			t.Errorf("%dx%d: frame has %d lines, overflowing by %d",
				s.w, s.h, len(lines), len(lines)-s.h)
		}
		// At any size with room for the chrome, the frame fills it exactly.
		if s.h >= chromeLines && len(lines) != s.h {
			t.Errorf("%dx%d: frame has %d lines, want %d", s.w, s.h, len(lines), s.h)
		}
	}
}

// TestFrameWithCreateRowFitsTerminal covers the create-row path, which takes
// a slot from the list and so has a different line budget.
func TestFrameWithCreateRowFitsTerminal(t *testing.T) {
	for _, h := range []int{24, 12, 8, 7, 6} {
		m, _ := newTestModel(t, "")
		m = sized(t, m, 80, h)
		m = typeText(t, m, "brand new idea")

		got := len(frameLines(m.View()))
		if got > h {
			t.Errorf("height %d with a create row: %d lines, overflowing by %d", h, got, got-h)
		}
		if h >= chromeLines && got != h {
			t.Errorf("height %d with a create row: %d lines, want %d", h, got, h)
		}
	}
}

// TestFrameNoWiderThanTerminal keeps long names from wrapping, which would
// silently add lines and re-trigger the scroll.
func TestFrameNoWiderThanTerminal(t *testing.T) {
	long := "2026-10-20-an-extremely-long-project-name-that-should-not-wrap-anywhere"
	m := newModelWithEntries(t, []string{long})
	m = sized(t, m, 40, 24)

	for i, l := range frameLines(m.View()) {
		if w := lipgloss.Width(l); w > 40 {
			t.Errorf("line %d is %d columns wide, want at most 40: %q", i+1, w, l)
		}
	}
}

func newTestConfig() config.Config {
	return config.Config{Path: "/t", Graduate: "/p", NoColors: true}
}

func newModelWithEntries(t *testing.T, names []string) Model {
	t.Helper()
	cfg := newTestConfig()
	entries := make([]workspace.Entry, 0, len(names))
	for i, n := range names {
		entries = append(entries, workspace.Entry{
			Name: n,
			Path: "/t/" + n,
			Mod:  ref.Add(-time.Duration(i) * 24 * time.Hour),
		})
	}
	m := New(cfg, Options{
		Entries: entries,
		Now:     func() time.Time { return ref },
		Exists:  func(string) bool { return false },
		Unique:  func(s string) string { return s },
	})
	return sized(t, m, 40, 24)
}
