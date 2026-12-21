// Package integration contains end-to-end tests that exercise the shell
// wrapper contract and the installers.
package integration

import (
	"os"
	"path/filepath"
	"testing"
)

// repoRoot relies on tests running in their package directory, so it also
// works for a test binary built on another system.
func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Clean(filepath.Join(dir, "..", ".."))
}
