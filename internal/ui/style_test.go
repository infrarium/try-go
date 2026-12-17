package ui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/infrarium/try-go/internal/config"
	"github.com/infrarium/try-go/internal/workspace"
)

// These tests cover the styling contract: the interface sets no colours of
// its own, relying on the terminal's configuration instead. That is a
// deliberate decision, so it needs a test to stop it drifting back.

func styledModel(t *testing.T, query string) Model {
	t.Helper()

	cfg := config.Config{Path: "/t", Graduate: "/p", NoColors: false}
	m := New(cfg, Options{
		Query:   query,
		Entries: testEntries(),
		Now:     func() time.Time { return ref },
		Exists:  func(string) bool { return false },
		Unique:  func(s string) string { return s },
	})
	return sized(t, m, 80, 24)
}

// TestStylesUseNoColours is the important one: no SGR colour parameter may
// appear anywhere in the output. 30-37, 40-47, 90-97 and 100-107 select a
// foreground or background; 38 and 48 introduce extended colour.
func TestStylesUseNoColours(t *testing.T) {
	m := styledModel(t, "")
	m = key(t, m, "down")
	m = key(t, m, "ctrl+d")

	for _, seq := range colourSequences(m.View()) {
		t.Errorf("frame contains colour sequence %q; the interface must inherit the terminal's palette", seq)
	}
}

func TestStylesUseTerminalAttributes(t *testing.T) {
	s := NewStyles(false)

	if !s.Selection.Reverse {
		t.Error("the selected row should use reverse video")
	}
	if !s.Staged.Strikethrough {
		t.Error("a row staged for deletion should use strikethrough")
	}
	if !s.Match.Bold {
		t.Error("matched runes should be bold")
	}
	if !s.Title.Bold || !s.Label.Bold {
		t.Error("titles and labels should be bold")
	}
	if !s.Date.Faint || !s.Meta.Faint || !s.Rule.Faint || !s.Hint.Faint {
		t.Error("secondary information should be faint")
	}
}

// TestPlainStylesRenderUnstyled checks that --no-colors removes every
// attribute rather than merely desaturating.
func TestPlainStylesRenderUnstyled(t *testing.T) {
	for _, plain := range []bool{true, false} {
		s := NewStyles(plain)
		if plain != s.Entry.plain {
			t.Fatalf("NewStyles(%v).Entry.plain = %v", plain, s.Entry.plain)
		}

		for _, c := range []struct {
			name  string
			style Style
		}{
			{"Title", s.Title}, {"Rule", s.Rule}, {"Label", s.Label},
			{"Entry", s.Entry}, {"Date", s.Date}, {"Meta", s.Meta},
			{"Match", s.Match}, {"Selection", s.Selection}, {"Staged", s.Staged},
			{"Hint", s.Hint}, {"Error", s.Error},
		} {
			if got := c.style.Render("abc"); plain && got != "abc" {
				t.Errorf("%s should render unstyled, got %q", c.name, got)
			}
		}
	}
}

// TestRenderDoesNotInterpretItsInput is the regression test for the bug that
// made struck-through rows print "[2;9m" as literal text: a styling layer
// that re-parses its input ends up styling the escape bytes of a string that
// is already styled.
func TestRenderDoesNotInterpretItsInput(t *testing.T) {
	staged := NewStyles(false).Staged

	// Wrapping an already-rendered string must not touch the escapes in it.
	inner := staged.Render("2026-10-01-alpha")
	outer := NewStyles(false).Selection.Render(inner)

	if !strings.Contains(outer, inner) {
		t.Fatalf("nested Render mangled its input:\n  inner %q\n  outer %q", inner, outer)
	}
	if strings.Contains(outer, "\x1b\x1b") {
		t.Errorf("escape bytes were restyled: %q", outer)
	}
}

// TestRowsAreBatched checks that a run of same-styled runes is emitted as one
// escape pair rather than one per rune.
func TestRowsAreBatched(t *testing.T) {
	m := styledModel(t, "")
	segs := m.nameSegments(row{entry: workspace.Entry{Name: "2026-10-01-demo"}}, Style{})

	// icon, date prefix, name: three segments. Only the date prefix carries
	// an attribute, so it is the only one that emits an escape pair.
	if len(segs) != 3 {
		t.Fatalf("segments = %d (%v), want 3", len(segs), segs)
	}

	line := render(segs)
	if n := strings.Count(line, "\x1b["); n != 2 { // open + reset
		t.Errorf("expected one styled segment, got %d escapes in %q", n, line)
	}
	if !strings.Contains(line, "\x1b[2m2026-10-01\x1b[0m") {
		t.Errorf("the ten-rune date prefix should be one span, got %q", line)
	}
}

// TestStrikethroughRowIsIntact is the end-to-end version: a staged row must
// render as text with a strikethrough around it, never as visible escape
// sequences.
func TestStrikethroughRowIsIntact(t *testing.T) {
	m := styledModel(t, "")
	m = key(t, m, "ctrl+d")

	line := frameLines(m.View())[4]

	if strings.Contains(line, "[") && strings.Contains(line, "m") && !strings.Contains(line, "\x1b[") {
		t.Errorf("row prints raw escape text: %q", line)
	}
	if !strings.Contains(line, "\x1b[9m") {
		t.Errorf("staged row should carry strikethrough: %q", line)
	}
	// The name is split across segments, so compare against the text with
	// the escapes removed.
	if got := stripEscapes(line); !strings.Contains(got, "2026-10-14-cctv-viewer") {
		t.Errorf("staged row lost its name: %q", got)
	}
	if n := strings.Count(line, "\x1b[9m"); n > 4 {
		t.Errorf("strikethrough was emitted per rune (%d spans): %q", n, line)
	}
}

// TestLongNamesAreTruncated checks the plain-text clipping path, which is
// where an escape sequence would get sliced in half if truncation ran on
// styled output.
func TestLongNamesAreTruncated(t *testing.T) {
	long := "2026-10-01-an-extremely-long-project-name-beyond-any-reasonable-width"
	m := newModelWithEntries(t, []string{long})
	m = sized(t, m, 40, 24)

	frame := m.View()
	if !strings.Contains(frame, "…") {
		t.Errorf("expected a truncated name, got:\n%s", frame)
	}
	for _, line := range frameLines(frame) {
		if strings.Contains(line, "\x1b[2;9m\x1b") {
			t.Errorf("sliced escape sequence in %q", line)
		}
	}
}

// TestNoLinesExceedTerminalWidth is the guard against wrapping, which adds a
// line and scrolls the header away.
func TestNoLinesExceedTerminalWidth(t *testing.T) {
	m := newModelWithEntries(t, []string{"2026-10-01-an-extremely-long-name-here", "no-date-prefix"})
	m = sized(t, m, 36, 24)
	m = key(t, m, "ctrl+d")

	for i, line := range frameLines(m.View()) {
		if w := lipgloss.Width(line); w > 36 {
			t.Errorf("line %d is %d columns wide, want at most 36: %q", i+1, w, line)
		}
	}
}

// The styling decision belongs to config, which resolves the environment
// once at startup. The ui package must not read the environment itself: if
// it did, the same code would render differently in a shell that exports
// NO_COLOR, and these tests would pass or fail depending on the machine.
func TestStylesDoNotDependOnTheEnvironment(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	t.Setenv("TRY_NO_COLORS", "1")

	s := NewStyles(false)
	if !s.Selection.Reverse {
		t.Error("the environment must not decide the styling")
	}
	if s.Entry.plain {
		t.Error("NewStyles(false) must not render plain")
	}
}

// colourSequences returns the SGR sequences in s that select a colour.
func colourSequences(s string) []string {
	var out []string

	runes := []rune(s)
	for i := 0; i < len(runes); i++ {
		if runes[i] != 0x1b || i+1 >= len(runes) || runes[i+1] != '[' {
			continue
		}
		j := i + 2
		for j < len(runes) && runes[j] != 'm' {
			j++
		}
		if j >= len(runes) {
			break
		}
		body := string(runes[i+2 : j])

		for _, part := range strings.Split(body, ";") {
			switch part {
			case "", "0", "1", "2", "3", "4", "7", "9",
				"22", "23", "24", "27", "29": // attributes and resets are fine
			default:
				out = append(out, body)
			}
		}
		i = j
	}
	return out
}

// Compile-time assurance that the key helper exercises the same interface
// users drive.
var _ tea.Model = Model{}

// stripEscapes removes SGR sequences so rendered text can be compared
// against plain expectations.
func stripEscapes(s string) string {
	var b strings.Builder
	runes := []rune(s)
	for i := 0; i < len(runes); i++ {
		if runes[i] != 0x1b || i+1 >= len(runes) || runes[i+1] != '[' {
			b.WriteRune(runes[i])
			continue
		}
		j := i + 2
		for j < len(runes) && runes[j] != 'm' {
			j++
		}
		i = j
	}
	return b.String()
}
