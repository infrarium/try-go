package ui

import (
	"testing"

	"github.com/infrarium/try-go/internal/script"
)

// renameOn opens the rename dialog on the first row of the fixture bucket,
// whose name is "2026-10-14-cctv-viewer", and reports the model plus that
// current name.
func renameOn(t *testing.T, m Model) (Model, string) {
	t.Helper()
	r, ok := m.current()
	if !ok {
		t.Fatal("fixture bucket has no current row to rename")
	}
	return key(t, m, "ctrl+r"), r.entry.Name
}

// TestRenameCommitSanitizesName pins the contract that the committed rename
// target is workspace.SlugName of the typed text -- the same slug rules the
// create row uses -- rather than the raw text. Unlike Slugify it keeps a
// leading date prefix, because that date is part of the name the user typed.
func TestRenameCommitSanitizesName(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{name: "spaces become hyphens", raw: "My New Dir", want: "my-new-dir"},
		{name: "surrounding space trimmed", raw: "  spaced  ", want: "spaced"},
		{name: "underscores become hyphens", raw: "snake_case", want: "snake-case"},
		{name: "dot dropped", raw: "a.b", want: "ab"},
		{name: "slash dropped", raw: "a/b", want: "ab"},
		{name: "unicode letters lowercased and kept", raw: "Ünïcodé", want: "ünïcodé"},
		{name: "trailing punctuation dropped", raw: "MyDir!!", want: "mydir"},
		{name: "date prefix kept", raw: "2026-10-20-cctv-viewer", want: "2026-10-20-cctv-viewer"},
		{name: "bare date kept", raw: "2026-10-14", want: "2026-10-14"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, _ := newTestModel(t, "")
			m, oldName := renameOn(t, m)

			m = typeText(t, m, tc.raw)
			m = key(t, m, "enter")

			if m.selection == nil {
				t.Fatalf("selection is nil; dialog error = %q", m.dialog.error)
			}
			if m.selection.Kind != script.KindRename {
				t.Fatalf("Kind = %v, want %v", m.selection.Kind, script.KindRename)
			}
			if m.selection.New != tc.want {
				t.Errorf("New = %q, want %q", m.selection.New, tc.want)
			}
			if m.selection.Old != oldName {
				t.Errorf("Old = %q, want %q", m.selection.Old, oldName)
			}
			if !m.quit {
				t.Error("a committed rename should quit the selector")
			}
		})
	}
}

// TestRenameDialogRejectsUnsuitableNames pins every reason the rename dialog
// refuses to close. In each case the dialog stays open and no selection is
// produced; pressing enter does not clear the error either.
func TestRenameDialogRejectsUnsuitableNames(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		// clear empties the prefilled field instead of typing, which is the
		// only way to reach a truly empty buffer: the first typed rune
		// replaces the prefill.
		clear bool
		want  string
	}{
		{name: "empty", clear: true, want: "Name cannot be empty"},
		{name: "blank", raw: "   ", want: "Name cannot be empty"},
		{name: "punctuation only", raw: "!!!", want: "Name must contain letters or digits"},
		{name: "traversal segment", raw: "..", want: "Name must contain letters or digits"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m, _ := newTestModel(t, "")
			m, _ = renameOn(t, m)

			if tc.clear {
				m.dialog.input.SetValue("")
				m.dialog.error = m.validate()
			} else {
				m = typeText(t, m, tc.raw)
			}

			if m.dialog.error != tc.want {
				t.Fatalf("error = %q, want %q", m.dialog.error, tc.want)
			}

			m = key(t, m, "enter")

			if m.selection != nil {
				t.Fatalf("selection = %+v, want nil", *m.selection)
			}
			if !m.dialogOpen() {
				t.Fatal("an invalid name must not close the dialog")
			}
			if m.dialog.error != tc.want {
				t.Errorf("error after enter = %q, want %q", m.dialog.error, tc.want)
			}
			if m.quit {
				t.Error("an invalid name must not quit the selector")
			}
		})
	}
}

// TestRenameRefusesUnchangedName covers an undated entry, whose prefill is
// already the sanitized slug of the current name: confirming it unchanged
// must be refused rather than emit a no-op `mv`.
func TestRenameRefusesUnchangedName(t *testing.T) {
	m := newModelWithEntries(t, []string{"foo"})
	m = key(t, m, "ctrl+r")

	if got := m.dialog.input.Value(); got != "foo" {
		t.Fatalf("prefilled = %q, want %q", got, "foo")
	}

	m = key(t, m, "enter")

	if m.selection != nil {
		t.Fatalf("selection = %+v, want nil", *m.selection)
	}
	if m.dialog.error != "Name is unchanged" {
		t.Errorf("error = %q, want %q", m.dialog.error, "Name is unchanged")
	}
	if !m.dialogOpen() {
		t.Fatal("an unchanged name must not close the dialog")
	}
}

// TestRenameRefusesUnchangedDatedName pins that a dated entry keeps its
// date: retyping its full current name is unchanged, not a fresh name that
// happens to lose the prefix.
func TestRenameRefusesUnchangedDatedName(t *testing.T) {
	m, _ := newTestModel(t, "")
	m, oldName := renameOn(t, m)

	if oldName != "2026-10-14-cctv-viewer" {
		t.Fatalf("current name = %q, want %q", oldName, "2026-10-14-cctv-viewer")
	}

	m = typeText(t, m, oldName)
	m = key(t, m, "enter")

	if m.selection != nil {
		t.Fatalf("selection = %+v, want nil", *m.selection)
	}
	if m.dialog.error != "Name is unchanged" {
		t.Errorf("error = %q, want %q", m.dialog.error, "Name is unchanged")
	}
	if !m.dialogOpen() {
		t.Fatal("an unchanged name must not close the dialog")
	}
}

// TestRenameRefusesExistingName pins that the collision message carries the
// sanitized slug, since that is the name that would actually be created.
func TestRenameRefusesExistingName(t *testing.T) {
	m, taken := newTestModel(t, "")
	taken["taken"] = true
	m, _ = renameOn(t, m)

	m = typeText(t, m, "Taken")

	if got := m.dialog.error; got != "Something already exists at taken" {
		t.Fatalf("error = %q, want %q", got, "Something already exists at taken")
	}

	m = key(t, m, "enter")

	if m.selection != nil {
		t.Fatalf("selection = %+v, want nil", *m.selection)
	}
	if !m.dialogOpen() {
		t.Fatal("a colliding name must not close the dialog")
	}
}
