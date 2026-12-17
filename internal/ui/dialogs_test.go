package ui

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/infrarium/try-go/internal/config"
	"github.com/infrarium/try-go/internal/workspace"
)

// symlinkedBucket builds a real bucket and a sibling symlink pointing into it.
// The link is what makes a destination lexically outside the bucket but
// physically inside it.
func symlinkedBucket(t *testing.T) (tmp, bucket, link string) {
	t.Helper()
	tmp = t.TempDir()
	bucket = filepath.Join(tmp, "bucket")
	if err := os.MkdirAll(bucket, 0o755); err != nil {
		t.Fatal(err)
	}
	link = filepath.Join(tmp, "link")
	if err := os.Symlink(bucket, link); err != nil {
		t.Fatal(err)
	}
	return tmp, bucket, link
}

// openGraduate builds a model on a real bucket and opens the graduate dialog
// on its only entry. The resolver is injected so the tests exercise whatever
// the caller supplies, usually the production implementation.
func openGraduate(t *testing.T, cfg config.Config, existsAt func(string) bool, resolve func(string) string) Model {
	t.Helper()
	m := New(cfg, Options{
		Entries: []workspace.Entry{
			{Name: "src", Path: filepath.Join(cfg.Path, "src"), Mod: ref},
		},
		Now:      func() time.Time { return ref },
		Exists:   func(string) bool { return false },
		Unique:   func(s string) string { return s },
		ExistsAt: existsAt,
		Resolve:  resolve,
	})
	m = sized(t, m, 80, 24)
	m = key(t, m, "ctrl+g")
	if !m.dialogOpen() {
		t.Fatal("ctrl+g should open the graduate dialog on an ordinary entry")
	}
	return m
}

// TestGraduateRefusesDestinationThroughSymlinkedParent covers the bypass: a
// destination whose parent links into the bucket is lexically outside it, so
// a purely lexical comparison accepts it even though it physically lands
// inside the bucket.
func TestGraduateRefusesDestinationThroughSymlinkedParent(t *testing.T) {
	tmp, bucket, link := symlinkedBucket(t)
	cfg := config.Config{Path: bucket, Graduate: filepath.Join(tmp, "grad"), NoColors: true}
	m := openGraduate(t, cfg, func(string) bool { return false }, resolvePath)

	for _, dest := range []string{
		filepath.Join(link, "graduated"),
		filepath.Join(link, "nested", "graduated"),
	} {
		m.dialog.input.SetValue(dest)
		got := m.validate()
		want := "Destination must not be inside " + bucket
		if got != want {
			t.Fatalf("validate(%q) = %q, want %q", dest, got, want)
		}
	}
}

// TestGraduateResolvesSymlinkedBucket is the other side of the same rule: the
// bucket itself may be reached through a symlink, so a destination written
// against the real bucket path must still be recognised as inside it.
func TestGraduateResolvesSymlinkedBucket(t *testing.T) {
	tmp, bucket, link := symlinkedBucket(t)
	cfg := config.Config{Path: link, Graduate: filepath.Join(tmp, "grad"), NoColors: true}
	m := openGraduate(t, cfg, func(string) bool { return false }, resolvePath)

	m.dialog.input.SetValue(filepath.Join(bucket, "graduated"))
	got := m.validate()
	want := "Destination must not be inside " + link
	if got != want {
		t.Fatalf("validate() = %q, want %q (resolved bucket must match resolved destination)", got, want)
	}
}

// TestGraduateAcceptsDestinationsOutsideBucket guards against a false
// positive: resolution must not reject a destination that genuinely lands
// outside the bucket, including paths whose final component does not exist
// yet.
func TestGraduateAcceptsDestinationsOutsideBucket(t *testing.T) {
	tmp, bucket, _ := symlinkedBucket(t)

	outside := filepath.Join(tmp, "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	outsideLink := filepath.Join(tmp, "outside-link")
	if err := os.Symlink(outside, outsideLink); err != nil {
		t.Fatal(err)
	}

	cfg := config.Config{Path: bucket, Graduate: filepath.Join(tmp, "grad"), NoColors: true}
	m := openGraduate(t, cfg, func(string) bool { return false }, resolvePath)

	for _, dest := range []string{
		filepath.Join(tmp, "plain", "graduated"),
		filepath.Join(outside, "graduated"),
		filepath.Join(outsideLink, "graduated"),
		filepath.Join(tmp, "grad", "src"),
	} {
		m.dialog.input.SetValue(dest)
		if got := m.validate(); got != "" {
			t.Fatalf("validate(%q) = %q, want no error", dest, got)
		}
	}
}

// TestGraduateValidationContract pins the pre-existing rules: their order,
// their messages, and their precedence over the resolution check.
func TestGraduateValidationContract(t *testing.T) {
	tmp, bucket, _ := symlinkedBucket(t)
	taken := filepath.Join(tmp, "taken")

	cfg := config.Config{Path: bucket, Graduate: filepath.Join(tmp, "grad"), NoColors: true}
	m := openGraduate(t, cfg, func(p string) bool { return p == taken }, resolvePath)

	cases := []struct {
		name string
		dest string
		want string
	}{
		{"empty", "", "Destination cannot be empty"},
		{"relative", "foo/bar", "Destination must be an absolute path"},
		{"matches source", filepath.Join(bucket, "src"), "Destination matches the source"},
		{"lexically inside", filepath.Join(bucket, "nested"), "Destination must not be inside " + bucket},
		{"already exists", taken, "Something already exists at " + taken},
		{"valid", filepath.Join(tmp, "grad", "src"), ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m.dialog.input.SetValue(tc.dest)
			if got := m.validate(); got != tc.want {
				t.Fatalf("validate(%q) = %q, want %q", tc.dest, got, tc.want)
			}
		})
	}
}

// TestGraduateRootBucketWithResolution keeps the bucket-of-"/" case honest
// once resolution is in play: a prefix test would compare against "//", and
// resolving "/" must not turn every absolute path into an outside one.
func TestGraduateRootBucketWithResolution(t *testing.T) {
	cfg := config.Config{Path: "/", Graduate: "/grad", NoColors: true}
	m := openGraduate(t, cfg, func(string) bool { return false }, resolvePath)

	m.dialog.input.SetValue("/elsewhere")
	got := m.validate()
	if got != "Destination must not be inside /" {
		t.Fatalf("validate() = %q, want %q", got, "Destination must not be inside /")
	}
}

// TestGraduateUnresolvableDestinationStillChecked ensures a resolver that
// cannot answer (empty result) falls back to the raw path instead of silently
// letting the destination through.
func TestGraduateUnresolvableDestinationStillChecked(t *testing.T) {
	tmp, bucket, _ := symlinkedBucket(t)
	cfg := config.Config{Path: bucket, Graduate: filepath.Join(tmp, "grad"), NoColors: true}
	m := openGraduate(t, cfg, func(string) bool { return false }, func(string) string { return "" })

	m.dialog.input.SetValue(filepath.Join(bucket, "nested"))
	got := m.validate()
	want := "Destination must not be inside " + bucket
	if got != want {
		t.Fatalf("validate() = %q, want %q", got, want)
	}
}

// TestResolvePath pins the resolver's contract: the longest existing prefix
// is expanded, and the components that do not exist yet are re-appended
// unchanged. A graduate destination normally does not exist, so resolution
// must tolerate a missing tail.
func TestResolvePath(t *testing.T) {
	tmp := t.TempDir()
	realTmp, err := filepath.EvalSymlinks(tmp)
	if err != nil {
		t.Fatal(err)
	}

	target := filepath.Join(tmp, "target")
	if err := os.MkdirAll(filepath.Join(target, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(tmp, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}

	realTarget := filepath.Join(realTmp, "target")

	cases := []struct {
		name string
		in   string
		want string
	}{
		{"fully existing path through link", filepath.Join(link, "sub"), filepath.Join(realTarget, "sub")},
		{"missing leaf below link", filepath.Join(link, "missing", "leaf"), filepath.Join(realTarget, "missing", "leaf")},
		{"no link at all", filepath.Join(target, "sub"), filepath.Join(realTarget, "sub")},
		{"nothing below an existing parent", filepath.Join(tmp, "a", "b", "c"), filepath.Join(realTmp, "a", "b", "c")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := resolvePath(tc.in); got != tc.want {
				t.Fatalf("resolvePath(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

// TestResolveDefaultsToIdentity pins the nil default. A Model built without
// the seam must behave exactly as before the seam existed: comparisons use the
// paths as typed, with no filesystem access.
func TestResolveDefaultsToIdentity(t *testing.T) {
	m := New(config.Config{NoColors: true}, Options{
		Now: func() time.Time { return ref },
	})
	for _, p := range []string{"", "/x/../y", "relative/path"} {
		if got := m.resolve(p); got != p {
			t.Fatalf("default resolve(%q) = %q, want identity", p, got)
		}
	}
}
