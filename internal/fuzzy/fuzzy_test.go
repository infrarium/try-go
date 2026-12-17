package fuzzy

import (
	"testing"
	"time"
)

var ref = time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)

func TestScoreNoMatch(t *testing.T) {
	if _, ok := Score("zzz", "alpha", ref, ref); ok {
		t.Fatal("expected no match for a non-subsequence")
	}
}

func TestScoreEmptyNeedleMatchesEverything(t *testing.T) {
	res, ok := Score("", "anything", ref, ref)
	if !ok {
		t.Fatal("empty needle should match every candidate")
	}
	if res.Score != baseScore+maxRecency {
		t.Fatalf("empty needle score = %v, want %v", res.Score, baseScore+maxRecency)
	}
}

func TestScoreExactBeatsPrefix(t *testing.T) {
	exact, _ := Score("alpha", "alpha", ref, ref)
	partial, _ := Score("alpha", "alpha-beta", ref, ref)
	if exact.Score <= partial.Score {
		t.Fatalf("exact %v should outscore partial %v", exact.Score, partial.Score)
	}
}

func TestScoreBoundaryBeatsMidWord(t *testing.T) {
	boundary, _ := Score("cctv", "2026-10-14-cctv-viewer", ref, ref)
	mid, _ := Score("view", "2026-10-14-cctv-viewer", ref, ref)
	if boundary.Score <= mid.Score {
		t.Fatalf("boundary match %v should beat mid-word %v", boundary.Score, mid.Score)
	}
}

func TestScoreRecencyOrdering(t *testing.T) {
	fresh, _ := Score("x", "x-project", ref, ref)
	old, _ := Score("x", "x-project", ref.AddDate(0, 0, -30), ref)
	if fresh.Score <= old.Score {
		t.Fatalf("recent %v should beat stale %v", fresh.Score, old.Score)
	}
}

func TestScorePositionsAreLeftmost(t *testing.T) {
	// "a-b-ab": a=0, -=1, b=2, -=3, a=4, b=5. The leftmost subsequence
	// picks a at 0 and b at 2 rather than the later run at 4,5.
	res, ok := Score("ab", "a-b-ab", ref, ref)
	if !ok {
		t.Fatal("expected a match")
	}
	want := []int{0, 2}
	if len(res.Positions) != len(want) {
		t.Fatalf("positions = %v, want %v", res.Positions, want)
	}
	for i := range want {
		if res.Positions[i] != want[i] {
			t.Fatalf("positions = %v, want %v", res.Positions, want)
		}
	}
}

func TestScoreUnicode(t *testing.T) {
	res, ok := Score("日本", "2026-10-20-日本語", ref, ref)
	if !ok {
		t.Fatal("expected rune-aware match")
	}
	if len(res.Positions) != 2 {
		t.Fatalf("positions = %v, want 2 entries", res.Positions)
	}
}

func TestScoreCaseSensitiveBonus(t *testing.T) {
	exact, _ := Score("Alpha", "Alpha", ref, ref)
	lower, _ := Score("alpha", "Alpha", ref, ref)
	if exact.Score <= lower.Score {
		t.Fatalf("case-exact %v should beat case-folded %v", exact.Score, lower.Score)
	}
}
