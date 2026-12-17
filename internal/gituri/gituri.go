// Package gituri parses the repository URI shapes people actually type:
// https:// URLs, ssh:// URLs, and the bare scp-like form git itself
// accepts, plus the GitHub pull-request variants layered on top.
package gituri

import (
	"regexp"
	"strconv"
	"strings"
)

// Repo is a parsed repository location.
type Repo struct {
	// Host is the git host, e.g. "github.com".
	Host string

	// User is the account or organisation that owns the repo.
	User string

	// Name is the repository name, without a .git suffix.
	Name string

	// SSH is true for the scp-like and ssh:// forms.
	SSH bool
}

// String renders the canonical clone URL for this repo.
func (r Repo) String() string {
	if r.SSH {
		return "git@" + r.Host + ":" + r.User + "/" + r.Name + ".git"
	}
	return "https://" + r.Host + "/" + r.User + "/" + r.Name + ".git"
}

// Slug renders "user-name", used to build dated directory names.
func (r Repo) Slug() string { return r.User + "-" + r.Name }

// The user group is greedy and the repo name takes the final path segment,
// so nested groups like gitlab.com/group/sub/project resolve to
// User="group/sub", Name="project".
var (
	httpsRe = regexp.MustCompile(`^(?:https?://|git://)([^/]+)/(.+)/([^/]+)/?$`)
	sshRe   = regexp.MustCompile(`^ssh://(?:[^@]+@)?([^/]+)/(.+)/([^/]+)/?$`)
	scpRe   = regexp.MustCompile(`^(?:[^@]+@)?([A-Za-z0-9._-]+):(.+)/([^/]+)$`)
)

// Parse extracts a Repo from a URI. The second return is false for input
// that is not recognisably a repository reference, which is how callers
// distinguish "clone this" from "search for this".
func Parse(uri string) (Repo, bool) {
	uri = strings.TrimSpace(uri)
	if uri == "" {
		return Repo{}, false
	}

	if m := httpsRe.FindStringSubmatch(uri); m != nil {
		return Repo{Host: m[1], User: m[2], Name: trimGit(m[3])}, true
	}
	if m := sshRe.FindStringSubmatch(uri); m != nil {
		return Repo{Host: m[1], User: m[2], Name: trimGit(m[3]), SSH: true}, true
	}
	if m := scpRe.FindStringSubmatch(uri); m != nil {
		return Repo{Host: m[1], User: m[2], Name: trimGit(m[3]), SSH: true}, true
	}
	return Repo{}, false
}

// trimGit removes the conventional .git suffix, which is present in clone
// URLs but absent from the human-facing repository name.
func trimGit(name string) string {
	return strings.TrimSuffix(name, ".git")
}

var (
	prPathRe = regexp.MustCompile(`/pull/(\d+)/?$`)
	prHashRe = regexp.MustCompile(`#(\d+)$`)

	// shorthandRe matches the bare "user/repo#123" form, which is not a URI
	// and so does not go through Parse.
	shorthandRe = regexp.MustCompile(`^([A-Za-z0-9._-]+)/([A-Za-z0-9._-]+)$`)
)

// PRNumber extracts a pull-request number from a GitHub pull URL or from
// the "user/repo#123" shorthand. ok is false when the input is not a PR
// reference.
func PRNumber(uri string) (number int, ok bool) {
	uri = strings.TrimSpace(uri)

	if m := prPathRe.FindStringSubmatch(uri); m != nil {
		return positive(m[1])
	}
	if m := prHashRe.FindStringSubmatch(uri); m != nil {
		base := strings.TrimSuffix(uri, m[0])
		if _, isRepo := Parse(base); !isRepo && shorthandRe.MatchString(base) {
			return positive(m[1])
		}
	}
	return 0, false
}

// StripPR removes the "/pull/N" suffix from a pull-request URL so the
// remainder parses as the repository it points at. Input that is not a pull
// URL is returned unchanged.
func StripPR(uri string) string {
	if m := prPathRe.FindStringSubmatch(uri); m != nil {
		return strings.TrimSuffix(uri, m[0])
	}
	if m := prHashRe.FindStringSubmatch(uri); m != nil {
		return strings.TrimSuffix(uri, m[0])
	}
	return uri
}

// ResolvePR parses a pull-request reference into the repository it belongs
// to and the pull request number, handling both the full URL form and the
// "user/repo#123" shorthand.
//
// It exists so callers do not each have to remember that a pull URL must
// have its "/pull/N" suffix stripped before it parses as a repository,
// which is an easy detail to get wrong.
func ResolvePR(uri string) (Repo, int, bool) {
	uri = strings.TrimSpace(uri)

	number, ok := PRNumber(uri)
	if !ok {
		return Repo{}, 0, false
	}

	base := StripPR(uri)
	if repo, ok := Parse(base); ok {
		return repo, number, true
	}
	if m := shorthandRe.FindStringSubmatch(base); m != nil {
		// The shorthand is GitHub's, so that is the host it means.
		return Repo{Host: "github.com", User: m[1], Name: trimGit(m[2])}, number, true
	}
	return Repo{}, 0, false
}

func positive(s string) (int, bool) {
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

// IsRepo reports whether s parses as a repository reference.
func IsRepo(s string) bool {
	_, ok := Parse(s)
	return ok
}
