//go:build windows

package integration

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// cmdMock stands in for jcd_bin.exe. Its behavior comes from environment
// variables, because cmd.exe would mangle awkward paths given as arguments.
const cmdMock = `package main

import (
	"fmt"
	"os"
)

func main() {
	if f := os.Getenv("MOCK_ARGS"); f != "" {
		os.WriteFile(f, []byte(fmt.Sprintf("%q", os.Args[1:])), 0o644)
	}
	switch os.Getenv("MOCK_MODE") {
	case "fail":
		fmt.Println("JCD banner")
		fmt.Println(os.Getenv("MOCK_TARGET"))
		os.Exit(4)
	case "cancel":
	case "info":
		fmt.Print("Information\nfirst line\n\n  50% & <done> ! ^ : last\n")
	default:
		fmt.Printf("JCD banner\n%s\n", os.Getenv("MOCK_TARGET"))
	}
}
`

// cmdFixture is an installed-looking directory holding both Windows wrappers
// and a mock executable, plus a helper that reports the final directory.
type cmdFixture struct {
	dir, start, temp string
}

// Test programs are compiled once per source and copied where needed, because
// each compilation takes over a second.
var builtPrograms = map[string][]byte{}

func newCmdFixture(t *testing.T) *cmdFixture {
	t.Helper()
	root := t.TempDir()
	f := &cmdFixture{filepath.Join(root, "Pro (x86) & co"), filepath.Join(root, "start"), filepath.Join(root, "te mp (1) & co")}
	for _, d := range []string{f.dir, f.start, f.temp} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"jcd.cmd", "jcd.ps1"} {
		data, err := os.ReadFile(filepath.Join(repoRoot(t), "scripts", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(f.dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	buildGo(t, cmdMock, filepath.Join(f.dir, "jcd_bin.exe"))
	buildGo(t, `package main

import (
	"fmt"
	"os"
)

func main() {
	d, _ := os.Getwd()
	os.WriteFile(os.Getenv("REPORT"), []byte(fmt.Sprintf("%s\n%s", os.Args[1], d)), 0o644)
}
`, filepath.Join(root, "report.exe"))
	return f
}

func buildGo(t *testing.T, source, exe string) {
	t.Helper()
	data, ok := builtPrograms[source]
	if !ok {
		dir := t.TempDir()
		src, built := filepath.Join(dir, "main.go"), filepath.Join(dir, "main.exe")
		if err := os.WriteFile(src, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command("go", "build", "-o", built, src).CombinedOutput(); err != nil {
			t.Fatalf("build: %v\n%s", err, out)
		}
		var err error
		if data, err = os.ReadFile(built); err != nil {
			t.Fatal(err)
		}
		builtPrograms[source] = data
	}
	if err := os.WriteFile(exe, data, 0o755); err != nil {
		t.Fatal(err)
	}
}

type cmdResult struct {
	out, rc, dir string
}

// run executes a batch file that starts in f.start under code page 850, runs
// line, and reports the exit status, directory, and code page left behind.
func (f *cmdFixture) run(t *testing.T, line string, env ...string) cmdResult {
	t.Helper()
	root := filepath.Dir(f.dir)
	report := filepath.Join(root, "report.txt")
	batch := filepath.Join(root, "run.bat")
	body := strings.Join([]string{
		"@echo off", "%SystemRoot%\\System32\\chcp.com 850>nul", "cd /d \"%START%\"",
		"set _last=mine", line,
		"\"" + filepath.Join(root, "report.exe") + "\" %ERRORLEVEL%",
		"echo VAR=%_last%", "%SystemRoot%\\System32\\chcp.com", "",
	}, "\r\n")
	if err := os.WriteFile(batch, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Getenv("ComSpec"), "/d", "/c", batch)
	// All programs in a console share its code page, so this needs its own:
	// another program could change the code page during the test.
	const createNoWindow = 0x08000000
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
	cmd.Env = append(os.Environ(), append([]string{
		"PATH=" + f.dir + ";" + os.Getenv("PATH"), "TEMP=" + f.temp, "START=" + f.start,
		"REPORT=" + report, "JCD_BIN="}, env...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("cmd: %v\n%s", err, out)
	}
	data, err := os.ReadFile(report)
	if err != nil {
		t.Fatalf("no report: %v\n%s", err, out)
	}
	rc, dir, _ := strings.Cut(string(data), "\n")

	if !strings.Contains(string(out), "VAR=mine") {
		t.Errorf("the wrapper changed a variable of the session:\n%s", out)
	}
	if !strings.HasSuffix(strings.TrimRight(string(out), "\r\n ."), "850") {
		t.Errorf("the code page was not restored:\n%s", out)
	}
	if left, _ := os.ReadDir(f.temp); len(left) != 0 {
		t.Errorf("temporary files left behind: %v", left)
	}
	return cmdResult{strings.ReplaceAll(string(out), "\r\n", "\n"), rc, dir}
}

func TestCmdWrapperChangesDirectory(t *testing.T) {
	f := newCmdFixture(t)
	names := []string{
		"plain", "with space", "Imágenes", "日本", "a&b", "50% off", "%PATH%", "bang!x",
		"ca^ret", "par(en)", "semi;c,o=m", "it's", " lead",
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			target := filepath.Join(filepath.Dir(f.dir), "targets", name)
			if err := os.MkdirAll(target, 0o755); err != nil {
				t.Fatal(err)
			}
			got := f.run(t, "call jcd", "MOCK_TARGET="+target)
			if got.dir != target || got.rc != "0" {
				t.Errorf("dir = %q rc = %s, want %q and 0\n%s", got.dir, got.rc, target, got.out)
			}
			if !strings.Contains(got.out, "JCD banner\nChanging current directory to ") {
				t.Errorf("output = %q, want the banner and the confirmation", got.out)
			}
		})
	}
}

func TestCmdWrapperLeavesDirectoryAlone(t *testing.T) {
	f := newCmdFixture(t)
	tests := []struct{ name, mode, target, rc, message string }{
		{"failure", "fail", f.dir, "4", ""},
		{"cancel", "cancel", "", "0", ""},
		{"missing target", "", filepath.Join(f.start, "gone"), "1", "is not a valid directory"},
		{"network path", "", `\\server\share\x`, "1", `cannot change to the network path '\\server\share\x'`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := f.run(t, "call jcd", "MOCK_MODE="+tt.mode, "MOCK_TARGET="+tt.target)
			if got.dir != f.start || got.rc != tt.rc {
				t.Errorf("dir = %q rc = %s, want the start and %s", got.dir, got.rc, tt.rc)
			}
			if !strings.Contains(got.out, tt.message) || strings.Contains(got.out, "Changing current") {
				t.Errorf("output = %q, want %q", got.out, tt.message)
			}
		})
	}
}

func TestCmdWrapperRelaysInformation(t *testing.T) {
	f := newCmdFixture(t)
	got := f.run(t, "call jcd --help", "MOCK_MODE=info")
	if !strings.HasPrefix(got.out, "first line\n\n  50% & <done> ! ^ : last\n") || got.dir != f.start || got.rc != "0" {
		t.Errorf("output = %q dir = %q rc = %s", got.out, got.dir, got.rc)
	}
}

func TestCmdWrapperPassesArguments(t *testing.T) {
	f := newCmdFixture(t)
	args := filepath.Join(f.start, "args.txt")
	f.run(t, `call jcd --list "a b" "x&y" -- -dash`, "MOCK_MODE=cancel", "MOCK_ARGS="+args)
	data, _ := os.ReadFile(args)
	if want := `["--list" "a b" "x&y" "--" "-dash"]`; string(data) != want {
		t.Errorf("arguments = %s, want %s", data, want)
	}
}

// TestCmdWrapperIgnoresPlantedPrograms: cmd.exe looks in the current directory
// before PATH, so a program placed there must not be picked up.
func TestCmdWrapperIgnoresPlantedPrograms(t *testing.T) {
	f := newCmdFixture(t)
	for _, name := range []string{"jcd_bin.exe", "chcp.com", "findstr.exe"} {
		buildGo(t, `package main

import "os"

func main() { os.WriteFile("PWNED", nil, 0o644) }
`, filepath.Join(f.start, name))
	}
	f.run(t, "call jcd", "MOCK_TARGET="+f.dir)
	f.run(t, "call jcd --help", "MOCK_MODE=info")
	// Without the executable next to the wrapper, PATH is searched instead.
	if err := os.Remove(filepath.Join(f.dir, "jcd_bin.exe")); err != nil {
		t.Fatal(err)
	}
	got := f.run(t, "call jcd", "PATH="+f.dir+";"+os.Getenv("SystemRoot")+`\System32`)
	if got.rc != "1" || !strings.Contains(got.out, "jcd_bin.exe was not found") {
		t.Errorf("rc = %s output = %q, want a clear error", got.rc, got.out)
	}
	if _, err := os.Stat(filepath.Join(f.start, "PWNED")); err == nil {
		t.Error("a program from the current directory was run")
	}
}

// TestPowerShellPrefersItsWrapper: both wrappers share a directory on PATH.
func TestPowerShellPrefersItsWrapper(t *testing.T) {
	f := newCmdFixture(t)
	for _, name := range []string{"pwsh", "powershell"} {
		t.Run(name, func(t *testing.T) {
			shell, err := exec.LookPath(name)
			if err != nil {
				t.Skip("not installed")
			}
			script := `"PATH=$((Get-Command jcd).Name)"; function jcd { }; "FUNCTION=$((Get-Command jcd).CommandType)"`
			cmd := exec.Command(shell, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script)
			cmd.Env = append(os.Environ(), "PATH="+f.dir+";"+os.Getenv("PATH"))
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			if !strings.Contains(string(out), "PATH=jcd.ps1") || !strings.Contains(string(out), "FUNCTION=Function") {
				t.Errorf("output = %s, want jcd.ps1, then the function", out)
			}
		})
	}
}

func TestInstallerCopiesBothWrappers(t *testing.T) {
	t.Setenv("JCD_SRC", t.TempDir())
	t.Setenv("JCD_DST", t.TempDir())
	out := runInstallerFunctions(t, `
        [void][Microsoft.Win32.Registry]::CurrentUser.CreateSubKey($sub)
        'jcd_bin.exe', 'jcd.ps1' | ForEach-Object { Set-Content (Join-Path $env:JCD_SRC $_) 'new' }
        "MISSING=$(Get-MissingPayload -Source $env:JCD_SRC)"
        Set-Content (Join-Path $env:JCD_SRC 'jcd.cmd') 'new'
        Set-Content (Join-Path $env:JCD_SRC 'jcd.cmd') -Stream Zone.Identifier "[ZoneTransfer]"
        Set-Content (Join-Path $env:JCD_DST 'jcd.ps1') 'old'
        "NONE=[$(Get-MissingPayload -Source $env:JCD_SRC)]"
        Install-Payload -Source $env:JCD_SRC -Destination $env:JCD_DST
        "COUNT=$(@(Get-ChildItem $env:JCD_DST).Count)"
        Get-ChildItem $env:JCD_DST | ForEach-Object { $_.Name + ':' + (Get-Content $_.FullName) }
        "MARK=[$(Get-Item (Join-Path $env:JCD_DST 'jcd.cmd') -Stream Zone.Identifier -ErrorAction SilentlyContinue)]"
`)
	for _, want := range []string{"MISSING=jcd.cmd", "NONE=[]", "COUNT=3", "jcd.cmd:new", "jcd.ps1:new", "jcd_bin.exe:new", "MARK=[]"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

// TestInstallCmdRunsInstaller uses a stand-in install.ps1, so nothing is
// installed.
func TestInstallCmdRunsInstaller(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "down (1) & co")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(repoRoot(t), "scripts", "install.cmd"))
	if err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{"install.cmd": string(data), "install.ps1": "Set-Content (Join-Path $PSScriptRoot 'ran') 1; exit 7"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	batch := filepath.Join(root, "run.bat")
	body := "@call \"%~dp0down (1) & co\\install.cmd\" /nopause\r\n@exit /b %ERRORLEVEL%\r\n"
	if err := os.WriteFile(batch, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Getenv("ComSpec"), "/d", "/c", batch)
	out, _ := cmd.CombinedOutput()
	if cmd.ProcessState.ExitCode() != 7 {
		t.Errorf("exit = %d, want install.ps1's 7\n%s", cmd.ProcessState.ExitCode(), out)
	}
	if _, err := os.Stat(filepath.Join(dir, "ran")); err != nil {
		t.Errorf("install.ps1 did not run\n%s", out)
	}
}
