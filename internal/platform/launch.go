package platform

import (
	"errors"
	"os/exec"
	"strings"
)

// ErrNoProgram reports that no suitable program was found for an action.
var ErrNoProgram = errors.New("no suitable program found")

// PathPlaceholder is replaced by the target path in custom opener arguments.
const PathPlaceholder = "{path}"

// startDetached starts cmd without waiting for it and without sharing the
// terminal the interface is drawn on. Tests replace it to observe the command
// without starting anything.
var startDetached = func(cmd *exec.Cmd) error {
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// RunOpener starts a user-configured opener: argv[0] is the program, and every
// occurrence of PathPlaceholder in the arguments is replaced by target. The
// program runs in dir. No shell is involved: each argument reaches the program
// as one argument, whatever characters the path contains.
func RunOpener(argv []string, target, dir string) error {
	if len(argv) == 0 || argv[0] == "" {
		return ErrNoProgram
	}
	args := make([]string, len(argv)-1)
	for i, a := range argv[1:] {
		args[i] = strings.ReplaceAll(a, PathPlaceholder, target)
	}
	return start(dir, argv[0], args...)
}

// start resolves program on PATH (never in the current directory) and starts
// it detached in dir.
func start(dir, program string, args ...string) error {
	cmd := exec.Command(program, args...)
	if cmd.Err != nil {
		return cmd.Err
	}
	cmd.Dir = dir
	return startDetached(cmd)
}
