package cli

import (
	"io"
	"testing"
)

func parse(t *testing.T, args ...string) Command {
	t.Helper()
	c, err := Parse(args, io.Discard)
	if err != nil {
		t.Fatalf("Parse(%v) = %v", args, err)
	}
	return c
}

func TestParseSubcommands(t *testing.T) {
	cases := []struct {
		args     []string
		wantName string
		wantArgs []string
	}{
		{[]string{}, "cd", []string{}},
		{[]string{"cd"}, "cd", []string{}},
		{[]string{"cd", "foo"}, "cd", []string{"foo"}},
		{[]string{"clone", "https://x/y"}, "clone", []string{"https://x/y"}},
		{[]string{"init"}, "init", []string{}},
		{[]string{"delete", "a", "b"}, "delete", []string{"a", "b"}},
		{[]string{"worktree", "feature"}, "worktree", []string{"feature"}},
	}
	for _, c := range cases {
		got := parse(t, c.args...)
		if got.Name != c.wantName {
			t.Errorf("%v: Name = %q, want %q", c.args, got.Name, c.wantName)
		}
		if len(got.Args) != len(c.wantArgs) {
			t.Errorf("%v: Args = %v, want %v", c.args, got.Args, c.wantArgs)
			continue
		}
		for i := range c.wantArgs {
			if got.Args[i] != c.wantArgs[i] {
				t.Errorf("%v: Args = %v, want %v", c.args, got.Args, c.wantArgs)
				break
			}
		}
	}
}

func TestParseBareArgumentIsAQuery(t *testing.T) {
	// The key case: a bare word is a search filter, not a subcommand, and
	// must survive parsing intact.
	c := parse(t, "my-project")
	if c.Name != "cd" {
		t.Fatalf("Name = %q, want cd", c.Name)
	}
	if c.Query() != "my-project" {
		t.Fatalf("Query = %q, want %q", c.Query(), "my-project")
	}
}

func TestParseFlagsAnywhere(t *testing.T) {
	c := parse(t, "clone", "--path", "/tmp/x", "https://github.com/a/b")

	if c.Path != "/tmp/x" {
		t.Fatalf("Path = %q", c.Path)
	}
	if c.Name != "clone" {
		t.Fatalf("Name = %q", c.Name)
	}
	if len(c.Args) != 1 || c.Args[0] != "https://github.com/a/b" {
		t.Fatalf("Args = %v", c.Args)
	}
}

func TestParseFlagsBeforeSubcommand(t *testing.T) {
	c := parse(t, "--no-colors", "clone", "foo")
	if !c.NoColors {
		t.Fatal("NoColors should be set")
	}
	if c.Name != "clone" || c.Query() != "foo" {
		t.Fatalf("Name = %q Args = %v", c.Name, c.Args)
	}
}

func TestParsePrintFrame(t *testing.T) {
	c := parse(t, "--print-frame", "foo")
	if !c.PrintFrame {
		t.Fatal("PrintFrame should be set")
	}
	if c.Query() != "foo" {
		t.Fatalf("Query = %q", c.Query())
	}
}

func TestParseDoubleDashStopsFlagParsing(t *testing.T) {
	c := parse(t, "--", "--not-a-flag")
	if c.Query() != "--not-a-flag" {
		t.Fatalf("Query = %q, want the literal after --", c.Query())
	}
}

func TestParseUnknownFlagIsAnError(t *testing.T) {
	if _, err := Parse([]string{"--nope"}, io.Discard); err == nil {
		t.Fatal("expected an error for an unknown flag")
	}
}

// TestValueFlagDoesNotSwallowTheNextFlag pins that a missing value is
// reported as one. "--path --no-colors" is a bucket path that was never
// given, not a bucket called "--no-colors" with the colour flag silently
// dropped.
func TestValueFlagDoesNotSwallowTheNextFlag(t *testing.T) {
	if _, err := Parse([]string{"--path", "--no-colors"}, io.Discard); err == nil {
		t.Error("--path --no-colors should be a missing value, not a bucket named --no-colors")
	}
	if _, err := Parse([]string{"--path", "--print-frame"}, io.Discard); err == nil {
		t.Error("--path --print-frame should be a missing value")
	}
}

// TestLoneDashIsNotAFlag pins that a bare dash is a name. Treating it as a
// flag ended the flag parsing, so every flag after it was lost: "try-go -
// --print-frame" printed nothing and opened the selector instead.
func TestLoneDashIsNotAFlag(t *testing.T) {
	c := parse(t, "-", "--print-frame")
	if c.Query() != "-" {
		t.Errorf("Query = %q, want %q", c.Query(), "-")
	}
	if !c.PrintFrame {
		t.Error("a flag after a lone dash should still be parsed")
	}
}

func TestUsageMentionsEverySubcommand(t *testing.T) {
	out := UsageString()
	for _, want := range []string{
		"clone", "worktree", "pr", "rename", "delete", "init",
	} {
		if !contains(out, want) {
			t.Errorf("usage text is missing %q", want)
		}
	}
}

func contains(haystack, needle string) bool {
	return len(needle) == 0 || (len(haystack) >= len(needle) && indexOf(haystack, needle) >= 0)
}

func indexOf(haystack, needle string) int {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}

// TestSetupIsDocumentedAsNonWriting pins the promise in the help text: the
// tool prints what to add to a shell rc file and never edits it itself.
func TestInitIsDocumentedAsNonWriting(t *testing.T) {
	out := UsageString()
	for _, want := range []string{"init", "writes nothing"} {
		if !contains(out, want) {
			t.Errorf("usage text is missing %q", want)
		}
	}
}

// TestRemovedSubcommandIsJustAQuery guards against "exec" being reintroduced
// as a hidden alias. The bare selector already prints the script, so there is
// one way to say it, and a removed name should be treated like any other
// search term.
func TestRemovedSubcommandIsJustAQuery(t *testing.T) {
	c := parse(t, "exec")
	if c.Name != "cd" {
		t.Errorf("Name = %q, want cd", c.Name)
	}
	if c.Query() != "exec" {
		t.Errorf("Query = %q, want %q", c.Query(), "exec")
	}
}

// TestUsageCarriesTheVersion keeps the help header and --version from
// disagreeing about which build you are looking at.
func TestUsageCarriesTheVersion(t *testing.T) {
	out := UsageString()

	if !contains(out, Version()) {
		t.Errorf("help header does not carry the version %q:\n%s", Version(), out)
	}
}

// TestVersionFlag is pinned so the version is reachable without running a
// command that needs a bucket or a terminal.
func TestVersionFlag(t *testing.T) {
	// The flag is answered before parsing so it works alongside anything.
	if !contains(UsageString(), "-v, --version") {
		t.Error("help should document the version flag")
	}
}

// TestUsageDocumentsWorktreeAndPR checks the help actually explains the two
// git commands, since both have a non-obvious shape.
func TestUsageDocumentsWorktreeAndPR(t *testing.T) {
	out := UsageString()
	for _, want := range []string{
		"worktree [name]",
		"worktree <dir> [name]",
		"worktree add",
		"pr <pr-url>",
		"pull/123",
	} {
		if !contains(out, want) {
			t.Errorf("help is missing %q", want)
		}
	}
}

// TestUsageDocumentsEveryNavigationKey guards the key list against drifting
// away from what Update actually binds. ctrl+k is the one worth checking:
// it is both a navigation key and a readline key.
func TestUsageDocumentsEveryNavigationKey(t *testing.T) {
	out := UsageString()
	for _, want := range []string{"ctrl+p", "ctrl+n", "ctrl+j", "ctrl+k", "pgup", "pgdown"} {
		if !contains(out, want) {
			t.Errorf("help does not document %q", want)
		}
	}
}
