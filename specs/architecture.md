# JCD — Architecture

- **Status:** Draft
- **Version:** 1.5.0
- **Last updated:** 2026-12-21

## 1. Technology stack

| Concern        | Choice |
| -------------- | ------ |
| Language       | Go 1.27.3 |
| TUI runtime    | Bubble Tea v2 (`charm.land/bubbletea/v2`, v2.1.x) |
| Styling/layout | Lip Gloss v2 (`charm.land/lipgloss/v2`) |
| Components     | Bubbles v2 (`charm.land/bubbles/v2`): `textinput`, `viewport` |
| CLI/config     | Cobra and Huh are candidates for a later milestone, not initial |

Bubble Tea v2 is chosen because it provides the Elm-style event loop, an
alternate-screen cell renderer, resize handling, and mouse support, while
leaving the listing layout fully under our control. Lower-level libraries
(`tcell`, `termbox`, `gocui`) would require re-implementing scrolling, input
parsing, and redraw.

## 2. Package layout

```
cmd/jcd/              command entry point: arguments, run loop, output protocol
internal/cli/         start-directory resolution, argument parsing, exit codes
internal/config/      optional JSON configuration (theme, sort, mouse, openers)
internal/fsentry/     portable model + pure logic (no TUI, no OS-specific code)
internal/history/     tracked-directory store for Quick Access
internal/jump/        matching and ranking of tracked directories (jump, Quick Access filter)
internal/tui/         Bubble Tea model, update, view, styles, help
internal/platform/    the only package with build-tagged OS-specific code
internal/version/     semantic version, single source of truth
internal/integration/ end-to-end tests for the shell wrapper contract
scripts/              shell wrappers, installer, and release tooling
specs/                living specifications
testdata/             fixture trees for tests
```

`internal/shellout` is intentionally absent: path emission and exit codes are
small enough to live in `cmd/jcd` and `internal/cli`.

## 3. Dependency rules

```
cmd/jcd  ──────────────►  internal/tui  ──────►  internal/fsentry
   │                          │                     ▲
   │                          └──────►  internal/history
   └──────────►  internal/platform  ──────────────┘
```

- `internal/fsentry` imports **only the standard library**. It must stay free
  of terminal and OS-specific dependencies.
- `internal/jump` imports `internal/history` (the tracked entries) and
  `internal/fsentry` (`Fold`), so jump matching and the listing search share
  one folding rule. It has no terminal or OS dependencies.
- `internal/history` also imports only the standard library. It owns the
  tracked-directory store used by Quick Access and has no terminal
  dependencies.
- `internal/platform` imports `internal/fsentry` to construct entries and
  attribute models. It is the only package with `//go:build` OS tags.
- `internal/tui` imports `internal/fsentry` for the model, `internal/history`
  for Quick Access, and `internal/platform` for OS actions (open file, drive
  list). It does not import `cmd`.
- `cmd/jcd` wires everything together and owns process exit. It loads the
  history store, passes it to the TUI, records the final selection, and saves
  the store. It also runs directory jumps (`resolveTarget` decides between
  opening a directory and jumping; `runJump` ranks with `internal/jump`,
  probes candidates, and reports the target) without starting the TUI.
- `internal/tui` imports `internal/jump` for the Quick Access filter.

Because OS-specific attribute extraction is injected into `fsentry.ScanDir` as
a function (`fsentry.AttrFunc`), the platform package implements the interface
without creating an import cycle.

## 4. Core model (`internal/fsentry`)

- `Entry` — name, path, kind, size, modification time, attributes, drive type.
- `Attributes` — portable attribute model with `Mask()` rendering.
- `Kind` — file, directory, symlink, drive, other.
- `DriveType` — mirrors the Windows `GetDriveType` values.
- `SortMode` — the six legacy modes, with `String`, `Next`, and `Normalize`.
- `Listing` — scan result with entries, directory count, and total file bytes.
- `ScanDirContext(ctx, dir, AttrFunc, SortMode)` — `ScanDir` that stops early
  when `ctx` is canceled.
- `ScanDir(dir, AttrFunc, SortMode)` — reads a directory, builds entries,
  computes summary counts, and sorts. Symlinks and irregular entries (Go's
  classification of NTFS junctions and mount points) are resolved with
  `os.Stat`: a directory target makes the entry a `KindDir` with the
  `Symlink` attribute; a regular-file target behind an irregular entry makes it
  a `KindFile`.
- `Sort`, `Matches`, `CountMatches`, `NthMatch`, `HumanFileSize` — pure
  helpers.
- `Fold` — the case- and diacritic-folding used by every match in the app.
  `ScanDir` caches each entry's folded name (`Entry.FoldedName`), so a search
  keystroke compares precomputed strings instead of re-folding every name.

`TotalBytes` sums **regular files only**, so it is meaningful and stable across
platforms (on Windows, directory sizes are zero, so this matches the legacy
value).

## 5. TUI model (`internal/tui`)

Follows the Elm architecture:

- `Model` holds the current `Listing`, cursor/offset, sort mode, search query,
  active theme, mouse flag, the tracked-directory store, and the active state
  (`browsing`, `searching`, `help`, `drive-select`, `quick-access`,
  `confirm-run`, `actions`). OS actions are injected as functions (`openFile`,
  `isExecutable`, `probePath`, `actions`, `scan`) so tests never launch programs or touch real
  history locations.
- Quitting has two outcomes: `quit` (Esc, Quick Access Enter) sets `ChosenDir`;
  `cancel` (Ctrl+C) sets `Cancelled` and leaves `ChosenDir` empty. `cmd/jcd`
  prints and records nothing for a cancelled session.
- `Update` handles key, mouse, and resize messages, switching on state.
- Status messages are set only through `setStatus` and `setError`, which number
  each message. `Update` starts one timer per new message; the timer's
  `statusExpiredMsg` carries that number and is ignored when a newer message
  has replaced it.
- Every directory change goes through `load(loadRequest)` (`load.go`). It scans
  in a goroutine and waits `loadGrace` for the result, applying it in the same
  `Update` when it is in time, so type-ahead keeps working. Otherwise it stores
  a numbered `pendingLoad` and returns a command that delivers a `loadDoneMsg`;
  messages with another number are ignored. `pendingLoad` is deliberately not a
  `State`: the previous state keeps rendering underneath. The goroutine works
  only on values it owns, never on the model.
- Quick Access caches existence checks in `quickStates` when it opens
  (`probeQuick`); rebuilding the rows performs no I/O. Late answers arrive as a
  numbered `quickProbeMsg`.
- The tests set `loadGrace` high enough to wait for every fast load and inject
  a directory reader they can hold and release, so they do not depend on
  timing.
- `View` renders the header, entry viewport, and footer with Lip Gloss and
  sets the terminal mouse mode when enabled.
- The listing is a **hand-rolled viewport** for pixel-faithful columns. Help
  uses `bubbles/viewport`; search uses `bubbles/textinput`.
- Quick Access is a centered bordered popup overlaid on the directory listing
  (the listing stays visible around it), flattened into a single list of
  section and entry rows. Navigation skips section rows; long paths are
  middle-truncated at segment boundaries (`truncateMiddlePath`).
- `Theme` bundles all styles. `default` is color-coded; `mono` uses bold,
  underline, and reverse video only.

Terminal actions (alternate screen) are declared on `tea.View` in v2.

### 5.1 Rendering and streams

The interface renders to **stderr** (`tea.WithOutput(os.Stderr)`). The shell
wrapper captures stdout to obtain the final directory, so stdout must carry
exactly one line: the resolved path. Input still comes from the terminal;
Bubble Tea v2 opens the TTY automatically when stdin is not a terminal.

The wrapper is invoked in the caller's session and applies the path with
`Set-Location`. The Go process never changes its parent's directory directly,
because that is not portable (or possible) for a child process.

### 5.2 Tracked directories (`internal/history`)

`history.Store` owns a single in-memory collection and its JSON file. It
exposes `Load`, `LoadOrRecover`, `Save`, `Record`, `ToggleFavorite`,
`PruneGone`, and `Sections`; the TUI derives the Favorites/Recent/Frequent views
from `Sections`. `Sections` keeps favorites out of the Recent and Frequent
views, so each directory appears in only one section. Recording deduplicates
case-insensitively on Windows, updates the visit count and timestamp, and trims
to the 100 best-ranked entries. The store is independent of the user-authored
configuration file.

- **Loading.** `Load` reports a parse failure as `ErrCorrupt`.
  `LoadOrRecover` never fails: it renames a corrupt file to
  `tracked.json.corrupt-<timestamp>`, or marks the store read-only (`Save`
  returns `ErrReadOnly`) when the file cannot be read, and returns a notice
  that `cmd/jcd` prints as a warning.
- **Saving.** The store remembers the collection it last loaded or saved (its
  *base*). `Save` re-reads the file, merges the changes made since the base
  (visit deltas, newest timestamp, changed favorite flags, additions and
  removals), and writes the result through a temporary file that is renamed
  over the original (`writeAtomic`), retrying briefly if Windows reports the
  target as busy. A file that has become unparseable is not replaced.
- **Existence checks.** `PathState` is `PathPresent`, `PathGone`, or
  `PathUnknown`. `StatProbe` reports *gone* only when `os.Stat` says the path
  does not exist while its volume root is reachable. `ProbeAll` runs probes
  concurrently with a deadline (unfinished probes are unknown). `PruneGone`
  removes only non-favorite entries that are gone; the Quick Access popup
  hides only gone entries.

## 6. Platform abstraction (`internal/platform`)

| File                 | Responsibility |
| -------------------- | -------------- |
| `attrs_windows.go`   | Map Win32 file attributes to `fsentry.Attributes`. |
| `attrs_unix.go`      | Map Unix mode bits/dotfiles to `fsentry.Attributes`. |
| `drives_windows.go`  | Enumerate `C:`–`Z:` via `GetLogicalDrives`/`GetDriveTypeW`. |
| `drives_unix.go`     | Return `/` as the single root. |
| `open_windows.go`    | Open a file with `ShellExecuteW` (no command interpreter), COM-initialized on a locked OS thread. |
| `open_unix.go`       | Open a file with `open` (macOS) or `xdg-open` (Linux), passing the path as a single argument. |
| `canonical_windows.go` | `CanonicalPath`: on-disk spelling of each component via `FindFirstFileW`. |
| `canonical_unix.go`  | `CanonicalPath`: `filepath.Clean` (names are case-sensitive). |
| `exec_windows.go`    | `IsExecutable`: `PATHEXT` extensions plus other launchable types. |
| `exec_unix.go`       | `IsExecutable`: regular files with an execute bit. |
| `launch.go`          | `RunOpener` (configured openers, `{path}` substitution) and the shared detached `start`; portable. |
| `launch_windows.go`  | `OpenFolder` (`ShellExecuteW`), `OpenTerminal` (`wt.exe -d .` in the folder, else PowerShell), `OpenEditor` (`Code.exe`, never `code.cmd`); new console per program. |
| `launch_unix.go`     | `OpenFolder`, `OpenTerminal`, `OpenEditor` for macOS and Linux; programs start in a new session. |
| `clipboard_windows.go` | `CopyText` through the Win32 clipboard API (`CF_UNICODETEXT`). |
| `clipboard_unix.go`  | `CopyText` through `pbcopy`, `wl-copy`, `xclip`, or `xsel`; `ErrNoProgram` otherwise (the TUI then uses OSC 52). |

## 7. Testing strategy

- **Unit tests** for `fsentry`: table-driven coverage of scan (empty, hidden,
  symlinks, Unicode, special characters, counts, totals), all six sort modes,
  search matching/nth-match, IEC size formatting, and attribute masks.
- **Config tests** for defaults, missing/partial/invalid files, and sort parsing.
- **History tests** for recording/upsert, Windows case-insensitive dedup,
  favorite toggling, eviction ranking, section derivation, JSON
  round-tripping, corrupt-file preservation, read-only fallback, atomic saves,
  merging between concurrent sessions, and pruning that keeps favorites,
  unreachable paths, and paths whose checks time out.
- **Platform tests** for attribute mapping: raw Win32 bitmasks plus real
  read-only/hidden/symlink files on Windows; dotfiles, permissions, and
  symlinks on Unix. Also: verbatim path hand-off to `ShellExecuteW` for names
  containing `cmd.exe` metacharacters, `ShellExecuteW` error mapping,
  executable detection, and real NTFS junctions in a scan.
- **TUI tests** driven through `Update`: every key, state transitions, error
  paths, Quick Access navigation/favorite toggling/enter-to-jump, Ctrl+C
  cancellation from every state, Backspace returning to the origin directory,
  search Enter with no matches, the launch confirmation, and Program-level
  tests of the real Bubble Tea loop (Esc and Ctrl+C).
- **Golden tests** for `View()` covering browsing, search, help, drives, Quick
  Access, the launch confirmation, and small terminals.
- **Integration tests** for the PowerShell, cmd.exe, and bash wrappers:
  success, failure, cancellation (no output), and special/Unicode paths; for
  which wrapper each Windows shell picks; for the Windows installer's PATH
  update (unexpanded entries, value kind, idempotence), run against a throwaway
  registry key; and for the Linux installer, run in a throwaway home directory.
- **Benchmarks** for sorting, searching, and scanning large listings.
- **CI matrix** on `windows-latest`, `ubuntu-latest`, and `macos-latest`, with
  a formatting gate and a race-detector run on Linux.

## 8. Build and release

- `go build ./...` and `go test ./...` must pass on all CI platforms.
- The production binaries (`jcd_bin.exe` and, for Linux, `jcd_bin`) are built
  with `-trimpath` and `-ldflags="-s -w"`, stripping DWARF symbols and debug
  info. The Linux one is cross-compiled without cgo, so it is static.
- `scripts/build_release.ps1` reads the version from
  `internal/version/version.go`, builds both binaries, verifies the Windows one
  reports the same version and the Linux one targets linux/amd64, stages the
  files under `dist\windows` and `dist\linux`, and produces
  `dist\jcd-<version>-windows-amd64.zip` and
  `dist\jcd-<version>-linux-amd64.tar.gz` for a GitHub Release. Staging
  normalizes line endings, and the `tar.exe` included in Windows writes the
  Unix permissions from a manifest. The build fails immediately if `go build`
  fails.
- `scripts/install.sh` installs the current user's copy on Linux; see
  `FR-INST-12` to `FR-INST-14`.
- `scripts/install.cmd` starts `install.ps1` without requiring a change of
  execution policy.
- `scripts/install.ps1` installs the current user's copy from an extracted
  release: it copies the files to `%LOCALAPPDATA%\Programs\JCD`, unblocks them
  (clearing the "Mark of the Web" so the wrapper runs under a normal execution
  policy), adds that directory to the User `PATH`, and appends a `jcd` function
  to `$PROFILE`. It is idempotent and never touches `%AppData%\jcd`. The PATH
  update (`Add-UserPathEntry`) reads and writes the registry value directly
  so variable references and the `REG_EXPAND_SZ` kind survive. Dot-sourcing
  the script only defines its functions, which lets the integration tests
  exercise them against a throwaway `HKCU\Software\JCD-Test-*` key.
- Semantic versioning; the current release is `1.5.0`.

## 9. Deliberate design decisions

- **Hand-rolled listing** instead of `bubbles/list` for exact column control.
- **Explicit search mode** instead of the legacy silent timed search.
- **Clean stdout protocol** (a banner line plus the path line for navigation; an
  `Information` mode-selector line followed by text for `--help` / `--version`)
  instead of the `*`-delimited format, which breaks on paths containing `*`. The
  marker lets the wrapper relay informational output instead of interpreting its
  last line as a directory.
- **UI on stderr, result on stdout** so a capturing wrapper receives only the
  banner and path.
- **Windows-first**; the platform layer keeps Unix support a small addition.
- **Quick Access uses a single tracked collection** and derives Favorites,
  Recent, and Frequent views from it, avoiding separate "recent" and "frequent"
  stores. Favorites are excluded from Recent and Frequent so each directory
  appears in only one section. The history lives in its own JSON file so user
  configuration is never rewritten.
