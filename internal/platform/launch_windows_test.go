//go:build windows

package platform

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// captureStart records the commands that would be started.
func captureStart(t *testing.T) *[]*exec.Cmd {
	t.Helper()
	var got []*exec.Cmd
	old := startDetached
	startDetached = func(cmd *exec.Cmd) error {
		got = append(got, cmd)
		return nil
	}
	t.Cleanup(func() { startDetached = old })
	return &got
}

// isolatePath points PATH at dir only, so lookups see exactly the fakes.
func isolatePath(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("PATH", dir)
	t.Setenv("PATHEXT", ".COM;.EXE;.BAT;.CMD")
	t.Setenv("LOCALAPPDATA", "")
	t.Setenv("ProgramFiles", "")
}

func touch(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestOpenTerminalPassesDirectoryAsWorkingDirectory(t *testing.T) {
	bin := t.TempDir()
	touch(t, filepath.Join(bin, "wt.exe"))
	isolatePath(t, bin)
	got := captureStart(t)

	// ';' separates commands for Windows Terminal; '&' and '%' are special to
	// cmd.exe. None of them may reach a command line.
	dir := filepath.Join(t.TempDir(), "a;b&c %X%")
	if err := OpenTerminal(dir); err != nil {
		t.Fatal(err)
	}
	if len(*got) != 1 {
		t.Fatalf("started %d commands, want 1", len(*got))
	}
	cmd := (*got)[0]
	if !strings.EqualFold(cmd.Path, filepath.Join(bin, "wt.exe")) {
		t.Errorf("program = %q, want wt.exe from PATH", cmd.Path)
	}
	if cmd.Dir != dir {
		t.Errorf("working directory = %q, want %q", cmd.Dir, dir)
	}
	if want := []string{cmd.Args[0], "-d", "."}; !slices.Equal(cmd.Args, want) {
		t.Errorf("args = %q, want %q (no path argument)", cmd.Args, want)
	}
	if cmd.SysProcAttr == nil {
		// detach is applied by the real startDetached; check it directly.
		detach(cmd)
	}
	if cmd.SysProcAttr.CreationFlags&createNewConsole == 0 {
		t.Error("the terminal does not get its own console")
	}
}

func TestOpenTerminalFallsBackToPowerShell(t *testing.T) {
	bin := t.TempDir()
	touch(t, filepath.Join(bin, "powershell.exe"))
	isolatePath(t, bin)
	got := captureStart(t)

	dir := t.TempDir()
	if err := OpenTerminal(dir); err != nil {
		t.Fatal(err)
	}
	if cmd := (*got)[0]; !strings.EqualFold(filepath.Base(cmd.Path), "powershell.exe") || cmd.Dir != dir {
		t.Errorf("fallback = %q in %q", cmd.Path, cmd.Dir)
	}
}

func TestOpenTerminalWithoutProgram(t *testing.T) {
	isolatePath(t, t.TempDir())
	captureStart(t)
	if err := OpenTerminal(t.TempDir()); err != ErrNoProgram {
		t.Errorf("err = %v, want ErrNoProgram", err)
	}
}

func TestOpenEditorStartsCodeExeNotScript(t *testing.T) {
	install := t.TempDir()
	touch(t, filepath.Join(install, "bin", "code.cmd"))
	touch(t, filepath.Join(install, "Code.exe"))
	isolatePath(t, filepath.Join(install, "bin"))
	got := captureStart(t)

	target := filepath.Join(t.TempDir(), "proj & co %PATH%")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := OpenEditor(target); err != nil {
		t.Fatal(err)
	}
	cmd := (*got)[0]
	if !strings.EqualFold(cmd.Path, filepath.Join(install, "Code.exe")) {
		t.Errorf("program = %q, want Code.exe (never code.cmd)", cmd.Path)
	}
	if want := []string{cmd.Args[0], target}; !slices.Equal(cmd.Args, want) {
		t.Errorf("args = %q, want %q", cmd.Args, want)
	}
	if cmd.Dir != target {
		t.Errorf("dir = %q, want %q", cmd.Dir, target)
	}
}

func TestOpenEditorFileRunsInItsFolder(t *testing.T) {
	local := t.TempDir()
	touch(t, filepath.Join(local, "Programs", "Microsoft VS Code", "Code.exe"))
	isolatePath(t, t.TempDir())
	t.Setenv("LOCALAPPDATA", local)
	got := captureStart(t)

	file := filepath.Join(t.TempDir(), "notes.txt")
	touch(t, file)
	if err := OpenEditor(file); err != nil {
		t.Fatal(err)
	}
	if cmd := (*got)[0]; cmd.Dir != filepath.Dir(file) || cmd.Args[1] != file {
		t.Errorf("cmd = %q in %q", cmd.Args, cmd.Dir)
	}
}

func TestOpenEditorWithoutCode(t *testing.T) {
	isolatePath(t, t.TempDir())
	captureStart(t)
	if err := OpenEditor(t.TempDir()); err != ErrNoProgram {
		t.Errorf("err = %v, want ErrNoProgram", err)
	}
}

func TestOpenFolderUsesShellExecute(t *testing.T) {
	var gotFile string
	old := shellExecute
	shellExecute = func(file, _ string) error { gotFile = file; return nil }
	t.Cleanup(func() { shellExecute = old })

	dir := `C:\a&b`
	if err := OpenFolder(dir); err != nil || gotFile != dir {
		t.Errorf("OpenFolder passed %q (err %v), want %q", gotFile, err, dir)
	}
}

func TestCopyTextRoundTrip(t *testing.T) {
	previous, err := readClipboardText()
	if err != nil {
		t.Skipf("clipboard unavailable: %v", err)
	}
	t.Cleanup(func() { _ = CopyText(previous) })

	want := `C:\Users\café\日本 & "quotes"`
	if err := CopyText(want); err != nil {
		t.Fatalf("CopyText: %v", err)
	}
	got, err := readClipboardText()
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("clipboard = %q, want %q", got, want)
	}
}
