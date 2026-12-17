package ui

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/infrarium/try-go/internal/config"
	"github.com/infrarium/try-go/internal/script"
	"github.com/infrarium/try-go/internal/workspace"
)

// runProgram drives a real tea.Program with a byte stream rather than
// calling Update directly. This is the layer the unit tests cannot reach:
// it proves that bubbletea parses the bytes we expect into the key messages
// the model expects, and that the program actually terminates.
//
// The stream must end with a key that quits. End-of-input alone is not a
// documented way to stop a bubbletea program, so relying on it would make
// this test hang rather than fail.
func runProgram(t *testing.T, m Model, input string) (Model, string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var out bytes.Buffer
	p := tea.NewProgram(m,
		tea.WithContext(ctx),
		tea.WithInput(strings.NewReader(input)),
		tea.WithOutput(&out),
		tea.WithoutSignalHandler(),
	)

	final, err := p.Run()
	if err != nil {
		t.Fatalf("program returned an error: %v", err)
	}

	fm, ok := final.(Model)
	if !ok {
		t.Fatalf("final model was %T, want ui.Model", final)
	}
	return fm, out.String()
}

func integrationModel(t *testing.T) Model {
	t.Helper()
	cfg := config.Config{Path: "/t", Graduate: "/p", NoColors: true}

	m := New(cfg, Options{
		Entries: []workspace.Entry{
			{Name: "2026-10-14-cctv-viewer", Path: "/t/2026-10-14-cctv-viewer", Mod: ref.Add(-120 * time.Hour)},
			{Name: "2026-09-21-teral-usp", Path: "/t/2026-09-21-teral-usp", Mod: ref.Add(-500 * time.Hour)},
		},
		Now:    func() time.Time { return ref },
		Exists: func(string) bool { return false },
		Unique: func(s string) string { return s },
	})
	return sized(t, m, 80, 24)
}

func TestProgramTypesAndSelects(t *testing.T) {
	m := integrationModel(t)

	// "usp", then Enter.
	final, _ := runProgram(t, m, "usp\r")

	sel := final.Selection()
	if sel == nil {
		t.Fatal("expected a selection")
	}
	if sel.Kind != script.KindCd || sel.Path != "/t/2026-09-21-teral-usp" {
		t.Fatalf("selection = %+v", sel)
	}
}

func TestProgramEscapeCancels(t *testing.T) {
	m := integrationModel(t)
	final, _ := runProgram(t, m, "\x1b")

	if sel := final.Selection(); sel == nil || sel.Kind != script.KindNone {
		t.Fatalf("escape should cancel, got %+v", sel)
	}
}

func TestProgramArrowKeysNavigate(t *testing.T) {
	m := integrationModel(t)

	// Down then Enter should land on the second row.
	final, _ := runProgram(t, m, "\x1b[B\r")

	sel := final.Selection()
	if sel == nil || sel.Path != "/t/2026-09-21-teral-usp" {
		t.Fatalf("selection after down+enter = %+v", sel)
	}
}

func TestProgramControlKeyOpensRename(t *testing.T) {
	m := integrationModel(t)

	// Ctrl-R, a new name, then Enter.
	final, _ := runProgram(t, m, "\x12renamed\r")

	sel := final.Selection()
	if sel == nil || sel.Kind != script.KindRename {
		t.Fatalf("selection = %+v, want a rename", sel)
	}
	if sel.New != "renamed" || sel.Old != "2026-10-14-cctv-viewer" {
		t.Fatalf("rename = %q -> %q", sel.Old, sel.New)
	}
}

func TestProgramCreatesDirectoryFromTypedName(t *testing.T) {
	m := integrationModel(t)
	final, _ := runProgram(t, m, "brand new thing\r")

	sel := final.Selection()
	if sel == nil || sel.Kind != script.KindMkdir {
		t.Fatalf("selection = %+v, want a mkdir", sel)
	}
	if sel.Path != "/t/2026-10-20-brand-new-thing" {
		t.Fatalf("path = %q", sel.Path)
	}
}

func TestProgramWritesRenderedOutput(t *testing.T) {
	m := integrationModel(t)
	_, out := runProgram(t, m, "\x1b")

	if out == "" {
		t.Fatal("program wrote nothing to its output")
	}
}
