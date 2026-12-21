//go:build windows

package platform

import (
	"os"
	"path/filepath"
	"strings"
)

// defaultPathExt is the Windows default for PATHEXT, used when the variable is
// not set.
const defaultPathExt = ".COM;.EXE;.BAT;.CMD;.VBS;.VBE;.JS;.JSE;.WSF;.WSH;.MSC"

// extraLaunchExts are file types that are not in PATHEXT but whose default
// action still runs code or changes the system: installers, screen savers,
// Control Panel items, HTML applications, shortcuts, and registry imports.
var extraLaunchExts = []string{".msi", ".msp", ".scr", ".cpl", ".hta", ".pif", ".lnk", ".reg"}

// IsExecutable reports whether opening path with its default handler would
// launch a program: its extension is listed in PATHEXT (or the Windows default
// when PATHEXT is unset) or is one of a few other launchable types.
func IsExecutable(path string) bool {
	return isExecutableExt(filepath.Ext(path), os.Getenv("PATHEXT"))
}

func isExecutableExt(ext, pathExt string) bool {
	if ext == "" {
		return false
	}
	if strings.TrimSpace(pathExt) == "" {
		pathExt = defaultPathExt
	}
	for _, e := range strings.Split(pathExt, ";") {
		if e = strings.TrimSpace(e); e != "" && strings.EqualFold(e, ext) {
			return true
		}
	}
	for _, e := range extraLaunchExts {
		if strings.EqualFold(e, ext) {
			return true
		}
	}
	return false
}
