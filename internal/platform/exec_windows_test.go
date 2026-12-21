//go:build windows

package platform

import "testing"

func TestIsExecutableExt(t *testing.T) {
	tests := []struct {
		ext, pathExt string
		want         bool
	}{
		{".exe", "", true},
		{".EXE", "", true},
		{".bat", ".COM;.EXE;.BAT", true},
		{".cmd", "", true},
		{".ps1", "", false},              // opens in an editor by default
		{".ps1", ".COM;.EXE;.PS1", true}, // unless the user added it to PATHEXT
		{".exe", " .com ; .exe ", true},  // whitespace tolerated
		{".bat", ".COM;.EXE", false},     // PATHEXT is honoured as configured
		{".msi", ".COM;.EXE", true},      // always-launchable extras
		{".lnk", "", true},
		{".reg", "", true},
		{".txt", "", false},
		{".exe.txt", "", false},
		{"", "", false},
	}
	for _, tt := range tests {
		if got := isExecutableExt(tt.ext, tt.pathExt); got != tt.want {
			t.Errorf("isExecutableExt(%q, %q) = %v, want %v", tt.ext, tt.pathExt, got, tt.want)
		}
	}
}

func TestIsExecutableUsesExtension(t *testing.T) {
	t.Setenv("PATHEXT", ".COM;.EXE;.BAT;.CMD")
	if !IsExecutable(`C:\tools\setup.exe`) {
		t.Error("setup.exe is not executable")
	}
	if IsExecutable(`C:\docs\notes.txt`) {
		t.Error("notes.txt is executable")
	}
	if IsExecutable(`C:\docs\archive.exe.txt`) {
		t.Error("archive.exe.txt is executable (only the last extension counts)")
	}
}
