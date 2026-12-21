# Shell wrappers

Thin shell integrations consume the path printed by the `jcd` executable and
change the parent shell's working directory.

This folder also contains the release installer and packaging tooling:

- `install.cmd` — starts `install.ps1` without changing the execution policy.
- `install.sh` — per-user installer shipped inside the Linux package.
- `install.ps1` — per-user installer shipped inside the release ZIP. It also
  unblocks the installed files (clears the "Mark of the Web") so the wrapper
  runs without a per-invocation `-ExecutionPolicy Bypass`. See
  [Installing from a Release](../README.md#installing-from-a-release).
- `install-readme.txt` and `install-readme-linux.txt` — plain-text installation
  guides staged into the packages as `readme.txt`.
- `build_release.ps1` — maintainer script that builds and packages the
  Windows and Linux releases. See
  [Creating a Release Package](../README.md#creating-a-release-package).

## PowerShell — `jcd.ps1`

The wrapper runs the navigator, captures the banner and final path from stdout,
prints the banner and a "Changing current directory to …" confirmation, then
applies the path with `Set-Location`. The interface renders to stderr.

The path crosses the process boundary as UTF-8. Windows PowerShell 5.1 decodes
native command output with `[Console]::OutputEncoding` (the OEM code page by
default), which corrupts non-ASCII names — for example `Imágenes` becomes
`Im├ígenes`. The wrapper saves that setting, switches to UTF-8 for the call, and
restores it afterwards, so accented and non-Latin directory names work.

Add one of these to your PowerShell profile:

```powershell
# Recommended: a function that passes arguments through.
function jcd { & "C:\tools\jcd\scripts\jcd.ps1" @args }

# Or an alias.
Set-Alias jcd "C:\tools\jcd\scripts\jcd.ps1"
```

Then:

```powershell
jcd
jcd C:\some\directory
```

Set `JCD_BIN` to point at a specific executable (defaults to `jcd_bin`). The
integration tests use this override.

## cmd.exe — `jcd.cmd`

Put it in a directory on `PATH`, ideally next to `jcd_bin.exe`. It captures
stdout in a temporary file, reads it as UTF-8, and applies the path with
`cd /d`. It can share a directory with `jcd.ps1`: PowerShell always picks the
latter. cmd.exe cannot change to a network path (`\\server\share`), so the
wrapper reports an error for those.

From a batch file, use `call jcd`.

## bash — `jcd.sh`

Source it from `~/.bashrc`; it defines the `jcd` function:

```sh
. ~/tools/jcd/jcd.sh
```

It uses the `jcd_bin` next to it, or the one on `PATH`. `cd -` returns to the
previous directory.

## Planned

- zsh and fish functions.

See [`../specs/behavior.md`](../specs/behavior.md) §7 for the output protocol.
