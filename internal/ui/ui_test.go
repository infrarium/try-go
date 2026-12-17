package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/infrarium/try-go/internal/config"
	"github.com/infrarium/try-go/internal/script"
	"github.com/infrarium/try-go/internal/workspace"
)

// ref is the fixed instant every test measures against. Nothing in the ui
// package is allowed to call time.Now, so pinning this is what makes the
// golden frames reproducible.
var ref = time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)

// testEntries is a small fixed bucket: a mix of dated and undated names,
// with staggered modification times.
func testEntries() []workspace.Entry {
	day := 24 * time.Hour
	return []workspace.Entry{
		{Name: "2026-10-14-cctv-viewer", Path: "/t/2026-10-14-cctv-viewer", Mod: ref.Add(-5 * day)},
		{Name: "2026-10-11-teral-youtube", Path: "/t/2026-10-11-teral-youtube", Mod: ref.Add(-9 * day)},
		{Name: "2026-09-21-teral-usp", Path: "/t/2026-09-21-teral-usp", Mod: ref.Add(-29 * day)},
		{Name: "no-date-prefix", Path: "/t/no-date-prefix", Mod: ref.Add(-29 * day)},
	}
}

// taken is the set of directory names that already exist in the test
// bucket. Tests mutate it to set up collisions.
type taken map[string]bool

func (t taken) exists(string) bool { return false }

func (t taken) unique(name string) string {
	if !t[name] {
		return name
	}
	for i := 2; ; i++ {
		candidate := name + "-" + itoa(i)
		if !t[candidate] {
			return candidate
		}
	}
}

func itoa(i int) string {
	if i < 10 {
		return string(rune('0' + i))
	}
	return itoa(i/10) + string(rune('0'+i%10))
}

// newTestModel builds a Model with colour disabled and a fixed size, so
// View() output is plain text and stable.
func newTestModel(t *testing.T, query string) (Model, taken) {
	t.Helper()
	cfg := config.Config{Path: "/t", Graduate: "/p", NoColors: true}
	taken := taken{}

	m := New(cfg, Options{
		Query:   query,
		Entries: testEntries(),
		Now:     func() time.Time { return ref },
		Exists:  func(name string) bool { return taken[name] },
		Unique:  taken.unique,
	})
	m = sized(t, m, 80, 24)
	return m, taken
}

func sized(t *testing.T, m Model, w, h int) Model {
	t.Helper()
	next, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return next.(Model)
}

// ctrlTypes maps the control-key names the test suite uses onto bubbletea's
// key types, so the tests can name keys the way a user would.
var ctrlTypes = map[string]tea.KeyType{
	"ctrl+a": tea.KeyCtrlA,
	"ctrl+b": tea.KeyCtrlB,
	"ctrl+c": tea.KeyCtrlC,
	"ctrl+d": tea.KeyCtrlD,
	"ctrl+e": tea.KeyCtrlE,
	"ctrl+f": tea.KeyCtrlF,
	"ctrl+g": tea.KeyCtrlG,
	"ctrl+h": tea.KeyCtrlH,
	"ctrl+j": tea.KeyCtrlJ,
	"ctrl+k": tea.KeyCtrlK,
	"ctrl+n": tea.KeyCtrlN,
	"ctrl+p": tea.KeyCtrlP,
	"ctrl+r": tea.KeyCtrlR,
	"ctrl+u": tea.KeyCtrlU,
	"ctrl+w": tea.KeyCtrlW,
}

// key sends a keystroke by its bubbletea name and returns the updated model.
func key(t *testing.T, m Model, name string) Model {
	t.Helper()

	var msg tea.KeyMsg
	switch {
	case name == "enter":
		msg = tea.KeyMsg{Type: tea.KeyEnter}
	case name == "esc":
		msg = tea.KeyMsg{Type: tea.KeyEscape}
	case name == "up":
		msg = tea.KeyMsg{Type: tea.KeyUp}
	case name == "down":
		msg = tea.KeyMsg{Type: tea.KeyDown}
	case name == "pgup":
		msg = tea.KeyMsg{Type: tea.KeyPgUp}
	case name == "pgdown":
		msg = tea.KeyMsg{Type: tea.KeyPgDown}
	default:
		if ctrl, ok := ctrlTypes[name]; ok {
			msg = tea.KeyMsg{Type: ctrl}
		} else if len([]rune(name)) == 1 {
			msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(name)}
		} else {
			t.Fatalf("key: unsupported key name %q", name)
		}
	}

	next, _ := m.Update(msg)
	return next.(Model)
}

// typeText sends each rune of s as a separate keystroke, which is what a
// terminal actually delivers.
func typeText(t *testing.T, m Model, s string) Model {
	t.Helper()
	for _, r := range s {
		m = key(t, m, string(r))
	}
	return m
}

func mustContain(t *testing.T, got string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(got, w) {
			t.Errorf("rendered frame missing %q\n\n---\n%s\n---", w, got)
		}
	}
}

func mustNotContain(t *testing.T, got string, unwanted ...string) {
	t.Helper()
	for _, w := range unwanted {
		if strings.Contains(got, w) {
			t.Errorf("rendered frame unexpectedly contains %q\n\n---\n%s\n---", w, got)
		}
	}
}

func TestViewShowsEntriesAndHints(t *testing.T) {
	m, _ := newTestModel(t, "")
	frame := m.View()

	mustContain(t, frame,
		"Try Directory Selection",
		"Search:",
		"2026-10-14-cctv-viewer",
		"no-date-prefix",
		"5d ago",
	)
	// An empty query has nothing to name, so the create row stays hidden.
	mustNotContain(t, frame, "Enter: Create")
}

func TestViewOrdersByRecencyThenName(t *testing.T) {
	m, _ := newTestModel(t, "")
	frame := m.View()

	order := []string{
		"2026-10-14-cctv-viewer",
		"2026-10-11-teral-youtube",
		"2026-09-21-teral-usp",
		"no-date-prefix",
	}
	at := make([]int, len(order))
	for i, name := range order {
		at[i] = strings.Index(frame, name)
		if at[i] < 0 {
			t.Fatalf("%s missing from frame", name)
		}
	}
	for i := 1; i < len(at); i++ {
		if at[i] < at[i-1] {
			t.Fatalf("%s appears before %s", order[i], order[i-1])
		}
	}
}

func TestFilteringNarrowsTheList(t *testing.T) {
	m, _ := newTestModel(t, "")
	m = typeText(t, m, "usp")
	frame := m.View()

	mustContain(t, frame, "2026-09-21-teral-usp")
	mustNotContain(t, frame, "cctv-viewer")
}

func TestNavigationMovesAndClamps(t *testing.T) {
	m, _ := newTestModel(t, "")
	if m.cursor != 0 {
		t.Fatalf("initial cursor = %d, want 0", m.cursor)
	}

	// Up at the top must not wrap.
	m = key(t, m, "up")
	if m.cursor != 0 {
		t.Fatalf("cursor after up-at-top = %d, want 0", m.cursor)
	}

	m = key(t, m, "down")
	if m.cursor != 1 {
		t.Fatalf("cursor after down = %d, want 1", m.cursor)
	}

	// Far past the end must clamp to the last row.
	for i := 0; i < 50; i++ {
		m = key(t, m, "down")
	}
	if m.cursor != len(m.rows)-1 {
		t.Fatalf("cursor after 50 downs = %d, want %d", m.cursor, len(m.rows)-1)
	}
}

func TestEnterSelectsExistingDirectory(t *testing.T) {
	m, _ := newTestModel(t, "")
	m = typeText(t, m, "cctv")
	m = key(t, m, "enter")

	sel := m.Selection()
	if sel == nil {
		t.Fatal("expected a selection")
	}
	if sel.Kind != script.KindCd {
		t.Fatalf("kind = %v, want KindCd", sel.Kind)
	}
	if sel.Path != "/t/2026-10-14-cctv-viewer" {
		t.Fatalf("path = %q", sel.Path)
	}
	if !m.Quitting() {
		t.Fatal("model should be quitting after a selection")
	}
}

func TestEscapeCancels(t *testing.T) {
	m, _ := newTestModel(t, "")
	m = key(t, m, "esc")

	if !m.Quitting() {
		t.Fatal("escape should quit")
	}
	if sel := m.Selection(); sel == nil || sel.Kind != script.KindNone {
		t.Fatalf("escape should produce a KindNone selection, got %+v", sel)
	}
}

func TestNewRowAppearsForNovelInput(t *testing.T) {
	m, _ := newTestModel(t, "")
	mustNotContain(t, m.View(), "Enter: Create")

	m = typeText(t, m, "novelty")
	mustContain(t, m.View(), "✨", "2026-10-20-novelty", "Enter: Create")
}

func TestNewRowIsSuppressedForDegenerateInput(t *testing.T) {
	m, _ := newTestModel(t, "")
	m = typeText(t, m, "!!! ")
	mustNotContain(t, m.View(), "Enter: Create")
}

func TestNewRowShowsCollisionSuffix(t *testing.T) {
	cfg := config.Config{Path: "/t", Graduate: "/p", NoColors: true}
	taken := taken{"2026-10-20-novelty": true, "2026-10-20-novelty-2": true}

	m := New(cfg, Options{
		Entries: testEntries(),
		Now:     func() time.Time { return ref },
		Exists:  func(n string) bool { return taken[n] },
		Unique:  taken.unique,
	})
	m = sized(t, m, 80, 24)
	m = typeText(t, m, "novelty")

	mustContain(t, m.View(), "2026-10-20-novelty-3")
}

func TestEnterOnNewRowCreatesDatedDirectory(t *testing.T) {
	m, _ := newTestModel(t, "")
	m = typeText(t, m, "My Cool  Thing!")
	m = key(t, m, "enter")

	sel := m.Selection()
	if sel == nil || sel.Kind != script.KindMkdir {
		t.Fatalf("expected a mkdir selection, got %+v", sel)
	}
	if sel.Path != "/t/2026-10-20-my-cool-thing" {
		t.Fatalf("path = %q", sel.Path)
	}
}

func TestNewRowIgnoresDestructiveKeys(t *testing.T) {
	m, _ := newTestModel(t, "")
	m = typeText(t, m, "novelty")
	m = key(t, m, "down") // move onto the create row
	if r, ok := m.current(); !ok || !r.isNew {
		t.Fatal("expected the cursor to land on the create row")
	}

	for _, k := range []string{"ctrl+d", "ctrl+r", "ctrl+g"} {
		m = key(t, m, k)
		if m.dialogOpen() {
			t.Fatalf("%s opened a dialog from the create row", k)
		}
		if len(m.marks) != 0 {
			t.Fatalf("%s marked a row from the create row", k)
		}
	}
}

// TestCreateRowSitsUnderLastMatch pins the create row to the list it belongs
// to. It follows the last rendered directory row, separated by exactly one
// blank line, rather than being pinned to the last slot of the region: on a
// mostly-empty screen a bottom-pinned create row drifted away from the
// entries it qualifies. When the query matches nothing at all, the create
// row is the first line of the region.
func TestCreateRowSitsUnderLastMatch(t *testing.T) {
	// listFirstLine is where the list region begins in a finished frame:
	// title(0), rule(1), search(2), rule(3), region, closing rule, footer.
	const listFirstLine = 4

	// listRegion returns the lines between the header and the closing rule.
	listRegion := func(t *testing.T, m Model) []string {
		t.Helper()
		lines := frameLines(m.View())
		rule := lastRuleIndex(t, lines)
		if rule <= listFirstLine {
			t.Fatalf("could not find the list region; frame:\n%s", strings.Join(lines, "\n"))
		}
		return lines[listFirstLine:rule]
	}

	// createIndex finds the create row inside the list region.
	createIndex := func(t *testing.T, region []string) int {
		t.Helper()
		for i, line := range region {
			if strings.Contains(line, "Create:") {
				return i
			}
		}
		t.Fatalf("no create row in the list region:\n%s", strings.Join(region, "\n"))
		return -1
	}

	// matched has at least one fuzzy match, unmatched has none.
	matched, _ := newTestModel(t, "usp")
	matched = sized(t, matched, 80, 24)
	unmatched, _ := newTestModel(t, "novelty")
	unmatched = sized(t, unmatched, 80, 24)

	// The create row follows the list it belongs to: one blank separator
	// line, then the create row itself.
	t.Run("AdjacencyAndSeparator", func(t *testing.T) {
		region := listRegion(t, matched)
		at := createIndex(t, region)

		if at < 2 {
			t.Fatalf("expected a directory row and a separator above the create row; create row at region index %d", at)
		}
		if got := region[at-1]; strings.TrimSpace(got) != "" {
			t.Errorf("expected exactly one blank separator line above the create row; line %d is %q", at-1, got)
		}
		last := region[at-2]
		if strings.TrimSpace(last) == "" {
			t.Errorf("expected a directory row above the separator; line %d is %q", at-2, last)
		}
		if !strings.Contains(last, "2026-09-21-teral-usp") {
			t.Errorf("expected the matched directory above the separator; line %d is %q", at-2, last)
		}
	})

	// A short list on a tall terminal leaves the create row in the middle of
	// the region, with blank padding below it.
	t.Run("NotBottomPinned", func(t *testing.T) {
		region := listRegion(t, matched)
		at := createIndex(t, region)

		if at == len(region)-1 {
			t.Errorf("create row is stuck to the last slot of the region; region:\n%s", strings.Join(region, "\n"))
		}
		if got := region[len(region)-1]; strings.TrimSpace(got) != "" {
			t.Errorf("expected blank padding after the create row; last region line is %q", got)
		}
	})

	// Nothing matched, so there is no list for the create row to follow: it
	// is the first line of the region, with nothing above it.
	t.Run("NoLeadingRows", func(t *testing.T) {
		if len(unmatched.rows) != 1 || !unmatched.rows[0].isNew {
			t.Fatalf("expected the query to match no entries at all, got %d rows", len(unmatched.rows))
		}
		region := listRegion(t, unmatched)
		at := createIndex(t, region)
		if at != 0 {
			t.Errorf("expected the create row to be the first line of the list region; it is at region index %d", at)
		}
	})

	// The create row labels itself on the left and keeps its hint on the
	// right.
	t.Run("LabelAndHint", func(t *testing.T) {
		region := listRegion(t, matched)
		create := region[createIndex(t, region)]

		mustContain(t, create, "Create:", "2026-10-20-usp", "Enter: Create")
	})
}

// TestMatchedDirsVisibleAtShortHeights guards the slot budget of the list
// region on a short terminal.
//
// The budget once went to zero at a height of eight: every matched
// directory dropped off the screen while the navigation window still
// counted them, so the cursor moved over rows nobody could see. The frame
// tests could not catch that, because they only count lines, and the frame
// was still exactly as tall as the screen.
//
// So this asserts content. Every height that can hold a match must show
// the match, must show the create row the layout promises, and must not
// spill past the bottom of the screen.
func TestMatchedDirsVisibleAtShortHeights(t *testing.T) {
	// listFirstLine is where the list region begins in a finished frame:
	// title(0), rule(1), search(2), rule(3), region, closing rule, footer.
	const listFirstLine = 4

	for _, h := range []int{24, 12, 9, 8} {
		t.Run(fmt.Sprintf("height-%d", h), func(t *testing.T) {
			m, _ := newTestModel(t, "usp")
			m = sized(t, m, 80, h)

			lines := frameLines(m.View())
			rule := lastRuleIndex(t, lines)
			if rule <= listFirstLine {
				t.Fatalf("could not find the list region; frame:\n%s", strings.Join(lines, "\n"))
			}
			region := lines[listFirstLine:rule]

			// The region owns exactly the lines the screen has left for
			// it. A longer region pushes the create row off the bottom.
			visible := h - chromeLines
			if len(region) != visible {
				t.Errorf("list region is %d lines, want the %d lines the screen has; region:\n%s",
					len(region), visible, strings.Join(region, "\n"))
			}

			// Walk the region once, noting where the create row landed and
			// how many directory rows made it onto the screen.
			createAt := -1
			dirs := 0
			for i, line := range region {
				switch {
				case strings.Contains(line, "Create:"):
					createAt = i
				case strings.TrimSpace(line) != "":
					dirs++
				}
			}

			// The match the user typed has to be on screen. A list that
			// shows nothing but the create row is a broken list.
			if dirs == 0 {
				t.Errorf("no matched directory is rendered; region:\n%s", strings.Join(region, "\n"))
			}

			// The create row belongs to the list it qualifies, so it has to
			// be on screen as well, not pushed past the bottom edge.
			switch {
			case createAt < 0:
				t.Errorf("the create row is not rendered; region:\n%s", strings.Join(region, "\n"))
			case createAt >= visible:
				t.Errorf("the create row is rendered at region line %d, past the %d lines the screen has; region:\n%s",
					createAt, visible, strings.Join(region, "\n"))
			}

			// The cursor must point at a row that is actually on screen.
			sel, ok := m.current()
			if !ok {
				t.Fatalf("no row is selected")
			}
			switch {
			case sel.isNew:
				if createAt < 0 {
					t.Errorf("the cursor is on the create row, but the create row is not rendered")
				}
			default:
				rendered := false
				for _, line := range region {
					if strings.Contains(line, "Create:") {
						continue
					}
					if strings.Contains(line, sel.entry.Name) {
						rendered = true
						break
					}
				}
				if !rendered {
					t.Errorf("the cursor is on %q, but that row is not rendered; region:\n%s",
						sel.entry.Name, strings.Join(region, "\n"))
				}
			}
		})
	}
}

// lastRuleIndex finds the closing horizontal rule, which is the last line
// made up entirely of box-drawing dashes.
func lastRuleIndex(t *testing.T, lines []string) int {
	t.Helper()
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.Trim(lines[i], "─ ") == "" && strings.Contains(lines[i], "─") {
			return i
		}
	}
	t.Fatalf("no rule found in frame:\n%s", strings.Join(lines, "\n"))
	return -1
}

func TestDeleteMarkThenConfirm(t *testing.T) {
	m, _ := newTestModel(t, "")
	m = key(t, m, "ctrl+d")

	if len(m.marks) != 1 {
		t.Fatalf("marks = %v, want one entry", m.marks)
	}
	if !strings.Contains(m.View(), "DELETE MODE") {
		t.Fatal("footer should switch to delete mode")
	}

	m = key(t, m, "enter")
	if !m.dialogOpen() {
		t.Fatal("enter on a marked row should open the confirm dialog")
	}
	mustContain(t, m.View(), "Type YES", "Type YES exactly to confirm")

	// Anything other than YES refuses to close.
	m = typeText(t, m, "yes")
	m = key(t, m, "enter")
	if !m.dialogOpen() {
		t.Fatal("lowercase yes should not confirm")
	}

	m.dialog.input.SetValue("")
	m = typeText(t, m, "YES")
	m = key(t, m, "enter")
	if m.dialogOpen() {
		t.Fatal("dialog should close after YES")
	}
	sel := m.Selection()
	if sel == nil || sel.Kind != script.KindDelete || len(sel.Paths) != 1 {
		t.Fatalf("selection = %+v, want a single-path delete", sel)
	}
}

func TestDeleteEscapeClearsMarks(t *testing.T) {
	m, _ := newTestModel(t, "")
	m = key(t, m, "ctrl+d")
	m = key(t, m, "ctrl+d") // toggle off
	if len(m.marks) != 0 {
		t.Fatalf("marks = %v, want none after toggling off", m.marks)
	}
}

// TestRowIconChangesForLink checks that an entry which has graduated — a
// symlink — is marked with the link icon, while an ordinary directory keeps
// the folder icon.
func TestRowIconChangesForLink(t *testing.T) {
	cfg := config.Config{Path: "/t", Graduate: "/p", NoColors: true}

	m := New(cfg, Options{
		Entries: []workspace.Entry{
			{Name: "a", Path: "/t/a", Mod: time.Now()},
			{Name: "b", Path: "/t/b", Mod: time.Now(), Link: true},
		},
		Now:    func() time.Time { return ref },
		Exists: func(string) bool { return false },
		Unique: func(s string) string { return s },
	})
	m = sized(t, m, 80, 24)

	frame := m.View()

	// The title carries its own folder icon ("📁  Try Directory Selection"),
	// so the title line is dropped before counting: only the row markers
	// are counted, which leaves exactly one 📁 (entry "a") and one 🔗
	// (entry "b").
	var body string
	for _, line := range frameLines(frame) {
		if strings.Contains(line, "Try Directory Selection") {
			continue
		}
		body += line + "\n"
	}

	if n := strings.Count(body, "🔗"); n != 1 {
		t.Errorf("link icon count = %d, want 1\n\n---\n%s\n---", n, frame)
	}
	if n := strings.Count(body, "📁"); n != 1 {
		t.Errorf("folder icon count = %d, want 1\n\n---\n%s\n---", n, frame)
	}

	// Each marker leads its own entry.
	mustContain(t, body, "🔗 b", "📁 a")
}

func TestRenameDialogPrefillsSlug(t *testing.T) {
	m, _ := newTestModel(t, "")
	m = key(t, m, "ctrl+r")

	if !m.dialogOpen() {
		t.Fatal("ctrl+r should open the rename dialog")
	}
	frame := m.View()
	mustContain(t, frame, "Rename directory", "New name:", "2026-10-14-cctv-viewer")

	if got := m.dialog.input.Value(); got != "cctv-viewer" {
		t.Fatalf("prefilled = %q, want %q", got, "cctv-viewer")
	}
}

func TestRenameDialogValidation(t *testing.T) {
	m, taken := newTestModel(t, "")
	m = key(t, m, "ctrl+r")

	m.dialog.input.SetValue("")
	m.dialog.error = m.validate()
	if !strings.Contains(m.dialog.error, "empty") {
		t.Fatalf("empty name error = %q", m.dialog.error)
	}

	// Rename sanitizes with workspace.SlugName, using the same slug rules
	// as the create row, so a character the sanitizer drops is not itself
	// an error: "a/b" becomes "ab", a perfectly valid name.
	m.dialog.input.SetValue("a/b")
	m.dialog.error = m.validate()
	if m.dialog.error != "" {
		t.Fatalf("slash name error = %q, want none", m.dialog.error)
	}

	// ".." would be concatenated onto the source's directory prefix by
	// the emitted `mv`, moving the entry out of the bucket. The sanitizer
	// strips every "." so the traversal segment leaves nothing behind,
	// which the empty-slug rule refuses -- as it does for a bare ".".
	m.dialog.input.SetValue("..")
	m.dialog.error = m.validate()
	if m.dialog.error != "Name must contain letters or digits" {
		t.Fatalf("traversal error = %q", m.dialog.error)
	}

	m.dialog.input.SetValue(".")
	m.dialog.error = m.validate()
	if m.dialog.error != "Name must contain letters or digits" {
		t.Fatalf("dot error = %q", m.dialog.error)
	}

	m.dialog.input.SetValue("fine")
	m.dialog.error = m.validate()
	if m.dialog.error != "" {
		t.Fatalf("valid name still errors: %q", m.dialog.error)
	}

	// A single "-" in the middle of a name is harmless: cfg.Path is
	// absolute, so the emitted operand never starts with "-".
	m.dialog.input.SetValue("my-project")
	m.dialog.error = m.validate()
	if m.dialog.error != "" {
		t.Fatalf("dashed name still errors: %q", m.dialog.error)
	}

	// A name that already exists in the bucket is refused. The predicate
	// reports anything occupying the name -- a file, a symlink or a
	// dangling symlink -- so the message must not claim "directory".
	taken["taken"] = true
	m.dialog.input.SetValue("taken")
	m.dialog.error = m.validate()
	if m.dialog.error != "Something already exists at taken" {
		t.Fatalf("duplicate name error = %q", m.dialog.error)
	}
}

func TestRenameCommit(t *testing.T) {
	m, _ := newTestModel(t, "")
	m = key(t, m, "ctrl+r")
	m.dialog.input.SetValue("renamed")
	m.dialog.error = m.validate()
	m = key(t, m, "enter")

	sel := m.Selection()
	if sel == nil || sel.Kind != script.KindRename {
		t.Fatalf("selection = %+v", sel)
	}
	if sel.Old != "2026-10-14-cctv-viewer" || sel.New != "renamed" {
		t.Fatalf("rename = %q -> %q", sel.Old, sel.New)
	}
}

func TestGraduateDialogPrefillsTarget(t *testing.T) {
	m, _ := newTestModel(t, "")
	m = key(t, m, "ctrl+g")

	if !m.dialogOpen() {
		t.Fatal("ctrl+g should open the graduate dialog")
	}
	if got := m.dialog.input.Value(); got != "/p/cctv-viewer" {
		t.Fatalf("prefilled destination = %q, want %q", got, "/p/cctv-viewer")
	}
	mustContain(t, m.View(), "Graduate to a directory", "Destination:")
}

// graduateModel builds a model with two rows: an ordinary directory and a
// symlink, which is what an entry that has already graduated looks like.
func graduateModel(t *testing.T) Model {
	t.Helper()
	day := 24 * time.Hour
	cfg := config.Config{Path: "/t", Graduate: "/p", NoColors: true}

	m := New(cfg, Options{
		Entries: []workspace.Entry{
			{Name: "2026-10-14-cctv-viewer", Path: "/t/2026-10-14-cctv-viewer", Mod: ref.Add(-5 * day)},
			{Name: "2026-09-21-teral-usp", Path: "/t/2026-09-21-teral-usp", Mod: ref.Add(-29 * day), Link: true},
		},
		Now:    func() time.Time { return ref },
		Exists: func(string) bool { return false },
		Unique: func(s string) string { return s },
	})
	return sized(t, m, 80, 24)
}

// TestGraduateRefusesSymlinkRow covers graduating an entry that has already
// graduated. Such a row is a symlink to the real directory, so "graduating" it
// would move the link and re-point it, leaving a chain of links behind
// instead of moving the directory.
func TestGraduateRefusesSymlinkRow(t *testing.T) {
	m := graduateModel(t)

	m = key(t, m, "down")
	r, ok := m.current()
	if !ok || !r.entry.Link {
		t.Fatal("the cursor should be on the symlink row")
	}

	m = key(t, m, "ctrl+g")

	if m.dialogOpen() {
		t.Fatal("ctrl+g on a symlink row should not open the graduate dialog")
	}
	if m.status == "" {
		t.Error("ctrl+g on a symlink row should say why it refused")
	}
	if !strings.Contains(m.status, "already graduated") {
		t.Errorf("status = %q, want it to say the entry is already graduated", m.status)
	}
	if m.selection != nil {
		t.Errorf("ctrl+g on a symlink row should select nothing, got %+v", m.selection)
	}

	// The message is transient: the next ordinary keystroke dismisses it.
	m = key(t, m, "down")
	if m.status != "" {
		t.Errorf("status should be cleared by the next keystroke, got %q", m.status)
	}
}

// TestGraduateOpensForOrdinaryRow is the converse of the refusal above: the
// guard must not be any broader than the symlink case.
func TestGraduateOpensForOrdinaryRow(t *testing.T) {
	m := graduateModel(t)

	r, ok := m.current()
	if !ok || r.entry.Link {
		t.Fatal("the first row should be an ordinary directory")
	}

	m = key(t, m, "ctrl+g")

	if !m.dialogOpen() {
		t.Fatal("ctrl+g on an ordinary row should open the graduate dialog")
	}
	if got := m.dialog.input.Value(); got != "/p/cctv-viewer" {
		t.Fatalf("prefilled destination = %q, want %q", got, "/p/cctv-viewer")
	}
}

func TestGraduateDialogValidation(t *testing.T) {
	// The graduate source sits inside the bucket, exactly as the real
	// ctrl+g path produces it. The source-match rule therefore has to be
	// checked before the inside-bucket rule, or its message is never
	// shown.
	cfg := config.Config{Path: "/t", Graduate: "/p", NoColors: true}
	m := New(cfg, Options{
		Entries: []workspace.Entry{
			{Name: "src", Path: "/t/src", Mod: ref},
		},
		Now:      func() time.Time { return ref },
		Exists:   func(string) bool { return false },
		Unique:   func(s string) string { return s },
		ExistsAt: func(p string) bool { return p == "/already/taken" },
	})
	m = sized(t, m, 80, 24)
	m = key(t, m, "ctrl+g")

	if !m.dialogOpen() {
		t.Fatal("ctrl+g should open the graduate dialog")
	}

	m.dialog.input.SetValue("")
	m.dialog.error = m.validate()
	if m.dialog.error != "Destination cannot be empty" {
		t.Fatalf("empty destination error = %q", m.dialog.error)
	}

	m.dialog.input.SetValue("foo/bar")
	m.dialog.error = m.validate()
	if m.dialog.error != "Destination must be an absolute path" {
		t.Fatalf("relative destination error = %q", m.dialog.error)
	}

	// A path inside the bucket that is not the source is still refused,
	// just with the general message.
	m.dialog.input.SetValue("/t/nested")
	m.dialog.error = m.validate()
	if m.dialog.error != "Destination must not be inside /t" {
		t.Fatalf("inside-bucket destination error = %q", m.dialog.error)
	}

	m.dialog.input.SetValue(m.dialog.targets[0])
	m.dialog.error = m.validate()
	if m.dialog.error != "Destination matches the source" {
		t.Fatalf("source destination error = %q", m.dialog.error)
	}

	m.dialog.input.SetValue("/already/taken")
	m.dialog.error = m.validate()
	if m.dialog.error != "Something already exists at /already/taken" {
		t.Fatalf("taken destination error = %q", m.dialog.error)
	}

	m.dialog.input.SetValue("/p/graduated")
	m.dialog.error = m.validate()
	if m.dialog.error != "" {
		t.Fatalf("valid destination still errors: %q", m.dialog.error)
	}
}

// TestGraduateDestinationInsideRootBucket covers the bucket of "/", where a
// plain string-prefix test would compare against "//" and never match.
func TestGraduateDestinationInsideRootBucket(t *testing.T) {
	cfg := config.Config{Path: "/", Graduate: "/p", NoColors: true}
	m := New(cfg, Options{
		Entries: []workspace.Entry{
			{Name: "src", Path: "/src", Mod: ref},
		},
		Now:      func() time.Time { return ref },
		Exists:   func(string) bool { return false },
		Unique:   func(s string) string { return s },
		ExistsAt: func(string) bool { return false },
	})
	m = sized(t, m, 80, 24)
	m = key(t, m, "ctrl+g")

	if !m.dialogOpen() {
		t.Fatal("ctrl+g should open the graduate dialog")
	}

	m.dialog.input.SetValue("/elsewhere")
	m.dialog.error = m.validate()
	if m.dialog.error != "Destination must not be inside /" {
		t.Fatalf("root-bucket destination error = %q", m.dialog.error)
	}

	// The source still wins over the general message.
	m.dialog.input.SetValue(m.dialog.targets[0])
	m.dialog.error = m.validate()
	if m.dialog.error != "Destination matches the source" {
		t.Fatalf("root-bucket source destination error = %q", m.dialog.error)
	}
}

func TestDialogEscapeLeavesList(t *testing.T) {
	m, _ := newTestModel(t, "")
	m = key(t, m, "ctrl+r")
	m = key(t, m, "esc")

	if m.dialogOpen() {
		t.Fatal("escape should close the dialog")
	}
	if m.Selection() != nil {
		t.Fatal("escape from a dialog should not produce a selection")
	}
	mustContain(t, m.View(), "Try Directory Selection")
}

func TestCtrlKIsNavigationWhenCaretIsAtAnEdge(t *testing.T) {
	m, _ := newTestModel(t, "")
	m = key(t, m, "down")
	m = key(t, m, "ctrl+k") // caret at end, so this navigates
	if m.cursor != 0 {
		t.Fatalf("ctrl+k should have moved up, cursor = %d", m.cursor)
	}
}

func TestCtrlKKillsToEndOfLineWhenCaretIsMidBuffer(t *testing.T) {
	m, _ := newTestModel(t, "")
	m = typeText(t, m, "abcdef")
	m.input.SetCursor(2)

	before := m.input.Value()
	m = key(t, m, "ctrl+k")

	if m.input.Value() == before {
		t.Fatal("ctrl+k should have killed to end of line")
	}
	if got := m.input.Value(); got != "ab" {
		t.Fatalf("value = %q, want %q", got, "ab")
	}
}

func TestShortTerminalStillRenders(t *testing.T) {
	m, _ := newTestModel(t, "")
	m = sized(t, m, 20, 6)

	frame := m.View()
	if frame == "" {
		t.Fatal("frame should not be empty even at a tiny size")
	}
}

// TestNoColorsEmitsNoColourSequences pins the promise that --no-colors and
// NO_COLOR remove colour. It deliberately does not assert the absence of
// every escape: the caret stays reverse-video even here, because a caret you
// cannot see is a broken text field.
func TestNoColorsEmitsNoColourSequences(t *testing.T) {
	m, _ := newTestModel(t, "")
	for _, seq := range colourSequences(m.View()) {
		t.Errorf("colourless frame contains colour sequence %q", seq)
	}
}

func TestDialogEscapeIsSilentUnlessWorkWasDiscarded(t *testing.T) {
	// Backing out of a rename dialog needs no message: the dialog closing is
	// the feedback.
	m, _ := newTestModel(t, "")
	m = key(t, m, "ctrl+r")
	m = key(t, m, "esc")
	if m.status != "" {
		t.Errorf("rename cancel should be silent, got status %q", m.status)
	}

	// Backing out of a delete confirmation does, because staged deletions
	// vanish without trace.
	m, _ = newTestModel(t, "")
	m = key(t, m, "ctrl+d")
	m = key(t, m, "enter") // opens the confirm dialog
	m = key(t, m, "esc")
	if m.status != "Delete cancelled" {
		t.Errorf("delete cancel status = %q, want %q", m.status, "Delete cancelled")
	}
}

func TestEmptyBucketExplainsItself(t *testing.T) {
	empty := New(config.Config{Path: "/t", NoColors: true}, Options{
		Now: func() time.Time { return ref },
	})
	empty = sized(t, empty, 80, 24)
	mustContain(t, empty.View(), "no directories yet")

	// The populated fixture, for contrast: no note when there are entries.
	m, _ := newTestModel(t, "")
	mustNotContain(t, m.View(), "no directories yet")

	// A query that slugifies to nothing filters everything out without
	// offering a create row, which is a different situation.
	m = typeText(t, m, "!!!")
	mustContain(t, m.View(), "nothing matches that")
}

// TestEmptyListNavigationIsSafe covers the crash that pressing a navigation
// key on an empty bucket caused. Clamping to len(rows)-1 yields -1 when the
// list is empty, and that negative value survived a refilter into the scroll
// offset, which then indexed the row list from the end.
func TestEmptyListNavigationIsSafe(t *testing.T) {
	sequences := [][]string{
		{"down", "a"},
		{"up", "z"},
		{"down", "down", "b"},
		{"pgdown", "x"},
		{"ctrl+n", "q"},
		{"pgup", "w"},
		{"down", "ctrl+j", "enter"},
	}

	for _, seq := range sequences {
		t.Run(strings.Join(seq, "_"), func(t *testing.T) {
			empty := New(config.Config{Path: "/t", NoColors: true}, Options{
				Now: func() time.Time { return ref },
			})
			m := sized(t, empty, 80, 24)

			for _, k := range seq {
				m = key(t, m, k)
				if m.cursor < 0 || m.offset < 0 {
					t.Fatalf("after %q: cursor=%d offset=%d, want both non-negative",
						k, m.cursor, m.offset)
				}
				// Rendering is where the crash actually happened.
				_ = m.View()
			}
		})
	}
}

// TestNavigationOnAPopulatedListThenEmptied covers the same clamp going the
// other way: a list that shrinks to nothing under the cursor.
func TestNavigationOnAPopulatedListThenEmptied(t *testing.T) {
	m, _ := newTestModel(t, "")

	for i := 0; i < len(m.rows); i++ {
		m = key(t, m, "down")
	}
	if m.cursor != len(m.rows)-1 {
		t.Fatalf("cursor = %d, want %d", m.cursor, len(m.rows)-1)
	}

	// Filter down to nothing by typing something that matches no entry and
	// slugifies away, so no create row appears either.
	m = typeText(t, m, "!!!")
	if len(m.rows) != 0 {
		t.Fatalf("rows = %d, want 0", len(m.rows))
	}

	m = key(t, m, "down")
	_ = m.View()

	if m.cursor < 0 || m.offset < 0 {
		t.Fatalf("cursor=%d offset=%d, want both non-negative", m.cursor, m.offset)
	}
}
