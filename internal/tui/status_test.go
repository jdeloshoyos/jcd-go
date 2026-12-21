package tui

import (
	"errors"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestStatusExpiresAndHintsReturn(t *testing.T) {
	m, _ := newTestModel(t)
	hints := ansi.Strip(m.renderFooter())

	next, cmd := m.Update(key(tea.KeyF5))
	m = next.(Model)
	if m.status != "refreshed" || cmd == nil {
		t.Fatalf("status = %q, timer set = %v; want a message with a timer", m.status, cmd != nil)
	}
	if ansi.Strip(m.renderFooter()) == hints {
		t.Fatal("the message is not shown")
	}

	// Run the real timer: it must deliver this message's own expiry.
	start := time.Now()
	msg := cmd()
	if d := time.Since(start); d < statusDuration-100*time.Millisecond {
		t.Errorf("the timer fired after %v, want about %v", d, statusDuration)
	}
	next, cmd = m.Update(msg)
	m = next.(Model)
	if got := ansi.Strip(m.renderFooter()); got != hints {
		t.Errorf("footer after expiry = %q, want the key hints", got)
	}
	if cmd != nil {
		t.Error("expiry started another timer")
	}
}

func TestStatusLifetimes(t *testing.T) {
	m, _ := newTestModel(t)
	stubActions(&m)

	m = press(t, m, key(tea.KeyF9), runeKey('e'))
	if got := m.statusLifetime(); got != 2*time.Second {
		t.Errorf("notification lifetime = %v, want 2s", got)
	}
	m.actions.explorer = func(string) error { return errors.New("boom") }
	m = press(t, m, key(tea.KeyF9), runeKey('e'))
	if got := m.statusLifetime(); got != 5*time.Second {
		t.Errorf("error lifetime = %v, want 5s", got)
	}
	// A notification after an error goes back to the short time.
	m = press(t, m, key(tea.KeyF5))
	if got := m.statusLifetime(); got != 2*time.Second {
		t.Errorf("notification after an error = %v, want 2s", got)
	}
}

// TestOldTimerKeepsNewerStatus: a timer only removes its own message, even
// when the newer message has the same text.
func TestOldTimerKeepsNewerStatus(t *testing.T) {
	m, _ := newTestModel(t)
	m = press(t, m, key(tea.KeyF5))
	old := statusExpiredMsg{seq: m.statusSeq}
	m = press(t, m, key(tea.KeyF5))

	next, _ := m.Update(old)
	m = next.(Model)
	if m.status != "refreshed" {
		t.Fatalf("status = %q, want the newer message kept", m.status)
	}
	next, _ = m.Update(statusExpiredMsg{seq: m.statusSeq})
	if got := next.(Model).status; got != "" {
		t.Errorf("status = %q, want it cleared by its own timer", got)
	}
}

func TestKeyPressClearsStatusWithoutTimer(t *testing.T) {
	m, _ := newTestModel(t)
	m = press(t, m, key(tea.KeyF5))
	next, cmd := m.Update(key(tea.KeyDown))
	if got := next.(Model).status; got != "" || cmd != nil {
		t.Errorf("status = %q, timer set = %v; want neither", got, cmd != nil)
	}
}
