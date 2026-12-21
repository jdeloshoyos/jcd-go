//go:build windows

package platform

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCanonicalPathRestoresCase(t *testing.T) {
	base := CanonicalPath(t.TempDir())
	real := filepath.Join(base, "MixedCase", "Sub Dir")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}

	got := CanonicalPath(strings.ToLower(real))
	if got != real {
		t.Errorf("CanonicalPath(lower) = %q, want %q", got, real)
	}
	if got := CanonicalPath(real + `\`); got != real {
		t.Errorf("CanonicalPath(trailing sep) = %q, want %q", got, real)
	}
}

func TestCanonicalPathUppercasesDrive(t *testing.T) {
	dir := CanonicalPath(t.TempDir())
	lower := strings.ToLower(dir[:1]) + dir[1:]
	if got := CanonicalPath(lower); got != dir {
		t.Errorf("CanonicalPath(%q) = %q, want %q", lower, got, dir)
	}
	root := strings.ToLower(dir[:3])
	if got := CanonicalPath(root); got != strings.ToUpper(root) {
		t.Errorf("CanonicalPath(%q) = %q, want %q", root, got, strings.ToUpper(root))
	}
}

func TestCanonicalPathKeepsMissingComponents(t *testing.T) {
	base := CanonicalPath(t.TempDir())
	missing := filepath.Join(base, "does-NOT-exist", "Child")
	if got := CanonicalPath(missing); got != missing {
		t.Errorf("CanonicalPath(missing) = %q, want %q", got, missing)
	}
}

func TestCanonicalPathWithFakeLookup(t *testing.T) {
	names := map[string]string{
		`C:\users`:               "Users",
		`C:\Users\jaime`:         "Jaime",
		`C:\Users\Jaime\PROJE~1`: "Projects Folder",
	}
	lookup := func(p string) (string, bool) {
		n, ok := names[p]
		return n, ok
	}
	tests := []struct{ in, want string }{
		{`c:\users\jaime`, `C:\Users\Jaime`},
		{`c:\users\jaime\PROJE~1\x`, `C:\Users\Jaime\Projects Folder\x`},
		{`C:\`, `C:\`},
		{`\\server\share\dir`, `\\server\share\dir`},
		{`relative\path`, `relative\path`},
	}
	for _, tt := range tests {
		if got := canonicalPath(tt.in, lookup); got != tt.want {
			t.Errorf("canonicalPath(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
