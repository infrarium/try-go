package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
)

const (
	iconEntry  = "📁"
	iconNew    = "✨"
	iconLink   = "🔗"
	titleText  = "📁  Try Directory Selection"
	createHint = "Enter: Create"
)

// createRowChromeLines is how many lines the create row claims from the
// list region: the row itself plus the blank separator line that
// precedes it.
const createRowChromeLines = 2

// searchLabelWidth is the width consumed by the two-space indent and the
// "Search: " label that precede the search field.
const searchLabelWidth = 12

// View renders the whole screen as a string.
//
// bubbletea owns the terminal, so this is not trying to reproduce any
// particular escape sequence; it produces plain lines with styles attached
// and lets the renderer place them.
func (m Model) View() string {
	if m.dialogOpen() {
		return strings.TrimRight(m.dialogView(m.width), "\n")
	}

	w := m.width
	if w < 20 {
		w = 20
	}

	// The frame is assembled as a slice of lines and joined without a
	// trailing newline on purpose. A frame exactly as tall as the terminal
	// and ending in a newline scrolls itself by one line, pushing the
	// header off the top.
	//
	// On a terminal too short for the decorative rules, the rules are what
	// go: dropping them keeps the title, the search field, and the footer,
	// which are the parts you cannot work without.
	compact := m.height < chromeLines

	lines := []string{m.styles.Title.Render(titleText)}
	if !compact {
		lines = append(lines, m.styles.Rule.Render(rule(w)))
	}
	lines = append(lines, m.styles.Label.Render("  Search: ")+m.input.View())
	if !compact {
		lines = append(lines, m.styles.Rule.Render(rule(w)))
	}

	// A terminal too short for the header, rules, and footer gets no list
	// at all rather than a frame taller than the screen.
	if m.visibleCount() > 0 {
		lines = append(lines, strings.Split(m.listView(w), "\n")...)
	}
	if !compact {
		lines = append(lines, m.styles.Rule.Render(rule(w)))
	}
	lines = append(lines, m.footerView(w))

	return strings.Join(lines, "\n")
}

// listView renders the scrolling window of rows.
//
// When the create row is visible it follows the last rendered directory row,
// separated from it by one blank line, so it stays visually attached to the
// list it qualifies instead of drifting to the bottom of a mostly-empty
// screen.
func (m Model) listView(w int) string {
	visible := m.visibleCount()
	if visible == 0 {
		return ""
	}
	pinned := m.hasCreateRow()

	var real []row
	if pinned {
		real = m.rows[:len(m.rows)-1]
	} else {
		real = m.rows
	}

	// The create row sits after the real entries, separated from them by a
	// blank line, and the scrolling region gives up those lines for it. On a
	// short terminal the separator is the first thing to go: see listSlots
	// and hasSeparatorLine.
	slots := m.listSlots()

	// start is a slice index; a defensive clamp here costs nothing and keeps
	// a bad offset from turning into a panic mid-render.
	start := m.offset
	if start < 0 {
		start = 0
	}
	if start > len(real) {
		start = len(real)
	}
	end := start + slots
	if end > len(real) {
		end = len(real)
	}

	lines := make([]string, 0, visible)

	// An empty list with no explanation reads as a broken program, so say
	// what to do about it.
	if len(m.rows) == 0 {
		note := m.emptyNote()
		for i := 0; i < slots; i++ {
			if i == 0 {
				lines = append(lines, note)
				continue
			}
			lines = append(lines, "")
		}
		return strings.Join(lines, "\n")
	}

	for i := start; i < end; i++ {
		lines = append(lines, m.renderRow(real[i], i == m.cursor, w))
	}
	n := end - start
	if pinned {
		if n > 0 && m.hasSeparatorLine() {
			lines = append(lines, "")
		}
		lines = append(lines, m.renderCreateRow(m.cursor == len(real), w))
	}
	for len(lines) < visible {
		lines = append(lines, "")
	}

	return strings.Join(lines, "\n")
}

// segment is a run of text sharing one style. Rows are built as a list of
// these and each is rendered exactly once, which is what keeps a row's
// background unbroken and its escape sequences intact.
type segment struct {
	text  string
	style Style
}

// render joins the segments into a single line.
func render(segs []segment) string {
	var b strings.Builder
	for _, s := range segs {
		b.WriteString(s.style.Render(s.text))
	}
	return b.String()
}

// rowIcon picks the leading marker: a link for a symlink entry (one that
// has graduated), a folder for everything else.
func (m Model) rowIcon(r row) string {
	if r.entry.Link {
		return iconLink
	}
	return iconEntry
}

// renderRow draws one existing directory.
func (m Model) renderRow(r row, selected bool, w int) string {
	base := m.rowStyle(r, selected)
	segs := m.nameSegments(r, base)

	if r.marked && !selected {
		// A staged row already says so through its strikethrough; repeating
		// it in the metadata column would just be noise.
		return m.layoutRow(segs, "", m.styles.Meta, base, w)
	}

	meta := relativeTime(r.entry.Mod, m.now()) + ", " + fmt.Sprintf("%.1f", r.score)
	metaStyle := m.styles.Meta
	if base != m.styles.Entry {
		// Inside a highlighted row the metadata takes the row's own style so
		// it stays readable against the inverse.
		metaStyle = base
	}
	return m.layoutRow(segs, meta, metaStyle, base, w)
}

// renderCreateRow draws the synthetic "create this" row. It uses the same
// geometry as a real entry so the layout maths needs no special case; only
// the marker and the right-hand hint differ.
func (m Model) renderCreateRow(selected bool, w int) string {
	base := m.styles.Entry
	metaStyle := m.styles.Meta
	if selected {
		base = m.styles.Selection
		// Match the real rows: the hint belongs to the row, so it takes the
		// row's style rather than staying faint against the inverse.
		metaStyle = base
	}
	return m.layoutRow(
		[]segment{{text: iconNew + " Create: " + m.rows[len(m.rows)-1].display, style: base}},
		createHint, metaStyle, base, w)
}

// layoutRow right-aligns meta and stretches the row to the full terminal
// width, so a background style covers the entire line.
//
// Truncation happens on the plain text before any styling is applied. It
// has to: measuring an already-styled string and then clipping it is how
// escape sequences get sliced in half, and a sliced escape sequence prints
// as literal garbage on the terminal.
func (m Model) layoutRow(segs []segment, meta string, metaStyle, base Style, w int) string {
	metaW := lipgloss.Width(meta)
	inner := segWidth(segs)

	// The name matters more than the metadata, so metadata gives way first.
	if inner+metaW+1 > w && metaW > w/3 {
		meta, metaW = "", 0
	}

	room := w - metaW - 1
	if inner > room {
		segs = truncateSegments(segs, room)
	}

	gap := w - segWidth(segs) - metaW
	if gap < 1 {
		gap = 1
	}

	out := append(segs,
		segment{text: strings.Repeat(" ", gap), style: base},
		segment{text: meta, style: metaStyle},
	)
	return render(out)
}

// segWidth is the visible width of a segment list.
func segWidth(segs []segment) int {
	n := 0
	for _, s := range segs {
		n += lipgloss.Width(s.text)
	}
	return n
}

// truncateSegments clips a segment list to maxWidth columns, marking the cut
// with an ellipsis. The style of each surviving run is preserved.
func truncateSegments(segs []segment, maxWidth int) []segment {
	if maxWidth < 2 {
		return nil
	}

	out := make([]segment, 0, len(segs))
	used := 0

	for _, s := range segs {
		runes := []rune(s.text)
		room := maxWidth - 1 - used // leave one column for the ellipsis
		if room <= 0 {
			break
		}

		// Clip on rune boundaries, then on display width: a rune can be
		// zero columns (a combining mark) or two (an emoji).
		kept := runes
		for len(kept) > 0 && lipgloss.Width(string(kept)) > room {
			kept = kept[:len(kept)-1]
		}
		if len(kept) > 0 {
			out = append(out, segment{text: string(kept), style: s.style})
			used += lipgloss.Width(string(kept))
		}
	}

	return append(out, segment{text: "…", style: segStyle(segs)})
}

func segStyle(segs []segment) Style {
	if len(segs) == 0 {
		return Style{}
	}
	return segs[0].style
}

// emptyNote explains an empty result in the terms of why it is empty.
func (m Model) emptyNote() string {
	if m.input.Value() != "" {
		return "  " + m.styles.Hint.Render("nothing matches that")
	}
	return "  " + m.styles.Hint.Render("no directories yet \u2014 type a name to create one")
}

// rowStyle picks the background for a row. Marked-for-deletion wins over
// selection, because it is the thing the user most needs to notice.
func (m Model) rowStyle(r row, selected bool) Style {
	switch {
	case r.marked:
		return m.styles.Staged
	case selected:
		return m.styles.Selection
	default:
		return m.styles.Entry
	}
}

// nameSegments splits a directory name into runs by how each rune should be
// styled: the date prefix, the runes the query matched, and the rest.
//
// Contiguous runes sharing a style are emitted as one segment. Styling rune
// by rune would wrap every character in its own escape pair, which bloats
// every frame the program redraws for no visual difference at all.
func (m Model) nameSegments(r row, base Style) []segment {
	runes := []rune(r.entry.Name)

	matched := make(map[int]bool, len(r.positions))
	for _, p := range r.positions {
		matched[p] = true
	}

	// spanKind classifies one rune so that runs can be grouped.
	type spanKind int
	const (
		spanEntry spanKind = iota
		spanDate
		spanMatch
	)
	styleFor := func(k spanKind) Style {
		switch k {
		case spanDate:
			return base.Inherit(m.styles.Date)
		case spanMatch:
			return base.Inherit(m.styles.Match)
		default:
			return base
		}
	}
	kindOf := func(i int) spanKind {
		switch {
		case matched[i]:
			return spanMatch
		case i < datePrefixLen:
			return spanDate
		default:
			return spanEntry
		}
	}

	segs := make([]segment, 0, 3)
	start := 0
	for i := 1; i <= len(runes); i++ {
		if i < len(runes) && kindOf(i) == kindOf(start) {
			continue
		}
		segs = append(segs, segment{
			text:  string(runes[start:i]),
			style: styleFor(kindOf(start)),
		})
		start = i
	}

	// The marker leads the name and carries the row's background.
	return append([]segment{{text: m.rowIcon(r) + " ", style: base}}, segs...)
}

// datePrefixLen is the width of a "YYYY-MM-DD" prefix. The hyphen that
// follows it renders as part of the name rather than the prefix.
const datePrefixLen = 10

// footerView renders the key hints, or a transient status message when one
// is set.
func (m Model) footerView(w int) string {
	if m.status != "" {
		return "  " + m.styles.Hint.Render(m.status)
	}

	if len(m.marks) > 0 {
		hint := fmt.Sprintf("DELETE MODE · %d marked · ^D toggle · enter confirm · esc cancel",
			len(m.marks))
		return "  " + m.styles.Hint.Render(truncate(hint, w-4))
	}

	hint := "↑/↓ move · enter select · ^R rename · ^G graduate · ^D delete · esc cancel"
	return "  " + m.styles.Hint.Render(truncate(hint, w-4))
}

func rule(w int) string {
	if w < 1 {
		return ""
	}
	return strings.Repeat("─", w)
}

func truncate(s string, w int) string {
	if w < 1 {
		return ""
	}
	if lipgloss.Width(s) <= w {
		return s
	}
	r := []rune(s)
	if len(r) <= w {
		return s
	}
	return string(r[:w-1]) + "…"
}

// relativeTime renders an age the way a person would say it: "just now",
// "5h ago", "3d ago", "2w ago". Anything past a month falls back to a date,
// because "52w ago" stops being information.
func relativeTime(t, now time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 7*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%dw ago", int(d.Hours()/24/7))
	default:
		return t.Format("2006-01-02")
	}
}

// frameLines splits a frame for inspection, discarding the trailing empty
// element a final newline would produce.
//
// This must only be used on a finished frame. Trimming is wrong mid-render,
// because the list's trailing blank lines are meaningful padding: trimming
// them collapses the frame and scrolls the header off the top.
func frameLines(frame string) []string {
	return strings.Split(strings.TrimRight(frame, "\n"), "\n")
}
