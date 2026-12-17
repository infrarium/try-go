// Package workspace knows how the tries bucket is laid out: which
// directories are entries, what they are named, and how to pick a name that
// does not collide with something already there.
package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Entry is one item in the bucket: a directory, or a symlink left behind
// by graduating one. Read the Link field to tell them apart.
type Entry struct {
	// Name is the directory basename, including any date prefix.
	Name string

	// Path is the absolute path to the directory.
	Path string

	// Mod is the directory's modification time, used for both ordering and
	// the relative timestamp shown in the list.
	Mod time.Time

	// Link is true when the entry is a symlink. For a Link, Mod is the
	// symlink's own mtime — roughly the graduation time — not the
	// target's.
	Link bool
}

// DateLayout is the date prefix format used for every generated directory.
const DateLayout = "2006-01-02"

// DatePrefix formats t as the YYYY-MM-DD prefix.
func DatePrefix(t time.Time) string { return t.Format(DateLayout) }

// SplitName separates an entry name into its date prefix and slug. ok is
// false when the name carries no recognisable prefix, in which case prefix
// is empty and slug is the whole name.
func SplitName(name string) (prefix, slug string, ok bool) {
	if len(name) < 11 || name[10] != '-' {
		return "", name, false
	}
	d := name[:10]
	if d[4] != '-' || d[7] != '-' {
		return "", name, false
	}
	for i, c := range d {
		if i == 4 || i == 7 {
			continue
		}
		if c < '0' || c > '9' {
			return "", name, false
		}
	}
	return d, name[11:], true
}

// SlugName normalises free-form user input into a filesystem-safe slug:
// lowercase, runs of spaces and underscores collapsed to hyphens, anything
// outside letters and digits dropped, leading and trailing hyphens trimmed.
//
// Unlike Slugify it leaves a leading date prefix alone: the date is part
// of the name, so renaming a directory must not drop the date the user
// typed. Creation re-stamps every name with today's date, so it strips
// the prefix first — that is Slugify's one extra rule.
//
// SlugName("") returns "" — callers treat that as "nothing to create".
func SlugName(s string) string {
	var b strings.Builder
	prevHyphen := false
	for _, r := range strings.ToLower(s) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
			prevHyphen = false
		case r == '-' || r == '_' || unicode.IsSpace(r):
			// Collapse any run of separators into a single hyphen.
			if !prevHyphen && b.Len() > 0 {
				b.WriteByte('-')
				prevHyphen = true
			}
		default:
			// Punctuation and anything else: dropped entirely.
		}
	}
	return strings.Trim(b.String(), "-")
}

// Slugify normalises free-form user input into a filesystem-safe slug:
// lowercase, runs of spaces and underscores collapsed to hyphens, anything
// outside [a-z0-9-] dropped, leading and trailing hyphens trimmed. An
// existing date prefix is stripped first so re-entering a dated name does
// not double it up.
//
// It is SlugName plus that date-prefix strip; see SlugName for the rule
// that keeps the prefix.
//
// Slugify("") returns "" — callers treat that as "nothing to create".
func Slugify(s string) string {
	if _, slug, ok := SplitName(s); ok {
		s = slug
	}
	return SlugName(s)
}

// DateName builds the conventional "YYYY-MM-DD-slug" name. It returns ""
// when the slug is empty after normalisation.
func DateName(prefix string, slug string) string {
	slug = Slugify(slug)
	if slug == "" {
		return ""
	}
	return prefix + "-" + slug
}

// UniqueName returns name if bucket/name does not exist, otherwise the same
// name with the lowest free numeric suffix appended: name-2, name-3, and so
// on. It never touches the filesystem beyond stat calls.
//
// A symlink counts as a taken name, including a dangling one: the link
// occupies the slot, so a create would collide with it.
func UniqueName(bucket, name string) string {
	if _, err := os.Lstat(filepath.Join(bucket, name)); os.IsNotExist(err) {
		return name
	}
	for i := 2; ; i++ {
		candidate := fmt.Sprintf("%s-%d", name, i)
		if _, err := os.Lstat(filepath.Join(bucket, candidate)); os.IsNotExist(err) {
			return candidate
		}
	}
}

// List returns every directory and symlink in bucket as an Entry, sorted
// by modification time, most recent first. Symlinks are included even
// when they dangle, so a graduated entry stays visible and deletable
// once its target is gone; for one, Mod is the link's own modification
// time — roughly when it graduated — not the target's. Unreadable
// entries are skipped rather than failing the whole listing.
func List(bucket string) ([]Entry, error) {
	items, err := os.ReadDir(bucket)
	if err != nil {
		return nil, err
	}

	entries := make([]Entry, 0, len(items))
	for _, it := range items {
		link := it.Type()&os.ModeSymlink != 0
		if !link && !it.IsDir() {
			continue
		}
		if strings.HasPrefix(it.Name(), ".") {
			continue
		}
		info, err := it.Info()
		if err != nil {
			continue
		}
		entries = append(entries, Entry{
			Name: it.Name(),
			Path: filepath.Join(bucket, it.Name()),
			Mod:  info.ModTime(),
			Link: link,
		})
	}

	SortByMod(entries)
	return entries, nil
}

// SortByMod orders entries most-recently-modified first, breaking ties by
// name so that listings are total and stable across runs.
func SortByMod(entries []Entry) {
	sort.Slice(entries, func(i, j int) bool {
		if !entries[i].Mod.Equal(entries[j].Mod) {
			return entries[i].Mod.After(entries[j].Mod)
		}
		return entries[i].Name < entries[j].Name
	})
}

// Exists reports whether a name already occupies a slot in the bucket.
//
// It uses Lstat deliberately: a graduated entry is a symlink, and a
// dangling one still occupies its name. Stat would follow the link and
// report the dangling link as absent, which would let a rename or a
// create collide with it.
func Exists(bucket, name string) bool {
	_, err := os.Lstat(filepath.Join(bucket, name))
	return err == nil
}
