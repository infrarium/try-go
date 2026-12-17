package ui

import (
	"strings"
)

// Style is a set of text attributes.
//
// There is deliberately no colour concept anywhere in this type. Foreground
// and background belong to the terminal: a hardcoded palette looks right on
// one setup and wrong on the next, and there is no value that is correct
// everywhere. What is left are the attributes a terminal is expected to
// render consistently, and this program leans on those.
//
// The mapping is chosen so each attribute carries its own meaning:
//
//	Bold          current state, emphasis, headings, matched runes
//	Faint         secondary information: rules, dates, metadata, hints
//	Reverse       the row the cursor is on
//	Strikethrough a row staged for deletion, which is literally its fate
type Style struct {
	Bold          bool
	Faint         bool
	Underline     bool
	Reverse       bool
	Strikethrough bool

	// plain suppresses every attribute, which is what --no-colors,
	// NO_COLOR and TRY_NO_COLORS mean, once config has resolved them.
	plain bool
}

// Bold returns a copy with bold set.
func (s Style) WithBold(v bool) Style { s.Bold = v; return s }

// Faint returns a copy with faint set.
func (s Style) WithFaint(v bool) Style { s.Faint = v; return s }

// Reverse returns a copy with reverse video set.
func (s Style) WithReverse(v bool) Style { s.Reverse = v; return s }

// Strikethrough returns a copy with strikethrough set.
func (s Style) WithStrikethrough(v bool) Style { s.Strikethrough = v; return s }

// Plain returns a copy that renders text undecorated.
func (s Style) Plain(v bool) Style { s.plain = v; return s }

// Inherit returns s with every attribute s does not already set taken from
// other. It is how a row's background combines with the emphasis on the text
// inside it: the row sets Reverse, the match sets Bold, and the result is
// both.
func (s Style) Inherit(other Style) Style {
	out := s
	if !out.Bold {
		out.Bold = other.Bold
	}
	if !out.Faint {
		out.Faint = other.Faint
	}
	if !out.Underline {
		out.Underline = other.Underline
	}
	if !out.Reverse {
		out.Reverse = other.Reverse
	}
	if !out.Strikethrough {
		out.Strikethrough = other.Strikethrough
	}
	return out
}

// codes returns the SGR parameters for this style, in ascending order.
func (s Style) codes() []string {
	var out []string
	if s.Bold {
		out = append(out, "1")
	}
	if s.Faint {
		out = append(out, "2")
	}
	if s.Underline {
		out = append(out, "4")
	}
	if s.Reverse {
		out = append(out, "7")
	}
	if s.Strikethrough {
		out = append(out, "9")
	}
	return out
}

// Render wraps text in this style's escape sequence.
//
// It appends the sequence to the text without interpreting it, which matters
// more than it looks. A general-purpose styling library re-parses its input,
// so handing it an already-styled string makes it style the escape bytes
// themselves — which is how a rendered frame ends up printing "[2;9m" as
// literal text. Here, wrapping is wrapping.
//
// Colourless terminals get the text back untouched. Whether the interface
// gets decoration at all is decided once at startup, by config.Load, and
// arrives here as the plain argument.
func (s Style) Render(text string) string {
	if s.plain || text == "" {
		return text
	}
	codes := s.codes()
	if len(codes) == 0 {
		return text
	}
	return "\x1b[" + strings.Join(codes, ";") + "m" + text + "\x1b[0m"
}

// Styles holds every style the interface uses.
type Styles struct {
	Title     Style
	Rule      Style
	Label     Style
	Entry     Style
	Date      Style
	Meta      Style
	Match     Style
	Selection Style
	Staged    Style
	Hint      Style
	Error     Style
}

// NewStyles returns the standard set. When plain is set, every style
// renders text unchanged: the layout survives, the decoration does not.
//
// The environment is not consulted here. config.Load resolves NO_COLOR and
// TRY_NO_COLORS into Config.NoColors at startup, and ui.New passes that
// value in, so the decision is made once and arrives as an argument.
func NewStyles(plain bool) Styles {
	if plain {
		var none Style
		none.plain = true
		return Styles{
			Title: none, Rule: none, Label: none, Entry: none, Date: none,
			Meta: none, Match: none, Selection: none, Staged: none,
			Hint: none, Error: none,
		}
	}

	return Styles{
		Title: Style{Bold: true},
		Rule:  Style{Faint: true},
		Label: Style{Bold: true},

		// The slug is left in the terminal's own foreground so it inherits
		// the user's configured text colour.
		Entry: Style{},

		// Reverse video is the one highlight that reads correctly in any
		// terminal palette, so it carries the cursor row.
		Selection: Style{Reverse: true},

		// Strikethrough says what is about to happen to this row more
		// directly than any colour could.
		Staged: Style{Strikethrough: true},

		Date:  Style{Faint: true},
		Meta:  Style{Faint: true},
		Match: Style{Bold: true},
		Hint:  Style{Faint: true},
		Error: Style{Bold: true, Underline: true},
	}
}
