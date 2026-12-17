package gituri

import "testing"

func TestParse(t *testing.T) {
	cases := []struct {
		in   string
		want Repo
		ok   bool
	}{
		{"https://github.com/tobi/try", Repo{Host: "github.com", User: "tobi", Name: "try"}, true},
		{"https://github.com/tobi/try.git", Repo{Host: "github.com", User: "tobi", Name: "try"}, true},
		{"https://github.com/tobi/try/", Repo{Host: "github.com", User: "tobi", Name: "try"}, true},
		{"http://gitlab.com/group/sub/proj", Repo{Host: "gitlab.com", User: "group/sub", Name: "proj"}, true},
		{"git@github.com:tobi/try.git", Repo{Host: "github.com", User: "tobi", Name: "try", SSH: true}, true},
		{"github.com:tobi/try", Repo{Host: "github.com", User: "tobi", Name: "try", SSH: true}, true},
		{"ssh://git@github.com/tobi/try.git", Repo{Host: "github.com", User: "tobi", Name: "try", SSH: true}, true},
		{"git://github.com/tobi/try", Repo{Host: "github.com", User: "tobi", Name: "try"}, true},
		{"", Repo{}, false},
		{"just-a-word", Repo{}, false},
		{"some/relative/path", Repo{}, false},
	}
	for _, c := range cases {
		got, ok := Parse(c.in)
		if ok != c.ok {
			t.Errorf("Parse(%q) ok = %v, want %v", c.in, ok, c.ok)
			continue
		}
		if ok && got != c.want {
			t.Errorf("Parse(%q) = %+v, want %+v", c.in, got, c.want)
		}
	}
}

func TestRepoString(t *testing.T) {
	https, _ := Parse("https://github.com/tobi/try")
	if got := https.String(); got != "https://github.com/tobi/try.git" {
		t.Errorf("https String() = %q", got)
	}
	ssh, _ := Parse("git@github.com:tobi/try.git")
	if got := ssh.String(); got != "git@github.com:tobi/try.git" {
		t.Errorf("ssh String() = %q", got)
	}
	if got := ssh.Slug(); got != "tobi-try" {
		t.Errorf("Slug() = %q", got)
	}
}

func TestPRNumber(t *testing.T) {
	cases := []struct {
		in   string
		want int
		ok   bool
	}{
		{"https://github.com/tobi/try/pull/123", 123, true},
		{"https://github.com/tobi/try/pull/7/", 7, true},
		{"tobi/try#456", 456, true},
		{"https://github.com/tobi/try", 0, false},
		{"notarepo#12", 0, false},
		{"https://github.com/tobi/try/pull/0", 0, false},
		{"", 0, false},
	}
	for _, c := range cases {
		got, ok := PRNumber(c.in)
		if ok != c.ok || got != c.want {
			t.Errorf("PRNumber(%q) = (%d,%v), want (%d,%v)", c.in, got, ok, c.want, c.ok)
		}
	}
}
