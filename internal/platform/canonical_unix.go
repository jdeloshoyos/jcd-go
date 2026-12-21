//go:build !windows

package platform

import "path/filepath"

// CanonicalPath returns the cleaned path. Unix filesystems are case-sensitive,
// so the given spelling is already the stored one.
func CanonicalPath(path string) string {
	if path == "" {
		return path
	}
	return filepath.Clean(path)
}
