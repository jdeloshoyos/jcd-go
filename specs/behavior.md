# JCD — Behaviour Specification

- **Status:** Draft
- **Version:** 1.4.0
- **Last updated:** 2026-12-21

This document defines exactly how the app behaves. It is the reference for the
test suite.

## 1. Application states

The TUI is a small state machine:

| State         | Description |
| ------------- | ----------- |
| `browsing`    | Normal directory listing and navigation. |
| `searching`   | Search-input mode is active. |
| `help`        | Help screen is displayed. |
| `drive-select`| Windows drive-selection screen. |
| `quick-access`| Quick Access popup for tracked directories. |
| `confirm-run` | Confirmation prompt before launching an executable file. |

Esc in `searching` returns to `browsing`; Esc in `browsing` quits. F1 toggles
`help`. Backspace at a drive root switches to `drive-select`. F4 opens
`quick-access` from `browsing`; Esc there closes it and returns to `browsing`.
Enter on an executable file switches to `confirm-run`; answering returns to
`browsing`. Ctrl+C cancels the session from **every** state (see §7.1).

## 2. Key bindings

### 2.1 Browsing

| Key          | Action |
| ------------ | ------ |
| `↑` / `↓`    | Move cursor one entry; scroll when at the view edge. |
| `PgUp`/`PgDn`| Move cursor one page. |
| `Home`/`End` | Jump to first/last entry. |
| `Enter`      | Enter directory, or open file (executables ask first; see §2.6). |
| `Backspace`  | Go to parent directory and select the directory just left (or drive-select at a drive root). |
| `F1` / `?`   | Toggle help. |
| `F2`         | Cycle sort mode. |
| `F3`         | Enter search mode with an empty query. |
| Any visible character | Enter search mode with that character as the query. |
| `Esc`        | Quit and report the current directory. |
| `Ctrl+C`     | Cancel: quit without reporting a directory. |

Keys already bound to an action keep it: only visible, printable, non-space
characters that are not otherwise mapped start a search (so `?` still toggles
help, and space does not search).

### 2.2 Searching

Typing a query moves the selection to the first match immediately; the matched
substring is highlighted in every matching row. Matching ignores case and
accents. Search can be opened with `F3` (empty query) or by typing any visible
character, which seeds the query.

| Key     | Action |
| ------- | ------ |
| `Enter` | Open the selected match (enter a directory or launch a file), then leave search mode. With a query that matches nothing, Enter does nothing and search stays active; with an empty query, Enter leaves search without opening anything. |
| `Tab`   | Jump to the next match, wrapping around. |
| `Shift+Tab` | Jump to the previous match. |
| `Esc`   | Cancel search mode; the selection is left where it is. |
| `←`/`→` | Move the text cursor within the query. |
| `Backspace` | Delete the previous character. |

### 2.3 Help

| Key          | Action |
| ------------ | ------ |
| `↑` / `↓`    | Scroll one line. |
| `PgUp`/`PgDn`| Scroll one page. |
| `Esc` / `F1` / `?` | Close help. |

### 2.4 Drive selection (Windows)

| Key   | Action |
| ----- | ------ |
| `↑`/`↓`| Move selection. |
| `Enter`| Navigate to the selected drive root. |
| `F1` / `?` | Toggle help; closing it returns here. |
| `Esc`  | Quit and report the last browsed directory. |

When the drive list opens, the drive that was just left is selected.

### 2.5 Quick Access

| Key          | Action |
| ------------ | ------ |
| `F4`         | Open Quick Access from browsing. |
| `↑` / `↓`    | Move the selection between directory entries (section headers are skipped). |
| `PgUp`/`PgDn`| Move one page of entries. |
| `Home`/`End` | First / last entry. |
| `Enter`      | Jump to the selected directory and quit, so the wrapper changes the shell's directory. |
| `F`          | Toggle the selected entry's favorite status. |
| `Esc`        | Close the popup without navigating. |

### 2.6 Launch confirmation

Opening a file whose default action would run a program asks for confirmation
first. The footer shows `Run "<name>"? This launches a program.` with the hint
`[Y]=Run [N]/[Esc]=Cancel`; the file name is truncated first when space is
short.

| Key          | Action |
| ------------ | ------ |
| `Y`          | Launch the file, then return to `browsing`. |
| `N` / `Esc`  | Do not launch; return to `browsing` with the status `not launched`. |
| `Ctrl+C`     | Cancel the session. |
| Any other key| Ignored; the prompt stays (Enter never confirms). |

A file counts as executable when:

- **Windows:** its extension is listed in `PATHEXT` (or, when `PATHEXT` is
  unset, the Windows default `.COM;.EXE;.BAT;.CMD;.VBS;.VBE;.JS;.JSE;.WSF;.WSH;.MSC`),
  compared case-insensitively, or it is one of `.msi`, `.msp`, `.scr`, `.cpl`,
  `.hta`, `.pif`, `.lnk`, `.reg`, whose default action also runs code or
  changes the system. Only the last extension counts (`a.exe.txt` is not
  executable).
- **Unix:** it is a regular file with any execute permission bit set.

The same rule applies when Enter is pressed in search mode.

## 3. Search semantics

- Search is case- and diacritic-insensitive and matches **anywhere** in the
  entry name (substring), not only at the start. Accents are stripped to their
  base character, so `ima` matches `imágenes`, `imá`, `imà`, and `ïma`.
- An empty query matches nothing.
- Typing moves the selection to the first match as soon as one exists; when
  nothing matches, the selection is left unchanged.
- The matched substring is highlighted in every matching row (selected or not)
  while search mode is active.
- `Enter` opens the selected match — entering a directory or launching a file —
  and leaves search mode. It never opens an entry the query does not match:
  with no matches it does nothing (search stays active and the status shows
  `no matches`), and with an empty query it only leaves search mode.
- `Tab` advances to the next match; after the last match it wraps to the first.
- If there are no matches, the footer shows a zero match count and the
  selection is unchanged.
- Search mode does not modify the listing; it only moves the selection.

## 4. Sorting rules

Six modes, cycled by F2:

| Mode | Order |
| ---- | ----- |
| 1    | Name ascending |
| 2    | Last-write time ascending |
| 3    | Size ascending |
| 4    | Name descending |
| 5    | Last-write time descending |
| 6    | Size descending |

Rules that apply to every mode:

1. Directories and drives always precede files.
2. Name comparisons are case-insensitive.
3. For date/size modes, equal keys are broken by ascending name.
4. Name-descending reverses only the name comparison; directories still come
   first.

## 5. Display layout

```
<path>                                                      <- row 1
<N> directories, <M> files; <size> used.      [F2]=... <pos>/<total>  <- row 2
<entry rows>                                                <- rows 3..H-1
[F1]=Show help [ESC]=Quit                 Search: <pattern>  <- row H
```

- When the path is wider than the terminal, it is abbreviated as
  `<leading>[...]<trailing>`.
- Entry row format:
  `<9-char attr mask> <YYYY/MM/DD HH:MM:SS> <name>[ (<size>)]`.
- Drives show `<letter>:` followed by a drive-type label.
- Symbolic links and NTFS junctions or mount points that point to a directory
  are listed as directories: they sort and count with directories, Enter opens
  them, and Backspace returns to the directory that contains the link. They
  keep the `l` attribute and are drawn in the link style so they stay
  distinguishable. A reparse point backed by a regular file is listed as a
  file. Broken links stay link entries; Enter on one reports the failure.

### 5.1 Attribute mask

Nine positions, in order. A dash means the attribute is absent.

| Pos | Letter | Meaning |
| --- | ------ | ------- |
| 1   | `d`    | Directory |
| 2   | `l`    | Reparse point / symlink |
| 3   | `r`    | Read-only |
| 4   | `h`    | Hidden |
| 5   | `s`    | System |
| 6   | `a`    | Archive |
| 7   | `c`    | Compressed |
| 8   | `i`    | Not content indexed |
| 9   | `e`    | Encrypted |

On non-Windows platforms the mask is derived from portable metadata: `d` for
directories, `l` for symlinks, `h` for dotfiles, and `r` when the owner lacks
write permission.

### 5.2 Quick Access popup

The popup is a centered, bordered window overlaid on the directory listing, so
the listing stays visible around it. It contains a single scrollable list
grouped into sections, in this order: Favorites (`★ Favorites`), Recent
(`🕒 Recent`), and Frequent (`🔥 Frequent`). A directory appears in Favorites or
in Recent/Frequent, but never in more than one of them. Empty sections are
omitted.

- Favorite entries are prefixed with `★ `; other entries are indented with two
  spaces so paths stay aligned.
- Each section header is a single line: `- ` followed by the section title and
  a dashed rule that fills the remaining width (for example
  `- ★ Favorites ------------------`); the cursor skips it.
- The popup footer shows `[↑↓]=Move [Enter]=Go [F]=Favorite [Esc]=Close`.
- When no tracked directory is available, the popup shows
  `No tracked directories yet.`

Paths wider than the popup are **middle-truncated at segment boundaries**: the
beginning (volume/root and as many leading segments as fit) and the end
(ideally the parent and leaf) are preserved, and removed middle segments are
replaced by `...`. For example:

```
C:\users\jaime\documents\projects\doccompose\backend
C:\users\jaime\...\doccompose\backend
C:\users\...\doccompose\backend
C:\...\doccompose\backend
```

Segment names are not cut while a shorter segment combination still fits. Only
as a last resort is the leaf itself truncated.

## 6. Size formatting

Sizes use standard IEC binary units. Values below 1 KiB are shown as whole
bytes (`512 B`). Larger values are divided by 1024 and shown with one decimal
place and an IEC unit: `KiB`, `MiB`, `GiB`, `TiB`, `PiB`, `EiB`, `ZiB`, `YiB`.

A value that would round to `1024.0` is promoted to the next unit, so
1 MiB − 1 byte renders as `1.0 MiB` rather than `1024.0 KiB`. This is a
deliberate change from the legacy `KB`/`MB` formatting.

## 7. Exit and output protocol

### 7.1 Success and cancellation

The app restores the terminal, then writes **two lines** to stdout: a banner
followed by the target path.

```
JCD Terminal Directory Navigator v<version>
<absolute target path>
```

and exits with status `0`. Nothing else is written to stdout.

**Cancellation.** Ctrl+C (from any state) quits without reporting a directory:
the app writes **nothing** to stdout, records no visit, and exits with status
`0`. The wrapper therefore leaves the shell's location unchanged. An interrupt
signal behaves the same way.

**Warnings.** A problem with the Quick Access history (see §12) is reported on
stderr as `jcd: warning: …` before the interface starts; it never changes the
exit status or stdout.

### 7.2 Failure

Errors are written to stderr and the process exits non-zero:

| Exit code | Meaning |
| --------- | ------- |
| `0`       | Success; banner and path written to stdout (or nothing, when cancelled). |
| `1`       | Runtime error (e.g. cannot read directory). |
| `2`       | Usage error (e.g. invalid argument). |
| `3`       | Terminal too small. |

### 7.3 Shell wrapper

A thin wrapper consumes the stdout lines and changes the parent shell's working
directory. Because the wrapper captures stdout, the TUI renders to **stderr**;
stdout carries only the banner and the path. The wrapper prints the banner and a
confirmation line, then applies the path (the last line). For PowerShell:

```powershell
$binary = if ($env:JCD_BIN) { $env:JCD_BIN } else { 'jcd_bin' }
$global:LASTEXITCODE = 0

# jcd writes UTF-8; force UTF-8 decoding for the native command and restore it.
$oldOutputEncoding = [Console]::OutputEncoding
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
try {
    $result = & $binary @args
} finally {
    [Console]::OutputEncoding = $oldOutputEncoding
}

if ($LASTEXITCODE -ne 0) { return }

$raw = @($result)
if ($raw.Count -eq 0) { return }

# --help / --version are informational: relay the text after the marker.
if ($raw[0] -eq 'Information') {
    $raw | Select-Object -Skip 1
    return
}

$lines = $raw | Where-Object { -not [string]::IsNullOrWhiteSpace($_) }
if ($lines.Count -eq 0) { return }

if ($lines.Count -ge 2) { Write-Host $lines[0] }   # banner
$target = $lines[-1]
if (Test-Path -LiteralPath $target -PathType Container) {
    Write-Host "Changing current directory to $target"
    Set-Location -LiteralPath $target
} else {
    [Console]::Error.WriteLine("jcd: '$target' is not a valid directory")
}
```

The path is transferred as **UTF-8**. Windows PowerShell 5.1 decodes a native
command's stdout with `[Console]::OutputEncoding`, which defaults to the OEM code
page (for example CP850). Reading UTF-8 bytes that way corrupts non-ASCII names:
the bytes for `á` (`0xC3 0xA1`) become `├í`, so `Imágenes` arrives as
`Im├ígenes`. A wrapper must therefore save `[Console]::OutputEncoding`, set it
to UTF-8 for the duration of the call, and restore it afterwards. This only
affects the captured stdout; the TUI renders directly to stderr and is
unaffected.

The Go process never attempts to modify the parent shell's directory directly
(a child process cannot portably change its parent's working directory). The
wrapper must therefore run in the caller's session (an alias or function in the
PowerShell profile), not in a separate process.

The repository ships this wrapper as `scripts/jcd.ps1`. `JCD_BIN` overrides the
executable it invokes, which also makes the wrapper easy to test.

### 7.4 Informational output

`--help` and `--version` are informational: they exit `0` but must not be
mistaken for a directory-change result. To make the two success shapes
distinguishable, the executable writes a **mode-selector line** first on stdout:

| First stdout line | Meaning |
| ----------------- | ------- |
| `Information`     | The remaining stdout is informational text (`--help` / `--version`). The wrapper relays it verbatim, preserving blank lines, and changes no directory. |
| *(anything else)* | Navigation result: a banner line followed by the target path, handled as in §7.3. |

The marker string is defined once as `cli.ModeInfo` in the Go code and matched
literally by the wrapper, so the two stay in sync. The wrapper consumes the
marker line rather than relaying it, so `jcd --help` and `jcd --version` produce
the same output as running the executable directly. Running the executable
directly shows the marker, which keeps the protocol human-readable.

## 8. Path resolution at startup

1. With no argument, use the current working directory.
2. Resolve relative arguments against the current working directory.
3. On Windows, an argument beginning with `\` is relative to the current drive
   root.
4. Trim trailing separators.
5. Verify the result is an existing directory; otherwise exit `2`.
6. If the app started on `drive-select` and the user quits without choosing a
   drive, report the last browsed directory.
7. A leading `--` ends option parsing, so a directory whose name begins with
   `-` can be passed as `jcd -- -dirname`.
8. Unknown options are usage errors (exit code `2`).

## 9. Terminal requirements

- Minimum size: 80 columns × 20 rows. Smaller terminals cause exit code `3`
  with a stderr message.
- The terminal is restored on every exit path (normal quit, error, signal).

## 10. Configuration

An optional JSON file configures the interface. It is resolved in this order:

1. `--config <path>`, `-c <path>`, or `--config=<path>`
2. the `JCD_CONFIG` environment variable
3. `<UserConfigDir>/jcd/config.json`

A missing file is not an error. Recognised fields:

| Field   | Values | Default |
| ------- | ------ | ------- |
| `theme` | `default`, `mono` | `default` |
| `sort`  | `name_asc`, `name_desc`, `date_asc`, `date_desc`, `size_asc`, `size_desc` | `name_asc` |
| `mouse` | boolean | `false` |

An invalid file, theme, or sort value is a usage error (exit code `2`).

When `mouse` is enabled, the mouse wheel moves the selection (and scrolls the
help screen) and left-clicking an entry selects it. Mouse support is off by
default so the terminal's native text selection keeps working.

## 11. Themes

Two themes are available:

- `default` — color-coded directories, files, links, and drives.
- `mono` — no colors; relies on bold, underline, and reverse video.

The help screen is a full-screen bordered panel in both themes.

## 12. Quick Access tracking

JCD keeps a single persisted collection of the directories the user has
selected. There are no separate "recent" and "frequent" collections: all views
are derived from this one list.

- A visit is recorded whenever the app exits normally with a reported
  directory (Esc, or Enter in Quick Access), just before the banner and path
  are written to stdout. A cancelled session (Ctrl+C) records nothing.
- If the directory is already tracked, its visit count is incremented and its
  last-visited time is updated; otherwise a new entry is created with a visit
  count of `1`.
- At most 100 directories are kept. When the collection exceeds the limit, the
  lowest-ranked entries are removed, favoring favorites, then frequently used
  (higher visit count), then recently used directories.
- Each tracked directory is classified as **present**, **gone**, or
  **unknown**. It is *gone* only when the filesystem positively reports that it
  does not exist (or is no longer a directory) while its volume root (`C:\`,
  `\\server\share\`, or `/`) is reachable. Any other outcome — an unplugged
  drive, a disconnected mapped drive, an offline share, an access error — is
  *unknown*. Checks run concurrently and are bounded in time: 750 ms when the
  popup is built and 2 s on exit; a check that has not finished counts as
  unknown.
- The popup hides directories that are gone and shows the rest, including
  unknown ones.
- On exit, before the visit is recorded, non-favorite directories that are gone
  are removed. **Favorites are never removed automatically.**
- The history file is written **atomically**: the new contents go to a
  temporary file in the same directory, which then replaces `tracked.json`. A
  crash never leaves a partial file.
- Saving **merges** with the file on disk, so several JCD sessions running at
  once do not overwrite each other. Relative to what a session last loaded or
  saved: its new visits are added to the count on disk, the newest visit time
  wins, a favorite flag it changed overrides the one on disk, entries added by
  other sessions are kept, and entries it removed stay removed unless another
  session changed them since.
- A history file that cannot be parsed is **never overwritten**. It is renamed
  to `tracked.json.corrupt-<UTC timestamp>` (for example
  `tracked.json.corrupt-20261221T153000Z`), a warning is printed, and the
  session starts with an empty history. If the file cannot be read at all, or
  the rename fails, the file is left untouched, a warning is printed, and
  nothing is saved during that session. If the file becomes unparseable while
  a session runs, that session's save is skipped.
- The history is stored separately from the configuration in
  `<UserConfigDir>/jcd/tracked.json` (`%AppData%\jcd\tracked.json` on Windows)
  as `{"directories": [...]}`. Each entry records `path`, `visit_count`,
  `last_visited_utc`, and `favorite`.
- The Favorites section lists every favorite, ordered by recency. Recent lists
  the 10 most recently visited non-favorites. Frequent lists the 10 most visited
  non-favorites, newest first on ties. Favorites are excluded from Recent and
  Frequent, so every directory appears in only one section.
