//go:build windows

package platform

import (
	"path/filepath"
	"strings"
	"syscall"
)

// CanonicalPath returns path with every existing component spelled as it is
// stored on disk: the drive letter is upper-cased and each folder name takes
// its on-disk case (8.3 short names such as PROGRA~1 are expanded too). Links
// and junctions are not resolved, and components that cannot be looked up
// keep the spelling they were given. This keeps the header, the Quick Access
// history, and the shell's location from showing "c:\users\..." variants of
// the same directory.
func CanonicalPath(path string) string {
	return canonicalPath(path, findName)
}

// findName returns the on-disk name of the last element of path.
func findName(path string) (string, bool) {
	ptr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return "", false
	}
	var data syscall.Win32finddata
	h, err := syscall.FindFirstFile(ptr, &data)
	if err != nil {
		return "", false
	}
	_ = syscall.FindClose(h)
	return syscall.UTF16ToString(data.FileName[:]), true
}

func canonicalPath(path string, lookup func(string) (string, bool)) string {
	if path == "" {
		return path
	}
	clean := filepath.Clean(path)
	vol := filepath.VolumeName(clean)
	if vol == "" || strings.ContainsAny(clean, "*?") {
		return clean
	}
	if len(vol) == 2 && vol[1] == ':' {
		vol = strings.ToUpper(vol)
	}

	cur := vol + `\`
	for _, part := range strings.Split(strings.Trim(clean[len(filepath.VolumeName(clean)):], `\`), `\`) {
		if part == "" {
			continue
		}
		sep := `\`
		if strings.HasSuffix(cur, `\`) {
			sep = ""
		}
		name := part
		if found, ok := lookup(cur + sep + part); ok && found != "" {
			name = found
		}
		cur += sep + name
	}
	return cur
}
