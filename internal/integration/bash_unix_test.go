//go:build linux || darwin

package integration

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// bashMock stands in for jcd_bin.
const bashMock = `#!/bin/sh
if [ -n "$MOCK_ARGS" ]; then for a in "$@"; do printf '[%s]' "$a"; done >"$MOCK_ARGS"; fi
case "$MOCK_MODE" in
fail) printf 'JCD banner\n%s\n' "$MOCK_TARGET"; exit 4 ;;
cancel) ;;
info) printf 'Information\nfirst line\n\n  50%% & $HOME \\n last\n\n' ;;
*) printf 'JCD banner\n%s\n' "$MOCK_TARGET" ;;
esac
`

func writeFile(t *testing.T, path, body string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func readScript(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "scripts", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

type bashFixture struct {
	dir, start string
}

func newBashFixture(t *testing.T) *bashFixture {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := &bashFixture{filepath.Join(root, "in stall"), filepath.Join(root, "start")}
	for _, d := range []string{f.dir, f.start} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(f.dir, "jcd.sh"), readScript(t, "jcd.sh"), 0o644)
	writeFile(t, filepath.Join(f.dir, "jcd_bin"), bashMock, 0o755)
	return f
}

// run sources the wrapper in f.start and runs line. The shell is strict (-u)
// to prove that the function works under it.
func (f *bashFixture) run(t *testing.T, line string, env ...string) (stdout, stderr, rc, dir string) {
	t.Helper()
	report := filepath.Join(filepath.Dir(f.dir), "report")
	script := `set -u; . "$WRAPPER"; cd "$START"
` + line + `
printf '%s\n%s' "$?" "$PWD" >"$REPORT"`
	cmd := exec.Command("bash", "--norc", "--noprofile", "-c", script)
	cmd.Env = append(os.Environ(), append([]string{
		"WRAPPER=" + filepath.Join(f.dir, "jcd.sh"), "START=" + f.start, "REPORT=" + report,
		"JCD_BIN=", "MOCK_MODE=", "MOCK_ARGS=", "MOCK_TARGET=",
	}, env...)...)
	var out, errOut strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		t.Fatalf("bash: %v\n%s", err, errOut.String())
	}
	data, err := os.ReadFile(report)
	if err != nil {
		t.Fatal(err)
	}
	rc, dir, _ = strings.Cut(string(data), "\n")
	return out.String(), errOut.String(), rc, dir
}

func TestBashWrapperChangesDirectory(t *testing.T) {
	f := newBashFixture(t)
	names := []string{
		"plain", "with space", "Imágenes", "日本", "a&b;c", "$HOME", "`id`", `back\slash`,
		`quo"te's`, "*", "-dash", "%s", "trailing ", "dot.", "Information",
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			target := filepath.Join(filepath.Dir(f.dir), "targets", name)
			if err := os.MkdirAll(target, 0o755); err != nil {
				t.Fatal(err)
			}
			out, errOut, rc, dir := f.run(t, "jcd", "MOCK_TARGET="+target)
			if dir != target || rc != "0" || errOut != "" {
				t.Errorf("dir = %q rc = %s stderr = %q, want %q", dir, rc, errOut, target)
			}
			if want := "JCD banner\nChanging current directory to " + target + "\n"; out != want {
				t.Errorf("output = %q, want %q", out, want)
			}
		})
	}
}

func TestBashWrapperGoesBack(t *testing.T) {
	f := newBashFixture(t)
	if _, _, rc, dir := f.run(t, "jcd; cd - >/dev/null", "MOCK_TARGET="+f.dir); dir != f.start || rc != "0" {
		t.Errorf("cd - went to %q (rc %s), want %q", dir, rc, f.start)
	}
}

func TestBashWrapperLeavesDirectoryAlone(t *testing.T) {
	f := newBashFixture(t)
	tests := []struct{ name, mode, target, rc, message string }{
		{"failure", "fail", f.dir, "4", ""},
		{"cancel", "cancel", "", "0", ""},
		{"missing target", "", f.start + "/gone", "1", "is not a valid directory"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, errOut, rc, dir := f.run(t, "jcd", "MOCK_MODE="+tt.mode, "MOCK_TARGET="+tt.target)
			if dir != f.start || rc != tt.rc || strings.Contains(out, "Changing") || !strings.Contains(errOut, tt.message) {
				t.Errorf("dir = %q rc = %s stdout = %q stderr = %q", dir, rc, out, errOut)
			}
		})
	}
}

// TestBashWrapperSurvivesErrexit: a failing jcd must not end a "set -e" shell
// before the caller can handle the status.
func TestBashWrapperSurvivesErrexit(t *testing.T) {
	f := newBashFixture(t)
	out, _, _, _ := f.run(t, `set -e; s=0; jcd || s=$?; echo "s=$s"; set +e`, "MOCK_MODE=fail")
	if out != "s=4\n" {
		t.Errorf("output = %q, want s=4", out)
	}
}

func TestBashWrapperRelaysInformation(t *testing.T) {
	f := newBashFixture(t)
	out, _, rc, dir := f.run(t, "jcd --help", "MOCK_MODE=info")
	if want := "first line\n\n  50% & $HOME \\n last\n\n"; out != want || rc != "0" || dir != f.start {
		t.Errorf("output = %q rc = %s dir = %q, want %q", out, rc, dir, want)
	}
}

func TestBashWrapperPassesArguments(t *testing.T) {
	f := newBashFixture(t)
	args := filepath.Join(f.start, "args")
	f.run(t, `jcd --list 'a b' '*' '' -- -dash`, "MOCK_MODE=cancel", "MOCK_ARGS="+args)
	data, _ := os.ReadFile(args)
	if want := "[--list][a b][*][][--][-dash]"; string(data) != want {
		t.Errorf("arguments = %s, want %s", data, want)
	}
}

func TestBashWrapperFindsExecutable(t *testing.T) {
	f := newBashFixture(t)
	bin := filepath.Join(f.dir, "jcd_bin")
	other := filepath.Join(f.start, "other")
	if err := os.Rename(bin, other); err != nil {
		t.Fatal(err)
	}
	if _, errOut, rc, _ := f.run(t, "jcd"); rc != "1" || !strings.Contains(errOut, "jcd_bin was not found") {
		t.Errorf("rc = %s stderr = %q, want a clear error", rc, errOut)
	}
	if _, _, _, dir := f.run(t, "jcd", "JCD_BIN="+other, "MOCK_TARGET="+f.dir); dir != f.dir {
		t.Errorf("JCD_BIN was not used: dir = %q", dir)
	}
	if err := os.Rename(other, filepath.Join(f.start, "jcd_bin")); err != nil {
		t.Fatal(err)
	}
	if _, _, _, dir := f.run(t, "jcd", "PATH="+f.start+":"+os.Getenv("PATH"), "MOCK_TARGET="+f.dir); dir != f.dir {
		t.Errorf("PATH was not searched: dir = %q", dir)
	}
}
