package platform

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestRunOpenerExpandsPlaceholderPerArgument(t *testing.T) {
	var got *exec.Cmd
	old := startDetached
	startDetached = func(cmd *exec.Cmd) error { got = cmd; return nil }
	t.Cleanup(func() { startDetached = old })

	// Use the test binary itself as a program that certainly exists.
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	target := filepath.Join("some dir", "a;b & c")
	dir := t.TempDir()
	if err := RunOpener([]string{self, "--open={path}", "{path}", "x"}, target, dir); err != nil {
		t.Fatal(err)
	}
	want := []string{self, "--open=" + target, target, "x"}
	if !slices.Equal(got.Args, want) {
		t.Errorf("args = %q, want %q", got.Args, want)
	}
	if got.Dir != dir {
		t.Errorf("dir = %q, want %q", got.Dir, dir)
	}
}

func TestRunOpenerErrors(t *testing.T) {
	old := startDetached
	startDetached = func(*exec.Cmd) error { t.Fatal("nothing should start"); return nil }
	t.Cleanup(func() { startDetached = old })

	if err := RunOpener(nil, "x", ""); err != ErrNoProgram {
		t.Errorf("empty argv: err = %v", err)
	}
	if err := RunOpener([]string{"jcd-no-such-program-xyz"}, "x", ""); err == nil {
		t.Error("missing program: no error")
	}
}

func TestRunOpenerIgnoresCurrentDirectory(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("current-directory lookup is a Windows concern")
	}
	old := startDetached
	startDetached = func(*exec.Cmd) error { t.Fatal("a program from the current directory was started"); return nil }
	t.Cleanup(func() { startDetached = old })

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "planted.exe"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	t.Setenv("PATH", "")
	if err := RunOpener([]string{"planted"}, "x", dir); err == nil {
		t.Error("RunOpener resolved a program from the current directory")
	}
}
