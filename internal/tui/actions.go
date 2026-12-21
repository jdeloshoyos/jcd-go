package tui

import (
	"errors"
	"fmt"
	"path/filepath"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"jcd-go/internal/platform"
)

// actionSet holds the programs behind the directory actions. Each launcher
// receives the target and the working directory to start the program in.
// Tests replace them to observe calls without starting anything.
type actionSet struct {
	explorer, terminal, editor func(target, dir string) error
	copyText                   func(string) error
	// editorLabel names the editor in the footer ("Code" unless configured).
	editorLabel string
}

// newActionSet uses the platform defaults, replaced by any configured opener.
func newActionSet(openers map[string][]string) actionSet {
	a := actionSet{
		explorer:    func(target, _ string) error { return platform.OpenFolder(target) },
		terminal:    func(target, _ string) error { return platform.OpenTerminal(target) },
		editor:      func(target, _ string) error { return platform.OpenEditor(target) },
		copyText:    platform.CopyText,
		editorLabel: "Code",
	}
	custom := func(argv []string) func(target, dir string) error {
		return func(target, dir string) error { return platform.RunOpener(argv, target, dir) }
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

// actionTarget is what the actions apply to: the highlighted entry, or the
// current directory when the listing is empty. folder is the target itself
// for directories and the containing directory for files.
type actionTarget struct {
	path, folder, name string
}

// openActions shows the action menu for the highlighted entry.
func (m *Model) openActions() {
	t, ok := m.currentTarget()
	if !ok {
		return
	}
	m.target = t
	m.actionsReturn = m.state
	m.state = StateActions
	m.status = ""
}

func (m Model) currentTarget() (actionTarget, bool) {
	if m.listing != nil && len(m.listing.Entries) > 0 {
		e := m.listing.Entries[m.cursor]
		folder := e.Path
		if !e.IsDirLike() {
			folder = filepath.Dir(e.Path)
		}
		return actionTarget{path: e.Path, folder: folder, name: e.Name}, true
	}
	if m.state == StateDriveSelect || m.dir == "" {
		return actionTarget{}, false
	}
	return actionTarget{path: m.dir, folder: m.dir, name: filepath.Base(m.dir)}, true
}

func (m Model) updateActions(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	t := m.target
	run := func(label string, launch func(target, dir string) error, target string) {
		if err := launch(target, t.folder); err != nil {
			m.status = label + ": " + actionError(err)
		} else {
			m.status = label + ": " + displaySafe(filepath.Base(target))
		}
	}

	var cmd tea.Cmd
	switch msg.String() {
	case "ctrl+c":
		return m.cancel()
	case "esc", "f9":
		m.state = m.actionsReturn
		return m, nil
	case "e", "E":
		run("opened in Explorer", m.actions.explorer, t.folder)
	case "t", "T":
		run("opened a terminal in", m.actions.terminal, t.folder)
	case "c", "C":
		run("opened in "+m.editorName(), m.actions.editor, t.path)
	case "p", "P":
		cmd = m.copy("path", t.path)
	case "n", "N":
		cmd = m.copy("name", t.name)
	default:
		return m, nil
	}
	m.state = m.actionsReturn
	return m, cmd
}

func (m Model) editorName() string {
	if m.actions.editorLabel == "Code" {
		return "VS Code"
	}
	return "the editor"
}

// copy places text on the clipboard. Without a native clipboard tool it falls
// back to the terminal's clipboard support (OSC 52).
func (m *Model) copy(what, text string) tea.Cmd {
	err := m.actions.copyText(text)
	switch {
	case err == nil:
		m.status = "copied " + what + ": " + displaySafe(text)
		return nil
	case errors.Is(err, platform.ErrNoProgram):
		m.status = "copied " + what + " (via the terminal): " + displaySafe(text)
		return tea.SetClipboard(text)
	default:
		m.status = "copy: " + err.Error()
		return nil
	}
}

func actionError(err error) string {
	if errors.Is(err, platform.ErrNoProgram) {
		return "no suitable program found"
	}
	return err.Error()
}

// renderActionsFooter lists the actions for the target. The keys stay
// visible; the name is truncated first when space is short.
func (m Model) renderActionsFooter() string {
	right := fmt.Sprintf("[E]=Explorer [T]=Terminal [C]=%s [P]=Path [N]=Name [Esc]", m.actions.editorLabel)
	prefix := "Actions: "
	avail := m.width - lipgloss.Width(right) - 1 - len(prefix)
	left := prefix + truncate(displaySafe(m.target.name), max(1, avail), "…")
	return m.theme.Status.Width(m.width).Render(twoColumn(left, right, m.width))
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
		m.status = err.Error()
		return
	}
	m.selectName(name)
	m.status = "refreshed"
}
