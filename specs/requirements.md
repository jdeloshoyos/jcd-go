# JCD — Requirements

- **Status:** Draft
- **Version:** 1.5.0
- **Last updated:** 2026-12-21

Requirement IDs are stable references used by the test suite and by
[`compatibility.md`](compatibility.md).

## 1. Functional requirements

### 1.1 Startup and arguments

| ID            | Requirement |
| ------------- | ----------- |
| `FR-START-1`  | The app accepts an optional target directory argument. With no argument it starts in the current working directory. |
| `FR-START-2`  | Relative arguments are resolved against the current working directory. |
| `FR-START-3`  | An argument that is not an existing directory produces a clear error on stderr and a non-zero exit code. |
| `FR-START-4`  | Trailing path separators are tolerated. |
| `FR-START-5`  | The app requires a terminal of at least 80 columns × 20 rows; otherwise it exits with a clear error. |
| `FR-START-6`  | The app supports `--version` / `-v` and `--help` / `-h`. |
| `FR-START-7`  | A leading `--` ends option parsing, so directories whose names begin with `-` can be passed. Unknown options are usage errors. |
| `FR-START-8`  | Paths containing spaces, Unicode, and shell-special characters are supported. |
| `FR-START-9`  | On Windows the start directory is spelled as stored on disk (drive letter upper-cased, on-disk case for each component, 8.3 short names expanded), without resolving links. |

### 1.2 Listing

| ID           | Requirement |
| ------------ | ----------- |
| `FR-LIST-1`  | The listing shows all files and subdirectories, including hidden and system entries. |
| `FR-LIST-2`  | The listing reports the number of directories, the number of files, and the total size of regular files. |
| `FR-LIST-3`  | An empty directory is displayed with zero entries and no errors. |
| `FR-LIST-4`  | Each entry exposes name, kind (file/directory/symlink/drive), size, modification time, and attributes. |
| `FR-LIST-5`  | Symbolic links and NTFS junctions/mount points that resolve to a directory are listed, counted, sorted, and entered as directories, keeping the `l` attribute and a distinct link style. Broken links remain link entries. |

### 1.3 Navigation

| ID          | Requirement |
| ----------- | ----------- |
| `FR-NAV-1`  | Up/Down moves the cursor and scrolls the view when needed. |
| `FR-NAV-2`  | PgUp/PgDn move the cursor by one visible page. |
| `FR-NAV-3`  | Home/End jump to the first/last entry. |
| `FR-NAV-4`  | Enter descends into the selected directory. |
| `FR-NAV-5`  | Backspace moves to the parent directory and selects the directory it came from (the first entry when that directory is not listed). |
| `FR-NAV-6`  | Backspace at a Windows drive root opens the drive-selection screen. |
| `FR-NAV-7`  | Enter on the drive-selection screen navigates to the selected drive root. |
| `FR-NAV-8`  | When the drive-selection screen opens, the drive that was just left is selected. |
| `FR-LOAD-1` | Directories are read in the background. One that loads within 100 ms appears directly; otherwise the previous listing stays visible and the footer shows what is loading and for how long. |
| `FR-LOAD-2` | Esc cancels a visible load and keeps the user where they were; Ctrl+C cancels the session. Other keys, mouse input, and pasted text are ignored while loading. |
| `FR-LOAD-3` | The current directory changes only when a load succeeds. The result of a canceled load is never applied. |
| `FR-LOAD-4` | For 300 ms after a visible load ends by itself, Esc is ignored unless another key was pressed first. |
| `FR-LOAD-5` | The start directory is read before the interface starts, keeping its error messages and exit codes. |

### 1.4 Sorting

| ID           | Requirement |
| ------------ | ----------- |
| `FR-SORT-1`  | F2 cycles through six sort modes: Name/Date/Size × Ascending/Descending. |
| `FR-SORT-2`  | Directories (and drives) always sort before files, in every mode. |
| `FR-SORT-3`  | Name comparisons are case-insensitive. |
| `FR-SORT-4`  | Date and size ties are broken by ascending name. |
| `FR-SORT-5`  | The active sort mode is shown in the status bar. |

### 1.5 Search

| ID           | Requirement |
| ------------ | ----------- |
| `FR-SRCH-1`  | F3 enters an explicit search-input mode; typing any visible, printable character not bound to another action also enters it, seeded with that character. |
| `FR-SRCH-2`  | Matching is a case- and diacritic-insensitive substring match anywhere in the entry name: `ima` matches `imágenes`, `imá`, `imà`, and `ïma`. |
| `FR-SRCH-3`  | Typing moves the selection to the first match; Tab cycles through matches, wrapping around. |
| `FR-SRCH-4`  | Esc cancels search mode without changing the selection. |
| `FR-SRCH-5`  | A search with no matches leaves the selection unchanged and shows a zero match count. |
| `FR-SRCH-6`  | The current search pattern is shown in the footer while searching. |
| `FR-SRCH-7`  | Enter opens the selected match (entering a directory or launching a file) and exits search mode. |
| `FR-SRCH-9`  | Enter never opens an entry the query does not match: with no matches it does nothing and search stays active; with an empty query it only exits search mode. |
| `FR-SRCH-8`  | The matched substring is highlighted in every matching row while searching. |

### 1.6 Display

| ID           | Requirement |
| ------------ | ----------- |
| `FR-DISP-1`  | Row 1 shows the current path, truncated when it exceeds the width. |
| `FR-DISP-2`  | Row 2 shows directory/file counts and total size, plus the position and sort mode. |
| `FR-DISP-3`  | Entry rows show the attribute mask, modification time, name, and (for files) human-readable size. |
| `FR-DISP-4`  | Directories, files, symlinks, and drives are visually distinguishable. |
| `FR-DISP-5`  | The selected entry is clearly highlighted. |
| `FR-DISP-6`  | The footer shows the primary key hints, function keys first and in numeric order. |
| `FR-DISP-7`  | Sizes use standard IEC units (`B`, `KiB`, `MiB`, `GiB`, …). |
| `FR-DISP-8`  | Control characters in names and paths are displayed as `?`, so names cannot inject terminal escape sequences. |
| `FR-DISP-9`  | Status messages replace the key hints for 2 seconds (5 seconds for errors) or until the next key press in the listing; an earlier message's timer never removes a later message. |

### 1.7 Help

| ID           | Requirement |
| ------------ | ----------- |
| `FR-HELP-1`  | F1 (or `?`) opens a scrollable help screen. |
| `FR-HELP-2`  | The help screen documents keys, search, sorting, and the attribute mask. |
| `FR-HELP-3`  | Esc or F1 closes help and restores the previous view. |

### 1.8 File opening

| ID           | Requirement |
| ------------ | ----------- |
| `FR-OPEN-1`  | Enter on a regular file opens it with the operating system's default handler. |
| `FR-OPEN-2`  | A failure to open a file is reported without terminating the app. |
| `FR-OPEN-3`  | The file path is passed to the OS handler verbatim, without a command interpreter, so characters special to a shell (`&`, `^`, `%`, `(`, `)`, `!`, …) can never run commands or alter the path. On Windows the handler is `ShellExecuteW`. |
| `FR-OPEN-4`  | Opening an executable file (Windows: a `PATHEXT` extension or `.msi`, `.msp`, `.scr`, `.cpl`, `.hta`, `.pif`, `.lnk`, `.reg`; Unix: any execute bit) requires explicit confirmation with `Y`; `N` or Esc declines and nothing is launched. |

### 1.9 Exit and shell integration

| ID           | Requirement |
| ------------ | ----------- |
| `FR-EXIT-1`  | Esc quits the app and restores the terminal. |
| `FR-EXIT-2`  | On success the app prints a banner line (`JCD Terminal Directory Navigator v<version>`) followed by the resolved target path to stdout and exits `0`. |
| `FR-EXIT-3`  | On failure the app prints a diagnostic to stderr and exits non-zero. |
| `FR-EXIT-4`  | The output contains no UI escape sequences or decorations. |
| `FR-EXIT-5`  | A PowerShell wrapper prints the banner and a "Changing current directory to …" line, then applies the returned path with `Set-Location`. |
| `FR-EXIT-6`  | `--help` and `--version` prefix their stdout with an `Information` mode-selector line; the wrapper relays the remaining text verbatim (preserving blank lines) and changes no directory. |
| `FR-EXIT-7`  | Ctrl+C cancels from any state: the app writes nothing to stdout, records no visit, and exits `0`, so the shell's location is unchanged. |
| `FR-EXIT-8`  | A target path containing a line break is not reported; the app prints an error and exits `1`. |
| `FR-EXIT-9`  | `jcd.cmd` gives cmd.exe the same behavior, for any directory name NTFS allows, without running programs from the current directory, changing the code page, or leaving files or variables behind. A UNC target is reported as an error. |
| `FR-EXIT-10` | `jcd.sh` gives bash the same behavior through a `jcd` function. |
| `FR-EXIT-11` | In PowerShell, `jcd` runs the PowerShell wrapper even when `jcd.cmd` is installed next to it. |

### 1.10 Configuration and mouse

| ID            | Requirement |
| ------------- | ----------- |
| `FR-CONF-1`   | The app reads an optional JSON configuration from `--config`, `JCD_CONFIG`, or `<UserConfigDir>/jcd/config.json`. |
| `FR-CONF-2`   | The theme is selectable (`default` or `mono`). |
| `FR-CONF-3`   | The initial sort mode is configurable. |
| `FR-CONF-4`   | Mouse support is configurable and off by default. |
| `FR-CONF-5`   | An invalid configuration file, theme, sort value, or opener is a usage error. |
| `FR-CONF-6`   | `openers` can replace the programs of the Explorer, terminal, and editor actions with an argument array in which `{path}` is replaced by the current directory; no shell is involved. |
| `FR-MOUSE-1`  | With mouse enabled, the wheel moves the selection and scrolls the help screen. |
| `FR-MOUSE-2`  | With mouse enabled, left-clicking an entry selects it. |

### 1.11 Quick Access

| ID         | Requirement |
| ---------- | ----------- |
| `FR-QA-1`  | F4 opens a single scrollable Quick Access popup from browsing, grouped into Favorites, Recent, and Frequent sections. |
| `FR-QA-2`  | Every normal exit that reports a directory records a visit: existing entries increment their visit count and timestamp; new entries start at `1`. A cancelled session records nothing. |
| `FR-QA-3`  | The tracked collection is capped at 100 directories, evicting the lowest-ranked entries and favoring favorites, then frequent, then recent entries. |
| `FR-QA-4`  | Favorites shows all favorites; Recent shows the 10 most recently visited non-favorites; Frequent shows the 10 most visited non-favorites. A directory appears in only one section. |
| `FR-QA-5`  | Up/Down move between directory entries, skipping section headers; PgUp/PgDn and Home/End also move the selection. |
| `FR-QA-6`  | Enter jumps to the selected directory and quits, so the wrapper changes the shell directory. |
| `FR-QA-7`  | Esc closes the popup without navigating (after clearing an active filter); F2 toggles the selected entry's favorite status and refreshes the list immediately. |
| `FR-QA-8`  | Favorite entries show a `★` indicator; non-favorites do not. |
| `FR-QA-9`  | Long paths are middle-truncated at segment boundaries, preserving the beginning and end and replacing removed middle segments with `...`. |
| `FR-QA-10` | The tracked history is persisted separately from the configuration in `<UserConfigDir>/jcd/tracked.json`. |
| `FR-QA-11` | The history file is written atomically, and saving merges with the file on disk so concurrent sessions do not lose each other's visits or favorite changes. |
| `FR-QA-12` | A history file that cannot be parsed is preserved as `tracked.json.corrupt-<timestamp>` and never overwritten; an unreadable file is left untouched and the session does not save. Either case prints a warning on stderr and does not prevent navigation. |
| `FR-QA-13` | Only non-favorite directories that are positively known to be gone (missing while their volume root is reachable) are removed automatically; favorites and unreachable locations are kept. Existence checks run concurrently with a time bound, so offline locations never block the interface or the exit. Quick Access checks each directory once per opening, finishing slow checks in the background. |
| `FR-QA-14` | Typing in Quick Access filters it with the directory-jump rules over every tracked directory, ranked like `jcd <terms>`; Backspace edits the filter. |
| `FR-QA-15` | Del forgets the selected entry; forgetting a favorite requires confirmation with `Y`. |
| `FR-QA-16` | Ctrl+D toggles the current directory's favorite status from the listing, adding it to the history when needed, and the header marks a favorite current directory with `★`. |

### 1.12 Directory jump

| ID           | Requirement |
| ------------ | ----------- |
| `FR-JUMP-1`  | A single argument that names an existing directory opens the interface there. A plain-name argument that names no directory, several arguments, or `-j`/`--jump` jump to a tracked directory instead. A path-like argument (`\`, `/`, `C:`, `.`, `..`) that names no directory remains a usage error. |
| `FR-JUMP-2`  | Matching is case- and diacritic-insensitive; every term must occur in the path in order, and the last term must occur in the last path component. |
| `FR-JUMP-3`  | Matches rank by leaf fit (exact, prefix, substring), then favorites first, then frecency (visits weighted ×4/×2/×0.5/×0.25 by age under an hour/day/week/older), then path. |
| `FR-JUMP-4`  | The current directory and directories that are not known to be present are never jump targets; existence checks are time-bounded. |
| `FR-JUMP-5`  | A successful jump starts no interface, writes the banner and path like a normal exit, records the visit, and exits `0`. |
| `FR-JUMP-6`  | When nothing usable matches, the app writes nothing to stdout, records nothing, explains the reason on stderr, and exits `4`. |
| `FR-JUMP-7`  | `--list <terms>` prints the `Information` marker and the ranked matches with favorite marks, visit counts, last-visit dates, and skip reasons, without recording anything. |
| `FR-JUMP-8`  | `-i <terms>` opens the interface with Quick Access filtered by the terms. |
| `FR-JUMP-9`  | `-j`, `--list`, and `-i` require at least one term; otherwise they are usage errors. |

### 1.13 Directory actions

| ID          | Requirement |
| ----------- | ----------- |
| `FR-ACT-1`  | F9 opens an action menu, in the footer, for the current directory, whatever entry is highlighted. It is not available in the drive list. |
| `FR-ACT-2`  | The menu offers: show in the file manager (`E`), open a terminal (`T`), open in the editor (`C`), and copy the full path (`P`); Esc or F9 closes it and other keys are ignored. |
| `FR-ACT-3`  | Programs start with the current directory as their working directory. |
| `FR-ACT-4`  | Programs start detached, in their own window, without a command interpreter, resolved on `PATH` only (never from the current directory); on Windows the editor is `Code.exe`, never the `code.cmd` script, and Windows Terminal receives the folder as its working directory, not as an argument. |
| `FR-ACT-5`  | Actions keep jcd running and report their result or error on the status line. |
| `FR-ACT-6`  | Copying uses the native clipboard and falls back to the terminal clipboard (OSC 52) when no clipboard tool exists. |
| `FR-ACT-7`  | F5 refreshes the listing (or the drive list), keeping the selection on the same name when it still exists. |

### 1.14 Installation and distribution

| ID            | Requirement |
| ------------- | ----------- |
| `FR-INST-1`   | The Windows release is a ZIP archive containing `install.cmd`, `install.ps1`, `jcd_bin.exe`, `jcd.ps1`, and `jcd.cmd` at the archive root. |
| `FR-INST-2`   | `install.ps1` locates `jcd_bin.exe`, `jcd.ps1`, and `jcd.cmd` next to itself via `$PSScriptRoot` and fails with a clear error, before changing anything, if any is missing. |
| `FR-INST-3`   | The installer installs for the current user only, into `%LOCALAPPDATA%\Programs\JCD`, creating the directory if needed; it never requires administrator privileges. |
| `FR-INST-4`   | The installer copies `jcd_bin.exe`, `jcd.ps1`, and `jcd.cmd` into the installation directory, replacing existing files on upgrade. |
| `FR-INST-5`   | The installer adds the installation directory to the **User** `PATH` only, never the system `PATH`, without creating duplicates, and is safe to run repeatedly. Existing entries are preserved exactly: the value is read without expanding variables (`%USERPROFILE%\…` stays a reference) and written back with its original registry kind (`REG_EXPAND_SZ` stays `REG_EXPAND_SZ`). Duplicates are detected after expansion, case-insensitively, ignoring a trailing `\`. Running programs are notified of the change (`WM_SETTINGCHANGE`). |
| `FR-INST-6`   | The installer adds the `jcd` integration function to the current user's `$PROFILE`, creating missing directories and files, preserving existing contents, avoiding duplicates, and is safe to run repeatedly. |
| `FR-INST-7`   | The installer never removes user data; `%AppData%\jcd\config.json` and `%AppData%\jcd\tracked.json` are preserved across upgrades. |
| `FR-INST-8`   | Already-configured conditions (existing installation directory, PATH entry, or profile block) are reported as informational, not as errors. |
| `FR-INST-9`   | The installer removes the "Mark of the Web" (`Zone.Identifier` alternate stream) from the installed files, so the wrapper runs under a normal execution policy without a per-invocation `-ExecutionPolicy Bypass`. |
| `FR-INST-10`  | `install.cmd` runs `install.ps1` with an execution-policy bypass for that run only, using PowerShell 7 when it is on `PATH` and Windows PowerShell otherwise, and returns its exit status. |
| `FR-INST-11`  | The Linux release is a `.tar.gz` archive with one top-level directory containing `install.sh`, `jcd_bin`, and `jcd.sh`. |
| `FR-INST-12`  | `install.sh` installs for the current user, without root, into `~/.local/share/jcd`. It fails with a clear error, before changing anything, on another operating system or architecture or when a file is missing. |
| `FR-INST-13`  | `install.sh` replaces each file atomically, so an upgrade works while jcd is running, and never touches `~/.config/jcd`. |
| `FR-INST-14`  | `install.sh` adds one marked block that sources `jcd.sh` to `~/.bashrc`, creating the file if needed, preserving its contents, permissions, and symbolic link, and never adding the block twice. |
| `FR-REL-1`    | `build_release.ps1` builds the Windows and Linux (amd64) production binaries, stages the distribution files, and produces `dist\jcd-<version>-windows-amd64.zip` and `dist\jcd-<version>-linux-amd64.tar.gz` whose contents match the layouts required by the installers. |
| `FR-REL-2`    | The release build fails immediately if the production build fails. |
| `FR-REL-3`    | In the Linux archive every text file has LF line endings and `jcd_bin` and `install.sh` are executable; in the Windows archive `.cmd` files have CRLF line endings. |
| `FR-REL-3`    | The release version is read from `internal/version/version.go`, so the archive name always matches the version the shipped binary reports. |

## 2. Non-functional requirements

| ID            | Requirement |
| ------------- | ----------- |
| `NFR-1`       | Single self-contained binary; no runtime dependencies beyond the OS. |
| `NFR-2`       | Portable core: filesystem logic is platform-agnostic; OS specifics are isolated in `internal/platform`. |
| `NFR-3`       | The core package has no terminal or UI dependencies so it can be unit-tested directly. |
| `NFR-4`       | Listings of directories with thousands of entries remain responsive, and no directory read blocks the interface for more than 100 ms once it is running. |
| `NFR-5`       | All keys behave consistently on Windows terminals (including Windows Terminal and conhost). |
| `NFR-6`       | The build and test suite run on Windows, Linux, and macOS in CI. |
| `NFR-7`       | Behaviour is covered by unit tests, TUI-level regression tests, and golden snapshots. |
| `NFR-8`       | Specs are updated whenever behaviour changes. |
| `NFR-9`       | Benchmarks cover sorting, searching, and scanning large listings. |

## 3. Acceptance criteria (initial milestone set)

- `go build ./...`, `go vet ./...`, and `go test ./...` pass on all three CI
  platforms.
- `internal/fsentry` has table-driven tests for scan, sort, search, size
  conversion, and attribute masks.
- The interactive TUI (later milestone) reproduces the full key set above.
- A PowerShell integration test verifies that the wrapper changes directory.
