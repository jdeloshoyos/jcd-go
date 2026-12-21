//go:build windows

package integration

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// runInstallerFunctions dot-sources scripts/install.ps1 (which then only
// defines its functions) and runs body against a throwaway registry key under
// HKCU\Software, so the real user PATH is never touched. The key is deleted
// afterwards.
func runInstallerFunctions(t *testing.T, body string) string {
	t.Helper()
	shell := findPowerShell(t)
	installer := filepath.Join(repoRoot(t), "scripts", "install.ps1")
	if _, err := os.Stat(installer); err != nil {
		t.Fatalf("installer not found: %v", err)
	}
	subKey := fmt.Sprintf(`Software\JCD-Test-%d`, time.Now().UnixNano())

	script := fmt.Sprintf(`& {
    . $env:JCD_INSTALLER
    $sub = $env:JCD_SUBKEY
    $expand = [Microsoft.Win32.RegistryValueKind]::ExpandString
    function Read-Raw {
        $k = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey($sub)
        try { $k.GetValue('Path', $null, [Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames) } finally { $k.Close() }
    }
    function Read-Kind {
        $k = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey($sub)
        try { $k.GetValueKind('Path') } finally { $k.Close() }
    }
    try {
%s
    } finally {
        [Microsoft.Win32.Registry]::CurrentUser.DeleteSubKeyTree($sub, $false)
    }
}`, body)

	cmd := exec.Command(shell, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script)
	cmd.Env = append(os.Environ(), "JCD_INSTALLER="+installer, "JCD_SUBKEY="+subKey)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("powershell: %v\n%s", err, out)
	}
	return string(out)
}

// TestInstallerKeepsUnexpandedPathEntries reproduces the PATH-flattening bug:
// entries that reference variables (%USERPROFILE%\...) must survive an install
// unexpanded, and the value must stay REG_EXPAND_SZ.
func TestInstallerKeepsUnexpandedPathEntries(t *testing.T) {
	out := runInstallerFunctions(t, `
        $k = [Microsoft.Win32.Registry]::CurrentUser.CreateSubKey($sub)
        $k.SetValue('Path', '%USERPROFILE%\bin;C:\Tools', $expand)
        $k.Close()

        $added = Add-UserPathEntry -Entry 'C:\JCD Install' -SubKey $sub
        $raw = Read-Raw
        $kind = Read-Kind
        if ($added -and $raw -eq '%USERPROFILE%\bin;C:\Tools;C:\JCD Install' -and $kind -eq $expand) {
            'PATH-OK'
        } else {
            "PATH-BAD added=$added raw=$raw kind=$kind"
        }`)
	if !strings.Contains(out, "PATH-OK") {
		t.Fatalf("installer changed existing PATH entries:\n%s", out)
	}
}

func TestInstallerPathIsIdempotent(t *testing.T) {
	out := runInstallerFunctions(t, `
        $k = [Microsoft.Win32.Registry]::CurrentUser.CreateSubKey($sub)
        $k.SetValue('Path', '%USERPROFILE%\bin;C:\JCD\', $expand)
        $k.Close()

        # Same entry with different case and no trailing '\', and an entry that
        # equals an existing one only after expansion.
        $a = Add-UserPathEntry -Entry 'c:\jcd' -SubKey $sub
        $b = Add-UserPathEntry -Entry "$env:USERPROFILE\bin" -SubKey $sub
        $raw = Read-Raw
        if (-not $a -and -not $b -and $raw -eq '%USERPROFILE%\bin;C:\JCD\') {
            'IDEMPOTENT-OK'
        } else {
            "IDEMPOTENT-BAD a=$a b=$b raw=$raw"
        }`)
	if !strings.Contains(out, "IDEMPOTENT-OK") {
		t.Fatalf("installer duplicated a PATH entry:\n%s", out)
	}
}

func TestInstallerCreatesMissingPath(t *testing.T) {
	out := runInstallerFunctions(t, `
        $added = Add-UserPathEntry -Entry 'C:\JCD' -SubKey $sub
        $raw = Read-Raw
        $kind = Read-Kind
        if ($added -and $raw -eq 'C:\JCD' -and $kind -eq $expand) { 'CREATE-OK' } else { "CREATE-BAD added=$added raw=$raw kind=$kind" }`)
	if !strings.Contains(out, "CREATE-OK") {
		t.Fatalf("installer did not create the PATH value:\n%s", out)
	}
}

func TestInstallerKeepsPlainStringKind(t *testing.T) {
	out := runInstallerFunctions(t, `
        $k = [Microsoft.Win32.Registry]::CurrentUser.CreateSubKey($sub)
        $k.SetValue('Path', 'C:\A', [Microsoft.Win32.RegistryValueKind]::String)
        $k.Close()

        [void](Add-UserPathEntry -Entry 'C:\B' -SubKey $sub)
        $kind = Read-Kind
        if ((Read-Raw) -eq 'C:\A;C:\B' -and $kind -eq [Microsoft.Win32.RegistryValueKind]::String) { 'KIND-OK' } else { "KIND-BAD kind=$kind" }`)
	if !strings.Contains(out, "KIND-OK") {
		t.Fatalf("installer changed the value kind:\n%s", out)
	}
}
