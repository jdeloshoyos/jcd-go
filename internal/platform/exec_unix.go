//go:build !windows

package platform

import "os"

// IsExecutable reports whether path is a regular file with any execute
// permission bit set, so opening it may run it.
func IsExecutable(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}
