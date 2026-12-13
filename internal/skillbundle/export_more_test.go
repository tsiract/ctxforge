package skillbundle

import (
	"path/filepath"
	"testing"
)

func TestSafePath(t *testing.T) {
	cases := []struct {
		in   string
		want bool
	}{
		{"a.md", true},
		{"dir/a.md", true},
		{"dir/sub/a.md", true},
		{"", false},
		{"a\\b.md", false},
		{"/abs.md", false},
		{"dir/../a.md", false},
		{"dir//a.md", false},
		{"dir/./a.md", false},
		{".", false},
		{"..", false},
	}
	for _, c := range cases {
		if got := safePath(c.in); got != c.want {
			t.Errorf("safePath(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestWriteMissingParent(t *testing.T) {
	// A nonexistent parent directory fails at the Lstat check before the archive
	// is built.
	path := filepath.Join(t.TempDir(), "nope", "skill.zip")
	if _, err := Write(path); err == nil {
		t.Fatal("expected an error for a missing parent directory")
	}
}
