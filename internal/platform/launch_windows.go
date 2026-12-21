//go:build windows

package platform

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

const (
	createNewConsole      = 0x00000010
	createNewProcessGroup = 0x00000200
)

// detach gives console programs their own window, so they never draw over the
// interface or receive its Ctrl+C. GUI programs ignore the flag.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNewConsole | createNewProcessGroup}
}

// OpenFolder shows dir in File Explorer.
func OpenFolder(dir string) error {
	return shellExecute(dir, dir)
}

// OpenTerminal opens a terminal window in dir: Windows Terminal when it is
// installed, otherwise PowerShell. The directory is passed as the working
// directory, never as an argument, because Windows Terminal treats ';' in its
// arguments as a command separator.
func OpenTerminal(dir string) error {
	if wt, err := exec.LookPath("wt.exe"); err == nil {
		return start(dir, wt, "-d", ".")
	}
	for _, shell := range []string{"pwsh.exe", "powershell.exe"} {
		if p, err := exec.LookPath(shell); err == nil {
			return start(dir, p, "-NoLogo")
		}
	}
	return ErrNoProgram
}

// OpenEditor opens path in Visual Studio Code. It starts Code.exe directly and
// never the code.cmd script on PATH, which cmd.exe would parse and which would
// therefore interpret characters such as '&' and '%' in the path.
func OpenEditor(path string) error {
	exe := vsCodeExe()
	if exe == "" {
		return ErrNoProgram
	}
	dir := path
	if fi, err := os.Stat(path); err != nil || !fi.IsDir() {
		dir = filepath.Dir(path)
	}
	return start(dir, exe, path)
}

// vsCodeExe locates Code.exe: next to the bin\code.cmd found on PATH, or in
// the per-user and machine-wide default install folders.
func vsCodeExe() string {
	var candidates []string
	if script, err := exec.LookPath("code"); err == nil {
		if bin := filepath.Dir(script); strings.EqualFold(filepath.Base(bin), "bin") {
			candidates = append(candidates, filepath.Join(filepath.Dir(bin), "Code.exe"))
		}
	}
	if d := os.Getenv("LOCALAPPDATA"); d != "" {
		candidates = append(candidates, filepath.Join(d, "Programs", "Microsoft VS Code", "Code.exe"))
	}
	if d := os.Getenv("ProgramFiles"); d != "" {
		candidates = append(candidates, filepath.Join(d, "Microsoft VS Code", "Code.exe"))
	}
	for _, c := range candidates {
		if fi, err := os.Stat(c); err == nil && fi.Mode().IsRegular() {
			return c
		}
	}
	return ""
}
