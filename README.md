# JCD — Terminal Directory Navigator

**Find the folder. Land there.** Browse with a few keystrokes, or jump straight
back to a folder you have used before. When you leave JCD, your shell is already
there.

![Finding a nested folder with cd and ls, then reaching the same folder by typing a few letters in JCD](docs/media/jcd-demo.gif)

JCD shows a directory listing in the terminal, lets you navigate the
filesystem with the keyboard, and — on exit — reports the final directory back
to a thin shell wrapper so the wrapper can change the shell's working
directory. It is a modern Go port of the PowerBASIC **JVA Directory Navigator**
(v1.2, 2010).

> **Status:** released (`1.5.0`). The interactive TUI is implemented:
> browsing, navigation, sort cycling, search, file opening (with confirmation
> before launching programs), a scrollable help screen, drive selection, a
> Quick Access popup for tracked directories, themes, optional mouse support,
> configuration, and `cd` integration for PowerShell, cmd.exe, and bash.

## Requirements

- Go 1.27 or newer
- For the wrappers: PowerShell 5.1 or later, cmd.exe, or bash 3.2 or later

## Build

```sh
go build -o jcd ./cmd/jcd
```

On Windows this produces `jcd.exe`.

For a smaller production binary, strip symbols and trim paths:

```powershell
go build -ldflags="-s -w" -trimpath -o .\jcd_bin.exe .\cmd\jcd
```

`-ldflags="-s -w"` removes DWARF symbol tables and debug information, and
`-trimpath` keeps source paths out of the binary. `jcd_bin` is the executable
name the wrappers look for by default.

## Installing from a Release

Official builds are on
[GitHub Releases](https://github.com/jdeloshoyos/jcd-go/releases). Each package
contains everything needed to install JCD for the current user, without
administrator or root rights. To upgrade, run the installer of the new version;
it never touches your configuration or history.

| System | Shells | Package |
| ------ | ------ | ------- |
| Windows (x64) | PowerShell, cmd.exe | `jcd-<version>-windows-amd64.zip` |
| Linux (x86_64) | bash | `jcd-<version>-linux-amd64.tar.gz` |

### Windows

1. Download and extract the ZIP.
2. Run `install.cmd` from the extracted folder. Windows may ask for
   confirmation, because the file was downloaded.
3. Open a new PowerShell or Command Prompt window and run `jcd`.

`install.cmd` starts `install.ps1` without changing your execution policy. You
can also run that script directly:

```powershell
powershell -ExecutionPolicy Bypass -File .\install.ps1
```

The installer configures the following:

- **Installation directory**: copies `jcd_bin.exe`, `jcd.ps1`, and `jcd.cmd` to
  `%LOCALAPPDATA%\Programs\JCD`, and removes the "Mark of the Web" from them.
- **User PATH**: adds that directory to your user `PATH` (never the system
  `PATH`). This is all that cmd.exe needs.
- **PowerShell profile**: adds a `jcd` function to `$PROFILE`.

> `install.cmd` configures the PowerShell 7 profile when PowerShell 7 is
> installed, and the Windows PowerShell 5.1 profile otherwise. To configure the
> other one, run `install.ps1` from it. Without the function, PowerShell still
> finds `jcd.ps1` through `PATH`, if your execution policy allows scripts.

To uninstall, delete `%LOCALAPPDATA%\Programs\JCD`, remove that directory from
your user `PATH`, and remove the `# JCD integration` block from `$PROFILE`. Your
configuration and history are in `%AppData%\jcd`.

### Linux

```sh
tar -xzf jcd-<version>-linux-amd64.tar.gz
cd jcd-<version>-linux-amd64
./install.sh
```

Then open a new bash terminal and run `jcd`.

The installer copies `jcd_bin` and `jcd.sh` to `~/.local/share/jcd`, and adds a
block to `~/.bashrc` that defines the `jcd` function.

Opening files and the file manager uses `xdg-open` (package `xdg-utils`), and
copying a path uses `wl-copy`, `xclip`, or `xsel` when available. Everything
else works without them.

To uninstall, delete `~/.local/share/jcd` and remove the `# JCD integration`
block from `~/.bashrc`. Your configuration and history are in `~/.config/jcd`.

## Use

A child process cannot change its parent shell's working directory, so a thin
wrapper runs `jcd`, captures the banner and final path from **stdout**, and
changes to it. The interface itself renders to **stderr**. On exit the wrapper prints the product banner and a
"Changing current directory to …" confirmation.

For `--help` and `--version`, the executable prefixes its informational output
with a marker line on stdout. The wrapper relays that text verbatim (it is not
treated as a directory) and leaves the current location unchanged, so
`jcd --help` and `jcd --version` behave like any other command-line tool.

The easiest way to set up JCD is to
[install it from a release](#installing-from-a-release). To configure it
manually instead, put the executable (`jcd_bin.exe`, or `jcd_bin` on Linux) on
`PATH`, or set `JCD_BIN` to its full path. Then set up your shell:

- **cmd.exe**: put `jcd.cmd` in a directory on `PATH`.
- **bash**: add `. /path/to/jcd.sh` to `~/.bashrc`.
- **PowerShell**: copy `jcd.ps1` somewhere permanent and add one of these to
  your profile:

```powershell
# Option A: a function (recommended; passes arguments reliably)
function jcd { & "C:\tools\jcd\scripts\jcd.ps1" @args }

# Option B: an alias
Set-Alias jcd "C:\tools\jcd\scripts\jcd.ps1"
```

Then:

```powershell
jcd                      # browse the current directory
jcd C:\some\directory    # start somewhere else
jcd --help               # usage
jcd --version            # version
jcd -- -dashdir          # a directory whose name begins with '-'
```

`jcd --help` and `jcd --version` print their output through the wrapper just as
the executable would when run directly.

### Jumping to a directory

`jcd` remembers the directories you choose (see [Quick Access](#configuration)),
so you can jump back to one without opening the interface:

![Visiting a folder once, jumping back to it with "jcd pay", then choosing between two matches with "jcd bill back"](docs/media/jcd-jump.gif)

```powershell
jcd backend              # best match whose folder name contains "backend"
jcd doc back             # several terms, in order; the last one is in the folder name
jcd --list jcd           # show the ranked matches without jumping
jcd -j src               # jump even if a folder named "src" exists here
jcd -i proj              # open Quick Access filtered by "proj"
```

- A single argument that names an existing directory still opens it, as
  before. Only a plain name that is not a directory here becomes a jump; an
  argument that looks like a path (`.\x`, `C:\x`, `a\b`) never does.
- Matching ignores case and accents. Every term must appear in the path in
  order, and the last term must appear in the final folder name.
- The best match wins: an exact folder name, then a prefix, then a substring;
  favorites first; then the most used and most recent.
- The current directory and directories that are unavailable are skipped.
  When nothing matches, jcd exits with status `4` and says why.

In PowerShell, the wrapper must run in your current session (via the function or
alias above), not in a separate process. `JCD_BIN` overrides the executable it
invokes; it defaults to `jcd_bin`.

## Configuration

An optional JSON file can select the theme, initial sort, mouse support, and
the programs used by the directory actions.
It is read from `--config <path>`, `JCD_CONFIG`, or the user config directory
(`%AppData%\jcd\config.json` on Windows):

```json
{
  "theme": "default",
  "sort": "name_asc",
  "mouse": false
}
```

- `theme`: `default` (colors) or `mono` (no colors; bold/underline/reverse).
- `sort`: `name_asc`, `name_desc`, `date_asc`, `date_desc`, `size_asc`, or
  `size_desc`.
- `mouse`: `true` enables wheel scrolling and click-to-select. Off by default
  so native terminal text selection keeps working.
- `openers` (optional): replace the program behind an `F9` action. Each value
  is the program and its arguments; `{path}` is replaced by the current folder. No
  shell is involved, so paths with `&`, `%`, or `;` are safe:

  ```json
  {
    "openers": {
      "editor": ["notepad++.exe", "-multiInst", "{path}"],
      "terminal": ["alacritty.exe"]
    }
  }
  ```

  Valid names are `explorer`, `terminal`, and `editor`. Programs always start in the
  current folder.

A missing config file is fine; an invalid one is a usage error. Sizes are shown
in IEC units (`B`, `KiB`, `MiB`, `GiB`, …).

JCD also records the directories you select so **Quick Access** (`F4`) can offer
favorites, recent, and frequent paths. Favorites appear only in the Favorites
section, while Recent and Frequent list the remaining directories. This history
is stored separately in `%AppData%\jcd\tracked.json`, next to the config file,
so the user-authored configuration is never rewritten. Up to 100 directories
are kept, favoring favorites, then frequently used, then recently used entries.

![Marking a favorite with Ctrl+D, then opening Quick Access with F4, filtering the list, and jumping to a folder](docs/media/jcd-quick-access.gif)

The history is written atomically and merged on save, so several JCD windows
can run at once without losing each other's changes. Favorites are never
removed automatically, and directories on drives or shares that are currently
unavailable are kept. If `tracked.json` is ever unreadable, JCD keeps a copy as
`tracked.json.corrupt-<timestamp>`, prints a warning, and starts a fresh
history instead of overwriting it.

## Keys

| Key | Action |
| --- | --- |
| Up / Down | Move the cursor |
| PgUp / PgDn | Move one page |
| Home / End | First / last entry |
| Enter | Enter a directory or open a file (programs ask for confirmation) |
| Backspace | Go to the parent directory, selecting the folder you came from (drive list at a drive root) |
| F1 / ? | Toggle the help screen |
| F2 | Cycle sort mode (Name/Date/Size × Asc/Desc) |
| F3 | Enter search mode (typing selects the first match) |
| F4 | Open Quick Access |
| F5 | Refresh the listing |
| Esc (while a folder is loading) | Cancel and stay in the current folder |
| F9 | Actions on the current folder: **E**xplorer, **T**erminal, VS **C**ode, copy **P**ath (not in the drive list) |
| Type a character | Enter search mode seeded with that character |
| Enter (search) | Open the selected entry, then leave search |
| Tab / Shift+Tab (search) | Next / previous match |
| Esc (search) | Cancel search |
| Ctrl+D | Toggle the current directory's favorite status |
| Up / Down (Quick Access) | Move the selection |
| Type (Quick Access) | Filter the list (same rules as `jcd <terms>`) |
| Enter (Quick Access) | Jump to the directory and quit |
| F2 (Quick Access) | Toggle the selected entry's favorite status |
| Del (Quick Access) | Forget the selected entry (favorites ask first) |
| Esc (Quick Access) | Clear the filter, or close the popup |
| Y (launch prompt) | Run the selected program |
| N / Esc (launch prompt) | Do not run it |
| Esc | Quit and change to the current directory |
| Ctrl+C | Cancel: quit and stay in the original directory |

Enter on an executable file (any extension in `PATHEXT`, such as `.exe`,
`.bat`, or `.cmd`, plus `.msi`, `.msp`, `.scr`, `.cpl`, `.hta`, `.pif`, `.lnk`,
and `.reg`) asks before launching it. Symbolic links and junctions to
directories are opened like directories.

## Test

```sh
go test ./...
go vet ./...
```

## Project layout

```
cmd/jcd/            command entry point, argument handling, output protocol
internal/cli/       start-directory resolution, terminal size, exit codes
internal/config/    optional JSON configuration (theme, sort, mouse, openers)
internal/fsentry/   portable filesystem model and pure logic (scan, sort, search, size)
internal/history/   tracked-directory store for Quick Access (favorites, recent, frequent)
internal/platform/  OS-specific behaviour (attributes, drives, open-file)
internal/tui/       Bubble Tea model, update, view, and styles
internal/integration/ end-to-end wrapper tests
scripts/            shell wrappers, installer, and release tooling
specs/              living product specifications
docs/media/         demo GIFs used in this README
legacy-app/         original PowerBASIC sources — reference only, never modified
```

## Creating a Release Package

Maintainers create the GitHub Release packages on Windows with:

```powershell
.\scripts\build_release.ps1
```

The script reads the version from `internal/version/version.go` (bump that
constant before releasing), builds the stripped production binaries, verifies
them, and writes:

```
dist\jcd-<version>-windows-amd64.zip
dist\jcd-<version>-linux-amd64.tar.gz
```

Attach both to the GitHub Release. The files they contain are also in
`dist\windows` and `dist\linux`.

## Specifications

The product is spec-driven. See `specs/` for the overview, requirements,
behaviour, architecture, and legacy-compatibility documents. Specs are updated
alongside the code.

## Legacy app

The original PowerBASIC sources live in `legacy-app/` and are provided purely
as reference material. They are **not** part of the build and must not be
modified.

## Versioning

The project follows [semantic versioning](https://semver.org/). The current
version is `1.5.0`.
