package ui

import (
	"path/filepath"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/infrarium/try-go/internal/workspace"
)

// dialogKind identifies which modal is open.
type dialogKind string

const (
	dialogNone     dialogKind = ""
	dialogDelete   dialogKind = "delete"
	dialogRename   dialogKind = "rename"
	dialogGraduate dialogKind = "graduate"
)

// dialogModel is a modal overlay. It carries its own text field and error
// line, and reports back a single outcome when it closes.
type dialogModel struct {
	kind dialogKind

	input textinput.Model

	// title is the heading rendered above the field.
	title string

	// subject lines describe what is being acted on, e.g. the current name.
	subject []string

	// error is the validation message, empty when the field is fine.
	error string

	// targets are the paths this dialog acts on: one for rename and
	// graduate, several for delete.
	targets []string

	// confirming gates destructive dialogs behind an exact YES.
	confirming bool

	// oldName is the rename source, kept separately from the field so the
	// field can hold just the slug.
	oldName string

	// initial is the value the field was opened with, and replaceOnType
	// reports whether the field still holds exactly that value.
	initial       string
	replaceOnType bool
}

// openDialog prepares a dialog with its field pre-filled.
func (m *Model) openDialog(kind dialogKind, title string, subject []string, initial string, targets []string, oldName string) {
	ti := newField()
	ti.SetValue(initial)
	ti.CursorEnd()

	m.dialog = dialogModel{
		kind:          kind,
		input:         ti,
		title:         title,
		subject:       subject,
		targets:       targets,
		oldName:       oldName,
		initial:       initial,
		replaceOnType: initial != "",
		confirming:    kind == dialogDelete,
	}
	// Validate immediately so a dialog that demands an exact answer says so
	// before the user types anything, rather than after their first keypress.
	m.dialog.error = m.validate()
}

// closeDialog discards any open dialog and returns the model to the list.
func (m *Model) closeDialog() {
	m.dialog = dialogModel{}
}

// dialogOpen reports whether a modal is currently taking input.
func (m Model) dialogOpen() bool { return m.dialog.kind != dialogNone }

// dialogUpdate routes a message to the open dialog.
//
// A prefilled field is a starting point, not a value to append to: the first
// printable keystroke replaces the whole thing. Without this, opening rename
// and typing "bar" on a prefilled "foo-bar" would produce "foo-barbar",
// which is never what anyone wanted.
func (m Model) dialogUpdate(msg tea.Msg) (Model, tea.Cmd) {
	if m.dialog.replaceOnType && msg != nil {
		if km, ok := msg.(tea.KeyMsg); ok && km.Type == tea.KeyRunes {
			m.dialog.input.SetValue(string(km.Runes))
			m.dialog.input.CursorEnd()
			m.dialog.replaceOnType = false
			m.dialog.error = m.validate()
			return m, nil
		}
	}

	var cmd tea.Cmd
	m.dialog.input, cmd = m.dialog.input.Update(msg)
	if m.dialog.input.Value() != m.dialog.initial {
		m.dialog.replaceOnType = false
	}
	m.dialog.error = m.validate()
	return m, cmd
}

// validate recomputes the dialog's error message. It is called after every
// keystroke so validation feedback is immediate rather than only on submit.
func (m Model) validate() string {
	v := strings.TrimSpace(m.dialog.input.Value())

	switch m.dialog.kind {
	case dialogDelete:
		if !m.dialog.confirming {
			return ""
		}
		if v != "YES" {
			return "Type YES exactly to confirm"
		}
		return ""

	case dialogRename:
		if v == "" {
			return "Name cannot be empty"
		}
		// The name that will actually be used is the sanitized slug,
		// derived with the same slug rules the create row uses. The
		// sanitizer drops everything that is not a letter or digit, so
		// the name can contain neither "/" nor ".": a traversal segment
		// such as ".." reduces to the empty slug below, and cannot
		// survive into the emitted name. The emitted `mv` still
		// concatenates the bare new name onto the source's directory
		// prefix, so this is what keeps the entry inside the bucket.
		// SlugName, not Slugify: a leading date prefix is part of the
		// name the user typed, so rename keeps it.
		slug := workspace.SlugName(v)
		if slug == "" {
			return "Name must contain letters or digits"
		}
		if slug == m.dialog.oldName {
			return "Name is unchanged"
		}
		if m.exists(slug) {
			return "Something already exists at " + slug
		}
		return ""

	case dialogGraduate:
		if v == "" {
			return "Destination cannot be empty"
		}
		if !filepath.IsAbs(v) {
			return "Destination must be an absolute path"
		}
		// Graduating an entry onto itself is the likeliest mistake, and
		// the source always lives inside the bucket, so this has to be
		// checked before the general inside-bucket rule or its message
		// could never be shown.
		if len(m.dialog.targets) > 0 && v == m.dialog.targets[0] {
			return "Destination matches the source"
		}
		// The destination must land outside the bucket: graduating a
		// directory into the bucket it came from would move it, not copy it.
		// Rel is used rather than a string prefix so that a bucket of "/"
		// behaves like any other.
		//
		// Both sides are resolved first. A lexical comparison is defeated by
		// a symlinked parent — a destination like /tmp/out/graduated where
		// /tmp/out links into the bucket is textually outside it but lands
		// inside — and resolving the bucket too keeps the two sides
		// comparable when the bucket itself is reached through a link.
		// An empty resolution means the resolver could not answer; falling
		// back to the raw path keeps the rule applied rather than silently
		// skipping it.
		if m.cfg.Path != "" {
			bucket := m.resolve(m.cfg.Path)
			if bucket == "" {
				bucket = m.cfg.Path
			}
			dest := m.resolve(v)
			if dest == "" {
				dest = v
			}
			if rel, err := filepath.Rel(bucket, dest); err == nil &&
				rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return "Destination must not be inside " + m.cfg.Path
			}
		}
		if m.existsAt(v) {
			return "Something already exists at " + v
		}
		return ""
	}
	return ""
}

// dialogView renders the modal overlay.
func (m Model) dialogView(width int) string {
	d := m.dialog
	var b strings.Builder

	b.WriteString("\n")
	b.WriteString(m.styles.Title.Render(d.title) + "\n")
	b.WriteString(m.styles.Rule.Render(strings.Repeat("─", width-4)) + "\n")

	for _, line := range d.subject {
		b.WriteString("  " + line + "\n")
	}

	label := "  "
	switch d.kind {
	case dialogRename:
		label = "  New name: "
	case dialogGraduate:
		label = "  Destination: "
	case dialogDelete:
		label = "  Type YES to confirm: "
	}
	b.WriteString("\n" + m.styles.Label.Render(label) + m.dialog.input.View() + "\n")

	if d.error != "" {
		b.WriteString("\n" + m.styles.Error.Render("  "+d.error) + "\n")
	}

	b.WriteString("\n")
	b.WriteString(m.styles.Rule.Render(strings.Repeat("─", width-4)) + "\n")
	b.WriteString(m.styles.Hint.Render("  enter confirm · esc cancel") + "\n")

	return b.String()
}
