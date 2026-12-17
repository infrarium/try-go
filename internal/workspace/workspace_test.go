package workspace

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSlugify(t *testing.T) {
	cases := []struct{ in, want string }{
		{"hello", "hello"},
		{"My Cool  Thing!", "my-cool-thing"},
		{"  leading and trailing  ", "leading-and-trailing"},
		{"snake_case_name", "snake-case-name"},
		{"weird!!!chars???", "weirdchars"},
		{"", ""},
		{"!!!", ""},
		{"---", ""},
		{"a/b", "ab"},
		{"2026-09-21-foo", "foo"},
		{"Ünïcodé", "ünïcodé"},
	}
	for _, c := range cases {
		if got := Slugify(c.in); got != c.want {
			t.Errorf("Slugify(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestSlugName(t *testing.T) {
	cases := []struct{ in, want string }{
		{"hello", "hello"},
		{"My New Dir", "my-new-dir"},
		{"  spaced  ", "spaced"},
		{"snake_case", "snake-case"},
		{"a.b", "ab"},
		{"a/b", "ab"},
		{"MyDir!!", "mydir"},
		{"Ünïcodé", "ünïcodé"},
		{"", ""},
		{"!!!", ""},
		{"   ", ""},
		{"..", ""},
		{"2026-09-21-foo", "2026-09-21-foo"},
		{"2026-10-14-cctv-viewer", "2026-10-14-cctv-viewer"},
		{"2026-10-14", "2026-10-14"},
	}
	for _, c := range cases {
		if got := SlugName(c.in); got != c.want {
			t.Errorf("SlugName(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestSplitName(t *testing.T) {
	cases := []struct {
		name   string
		prefix string
		slug   string
		wantOK bool
	}{
		{"2026-09-21-foo", "2026-09-21", "foo", true},
		{"no-date-prefix", "", "no-date-prefix", false},
		{"2026-9-1-x", "", "2026-9-1-x", false},
		{"2026-09-21", "", "2026-09-21", false},
	}
	for _, c := range cases {
		p, s, ok := SplitName(c.name)
		if p != c.prefix || s != c.slug || ok != c.wantOK {
			t.Errorf("SplitName(%q) = (%q,%q,%v), want (%q,%q,%v)",
				c.name, p, s, ok, c.prefix, c.slug, c.wantOK)
		}
	}
}

func TestDateName(t *testing.T) {
	if got := DateName("2026-10-20", "My Thing"); got != "2026-10-20-my-thing" {
		t.Fatalf("DateName = %q", got)
	}
	if got := DateName("2026-10-20", "!!!"); got != "" {
		t.Fatalf("DateName with degenerate slug = %q, want empty", got)
	}
}

func TestUniqueNameAppendsSuffix(t *testing.T) {
	dir := t.TempDir()

	if got := UniqueName(dir, "fresh"); got != "fresh" {
		t.Fatalf("unused name = %q, want %q", got, "fresh")
	}
	mkdir(t, dir, "taken")
	if got := UniqueName(dir, "taken"); got != "taken-2" {
		t.Fatalf("first collision = %q, want %q", got, "taken-2")
	}
	mkdir(t, dir, "taken-2")
	mkdir(t, dir, "taken-3")
	if got := UniqueName(dir, "taken"); got != "taken-4" {
		t.Fatalf("second collision = %q, want %q", got, "taken-4")
	}
}

func TestUniqueNameAvoidsDanglingSymlink(t *testing.T) {
	dir := t.TempDir()

	dangling := filepath.Join(dir, "nonexistent")
	if err := os.Symlink(dangling, filepath.Join(dir, "taken")); err != nil {
		t.Fatal(err)
	}

	if got := UniqueName(dir, "taken"); got != "taken-2" {
		t.Fatalf("dangling symlink collision = %q, want %q", got, "taken-2")
	}
}

func TestExistsSeesDanglingSymlink(t *testing.T) {
	dir := t.TempDir()

	dangling := filepath.Join(dir, "nonexistent")
	if err := os.Symlink(dangling, filepath.Join(dir, "2026-10-19-x")); err != nil {
		t.Fatal(err)
	}

	if !Exists(dir, "2026-10-19-x") {
		t.Errorf("Exists(dangling symlink) = false, want true")
	}

	elsewhere := filepath.Join(t.TempDir(), "elsewhere")
	if err := os.Mkdir(elsewhere, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, filepath.Join(dir, "live")); err != nil {
		t.Fatal(err)
	}
	if !Exists(dir, "live") {
		t.Errorf("Exists(live symlink to dir) = false, want true")
	}

	if Exists(dir, "absent") {
		t.Errorf("Exists(absent) = true, want false")
	}
}

func TestListSkipsFilesAndDotDirs(t *testing.T) {
	dir := t.TempDir()
	mkdir(t, dir, "2026-10-01-alpha")
	mkdir(t, dir, ".hidden")
	if err := os.WriteFile(filepath.Join(dir, "loose.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	entries, err := List(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name != "2026-10-01-alpha" {
		t.Fatalf("entries = %+v, want exactly the one visible directory", entries)
	}
}

func TestListOrdersByModTimeDesc(t *testing.T) {
	dir := t.TempDir()
	mkdir(t, dir, "older")
	mkdir(t, dir, "newer")

	base := time.Now().Add(-48 * time.Hour)
	setMod(t, filepath.Join(dir, "older"), base)
	setMod(t, filepath.Join(dir, "newer"), base.Add(24*time.Hour))

	entries, err := List(dir)
	if err != nil {
		t.Fatal(err)
	}
	if entries[0].Name != "newer" {
		t.Fatalf("first = %q, want %q", entries[0].Name, "newer")
	}
}

func mkdir(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.Mkdir(filepath.Join(dir, name), 0o755); err != nil {
		t.Fatal(err)
	}
}

func setMod(t *testing.T, path string, mod time.Time) {
	t.Helper()
	if err := os.Chtimes(path, mod, mod); err != nil {
		t.Fatal(err)
	}
}

func TestListIncludesSymlink(t *testing.T) {
	dir := t.TempDir()
	mkdir(t, dir, "a")

	elsewhere := filepath.Join(t.TempDir(), "elsewhere")
	if err := os.Mkdir(elsewhere, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, filepath.Join(dir, "b")); err != nil {
		t.Fatal(err)
	}

	entries, err := List(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %+v, want 2 entries", entries)
	}

	byName := map[string]Entry{}
	for _, e := range entries {
		byName[e.Name] = e
	}

	a, ok := byName["a"]
	if !ok {
		t.Fatalf("entries = %+v, want an entry named %q", entries, "a")
	}
	if a.Link {
		t.Errorf("entry %q Link = true, want false", a.Name)
	}
	if a.Mod.IsZero() {
		t.Errorf("entry %q Mod is zero", a.Name)
	}

	b, ok := byName["b"]
	if !ok {
		t.Fatalf("entries = %+v, want an entry named %q", entries, "b")
	}
	if !b.Link {
		t.Errorf("entry %q Link = false, want true", b.Name)
	}
	if b.Mod.IsZero() {
		t.Errorf("entry %q Mod is zero", b.Name)
	}
}

func TestListIncludesDanglingSymlink(t *testing.T) {
	dir := t.TempDir()
	if err := os.Symlink(filepath.Join(dir, "nonexistent"), filepath.Join(dir, "a")); err != nil {
		t.Fatal(err)
	}

	entries, err := List(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("entries = %+v, want exactly 1 entry", entries)
	}
	if entries[0].Name != "a" {
		t.Fatalf("entry name = %q, want %q", entries[0].Name, "a")
	}
	if !entries[0].Link {
		t.Errorf("entry %q Link = false, want true", entries[0].Name)
	}
}
