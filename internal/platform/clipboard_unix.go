//go:build !windows

package platform

import (
	"os/exec"
	"runtime"
	"strings"
)

// CopyText places s on the clipboard using the platform's clipboard tool. It
// returns ErrNoProgram when none is available; callers may then fall back to
// the terminal's own clipboard support (OSC 52).
func CopyText(s string) error {
	var tools [][]string
	if runtime.GOOS == "darwin" {
		tools = [][]string{{"pbcopy"}}
	} else {
		tools = [][]string{
			{"wl-copy"},
			{"xclip", "-selection", "clipboard"},
			{"xsel", "--clipboard", "--input"},
		}
	}
	for _, t := range tools {
		if _, err := exec.LookPath(t[0]); err != nil {
			continue
		}
		cmd := exec.Command(t[0], t[1:]...)
		cmd.Stdin = strings.NewReader(s)
		return cmd.Run()
	}
	return ErrNoProgram
}
