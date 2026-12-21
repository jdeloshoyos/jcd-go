package tui

import "jcd-go/internal/version"

// helpText returns the full help document. Lines are kept within 72 columns so
// they fit the minimum supported terminal width without wrapping.
func helpText() string {
	return helpBody
}

const helpBody = `by Jaime de los Hoyos M.

Commands:
  Up / Down / PgUp / PgDn   Navigate the listing
  Home / End                First / last entry
  Enter                     Open a directory or file
                            (programs ask for confirmation first)
  Backspace                 Go up one level, selecting the folder
                            you came from (at a drive root: show
                            the drive list)
  Esc                       Quit and change to the current directory
                            (while a folder is loading: cancel it)
  Ctrl+C                    Cancel: quit and stay where you were
  F1 or ?                   Toggle this help
  F2                        Cycle the sort mode
  F3                        Start a search (or start typing)
  F4                        Open Quick Access
  F5                        Refresh the listing
  F9                        Actions on the current folder
  Ctrl+D                    Toggle the current directory as a
                            favorite (header shows ★)

Search:
  Matching ignores case and accents and matches anywhere in the name.
  Typing moves the selection to the first match.
    Enter       Open the selected match and leave search
                (does nothing when nothing matches)
    Tab         Next match (wraps)
    Shift+Tab   Previous match
    Esc         Cancel the search

Quick Access (F4):
  Shows the directories you visited, grouped into Favorites, Recent,
  and Frequent sections. Long paths keep their beginning and end;
  removed middle folders are shown as "...".
    Up / Down   Move the selection
    Enter       Jump to the directory and quit (the shell enters it)
    Typing      Filter all tracked directories (as jcd <terms>)
    Backspace   Edit the filter
    F2          Toggle the selected entry's favorite status
    Del         Forget the selected entry (favorites ask first)
    Esc         Clear the filter, or close the popup

Actions (F9):
  Act on the current folder (the one shown at the top), whatever
  entry is highlighted. Not available in the drive list.
    E           Open in File Explorer
    T           Open a terminal there (Windows Terminal or
                PowerShell)
    C           Open in VS Code (or the configured editor)
    P           Copy the full path
    Esc         Close the menu

Jump from the command line:
  jcd <terms>         Jump to the best matching tracked directory
  jcd --list <terms>  Show the ranked matches
  jcd -i <terms>      Open Quick Access filtered by the terms
  The last term must appear in the final folder name. A single
  argument that is an existing directory opens it instead.

Launching programs:
  Enter on an executable file (any PATHEXT extension such as .exe,
  .bat, or .cmd, plus .msi, .lnk, .reg, and similar) asks first:
    Y           Run it
    N / Esc     Do not run it

Sort modes (F2):
  Name / Date / Size, ascending and descending. Directories always
  come first; ties are broken by name.

Entry attributes:
  d = Directory
  l = Reparse point / symbolic link
  r = Read-only
  h = Hidden
  s = System
  a = Archive
  c = Compressed
  i = Not content indexed
  e = Encrypted

Drives:
  Backspace at a drive root shows the system drives, with the drive
  you left selected. Press Enter to open a drive's root. Esc quits
  and keeps the last browsed directory.

Links:
  Symbolic links and junctions to directories are listed and opened
  like directories, and are marked with "l" in the attributes.

Configuration:
  An optional config.json can select the theme ("default" or "mono"),
  the initial sort, mouse support, and the programs used by the
  actions ("openers"). See the project README.

Sizes use IEC units: B, KiB, MiB, GiB, TiB, ... (1 KiB = 1024 B).

JCD is a Go port of the PowerBASIC JVA Directory Navigator (v1.2, 2010).`

// renderHelp draws the help panel. The panel occupies exactly the screen: a
// one-line title, a scrollable viewport, and a one-line footer inside a border.
func (m Model) renderHelp() string {
	innerWidth := m.helpViewportWidth()

	title := padRight(truncate("JCD Help — "+version.Version, innerWidth, "…"), innerWidth)
	footer := padRight(truncate("[Up/Down/PgUp/PgDn]=Scroll  [F1/Esc]=Close", innerWidth, "…"), innerWidth)

	content := m.theme.HeaderPath.Render(title) + "\n" +
		m.help.View() + "\n" +
		m.theme.Footer.Render(footer)

	return m.theme.HelpBox.Render(content)
}
