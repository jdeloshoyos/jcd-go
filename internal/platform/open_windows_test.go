//go:build windows

package platform

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestOpenFilePassesPathVerbatim guards against command injection: the path
// must reach the Shell API unchanged, with no command interpreter in between,
// even when the name contains characters that cmd.exe treats specially.
func TestOpenFilePassesPathVerbatim(t *testing.T) {
	dir := t.TempDir()
	names := []string{
		"report&md,INJECTED",
		"my file %USERNAME%.txt",
		"caret^(paren)!bang.txt",
		"café-Δ-日本.txt",
	}

	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(dir, name)

			var gotFile, gotDir string
			old := shellExecute
			shellExecute = func(file, workDir string) error {
				gotFile, gotDir = file, workDir
				return nil
			}
			t.Cleanup(func() { shellExecute = old })

			if err := OpenFile(path); err != nil {
				t.Fatalf("OpenFile: %v", err)
			}
			if gotFile != path {
				t.Errorf("file = %q, want %q (verbatim)", gotFile, path)
			}
			if gotDir != dir {
				t.Errorf("dir = %q, want %q", gotDir, dir)
			}
		})
	}

	if _, err := os.Stat(filepath.Join(dir, "INJECTED")); err == nil {
		t.Fatal("an injected command created the INJECTED directory")
	}
}

func TestOpenFileReportsFailure(t *testing.T) {
	old := shellExecute
	shellExecute = func(string, string) error { return shellExecuteError(31) }
	t.Cleanup(func() { shellExecute = old })

	err := OpenFile(`C:\nowhere\file.unknownext`)
	if err == nil {
		t.Fatal("OpenFile returned nil, want an error")
	}
	if !errors.Is(err, errShellExecute) {
		t.Errorf("error %v does not wrap errShellExecute", err)
	}
	if !strings.Contains(err.Error(), "no application is associated") {
		t.Errorf("error = %q, want the no-association reason", err)
	}
}

func TestShellExecuteError(t *testing.T) {
	tests := []struct {
		ret  uintptr
		want string
	}{
		{33, ""},
		{42, ""},
		{2, "file not found"},
		{3, "path not found"},
		{5, "access denied"},
		{31, "no application is associated"},
		{0, "out of memory"},
		{7, "unknown error"},
	}
	for _, tt := range tests {
		err := shellExecuteError(tt.ret)
		if tt.want == "" {
			if err != nil {
				t.Errorf("shellExecuteError(%d) = %v, want nil", tt.ret, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("shellExecuteError(%d) = %v, want %q", tt.ret, err, tt.want)
		}
	}
}
