#Requires -Version 5.1
<#
.SYNOPSIS
    Installs JCD for the current user.

.DESCRIPTION
    Run this script from an extracted JCD release package. It expects
    jcd_bin.exe, jcd.ps1, and jcd.cmd to sit next to this script.

    The installer:
      * copies those files to %LOCALAPPDATA%\Programs\JCD;
      * adds that directory to the current user's PATH (never the system PATH),
        which is all that cmd.exe needs to find jcd;
      * adds a jcd function to the current user's PowerShell profile;
      * unblocks the installed files (clears the "Mark of the Web").

    It is safe to run repeatedly. Running it again upgrades the installed files
    and never touches user configuration in %AppData%\jcd.
#>
[CmdletBinding()]
param()

$ErrorActionPreference = 'Stop'

function Write-Ok {
    param([Parameter(Mandatory = $true)][string]$Message)
    Write-Host "[OK] $Message"
}

function Write-ErrorLine {
    param([Parameter(Mandatory = $true)][string]$Message)
    Write-Host "Error: $Message" -ForegroundColor Red
}

# Returns a comparable form of a PATH entry (case-insensitive, no trailing '\').
function Get-PathKey {
    param([string]$Entry)
    if ([string]::IsNullOrWhiteSpace($Entry)) { return '' }
    return $Entry.Trim().TrimEnd('\')
}

# Adds $Entry to the Path value under HKCU\$SubKey unless an equivalent entry
# is already present, and returns $true when the value was changed.
#
# The value is read with DoNotExpandEnvironmentNames and written back with its
# original kind, so entries such as %USERPROFILE%\bin keep referring to the
# variable instead of being frozen to its current value. (Reading through
# [Environment]::GetEnvironmentVariable expands them, and writing the result
# back would replace every reference with a literal path.) Entries are compared
# after expansion, case-insensitively, ignoring a trailing '\'.
function Add-UserPathEntry {
    param(
        [Parameter(Mandatory = $true)][string]$Entry,
        [string]$SubKey = 'Environment'
    )

    $expandString = [Microsoft.Win32.RegistryValueKind]::ExpandString
    $key = [Microsoft.Win32.Registry]::CurrentUser.CreateSubKey($SubKey)
    try {
        $raw = $key.GetValue('Path', $null, [Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames)
        $kind = $expandString
        if ($null -ne $raw) {
            $kind = $key.GetValueKind('Path')
            if ($kind -ne [Microsoft.Win32.RegistryValueKind]::String) { $kind = $expandString }
        }

        $wanted = Get-PathKey ([Environment]::ExpandEnvironmentVariables($Entry))
        if (-not [string]::IsNullOrEmpty($raw)) {
            foreach ($existing in ($raw -split ';')) {
                $existingKey = Get-PathKey ([Environment]::ExpandEnvironmentVariables($existing))
                if ($existingKey -ne '' -and $existingKey -ieq $wanted) {
                    return $false
                }
            }
        }

        if ([string]::IsNullOrEmpty($raw)) {
            $newValue = $Entry
        } else {
            $newValue = $raw.TrimEnd(';') + ';' + $Entry
        }
        $key.SetValue('Path', $newValue, $kind)
        return $true
    } finally {
        $key.Close()
    }
}

# Tells running programs (Explorer, new terminals) that the user environment
# changed, as [Environment]::SetEnvironmentVariable would. Failure is harmless:
# the change still applies to programs started after the next sign-in.
function Send-EnvironmentChange {
    try {
        if (-not ('JcdInstall.NativeMethods' -as [type])) {
            Add-Type -Namespace JcdInstall -Name NativeMethods -MemberDefinition @'
[System.Runtime.InteropServices.DllImport("user32.dll", SetLastError = true, CharSet = System.Runtime.InteropServices.CharSet.Unicode)]
public static extern System.IntPtr SendMessageTimeout(System.IntPtr hWnd, uint Msg, System.UIntPtr wParam, string lParam, uint fuFlags, uint uTimeout, out System.UIntPtr lpdwResult);
'@
        }
        $result = [UIntPtr]::Zero
        # HWND_BROADCAST, WM_SETTINGCHANGE, SMTO_ABORTIFHUNG, 5 s timeout.
        [void][JcdInstall.NativeMethods]::SendMessageTimeout([IntPtr]0xffff, 0x1A, [UIntPtr]::Zero, 'Environment', 2, 5000, [ref]$result)
    } catch {
        Write-Verbose "Could not broadcast the environment change: $_"
    }
}

# The files to install. jcd.ps1 serves PowerShell and jcd.cmd serves cmd.exe.
$payload = @('jcd_bin.exe', 'jcd.ps1', 'jcd.cmd')

# Returns the first payload file missing from $Source, or nothing.
function Get-MissingPayload {
    param([Parameter(Mandatory = $true)][string]$Source)
    foreach ($name in $payload) {
        if (-not (Test-Path -LiteralPath (Join-Path $Source $name) -PathType Leaf)) {
            return $name
        }
    }
}

# Copies the payload and unblocks the copies. A downloaded ZIP tags its files
# with a "Mark of the Web" (Zone.Identifier alternate stream). PowerShell's
# execution policy (for example RemoteSigned) blocks scripts carrying that
# mark, and Windows warns about executables that have it. Unblocking is a no-op
# when no mark is present.
function Install-Payload {
    param(
        [Parameter(Mandatory = $true)][string]$Source,
        [Parameter(Mandatory = $true)][string]$Destination
    )
    foreach ($name in $payload) {
        $target = Join-Path $Destination $name
        Copy-Item -LiteralPath (Join-Path $Source $name) -Destination $target -Force
        Unblock-File -LiteralPath $target
    }
}

# Dot-sourcing the script (as the tests do) only defines the functions above.
if ($MyInvocation.InvocationName -eq '.') {
    return
}

Write-Host 'Installing JCD...'
Write-Host ''

# --- Locate the release payload ----------------------------------------------

$missing = Get-MissingPayload -Source $PSScriptRoot
if ($missing) {
    Write-ErrorLine "$missing was not found next to install.ps1."
    Write-Host "Expected: $(Join-Path $PSScriptRoot $missing)"
    Write-Host 'Extract the full release ZIP and run the installer from that folder.'
    exit 1
}
Write-Ok 'Found all the files'

# --- Resolve the installation directory --------------------------------------

$localAppData = $env:LOCALAPPDATA
if ([string]::IsNullOrWhiteSpace($localAppData)) {
    $localAppData = [Environment]::GetFolderPath('LocalApplicationData')
}
if ([string]::IsNullOrWhiteSpace($localAppData)) {
    Write-ErrorLine 'Could not determine the LOCALAPPDATA folder.'
    exit 1
}

$installDir = Join-Path $localAppData 'Programs\JCD'

if (Test-Path -LiteralPath $installDir -PathType Container) {
    Write-Ok 'Installation directory already exists'
} else {
    New-Item -ItemType Directory -Path $installDir -Force | Out-Null
    Write-Ok 'Created installation directory'
}

# --- Install the files (overwrite on upgrade) --------------------------------

Install-Payload -Source $PSScriptRoot -Destination $installDir
Write-Ok "Installed $($payload -join ', ')"

# --- Add the installation directory to the User PATH -------------------------

if (Add-UserPathEntry -Entry $installDir) {
    Send-EnvironmentChange
    Write-Ok 'Added installation directory to User PATH'
} else {
    Write-Ok 'User PATH already configured'
}

# --- Add the integration function to the PowerShell profile ------------------

$profilePath = $PROFILE
if ([string]::IsNullOrWhiteSpace($profilePath)) {
    Write-ErrorLine 'Could not determine the PowerShell profile path ($PROFILE).'
    exit 1
}

$profileDir = Split-Path -Parent $profilePath
if (-not (Test-Path -LiteralPath $profileDir -PathType Container)) {
    New-Item -ItemType Directory -Path $profileDir -Force | Out-Null
}

$profileBlock = @'
# JCD integration
function jcd {
& "$env:LOCALAPPDATA\Programs\JCD\jcd.ps1" @args
}
'@

$profileText = ''
if (Test-Path -LiteralPath $profilePath -PathType Leaf) {
    $profileText = Get-Content -LiteralPath $profilePath -Raw
    if ($null -eq $profileText) { $profileText = '' }
}

if ($profileText.Contains('# JCD integration')) {
    Write-Ok 'PowerShell profile already configured'
} else {
    $newline = [Environment]::NewLine
    $prefix = ''
    if ($profileText.Length -gt 0) {
        if (-not $profileText.EndsWith("`n")) {
            $prefix += $newline
        }
        $prefix += $newline
    }
    $textToAppend = $prefix + $profileBlock.TrimEnd() + $newline
    [System.IO.File]::AppendAllText(
        $profilePath,
        $textToAppend,
        [System.Text.UTF8Encoding]::new($false)
    )
    Write-Ok 'Added JCD integration to PowerShell profile'
}

# --- Done ---------------------------------------------------------------------

Write-Host ''
Write-Host 'Installation complete.'
Write-Host ''
Write-Host 'Open a new PowerShell or Command Prompt window and run:'
Write-Host ''
Write-Host 'jcd'
exit 0
