//go:build !windows

package platform

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
)

// detach starts the program in its own session, so it never reads the
// interface's terminal or receives its signals.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}

// OpenFolder shows dir in the desktop file manager.
func OpenFolder(dir string) error {
	return OpenFile(dir)
}

// OpenTerminal opens a terminal window in dir.
func OpenTerminal(dir string) error {
	if runtime.GOOS == "darwin" {
		return start(dir, "open", "-a", "Terminal", dir)
	}
	programs := []string{"x-terminal-emulator", "gnome-terminal", "konsole", "xterm"}
	if t := os.Getenv("TERMINAL"); t != "" {
		programs = append([]string{t}, programs...)
	}
	for _, p := range programs {
		if resolved, err := exec.LookPath(p); err == nil {
			return start(dir, resolved)
		}
	}
	return ErrNoProgram
}

// OpenEditor opens path in Visual Studio Code.
func OpenEditor(path string) error {
	code, err := exec.LookPath("code")
	if err != nil {
		return ErrNoProgram
	}
	dir := path
	if fi, err := os.Stat(path); err != nil || !fi.IsDir() {
		dir = filepath.Dir(path)
	}
	return start(dir, code, path)
}
