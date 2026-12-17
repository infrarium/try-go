package ui

import (
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/infrarium/try-go/internal/script"
	"github.com/infrarium/try-go/internal/workspace"
)

// Update handles every message the program can deliver.
//
// The order of the checks below is the whole keybinding design: modal keys
// win, then mode keys, then navigation, and only what survives all of that
// reaches the search field. In particular the navigation aliases are
// intercepted before the text field sees them, because the field would
// otherwise claim Ctrl-K as "delete forward" and Ctrl-N as "next".
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {

	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		// The search field shares a line with its label and must not run
		// past the right edge, so its width tracks the terminal.
		m.input.Width = max(10, msg.Width-searchLabelWidth)
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}

	return m, nil
}

func (m Model) handleKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	var cmd tea.Cmd

	if m.dialogOpen() {
		m, cmd = m.handleDialogKey(msg)
		if m.quit {
			return m, tea.Quit
		}
		return m, cmd
	}

	key := msg.String()

	// Escape and interrupt always cancel, from anywhere.
	if key == "esc" || key == "ctrl+c" {
		m.selection = &script.Selection{Kind: script.KindNone}
		m.quit = true
		return m, tea.Quit
	}

	// A transient status message belongs to the keystroke that produced it:
	// the next ordinary keystroke dismisses it, so it cannot sit over the
	// footer while the user keeps working. The modifier bindings act on the
	// list itself, so they leave whatever is on screen alone.
	if !strings.HasPrefix(key, "ctrl+") {
		m.status = ""
	}

	if handled, next := m.handleModeKey(key); handled {
		m = next
	} else if handled, next := m.handleNavKey(key); handled {
		m = next
	} else {
		// Everything left belongs to the search field.
		before := m.input.Value()
		m.input, cmd = m.input.Update(msg)
		if m.input.Value() != before {
			m.cursor = 0
			m.refilter(m.source)
			m.status = ""
		}
	}

	// Any handler that produced a selection is responsible for quitting;
	// without this the model would set the selection and the program would
	// sit in its event loop forever.
	if m.quit {
		return m, tea.Quit
	}
	return m, cmd
}

// handleModeKey dispatches the keys that act on a row rather than on the
// search field: select, and the three destructive/transforming dialogs.
func (m Model) handleModeKey(key string) (bool, Model) {
	switch key {

	case "enter":
		return true, m.commit()

	case "ctrl+d":
		// Toggling a mark is only meaningful on a real row. On the create
		// row there is nothing yet to delete, so the key is ignored.
		r, ok := m.current()
		if ok && !r.isNew {
			m.toggleMark(r.entry.Path)
			m.refilter(m.source)
		}
		return true, m

	case "ctrl+r":
		r, ok := m.current()
		if !ok || r.isNew {
			return true, m
		}
		_, slug, _ := workspace.SplitName(r.entry.Name)
		m.openDialog(dialogRename, "Rename directory",
			[]string{r.entry.Name}, slug,
			[]string{r.entry.Path}, r.entry.Name)
		return true, m

	case "ctrl+g":
		r, ok := m.current()
		if !ok || r.isNew {
			return true, m
		}
		// A symlink is an entry that has already graduated: the real
		// directory lives behind it. Moving the link would only rename it
		// and leave a chain of links behind, so the graduation is
		// refused before the dialog can even be opened.
		if r.entry.Link {
			m.status = "already graduated — enter opens it"
			return true, m
		}
		_, slug, _ := workspace.SplitName(r.entry.Name)
		dest := filepath.Join(m.cfg.Graduate, slug)
		m.openDialog(dialogGraduate, "Graduate to a directory",
			[]string{r.entry.Name, "A symlink will be left behind."},
			dest, []string{r.entry.Path}, "")
		return true, m
	}

	return false, m
}

// handleNavKey moves the cursor and scrolls the viewport.
//
// Ctrl-K is genuinely ambiguous: it is both the conventional vi binding for
// "up" and the conventional readline binding for "kill to end of line".
// The resolution here is to give the field what it wants when the caret is
// mid-buffer, and otherwise treat the key as navigation. This is the one
// binding in the program most likely to need revisiting after real use.
func (m Model) handleNavKey(key string) (bool, Model) {
	visible := m.scrollWindow()

	switch key {
	case "up", "ctrl+p":
		m.moveCursor(-1, visible)
		return true, m
	case "down", "ctrl+n", "ctrl+j":
		m.moveCursor(1, visible)
		return true, m
	case "pgup":
		m.moveCursor(-visible, visible)
		return true, m
	case "pgdown":
		m.moveCursor(visible, visible)
		return true, m
	case "ctrl+k":
		pos, length := m.input.Position(), len([]rune(m.input.Value()))
		if pos > 0 && pos < length {
			return false, m // let the field kill to end of line
		}
		m.moveCursor(-1, visible)
		return true, m
	}
	return false, m
}

// handleDialogKey routes keys to the open modal and applies the outcome.
func (m Model) handleDialogKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "ctrl+c":
		// Only say something when backing out had a consequence. A dialog
		// closing is its own feedback; a set of staged deletions quietly
		// disappearing is worth a word.
		if len(m.dialog.targets) > 0 && m.dialog.kind == dialogDelete {
			m.status = "Delete cancelled"
		}
		m.closeDialog()
		return m, nil
	case "enter":
		if m.dialog.error != "" {
			return m, nil // refuse to close on invalid input
		}
		return m.commitDialog(), nil
	}
	return m.dialogUpdate(msg)
}

// commitDialog turns a confirmed dialog into a selection.
func (m Model) commitDialog() Model {
	value := strings.TrimSpace(m.dialog.input.Value())
	kind, targets, oldName := m.dialog.kind, m.dialog.targets, m.dialog.oldName

	m.closeDialog()

	switch kind {
	case dialogDelete:
		m.selection = &script.Selection{Kind: script.KindDelete, Paths: targets}
	case dialogRename:
		m.selection = &script.Selection{
			Kind: script.KindRename,
			Path: filepath.Join(m.cfg.Path, oldName),
			Old:  oldName,
			New:  workspace.SlugName(value),
		}
	case dialogGraduate:
		m.selection = &script.Selection{
			Kind: script.KindGraduate,
			Src:  targets[0],
			Dest: value,
		}
	default:
		return m
	}

	m.quit = true
	return m
}

// commit turns the highlighted row into a selection: either create a new
// directory, delete the staged set, or cd into an existing one.
func (m Model) commit() Model {
	if len(m.marks) > 0 {
		m.openDialog(dialogDelete, "Delete selected directories?",
			m.markSummary(), "", m.marks, "")
		m.marks = nil
		m.refilter(m.source)
		return m
	}

	r, ok := m.current()
	if !ok {
		return m
	}

	if r.isNew {
		m.selection = &script.Selection{Kind: script.KindMkdir, Path: filepath.Join(m.cfg.Path, r.display)}
	} else {
		m.selection = &script.Selection{Kind: script.KindCd, Path: r.entry.Path}
	}

	m.quit = true
	return m
}

// markSummary lists what is staged for deletion, for the confirm dialog.
func (m Model) markSummary() []string {
	out := make([]string, 0, len(m.marks))
	for _, p := range m.marks {
		out = append(out, filepath.Base(p))
	}
	return out
}

// current returns the highlighted row.
func (m Model) current() (row, bool) {
	if m.cursor < 0 || m.cursor >= len(m.rows) {
		return row{}, false
	}
	return m.rows[m.cursor], true
}

// moveCursor shifts the cursor by delta and scrolls it back into view. It
// clamps rather than wrapping, so holding an arrow key at either end does
// nothing instead of surprising you.
func (m *Model) moveCursor(delta, visible int) {
	if len(m.rows) == 0 {
		// Nothing to move through. Leaving the cursor at -1 here used to
		// poison the scroll offset, which outlived the empty list and
		// crashed the renderer on the next keystroke.
		m.cursor, m.offset = 0, 0
		return
	}

	m.cursor += delta
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= len(m.rows) {
		m.cursor = len(m.rows) - 1
	}
	m.scrollIntoView(visible)
}

// scrollIntoView adjusts the viewport offset so the cursor is on screen.
//
// The offset is a slice index, so it is kept non-negative here rather than
// being trusted to callers: a negative offset reaches listView as a negative
// start index and panics on the first row.
func (m *Model) scrollIntoView(visible int) {
	if visible < 1 {
		visible = 1
	}
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+visible {
		m.offset = m.cursor - visible + 1
	}
	if m.offset > 0 && m.offset >= len(m.rows) {
		m.offset = len(m.rows) - 1
	}
	if m.offset < 0 {
		m.offset = 0
	}
}
