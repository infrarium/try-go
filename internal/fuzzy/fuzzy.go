// Package fuzzy scores a candidate name against a query string. Matching is
// subsequence-based: every rune of the query must appear in the name in
// order, but not necessarily adjacently.
//
// Scoring is intentionally a small set of independent, inspectable terms
// rather than a single opaque number. When a result surprises you, you can
// read which term produced it.
package fuzzy

import (
	"strings"
	"time"
	"unicode"
)

// Scoring weights. These are the knobs; everything below is a consequence.
const (
	baseScore       = 1.0
	exactNameBonus  = 10.0
	datePrefixBonus = 4.0
	boundaryBonus   = 3.0
	consecutive     = 1.5
	caseBonus       = 1.0
	firstMatchPenal = 0.15
	maxRecency      = 2.0

	// recencyWindow is the age at which the recency term decays to zero.
	recencyWindow = 90 * 24 * time.Hour
)

// Result is a successful match.
type Result struct {
	// Positions are the indices in the name that matched, in order. The UI
	// uses these to highlight the matched runes.
	Positions []int

	// Score ranks candidates against each other. Higher is better.
	Score float64
}

// Score reports whether needle matches name, and if so how well. mod is the
// candidate's modification time and now is the reference instant; both are
// passed in rather than read from the clock so results are reproducible.
//
// An empty needle matches everything with the base score, which lets callers
// use a single code path for "no filter" and "filter".
func Score(needle, name string, mod, now time.Time) (Result, bool) {
	positions, ok := match(needle, name)
	if !ok {
		return Result{}, false
	}

	score := baseScore

	lowerNeedle := strings.ToLower(needle)
	lowerName := strings.ToLower(name)

	if lowerNeedle == lowerName {
		score += exactNameBonus
	}
	if isDatePrefix(needle) && strings.HasPrefix(lowerName, lowerNeedle) {
		score += datePrefixBonus
	}

	// Boundary credit for the first matched rune, plus credit for every
	// additional rune that continues an existing run.
	first := -1
	for i, pos := range positions {
		if i == 0 {
			first = pos
		} else if positions[i-1] == pos-1 {
			score += consecutive
		}
	}
	if first >= 0 {
		if first == 0 || isBoundary(name, first-1) {
			score += boundaryBonus
		}
		score -= firstMatchPenal * float64(first)
	}

	// Case fidelity: the query rune matching the name rune exactly, rather
	// than only case-insensitively.
	needleRunes := []rune(needle)
	for i, pos := range positions {
		if i < len(needleRunes) && needleRunes[i] == []rune(name)[pos] {
			score += caseBonus
		}
	}

	score += recency(mod, now)

	return Result{Positions: positions, Score: score}, true
}

// match finds a leftmost subsequence of needle within name. Leftmost is
// deliberate: when several alignments exist, the earliest one is the one a
// reader would expect the highlight to follow.
func match(needle, name string) ([]int, bool) {
	needleRunes := []rune(needle)
	nameRunes := []rune(name)
	positions := make([]int, 0, len(needleRunes))

	i := 0
	for pos := 0; pos < len(nameRunes) && i < len(needleRunes); pos++ {
		if equalRune(nameRunes[pos], needleRunes[i]) {
			positions = append(positions, pos)
			i++
		}
	}
	if i < len(needleRunes) {
		return nil, false
	}
	return positions, true
}

// recency decays linearly from maxRecency at "now" to 0 at recencyWindow.
func recency(mod, now time.Time) float64 {
	age := now.Sub(mod)
	if age <= 0 {
		return maxRecency
	}
	if age >= recencyWindow {
		return 0
	}
	return maxRecency * (1 - age.Seconds()/recencyWindow.Seconds())
}

func equalRune(a, b rune) bool {
	return unicode.ToLower(a) == unicode.ToLower(b)
}

// isBoundary reports whether the rune at index i ends a word, making i a
// natural starting point for a match.
func isBoundary(s string, i int) bool {
	if i < 0 {
		return true
	}
	switch s[i] {
	case '-', '_', '/', ' ', '.', '@':
		return true
	}
	return false
}

// isDatePrefix reports whether s looks like a YYYY-MM-DD prefix.
func isDatePrefix(s string) bool {
	if len(s) < 10 {
		return false
	}
	if s[4] != '-' || s[7] != '-' {
		return false
	}
	for i, c := range s[:10] {
		if i == 4 || i == 7 {
			continue
		}
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
