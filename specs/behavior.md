# JCD — Behaviour Specification

- **Status:** Draft
- **Version:** 1.5.0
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
| `actions`     | Action menu for the current directory (F9). |

Esc in `searching` returns to `browsing`; Esc in `browsing` quits. F1 toggles
`help`. Backspace at a drive root switches to `drive-select`. F4 opens
`quick-access` from `browsing`; Esc there closes it and returns to `browsing`.
Enter on an executable file switches to `confirm-run`; answering returns to
`browsing`. F9 opens `actions` from `browsing` only; choosing an
action or pressing Esc returns to `browsing`. Ctrl+C cancels the
session from **every** state (see §7.1).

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
| `Ctrl+D`     | Toggle the current directory's favorite status (adding it to the history if needed). |
| `F5`         | Refresh the listing, keeping the selection on the same name when it still exists. |
| `F9`         | Open the action menu for the current directory (§2.7). |

Keys already bound to an action keep it: only visible, printable, non-space
characters that are not otherwise mapped start a search (so `?` still toggles
help, and space does not search).

### 2.1.1 Loading a directory

Opening a directory, a link, or a drive, going up, and refreshing all read the
directory in the background:

- jcd waits up to **100 ms** for the result. A directory that loads in that
  time appears at once, with no other visible effect. Keys typed ahead are
  handled afterwards, in order, against the new listing.
- Otherwise the previous listing stays on screen and the footer shows
  `Loading "<name>"…`, the elapsed seconds, and `[Esc]=Cancel` until the
  directory arrives.

While that message is shown:

| Key          | Action |
| ------------ | ------ |
| `Esc`        | Cancel the load and stay where the user was, with the status `loading canceled`. A second `Esc` quits as usual. |
| `Ctrl+C`     | Cancel the session. |
| Any other key, mouse input, or pasted text | Ignored, so nothing acts on the outdated listing. |

- The current directory, the listing, and the selection change only when a load
  succeeds. A failed load reports its error (§5.3) and a canceled one is
  discarded even if its result arrives later; both leave everything as it was.
- For **300 ms** after a load that showed the message ends by itself, `Esc` is
  ignored, so a press meant to cancel the load cannot quit jcd instead.
  Pressing any other key ends this protection.
- The first directory is read before the interface starts, so its errors keep
  going to stderr with the documented exit codes.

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
| `F5`   | Re-enumerate the drives. |
| `Esc`  | Quit and report the last browsed directory. |

When the drive list opens, the drive that was just left is selected.

### 2.5 Quick Access

| Key          | Action |
| ------------ | ------ |
| `F4`         | Open Quick Access from browsing; in the popup, close it. |
| `↑` / `↓`    | Move the selection between directory entries (section headers are skipped). |
| `PgUp`/`PgDn`| Move one page of entries. |
| `Home`/`End` | First / last entry. |
| `Enter`      | Jump to the selected directory and quit, so the wrapper changes the shell's directory. |
| Any visible character | Add it to the filter (see below). A space separates terms once the filter has a term. |
| `Backspace`  | Delete the last character of the filter. |
| `F2`         | Toggle the selected entry's favorite status. |
| `Del`        | Forget the selected entry (remove it from the history). A favorite asks first: `Forget this favorite? [Y]=Forget [N/Esc]=Keep`; while asking, only `Y`, `N`, `Esc`, and `Ctrl+C` act. |
| `Esc`        | Clear the filter if there is one; otherwise close the popup without navigating. |

**Filtering.** Typing narrows the popup with the directory-jump rules of §13:
terms are matched case- and diacritic-insensitively, in order, with the last
term in the last path component. While a filter is active the popup shows a
single section, `🔎 Matches`, holding **every** tracked directory that matches
(not only the ones shown in Recent and Frequent), ranked exactly like
`jcd <terms>`, with the best match selected. Directories known to be gone are
hidden as usual. `jcd -i <terms>` opens the popup with this filter already
applied.

### 2.6 Launch confirmation

Opening a file whose default action would run a program asks for confirmation
first. The footer shows `Run "<name>"? This launches a program.` with the hint
`[Y]=Run [N/Esc]=Cancel`; the file name is truncated first when space is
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

### 2.7 Directory actions

`F9` acts on the **current directory**: the one shown in the header. The
highlighted entry plays no part. The footer becomes
`This folder: [E]=Explorer [T]=Terminal [C]=VS Code [P]=Copy path [Esc]=Close`
(`[C]=Editor` when an editor opener is configured). The listing stays visible
and the selection does not move. The drive list has no current directory, so
`F9` does nothing there.

| Key | Action |
| --- | ------ |
| `E` | Show the directory in the file manager (File Explorer on Windows). |
| `T` | Open a terminal window in the directory. |
| `C` | Open the directory in Visual Studio Code (or the configured editor). |
| `P` | Copy the directory's full path to the clipboard. |
| `Esc` / `F9` | Close the menu. |
| `Ctrl+C` | Cancel the session. |
| Any other key | Ignored; the menu stays. |

- Every program starts with the current directory as its working directory.
- Choosing an action closes the menu and keeps jcd running. The status line
  reports the result (`opened in Explorer`, `copied path: C:\work\docs`) or the
  error (`could not open in a terminal: no suitable program found`); see §5.3.
- Programs are started detached, in their own window (a new console on
  Windows), and never through a command interpreter: the path reaches the
  program as a single argument or as the working directory, so characters such
  as `&`, `%`, `^`, and `;` are never interpreted.
- Default programs:
  - **Windows:** `E` uses the Shell's default action on the folder; `T` starts
    Windows Terminal (`wt.exe -d .` in the folder; the path is not passed as an
    argument, because Windows Terminal splits its arguments at `;`), or
    PowerShell (`pwsh.exe`, then `powershell.exe`) when Windows Terminal is not
    installed; `C` starts `Code.exe` directly — located next to the
    `bin\code.cmd` found on `PATH`, or in the default per-user or machine-wide
    install folder — and never runs the `code.cmd` script. Programs are looked
    up on `PATH`, never in the current directory.
  - **macOS:** `open`, `open -a Terminal`, and `code`.
  - **Linux:** `xdg-open`; `$TERMINAL`, `x-terminal-emulator`,
    `gnome-terminal`, `konsole`, or `xterm`; and `code`.
- The clipboard is set through the Windows clipboard API (Unicode text), or
  `pbcopy`, `wl-copy`, `xclip`, or `xsel`. When none is available, jcd asks the
  terminal to set its clipboard (OSC 52) and the status says `(via the
  terminal)`.
- Each of `E`, `T`, and `C` can be replaced in the configuration (§10,
  `openers`).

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
<key hints, status message, or prompt>                      <- row H
```

- The browsing footer lists
  `[F1]=Help [F3]=Search [F4]=Quick [F9]=Actions [Enter]=Open [Bksp]=Up [ESC]=Quit`:
  function keys first, in numeric order (`F2` is on row 2; the arrow keys and
  `F5` are not listed, for lack of room). The drive list shows
  `[F1]=Help [↑↓]=Select [Enter]=Open [ESC]=Quit`. A status message temporarily
  replaces the hints (§5.3).
- When the path is wider than the terminal, it is abbreviated as
  `<leading>[...]<trailing>`.
- When the current directory is a favorite, the path is prefixed with `★ `;
  the marker stays visible when the path is abbreviated.
- Entry row format:
  `<9-char attr mask> <YYYY/MM/DD HH:MM:SS> <name>[ (<size>)]`.
- Control characters in names and paths (C0, DEL, and C1, including the ESC
  that starts terminal escape sequences) are displayed as `?`, so a file name
  can never move the cursor, recolor the screen, or send commands to the
  terminal. This applies to the listing, the header, Quick Access, and the
  launch prompt. Only Unix filesystems allow such names.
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
- The popup footer shows
  `[Type]=Filter [F2]=Favorite [Del]=Forget [Enter]=Go [Esc]=Close`; while
  filtering it shows
  `[Bksp]=Edit [F2]=Favorite [Del]=Forget [Enter]=Go [Esc]=Clear`, and the title
  line shows `Filter: <query>_` on the right.
- When no tracked directory is available, the popup shows
  `No tracked directories yet.`; when a filter matches nothing, it shows
  `No tracked directory matches "<query>".`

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

### 5.3 Status messages

Results and errors appear in the footer, in place of the key hints:

- A **notification** (for example `copied path: ...`, `not launched`,
  `refreshed`, `sorted by ...`) disappears after **2 seconds**.
- An **error** (for example a directory that cannot be read, or a program that
  cannot be opened) disappears after **5 seconds**, to leave time to read it.
- A key press in the listing or the drive list, or a click on an entry, clears
  the message at once.
- Each message has its own full duration: the timer of an earlier message never
  removes a later one, even when both have the same text.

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

**Unreportable paths.** The protocol is line-based, so a target path that
contains a line break (possible only on Unix) cannot be reported. The app
writes an error to stderr, records nothing, and exits `1` instead.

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
| `4`       | Directory jump: no usable tracked directory matches (see §13). |

### 7.3 Shell wrappers

A thin wrapper consumes the stdout lines and changes the parent shell's working
directory. Because the wrapper captures stdout, the TUI renders to **stderr**;
stdout carries only the banner and the path. The wrapper prints the banner and a
confirmation line, then applies the path (the last line).

| Shell | Wrapper | How `jcd` reaches it |
| ----- | ------- | -------------------- |
| PowerShell | `scripts/jcd.ps1` | A `jcd` function in the profile, or `PATH`. |
| cmd.exe | `scripts/jcd.cmd` | `PATH`. |
| bash | `scripts/jcd.sh` | Sourced from `~/.bashrc`; defines a `jcd` function. |

Every wrapper follows the same rules: arguments pass through unchanged; a
non-zero exit status changes no directory (cmd.exe and bash return that status
to the caller); empty output means a canceled session and changes nothing;
informational output is relayed (§7.4); a target that is not a directory is
reported on stderr; and `JCD_BIN` overrides the executable.

`jcd.ps1` and `jcd.cmd` are installed in the same directory. PowerShell looks
for aliases, then functions, then `.ps1` files before `.cmd` files, so typing
`jcd` there never runs `jcd.cmd`, whose directory change would be lost.
cmd.exe does not run `.ps1` files, so it always finds `jcd.cmd`.

#### 7.3.1 PowerShell

```powershell
$binary = if ($env:JCD_BIN) { $env:JCD_BIN } else { 'jcd_bin' }
$global:LASTEXITCODE = 0

# jcd writes UTF-8; force UTF-8 decoding for the native command and restore it.
# Hosts without a console (such as the ISE) cannot change it; the call still runs.
$oldOutputEncoding = $null
try {
    try {
        $oldOutputEncoding = [Console]::OutputEncoding
        [Console]::OutputEncoding = [System.Text.Encoding]::UTF8
    } catch { $oldOutputEncoding = $null }
    $result = & $binary @args
} finally {
    if ($null -ne $oldOutputEncoding) {
        try { [Console]::OutputEncoding = $oldOutputEncoding } catch { }
    }
}

if ($LASTEXITCODE -ne 0) { return }

$raw = @($result)
if ($raw.Count -eq 0) { return }

# --help / --version are informational: relay the text after the marker.
if ($raw[0] -eq 'Information') {
    $raw | Select-Object -Skip 1
    return
}

# @() keeps a single line an array, so $lines[-1] is the line, not its last char.
$lines = @($raw | Where-Object { -not [string]::IsNullOrWhiteSpace($_) })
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

#### 7.3.2 cmd.exe

- The executable is `jcd_bin.exe` next to `jcd.cmd`, given by its full path;
  when it is not there, `jcd_bin.exe` is searched on `PATH` only. The current
  directory, which cmd.exe searches first, is never used, so a planted program
  cannot run. System tools are called by their full path for the same reason.
- stdout goes to a temporary file in `%TEMP%`, which is always deleted. This
  keeps the exit status and avoids re-parsing the arguments.
- The file is read as UTF-8 (`chcp 65001`) and the previous code page is
  restored afterwards.
- Delayed expansion is off, so `%`, `!`, `^`, and `&` in a path are literal.
- The directory changes with `cd /d` after `endlocal`, because `endlocal`
  restores the previous directory. No variable leaks into the session.
- cmd.exe cannot use a UNC path as its current directory: the wrapper reports
  `jcd: cmd.exe cannot change to the network path ...` and returns `1`.

#### 7.3.3 bash

- `jcd.sh` is sourced and defines the function `jcd`. It works with bash 3.2
  and later.
- The executable is `jcd_bin` next to `jcd.sh`, or on `PATH` when it is not
  there.
- The directory changes with the shell's own `cd`, so `cd -` returns to the
  previous one.

### 7.4 Informational output

`--help` and `--version` are informational: they exit `0` but must not be
mistaken for a directory-change result. To make the two success shapes
distinguishable, the executable writes a **mode-selector line** first on stdout:

| First stdout line | Meaning |
| ----------------- | ------- |
| `Information`     | The remaining stdout is informational text (`--help` / `--version`). The wrapper relays it verbatim, preserving blank lines, and changes no directory. |
| *(anything else)* | Navigation result: a banner line followed by the target path, handled as in §7.3. |

The marker string is defined once as `cli.ModeInfo` in the Go code and matched
literally by the wrappers, so they stay in sync. The wrapper consumes the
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
6. On Windows, spell the directory as it is stored on disk: the drive letter
   is upper-cased, every existing component takes its on-disk case, and 8.3
   short names (`PROGRA~1`) are expanded. Links and junctions are not
   resolved; components that cannot be looked up keep the given spelling. So
   `jcd c:\users\me` shows, records, and reports `C:\Users\Me`.
7. If the app started on `drive-select` and the user quits without choosing a
   drive, report the last browsed directory.
8. A leading `--` ends option parsing, so a directory whose name begins with
   `-` can be passed as `jcd -- -dirname`.
9. Unknown options are usage errors (exit code `2`).
10. A single argument that does **not** name an existing directory is tried as
    a directory jump (§13) when it is a plain name. An argument that looks like
    a path — it contains `\` or `/`, starts with a drive (`C:`), or is `.` or
    `..` — is never a jump: if it names no directory, it is a usage error
    (exit `2`) as before. Several arguments, or `-j`, `--list`, or `-i`, always
    mean a jump.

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
| `openers` | object mapping `explorer`, `terminal`, `editor` to an array of strings | none |

An invalid file, theme, sort value, or opener is a usage error (exit code `2`).

`openers` replaces the program behind a directory action (§2.7). Each value is
the program followed by its arguments; every `{path}` in an argument is
replaced by the current directory. The program is looked up on `PATH` and
started in that directory, without a shell. An unknown opener name, an empty array, or an empty
program name is invalid. For example:

```json
{
  "openers": {
    "editor": ["notepad++.exe", "-multiInst", "{path}"],
    "terminal": ["alacritty.exe"]
  }
}
```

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
- If the directory is already tracked, its visit count is incremented, its
  last-visited time is updated, and its stored spelling is replaced by the
  latest one (so older `c:\users\...` variants converge on the canonical
  spelling); otherwise a new entry is created with a visit
  count of `1`.
- At most 100 directories are kept. When the collection exceeds the limit, the
  lowest-ranked entries are removed, favoring favorites, then frequently used
  (higher visit count), then recently used directories.
- Each tracked directory is classified as **present**, **gone**, or
  **unknown**. It is *gone* only when the filesystem positively reports that it
  does not exist (or is no longer a directory) while its volume root (`C:\`,
  `\\server\share\`, or `/`) is reachable. Any other outcome — an unplugged
  drive, a disconnected mapped drive, an offline share, an access error — is
  *unknown*. Checks run concurrently and are bounded in time; a check that has
  not finished counts as unknown. On exit they get 2 s.
- The popup checks every tracked directory **once, when it opens**, and reuses
  the answers while it stays open: filtering, toggling a favorite, and
  forgetting an entry never touch the disk to check existence. It waits up to
  100 ms for the answers; the remaining checks continue in the background for
  up to 5 s.
- The popup hides directories that are gone and shows the rest, including
  unknown ones. When a background check finds that one is gone, it disappears
  from the open popup and the selection stays on the same directory (or moves
  to a neighbor if the selected one disappeared).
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
- `Ctrl+D` while browsing marks the current directory as a favorite (adding it
  with no visits if it is not tracked yet) or unmarks it, saves immediately,
  and reports `★ added to favorites` or `removed from favorites`. `F2` in Quick
  Access toggles the selected entry and `Del` forgets it; both save
  immediately.
- The Favorites section lists every favorite, ordered by recency. Recent lists
  the 10 most recently visited non-favorites. Frequent lists the 10 most visited
  non-favorites, newest first on ties. Favorites are excluded from Recent and
  Frequent, so every directory appears in only one section.

## 13. Directory jump

`jcd <terms...>` changes straight to the best matching tracked directory (the
Quick Access collection of §12) without starting the interface.

### 13.1 When an argument is a jump

| Command | Meaning |
| ------- | ------- |
| `jcd <name>` where `<name>` is an existing directory (relative or absolute) | Open the interface there (unchanged behaviour). |
| `jcd <name>` where `<name>` is a plain name and no such directory exists | Jump with the term `<name>`. |
| `jcd <path>` that looks like a path (`\`, `/`, `C:`, `.`, `..`) and does not exist | Usage error, exit `2`. |
| `jcd <term> <term>...` | Jump with all terms. |
| `jcd -j <terms...>` / `--jump` | Jump even when a directory named like the term exists. |
| `jcd --list <terms...>` | List the ranked matches instead of jumping. |
| `jcd -i <terms...>` / `--interactive` | Open Quick Access filtered by the terms (§2.5). |

`-j`, `--list`, and `-i` without any term are usage errors (exit `2`). An
argument may contain several space-separated terms (`jcd "doc back"`).

### 13.2 Matching

Terms and paths are folded exactly like the listing search: case and accents
are ignored. A tracked directory matches when:

1. every term occurs in its path, **in the order given**, each occurrence after
   the previous one; and
2. the **last term occurs in the last path component** (the leaf).

So `jcd back` matches `C:\work\doccompose\backend`, `jcd doc back` narrows it,
`jcd back doc` does not match it, and `jcd projects` does not match
`C:\projects\deep\other`. A bare drive root has no leaf and never matches.

### 13.3 Ranking

Matches are ordered by, in turn:

1. how the last term fits the leaf: **exact** name, then **prefix**, then
   **substring**;
2. favorites before non-favorites;
3. **frecency**: the visit count weighted by the time since the last visit —
   ×4 within the last hour, ×2 within the last day, ×0.5 within the last week,
   ×0.25 otherwise;
4. the path, alphabetically, so the order is deterministic.

### 13.4 Result

- The first match that is usable is the target. A match is skipped when it is
  the current directory, or when its existence check (§12, bounded to 2 s)
  does not report it as present (gone or unavailable), because the shell could
  not enter it.
- A jump ends exactly like a normal exit: the banner and the path are written
  to stdout, the visit is recorded (after the usual pruning), and the exit
  status is `0`. The wrapper changes directory as usual.
- No interface is started, so the terminal-size requirement does not apply.
- When nothing usable matches, nothing is written to stdout, nothing is
  recorded, and the exit status is `4`. stderr explains why:
  - `jcd: no tracked directory matches "<terms>"`;
  - for a single plain name: `jcd: "<name>" is not a directory here, and no
    tracked directory matches it`;
  - when only skipped matches exist: `jcd: no reachable tracked directory
    matches "<terms>" (...; see jcd --list <terms>)`.

### 13.5 Listing candidates

`jcd --list <terms...>` writes the `Information` mode-selector line (§7.4)
followed by one line per match, best first, and records nothing:

```
★ C:\fav\jcd  (3 visits, last 2026-12-20)
  C:\work\jcd  (10 visits, last 2026-12-21; current directory)
```

`★` marks favorites. A note says when a match would be skipped (`current
directory`, `missing`, or `unavailable`). The wrapper relays the list verbatim.
With no match, nothing is written to stdout and the exit status is `4`.
