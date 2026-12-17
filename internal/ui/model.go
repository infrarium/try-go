package ui

import (
	"sort"
	"time"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/infrarium/try-go/internal/config"
	"github.com/infrarium/try-go/internal/fuzzy"
	"github.com/infrarium/try-go/internal/script"
	"github.com/infrarium/try-go/internal/workspace"
)

// row is one line in the list. A row is either a real directory or the
// synthetic "create this" row, distinguished by isNew.
type row struct {
	entry workspace.Entry
	score float64

	// positions indexes into the runes of entry.Name, marking which runes
	// the search query matched so they can be highlighted.
	positions []int

	// isNew marks the synthetic create row.
	isNew bool

	// display overrides entry.Name for the create row, which shows the
	// resolved, collision-free name it would actually create.
	display string

	// marked is set while this row is queued for deletion.
	marked bool
}

// Options configures a Model. Everything that would otherwise reach out to
// the filesystem or the clock is injected here, so a Model constructed in a
// test behaves identically every run.
type Options struct {
	// Query pre-fills the search field.
	Query string

	// Entries is the bucket listing. When nil, Run fills it in from disk.
	Entries []workspace.Entry

	// Now supplies the current time for scoring and relative timestamps.
	Now func() time.Time

	// Exists reports whether a directory name is already taken in the
	// bucket. Used to resolve the create row's collision suffix.
	Exists func(name string) bool

	// ExistsAt reports whether an absolute path already exists, whatever
	// it is. The graduate destination is an absolute path outside the
	// bucket, which Exists cannot express.
	ExistsAt func(path string) bool

	// Resolve expands symlinks in a path and returns the resolved form,
	// leaving components that do not exist yet in place. The graduate
	// check needs it because a destination whose parent links into the
	// bucket is lexically outside it but physically inside: only resolved
	// paths answer the question the rule is actually asking.
	Resolve func(path string) string

	// Unique appends the lowest free numeric suffix to name.
	Unique func(name string) string
}

// Model is the selector. Update and View are pure: they read nothing from
// the process, the clock, or the filesystem except through the functions
// injected in Options.
type Model struct {
	cfg    config.Config
	styles Styles

	input textinput.Model

	// rows is the filtered, scored, ordered view of the bucket.
	rows   []row
	cursor int
	offset int

	// source is the unfiltered bucket listing. Refiltering always starts
	// from this, so repeated edits to the query never compound.
	source []workspace.Entry

	// marks is the set of paths staged for deletion.
	marks []string

	width  int
	height int

	now       func() time.Time
	exists    func(string) bool
	existsAt  func(string) bool
	resolve   func(string) string
	unique    func(string) string
	newPrefix string

	dialog dialogModel

	// selection is the outcome. It is nil until the user commits to
	// something, at which point Run returns it.
	selection *script.Selection

	// status is a transient message shown in place of the footer hints.
	status string
	quit   bool
}

// newField builds a search/dialog text field that honours the no-colours
// contract.
//
// bubbles ships a hardcoded 256-colour grey for its placeholder and
// suggestions, which would silently override the user's terminal palette.
// Both are replaced with dim, which says the same thing using an attribute
// every terminal renders consistently.
func newField() textinput.Model {
	ti := textinput.New()
	ti.Prompt = ""
	ti.CharLimit = 200
	ti.Width = 60

	faint := lipgloss.NewStyle().Faint(true)
	ti.PlaceholderStyle = faint
	ti.CompletionStyle = faint

	// A blinking cursor would make rendered output depend on wall-clock
	// timing, which would make golden frames unreproducible.
	ti.Cursor.SetMode(cursor.CursorStatic)
	ti.Focus()
	return ti
}

// New builds a Model ready to run.
func New(cfg config.Config, opts Options) Model {
	now := opts.Now
	if now == nil {
		now = time.Now
	}

	ti := newField()
	if opts.Query != "" {
		ti.SetValue(opts.Query)
		ti.CursorEnd()
	}

	exists := opts.Exists
	if exists == nil {
		exists = func(string) bool { return false }
	}
	existsAt := opts.ExistsAt
	if existsAt == nil {
		existsAt = func(string) bool { return false }
	}
	resolve := opts.Resolve
	if resolve == nil {
		// Identity keeps a Model built without the seam pure: it compares
		// paths as typed and never touches the filesystem.
		resolve = func(s string) string { return s }
	}
	unique := opts.Unique
	if unique == nil {
		unique = func(s string) string { return s }
	}

	m := Model{
		cfg:       cfg,
		styles:    NewStyles(cfg.NoColors),
		input:     ti,
		now:       now,
		exists:    exists,
		existsAt:  existsAt,
		resolve:   resolve,
		unique:    unique,
		newPrefix: workspace.DatePrefix(now()),
		width:     80,
		height:    24,
	}
	m.source = opts.Entries
	m.refilter(opts.Entries)
	return m
}

// Init satisfies tea.Model. The selector needs no startup command: all state
// is already populated by New.
func (m Model) Init() tea.Cmd { return nil }

// Selection returns the outcome, or nil if the user cancelled.
func (m Model) Selection() *script.Selection { return m.selection }

// Quitting reports whether the program should exit.
func (m Model) Quitting() bool { return m.quit }

// refilter recomputes the visible rows from the current query. It is the
// single place where the bucket listing is turned into something displayable,
// and it is called whenever the query changes.
func (m *Model) refilter(entries []workspace.Entry) {
	query := m.input.Value()
	now := m.now()

	kept := make([]row, 0, len(entries))
	for _, e := range entries {
		res, ok := fuzzy.Score(query, e.Name, e.Mod, now)
		if !ok {
			continue
		}
		kept = append(kept, row{entry: e, score: res.Score, positions: res.Positions})
	}

	sort.SliceStable(kept, func(i, j int) bool {
		if kept[i].score != kept[j].score {
			return kept[i].score > kept[j].score
		}
		if !kept[i].entry.Mod.Equal(kept[j].entry.Mod) {
			return kept[i].entry.Mod.After(kept[j].entry.Mod)
		}
		return kept[i].entry.Name < kept[j].entry.Name
	})

	for i := range kept {
		kept[i].marked = m.isMarked(kept[i].entry.Path)
	}

	m.rows = append(kept, m.createRow()...)
	m.clampCursor()
}

// createRow builds the synthetic "create a new directory" row, or reports
// nil when it should not be shown.
//
// The row appears whenever the query slugifies to something non-empty. It is
// never suppressed because the target is taken: on collision the row shows
// the suffixed name it would actually create, so the user sees the outcome
// before committing rather than discovering it afterwards. A query that
// matches an existing directory is a perfectly good reason to create another
// one, so the row stays.
func (m *Model) createRow() []row {
	raw := m.input.Value()
	if raw == "" {
		return nil
	}

	slug := workspace.Slugify(raw)
	if slug == "" {
		return nil
	}

	name := workspace.DateName(m.newPrefix, slug)
	if name == "" {
		return nil
	}

	return []row{{
		isNew:   true,
		display: m.unique(name),
	}}
}

// isMarked reports whether a path is staged for deletion.
func (m *Model) isMarked(path string) bool {
	for _, p := range m.marks {
		if p == path {
			return true
		}
	}
	return false
}

// toggleMark stages or unstages a path, returning the new marked state.
func (m *Model) toggleMark(path string) bool {
	for i, p := range m.marks {
		if p == path {
			m.marks = append(m.marks[:i], m.marks[i+1:]...)
			return false
		}
	}
	m.marks = append(m.marks, path)
	return true
}

// clampCursor keeps the cursor and the scroll offset inside the list after a
// re-filter. The list can shrink to nothing, so both are bounds-checked
// against its length rather than assumed to have room.
func (m *Model) clampCursor() {
	if len(m.rows) == 0 {
		m.cursor, m.offset = 0, 0
		return
	}
	if m.cursor >= len(m.rows) {
		m.cursor = len(m.rows) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.offset < 0 {
		m.offset = 0
	}
	if m.offset >= len(m.rows) {
		m.offset = len(m.rows) - 1
	}
}

// visibleCount is the total height of the list region, including the create
// row when one is present. It is the size of the region, not of the scrolling
// window over real entries: listView owns the split between the two, and
// scrollWindow derives the navigation size from this.
func (m Model) visibleCount() int {
	n := m.height - chromeLines
	if n < 0 {
		n = 0
	}
	return n
}

// listSlots is how many real directory rows fit in the list region beside
// the create row. The create row claims a line plus one for the blank
// separator, but the separator is the first thing to give way when the
// terminal is short: hiding a directory the user actually matched is worse
// than hiding a blank line, so below two usable lines the separator is
// dropped and the create row keeps its single line.
func (m Model) listSlots() int {
	n := m.visibleCount()
	if !m.hasCreateRow() {
		return n
	}
	if n -= createRowChromeLines; n < 1 {
		n = m.visibleCount() - 1
	}
	if n < 0 {
		n = 0
	}
	return n
}

// hasSeparatorLine reports whether the region has room for the blank line
// that separates the create row from the rows above it.
func (m Model) hasSeparatorLine() bool {
	return m.visibleCount() > createRowChromeLines
}

// scrollWindow is how many real entries are scrollable at once. It derives
// from listSlots(), which has already discounted the create row and the
// separator line it needs; on a short terminal the separator is the first
// thing dropped, not the create row. It never drops below one, because a
// zero-height window would make every navigation key a no-op.
func (m Model) scrollWindow() int {
	n := m.listSlots()
	if n < 1 {
		n = 1
	}
	return n
}

// chromeLines counts the fixed header, rules, and footer lines that sit
// above and below the scrolling list.
const chromeLines = 6

func (m Model) hasCreateRow() bool {
	return len(m.rows) > 0 && m.rows[len(m.rows)-1].isNew
}
