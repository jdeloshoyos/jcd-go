package tui

import (
	"time"

	tea "charm.land/bubbletea/v2"
)

// How long a status message replaces the key hints. Errors stay longer because
// they take longer to read.
const (
	statusDuration      = 2 * time.Second
	statusErrorDuration = 5 * time.Second
)

// statusExpiredMsg reports that the time of message number seq is over.
type statusExpiredMsg struct{ seq int }

// setStatus shows a notification in the footer.
func (m *Model) setStatus(text string) {
	m.status = text
	m.statusError = false
	m.statusSeq++
}

// setError shows an error in the footer.
func (m *Model) setError(text string) {
	m.setStatus(text)
	m.statusError = true
}

// statusLifetime returns how long the current message stays visible.
func (m Model) statusLifetime() time.Duration {
	if m.statusError {
		return statusErrorDuration
	}
	return statusDuration
}

// expireStatus clears the message seq refers to. A timer that belongs to an
// earlier message does nothing.
func (m *Model) expireStatus(seq int) {
	if seq == m.statusSeq {
		m.status = ""
	}
}

// statusTimer returns the command that expires the current message.
func (m Model) statusTimer() tea.Cmd {
	seq := m.statusSeq
	return tea.Tick(m.statusLifetime(), func(time.Time) tea.Msg {
		return statusExpiredMsg{seq: seq}
	})
}
