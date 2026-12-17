package ui

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// update regenerates the golden files. Run with:
//
//	go test ./internal/ui/ -update
var update = flag.Bool("update", false, "rewrite golden files")

// goldenCase describes one frame worth pinning.
type goldenCase struct {
	name string
	// keys are sent to the model before the frame is captured.
	keys []string
	// typed is sent one rune at a time, before keys.
	typed string
	// taken pre-creates directory names so collisions can be rendered.
	taken []string
	// width and height pin the terminal geometry.
	width, height int
}

func goldenCases() []goldenCase {
	return []goldenCase{
		{name: "empty", width: 80, height: 24},
		{name: "filtered", typed: "cctv", width: 80, height: 24},
		{name: "create_row", typed: "brand new thing", width: 80, height: 24},
		{
			name:  "create_row_collision",
			typed: "novelty",
			taken: []string{"2026-10-20-novelty", "2026-10-20-novelty-2"},
			width: 80, height: 24,
		},
		{name: "cursor_moved", keys: []string{"down", "down"}, width: 80, height: 24},
		{name: "delete_mark", keys: []string{"ctrl+d"}, width: 80, height: 24},
		{name: "delete_confirm", keys: []string{"ctrl+d", "enter"}, width: 80, height: 24},
		{name: "rename_dialog", keys: []string{"ctrl+r"}, width: 80, height: 24},
		{name: "graduate_dialog", keys: []string{"ctrl+g"}, width: 80, height: 24},
		{name: "no_match", typed: "zzzz", width: 80, height: 24},
		{name: "short_terminal", typed: "cctv", width: 44, height: 12},
	}
}

// TestGoldenFrames pins the rendered output of a set of representative
// states. It is the cheapest way to notice that a layout change altered
// something nobody intended to alter.
func TestGoldenFrames(t *testing.T) {
	dir := filepath.Join("testdata")
	if *update {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	for _, tc := range goldenCases() {
		t.Run(tc.name, func(t *testing.T) {
			m, taken := newTestModel(t, "")
			for _, name := range tc.taken {
				taken[name] = true
			}
			if tc.taken != nil {
				m = m.withTaken(taken)
			}

			m = sized(t, m, tc.width, tc.height)
			if tc.typed != "" {
				m = typeText(t, m, tc.typed)
			}
			for _, k := range tc.keys {
				m = key(t, m, k)
			}

			got := m.View()
			path := filepath.Join(dir, tc.name+".golden")

			if *update {
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}

			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("missing golden %s: %v (run: go test ./internal/ui/ -update)", path, err)
			}
			if got != string(want) {
				t.Errorf("frame differs from %s\n--- want ---\n%s\n--- got ---\n%s\n---",
					path, want, got)
			}
		})
	}
}

// withTaken rebuilds the model against a different set of pre-existing
// directory names.
func (m Model) withTaken(t taken) Model {
	m.exists = func(name string) bool { return t[name] }
	m.unique = t.unique
	m.refilter(m.source)
	return m
}

// TestGoldenFramesAreSanitised guards against a golden file that has picked
// up terminal escapes, which would make it useless as a review artifact.
func TestGoldenFramesAreSanitised(t *testing.T) {
	for _, tc := range goldenCases() {
		data, err := os.ReadFile(filepath.Join("testdata", tc.name+".golden"))
		if err != nil {
			continue // not generated yet
		}
		if strings.Contains(string(data), "\x1b[") {
			t.Errorf("golden %s contains escape sequences", tc.name)
		}
	}
}
