#Requires -Version 5.1
<#
.SYNOPSIS
    Builds the JCD release packages for GitHub Releases.

.DESCRIPTION
    Builds the stripped production binaries for Windows and Linux (amd64),
    stages the files under dist\windows and dist\linux, and creates

      dist\jcd-<version>-windows-amd64.zip     (files at the archive root)
      dist\jcd-<version>-linux-amd64.tar.gz    (files in one directory)

    ready for users to extract and run install.cmd or install.sh.

    The version is read from internal/version/version.go, which is the same
    constant the binaries report. That keeps the archive names and the shipped
    binaries in sync, so bump that constant before creating a release.

    It runs on Windows 10 or later, which includes the tar.exe it needs.
#>
[CmdletBinding()]
param()

$ErrorActionPreference = 'Stop'

$repoRoot = Split-Path -Parent $PSScriptRoot
$distDir = Join-Path $repoRoot 'dist'
$windowsBinary = Join-Path $repoRoot 'jcd_bin.exe'
$linuxBinary = Join-Path $repoRoot 'jcd_bin'
$versionFile = Join-Path $repoRoot 'internal\version\version.go'
$tar = Join-Path $env:SystemRoot 'System32\tar.exe'

# --- Read the version from the code ------------------------------------------

$versionSource = Get-Content -LiteralPath $versionFile -Raw
$versionMatch = [regex]::Match($versionSource, 'const\s+Version\s*=\s*"([^"]+)"')
if (-not $versionMatch.Success) {
    throw "Could not read the version from $versionFile."
}
$Version = $versionMatch.Groups[1].Value

if ($Version -notmatch '^\d+\.\d+\.\d+([-+][0-9A-Za-z.-]+)?$') {
    throw "Version '$Version' in $versionFile is not a valid semantic version."
}

$zipName = "jcd-$Version-windows-amd64.zip"
$tarRoot = "jcd-$Version-linux-amd64"
$tarName = "$tarRoot.tar.gz"

# --- Build the production binaries -------------------------------------------

# Builds the binary for one system without cgo, so it has no dependencies, and
# restores the caller's Go settings afterwards.
function Build-Binary {
    param([string]$System, [string]$Output)

    Write-Host "Building $(Split-Path -Leaf $Output) for $System (version $Version)..."
    $settings = @{ GOOS = $System; GOARCH = 'amd64'; CGO_ENABLED = '0' }
    $previous = @{}
    foreach ($name in $settings.Keys) {
        $previous[$name] = [Environment]::GetEnvironmentVariable($name)
        [Environment]::SetEnvironmentVariable($name, $settings[$name])
    }
    Push-Location $repoRoot
    try {
        & go build -ldflags="-s -w" -trimpath -o $Output './cmd/jcd'
        if ($LASTEXITCODE -ne 0) {
            throw "go build for $System failed with exit code $LASTEXITCODE."
        }
    } finally {
        Pop-Location
        foreach ($name in $previous.Keys) {
            [Environment]::SetEnvironmentVariable($name, $previous[$name])
        }
    }

    $info = (& go version -m $Output) -join "`n"
    if ($info -notmatch "GOOS=$System\b" -or $info -notmatch 'GOARCH=amd64\b') {
        throw "$Output is not a $System amd64 binary."
    }
}

Build-Binary -System 'windows' -Output $windowsBinary
Build-Binary -System 'linux' -Output $linuxBinary

# Verify the binary reports the version the archives are named after. The Linux
# one cannot run here; it is built from the same source.
$reported = (& $windowsBinary --version) -join ' '
if ($LASTEXITCODE -ne 0) {
    throw "The built binary failed to report its version (exit code $LASTEXITCODE)."
}
if ($reported -notmatch [regex]::Escape($Version)) {
    throw "Built binary reports '$($reported.Trim())', expected version '$Version'."
}

# --- Stage the distribution files --------------------------------------------

if (Test-Path -LiteralPath $distDir) {
    Remove-Item -LiteralPath $distDir -Recurse -Force
}

# Copies a UTF-8 text file with the given line ending, whatever the checkout
# uses. bash rejects scripts with CRLF, and cmd.exe can misread them with LF.
function Copy-Text {
    param([string]$Source, [string]$Destination, [string]$NewLine)
    $text = [System.IO.File]::ReadAllText($Source) -replace "`r?`n", $NewLine
    [System.IO.File]::WriteAllText($Destination, $text, [System.Text.UTF8Encoding]::new($false))
}

$windowsDir = Join-Path $distDir 'windows'
$linuxDir = Join-Path $distDir 'linux'
New-Item -ItemType Directory -Path $windowsDir, $linuxDir -Force | Out-Null

$license = Join-Path $repoRoot 'LICENSE'

$windowsText = [ordered]@{
    'install.cmd' = Join-Path $PSScriptRoot 'install.cmd'
    'install.ps1' = Join-Path $PSScriptRoot 'install.ps1'
    'jcd.ps1'     = Join-Path $PSScriptRoot 'jcd.ps1'
    'jcd.cmd'     = Join-Path $PSScriptRoot 'jcd.cmd'
    'readme.txt'  = Join-Path $PSScriptRoot 'install-readme.txt'
    'LICENSE'     = $license
}
foreach ($name in $windowsText.Keys) {
    Copy-Text $windowsText[$name] (Join-Path $windowsDir $name) "`r`n"
}
Copy-Item -LiteralPath $windowsBinary -Destination $windowsDir

$linuxText = [ordered]@{
    'install.sh' = Join-Path $PSScriptRoot 'install.sh'
    'jcd.sh'     = Join-Path $PSScriptRoot 'jcd.sh'
    'readme.txt' = Join-Path $PSScriptRoot 'install-readme-linux.txt'
    'LICENSE'    = $license
}
foreach ($name in $linuxText.Keys) {
    Copy-Text $linuxText[$name] (Join-Path $linuxDir $name) "`n"
}
Copy-Item -LiteralPath $linuxBinary -Destination $linuxDir

# --- Create the archives ------------------------------------------------------

Compress-Archive -Path (Join-Path $windowsDir '*') -DestinationPath (Join-Path $distDir $zipName)

# Windows files have no Unix permissions, so a manifest (mtree format) sets
# them, along with a neutral owner.
$executable = @('install.sh', 'jcd_bin')
$time = [DateTimeOffset]::UtcNow.ToUnixTimeSeconds()
$common = "uid=0 gid=0 uname=root gname=root time=$time.0"
$manifest = @('#mtree', "$tarRoot type=dir mode=0755 $common")
foreach ($name in @($linuxText.Keys) + 'jcd_bin') {
    $mode = if ($executable -contains $name) { '0755' } else { '0644' }
    $manifest += "$tarRoot/$name type=file mode=$mode $common contents=linux/$name"
}
$manifestPath = Join-Path $distDir 'manifest.mtree'
[System.IO.File]::WriteAllText($manifestPath, ($manifest -join "`n") + "`n")

Push-Location $distDir
try {
    & $tar -czf $tarName '@manifest.mtree'
    if ($LASTEXITCODE -ne 0) {
        throw "tar failed with exit code $LASTEXITCODE."
    }
    $listing = @(& $tar -tvzf $tarName)
} finally {
    Pop-Location
    Remove-Item -LiteralPath $manifestPath
}

# Verify the permissions, because a mistake would only show on Linux.
if ($listing.Count -ne $linuxText.Count + 2) {
    throw "$tarName has unexpected contents:`n$($listing -join "`n")"
}
foreach ($name in $executable) {
    if (-not ($listing -match "^-rwxr-xr-x .*/$([regex]::Escape($name))$")) {
        throw "$name is not executable in $tarName."
    }
}

Write-Host ''
Write-Host 'Release packages created:'
Write-Host ''
Write-Host "  Version: $Version"
Write-Host "  dist\$zipName"
Write-Host "  dist\$tarName"
