//go:build !windows

package platform

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsExecutable(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "run.sh")
	plain := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(script, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plain, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	if !IsExecutable(script) {
		t.Error("run.sh (0755) is not executable")
	}
	if IsExecutable(plain) {
		t.Error("notes.txt (0644) is executable")
	}
	if IsExecutable(dir) {
		t.Error("a directory is executable")
	}
	if IsExecutable(filepath.Join(dir, "missing")) {
		t.Error("a missing file is executable")
	}
}
