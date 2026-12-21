//go:build linux

package integration

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// linuxPackage lays out an extracted release with a mock executable and
// returns it with a throwaway home directory.
func linuxPackage(t *testing.T) (pkg, home string) {
	t.Helper()
	if runtime.GOARCH != "amd64" {
		t.Skip("the release targets amd64")
	}
	root := t.TempDir()
	pkg, home = filepath.Join(root, "pack age"), filepath.Join(root, "ho me")
	for _, d := range []string{pkg, home} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(pkg, "install.sh"), readScript(t, "install.sh"), 0o755)
	writeFile(t, filepath.Join(pkg, "jcd.sh"), readScript(t, "jcd.sh"), 0o644)
	writeFile(t, filepath.Join(pkg, "jcd_bin"), bashMock, 0o644)
	return pkg, home
}

func runLinuxInstaller(t *testing.T, pkg, home string) (string, error) {
	t.Helper()
	cmd := exec.Command(filepath.Join(pkg, "install.sh"))
	cmd.Env = append(os.Environ(), "HOME="+home, "MOCK_MODE=info")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func mustInstall(t *testing.T, pkg, home string) string {
	t.Helper()
	out, err := runLinuxInstaller(t, pkg, home)
	if err != nil {
		t.Fatalf("install: %v\n%s", err, out)
	}
	return out
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestLinuxInstallerFreshInstall(t *testing.T) {
	pkg, home := linuxPackage(t)
	mustInstall(t, pkg, home)

	dir := filepath.Join(home, ".local/share/jcd")
	for name, mode := range map[string]os.FileMode{"jcd_bin": 0o755, "jcd.sh": 0o644} {
		if info, err := os.Stat(filepath.Join(dir, name)); err != nil || info.Mode().Perm() != mode {
			t.Errorf("%s: info = %v err = %v, want mode %o", name, info, err, mode)
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 2 {
		t.Errorf("installed files = %v, want only the two", entries)
	}

	// A new interactive shell must have a working jcd function.
	cmd := exec.Command("bash", "--rcfile", filepath.Join(home, ".bashrc"), "-i", "-c", `jcd && echo "PWD=$PWD"`)
	cmd.Env = append(os.Environ(), "HOME="+home, "JCD_BIN=", "MOCK_MODE=", "MOCK_TARGET="+pkg)
	if out, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(out), "PWD="+pkg+"\n") {
		t.Errorf("jcd in a new shell: %v\n%s", err, out)
	}
}

func TestLinuxInstallerUpgrade(t *testing.T) {
	pkg, home := linuxPackage(t)
	bashrc := filepath.Join(home, ".bashrc")
	real := filepath.Join(home, "dotfiles-bashrc")
	config := filepath.Join(home, ".config/jcd/tracked.json")
	if err := os.MkdirAll(filepath.Dir(config), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, config, "history", 0o600)
	writeFile(t, real, "export MINE=1 # no final newline", 0o600)
	if err := os.Symlink(real, bashrc); err != nil {
		t.Fatal(err)
	}

	mustInstall(t, pkg, home)
	first := read(t, bashrc)
	if !strings.HasPrefix(first, "export MINE=1 # no final newline\n\n# JCD integration\n") {
		t.Errorf(".bashrc = %q, want the old contents, then the block", first)
	}

	writeFile(t, filepath.Join(pkg, "jcd_bin"), bashMock+"# v2\n", 0o644)
	out := mustInstall(t, pkg, home)
	if read(t, bashrc) != first || !strings.Contains(out, "already configured") {
		t.Errorf("the second install changed .bashrc:\n%s\n%s", read(t, bashrc), out)
	}
	if !strings.HasSuffix(read(t, filepath.Join(home, ".local/share/jcd/jcd_bin")), "# v2\n") {
		t.Error("the program was not upgraded")
	}
	if info, err := os.Lstat(bashrc); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Errorf(".bashrc is no longer a symbolic link: %v %v", info, err)
	}
	if info, err := os.Stat(real); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf(".bashrc permissions changed: %v %v", info, err)
	}
	if read(t, config) != "history" {
		t.Error("the history was changed")
	}
}

func TestLinuxInstallerRefusesBeforeChanging(t *testing.T) {
	t.Run("missing file", func(t *testing.T) {
		pkg, home := linuxPackage(t)
		if err := os.Remove(filepath.Join(pkg, "jcd.sh")); err != nil {
			t.Fatal(err)
		}
		checkRefused(t, pkg, home, "jcd.sh was not found")
	})
	t.Run("other architecture", func(t *testing.T) {
		pkg, home := linuxPackage(t)
		fake := t.TempDir()
		writeFile(t, filepath.Join(fake, "uname"), "#!/bin/sh\n[ \"$1\" = -s ] && echo Linux || echo aarch64\n", 0o755)
		t.Setenv("PATH", fake+":"+os.Getenv("PATH"))
		checkRefused(t, pkg, home, "this system is Linux aarch64")
	})
}

func checkRefused(t *testing.T, pkg, home, message string) {
	t.Helper()
	out, err := runLinuxInstaller(t, pkg, home)
	if err == nil || !strings.Contains(out, message) {
		t.Errorf("err = %v output = %s, want %q", err, out, message)
	}
	if entries, _ := os.ReadDir(home); len(entries) != 0 {
		t.Errorf("the home directory was changed: %v", entries)
	}
}
