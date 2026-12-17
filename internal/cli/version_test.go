package cli

import "testing"

// TestResolveVersion covers the build-info fallback: a `go install` build has
// no link-time stamp but does carry the module version in its build info, so
// it should report the tag it was installed from rather than "dev".
func TestResolveVersion(t *testing.T) {
	tests := []struct {
		name      string
		stamped   string
		buildInfo string
		want      string
	}{
		{
			name:      "stamp wins without build info",
			stamped:   "0.1.0",
			buildInfo: "",
			want:      "0.1.0",
		},
		{
			name:      "stamp wins over a tagged build info",
			stamped:   "0.1.0",
			buildInfo: "v0.1.0",
			want:      "0.1.0",
		},
		{
			name:      "stamp wins over devel build info",
			stamped:   "0.1.0",
			buildInfo: "(devel)",
			want:      "0.1.0",
		},
		{
			name:      "dev with no build info stays dev",
			stamped:   "dev",
			buildInfo: "",
			want:      "dev",
		},
		{
			name:      "dev with devel build info stays dev",
			stamped:   "dev",
			buildInfo: "(devel)",
			want:      "dev",
		},
		{
			name:      "dev falls back to the module version",
			stamped:   "dev",
			buildInfo: "v0.1.0",
			want:      "v0.1.0",
		},
		{
			name:      "dev falls back to a pseudo-version",
			stamped:   "dev",
			buildInfo: "v0.1.1-0.20260101000000-abcdef123456",
			want:      "v0.1.1-0.20260101000000-abcdef123456",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Helper()
			if got := resolveVersion(tt.stamped, tt.buildInfo); got != tt.want {
				t.Errorf("resolveVersion(%q, %q) = %q, want %q", tt.stamped, tt.buildInfo, got, tt.want)
			}
		})
	}
}
