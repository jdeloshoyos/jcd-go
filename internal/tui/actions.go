package tui

import (
	"errors"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"jcd-go/internal/platform"
)

// actionSet holds the programs behind the directory actions. Each launcher
// receives the directory to open. Tests replace them to observe calls without
// starting anything.
type actionSet struct {
	explorer, terminal, editor func(dir string) error
	copyText                   func(string) error
	// editorLabel names the editor in the footer ("VS Code" unless configured).
	editorLabel string
}

// newActionSet uses the platform defaults, replaced by any configured opener.
func newActionSet(openers map[string][]string) actionSet {
	a := actionSet{
		explorer:    platform.OpenFolder,
		terminal:    platform.OpenTerminal,
		editor:      platform.OpenEditor,
		copyText:    platform.CopyText,
		editorLabel: "VS Code",
	}
	custom := func(argv []string) func(dir string) error {
		return func(dir string) error { return platform.RunOpener(argv, dir, dir) }
	}
	if argv, ok := openers["explorer"]; ok {
		a.explorer = custom(argv)
	}
	if argv, ok := openers["terminal"]; ok {
		a.terminal = custom(argv)
	}
	if argv, ok := openers["editor"]; ok {
		a.editor = custom(argv)
		a.editorLabel = "Editor"
	}
	return a
}

// openActions shows the action menu for the current directory.
func (m *Model) openActions() {
	m.state = StateActions
	m.status = ""
}

// updateActions runs the chosen action on the current directory. The
// highlighted entry plays no part.
func (m Model) updateActions(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	switch msg.String() {
	case "ctrl+c":
		return m.cancel()
	case "esc", "f9":
		// Close the menu.
	case "e", "E":
		m.openDirIn("Explorer", m.actions.explorer)
	case "t", "T":
		m.openDirIn("a terminal", m.actions.terminal)
	case "c", "C":
		name := m.actions.editorLabel
		if name == "Editor" {
			name = "the editor"
		}
		m.openDirIn(name, m.actions.editor)
	case "p", "P":
		cmd = m.copyPath()
	default:
		return m, nil
	}
	m.state = StateBrowsing
	return m, cmd
}

func (m *Model) openDirIn(program string, launch func(dir string) error) {
	err := launch(m.dir)
	switch {
	case err == nil:
		m.setStatus("opened in " + program)
	case errors.Is(err, platform.ErrNoProgram):
		m.setError("could not open in " + program + ": no suitable program found")
	default:
		m.setError("could not open in " + program + ": " + err.Error())
	}
}

// copyPath places the current directory on the clipboard. Without a native
// clipboard tool it falls back to the terminal's clipboard support (OSC 52).
func (m *Model) copyPath() tea.Cmd {
	err := m.actions.copyText(m.dir)
	switch {
	case err == nil:
		m.setStatus("copied path: " + displaySafe(m.dir))
	case errors.Is(err, platform.ErrNoProgram):
		m.setStatus("copied path (via the terminal): " + displaySafe(m.dir))
		return tea.SetClipboard(m.dir)
	default:
		m.setError("could not copy the path: " + err.Error())
	}
	return nil
}

func (m Model) renderActionsFooter() string {
	keys := fmt.Sprintf("This folder: [E]=Explorer [T]=Terminal [C]=%s [P]=Copy path [Esc]=Close", m.actions.editorLabel)
	return m.theme.Status.Width(m.width).Render(truncate(keys, m.width, "…"))
}

// refresh rescans the current directory, keeping the selection on the same
// name when it still exists.
func (m *Model) refresh() {
	if m.state == StateDriveSelect {
		m.enterDriveSelect()
		return
	}
	name := ""
	if m.listing != nil && len(m.listing.Entries) > 0 {
		name = m.listing.Entries[m.cursor].Name
	}
	if err := m.loadDir(m.dir); err != nil {
		m.setError(err.Error())
		return
	}
	m.selectName(name)
	m.setStatus("refreshed")
}
