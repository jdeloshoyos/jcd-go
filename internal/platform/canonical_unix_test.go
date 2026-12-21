//go:build !windows

package platform

import "testing"

func TestCanonicalPathIsClean(t *testing.T) {
	if got := CanonicalPath("/tmp/Some/../Dir/"); got != "/tmp/Dir" {
		t.Errorf("CanonicalPath = %q, want /tmp/Dir", got)
	}
	if got := CanonicalPath(""); got != "" {
		t.Errorf("CanonicalPath(\"\") = %q, want empty", got)
	}
}
