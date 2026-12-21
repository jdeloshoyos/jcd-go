package tui

import (
	"unicode"

	tea "charm.land/bubbletea/v2"

	"jcd-go/internal/fsentry"
)

// Update implements tea.Model. It starts the timer of any status message that
// handling msg produced.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := m.handle(msg)
	if n, ok := next.(Model); ok && !n.quitting && n.status != "" && n.statusSeq != m.statusSeq {
		cmd = tea.Batch(cmd, n.statusTimer())
	}
	return next, cmd
}

func (m Model) handle(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.search.SetWidth(m.searchInputWidth())
		if m.state == StateHelp {
			m.help.SetWidth(m.helpViewportWidth())
			m.help.SetHeight(m.helpViewportHeight())
		}
		m.ensureVisible()
		if m.state == StateQuickAccess {
			m.ensureQuickVisible()
		}
		return m, nil

	case statusExpiredMsg:
		m.expireStatus(msg.seq)
		return m, nil

	case loadDoneMsg:
		m.loadDone(msg)
		return m, nil

	case loadTickMsg:
		if m.loading != nil && msg.id == m.loading.id {
			return m, loadTick(msg.id)
		}
		return m, nil

	case quickProbeMsg:
		m.quickProbed(msg)
		return m, nil

	case tea.KeyPressMsg:
		if m.loading != nil {
			return m.updateLoading(msg)
		}
		if m.lateEsc(msg) {
			return m, nil
		}
		switch m.state {
		case StateSearching:
			return m.updateSearching(msg)
		case StateHelp:
			return m.updateHelp(msg)
		case StateDriveSelect:
			return m.updateDriveSelect(msg)
		case StateQuickAccess:
			return m.updateQuickAccess(msg)
		case StateConfirmRun:
			return m.updateConfirmRun(msg)
		case StateActions:
			return m.updateActions(msg)
		default:
			return m.updateBrowsing(msg)
		}

	case tea.PasteMsg:
		if m.state == StateSearching {
			var cmd tea.Cmd
			m.search, cmd = m.search.Update(msg)
			m.followFirstMatch()
			return m, cmd
		}

	case tea.MouseWheelMsg:
		return m.updateMouseWheel(msg)

	case tea.MouseClickMsg:
		return m.updateMouseClick(msg)
	}
	return m, nil
}

func (m Model) updateMouseWheel(msg tea.MouseWheelMsg) (tea.Model, tea.Cmd) {
	if !m.mouse || m.loading != nil {
		return m, nil
	}

	switch m.state {
	case StateBrowsing, StateDriveSelect:
		switch msg.Button {
		case tea.MouseWheelUp:
			m.move(-3)
		case tea.MouseWheelDown:
			m.move(3)
		}
	case StateHelp:
		var cmd tea.Cmd
		m.help, cmd = m.help.Update(msg)
		return m, cmd
	}
	return m, nil
}

func (m Model) updateMouseClick(msg tea.MouseClickMsg) (tea.Model, tea.Cmd) {
	if !m.mouse || m.loading != nil || msg.Button != tea.MouseLeft {
		return m, nil
	}
	if m.state != StateBrowsing && m.state != StateDriveSelect {
		return m, nil
	}

	// The first two rows are the header; entries start on row 2 (zero-based).
	row := msg.Y - 2
	if row < 0 || row >= m.visibleRows() {
		return m, nil
	}
	idx := m.offset + row
	if m.listing == nil || idx >= len(m.listing.Entries) {
		return m, nil
	}

	m.setCursor(idx)
	m.status = ""
	return m, nil
}

func (m Model) updateBrowsing(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if key := msg.String(); key != "ctrl+c" {
		m.status = ""
	}

	switch msg.String() {
	case "ctrl+c":
		return m.cancel()
	case "esc":
		return m.quit()
	case "up":
		m.move(-1)
	case "down":
		m.move(1)
	case "pgup":
		m.move(-m.visibleRows())
	case "pgdown":
		m.move(m.visibleRows())
	case "home":
		m.setCursor(0)
	case "end":
		if m.listing != nil {
			m.setCursor(len(m.listing.Entries) - 1)
		}
	case "enter":
		return m.with((*Model).enter)
	case "backspace":
		return m.with((*Model).goUp)
	case "f1", "?":
		m.startHelp(StateBrowsing)
	case "f2":
		m.cycleSort()
	case "f3":
		m.startSearch()
	case "f4":
		return m.with((*Model).openQuickAccess)
	case "ctrl+d":
		m.toggleCurrentFavorite()
	case "f5":
		return m.with((*Model).refresh)
	case "f9":
		m.openActions()
	default:
		// Typing a visible, printable character starts a search seeded with it.
		if seed := searchSeed(msg); seed != "" {
			m.startSearchWith(seed)
		}
	}
	return m, nil
}

// searchSeed returns the text that should seed a new search, or "" when the
// keystroke should not start one. Only visible, printable, non-space
// characters start a search; mapped keys (arrows, Enter, F-keys, "?", Esc,
// etc.) either have an empty Text or are handled before this check.
func searchSeed(msg tea.KeyPressMsg) string {
	if msg.Text == "" {
		return ""
	}
	for _, r := range msg.Text {
		if unicode.IsSpace(r) || !unicode.IsPrint(r) {
			return ""
		}
	}
	return msg.Text
}

func (m Model) updateDriveSelect(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if key := msg.String(); key != "ctrl+c" {
		m.status = ""
	}

	switch msg.String() {
	case "ctrl+c":
		return m.cancel()
	case "esc":
		return m.quit()
	case "up":
		m.move(-1)
	case "down":
		m.move(1)
	case "pgup":
		m.move(-m.visibleRows())
	case "pgdown":
		m.move(m.visibleRows())
	case "home":
		m.setCursor(0)
	case "end":
		if m.listing != nil {
			m.setCursor(len(m.listing.Entries) - 1)
		}
	case "enter":
		return m.with((*Model).openSelected)
	case "f1", "?":
		m.startHelp(StateDriveSelect)
	case "f5":
		return m.with((*Model).refresh)
	}
	return m, nil
}

func (m Model) updateSearching(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m.cancel()
	case "esc":
		m.exitSearch()
		return m, nil
	case "enter":
		query := m.search.Value()
		if query == "" {
			// Nothing was searched for: leave search without opening anything.
			m.exitSearch()
			return m, nil
		}
		if m.listing == nil || len(fsentry.Matches(m.listing.Entries, query)) == 0 {
			// Never open an entry the query does not match.
			m.setStatus("no matches")
			return m, nil
		}
		m.exitSearch()
		return m.with((*Model).enter)
	case "tab", "down":
		m.jumpNextMatch(1)
		return m, nil
	case "shift+tab", "up":
		m.jumpNextMatch(-1)
		return m, nil
	default:
		var cmd tea.Cmd
		m.search, cmd = m.search.Update(msg)
		m.followFirstMatch()
		return m, cmd
	}
}

func (m Model) updateHelp(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m.cancel()
	case "esc", "f1", "?":
		m.closeHelp()
		return m, nil
	}

	var cmd tea.Cmd
	m.help, cmd = m.help.Update(msg)
	return m, cmd
}

// updateConfirmRun handles the launch confirmation: only an explicit "y"
// launches the program; "n" and Esc decline, and every other key is ignored.
func (m Model) updateConfirmRun(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m.cancel()
	case "y", "Y":
		m.confirmRun()
	case "n", "N", "esc":
		m.declineRun()
	}
	return m, nil
}

// quit ends the session and reports the current directory to the shell.
func (m Model) quit() (tea.Model, tea.Cmd) {
	m.quitting = true
	m.chosen = m.dir
	return m, tea.Quit
}

// cancel ends the session without reporting a directory, so the shell stays
// where it was and no visit is recorded.
func (m Model) cancel() (tea.Model, tea.Cmd) {
	m.quitting = true
	m.cancelled = true
	m.chosen = ""
	return m, tea.Quit
}

// with runs an operation that may produce a command and returns both results
// in the form Update needs.
func (m Model) with(op func(*Model) tea.Cmd) (tea.Model, tea.Cmd) {
	cmd := op(&m)
	return m, cmd
}
