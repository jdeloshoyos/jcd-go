package tui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"jcd-go/internal/fsentry"
	"jcd-go/internal/platform"
)

// actionCall records one launcher invocation.
type actionCall struct{ action, target string }

// stubActions replaces every launcher with a recorder.
func stubActions(m *Model) *[]actionCall {
	var calls []actionCall
	rec := func(name string) func(string) error {
		return func(target string) error {
			calls = append(calls, actionCall{name, target})
			return nil
		}
	}
	m.actions = actionSet{
		explorer:    rec("explorer"),
		terminal:    rec("terminal"),
		editor:      rec("editor"),
		copyText:    rec("copy"),
		editorLabel: "VS Code",
	}
	return &calls
}

// TestActionsUseCurrentDirectory: whatever is highlighted (a directory or a
// file), every action applies to the directory being browsed.
func TestActionsUseCurrentDirectory(t *testing.T) {
	keys := []struct {
		key    rune
		action string
		status string
	}{
		{'e', "explorer", "opened in Explorer"},
		{'t', "terminal", "opened in a terminal"},
		{'C', "editor", "opened in VS Code"},
		{'p', "copy", "copied path: "},
	}
	for _, k := range keys {
		for _, selected := range []string{"alpha", "charlie.txt"} {
			t.Run(string(k.key)+"/"+selected, func(t *testing.T) {
				m, dir := newTestModel(t)
				calls := stubActions(&m)
				m.selectName(selected)

				m = press(t, m, key(tea.KeyF9))
				if m.State() != StateActions {
					t.Fatalf("F9: state = %v, want actions", m.State())
				}
				m = press(t, m, runeKey(k.key))

				if want := (actionCall{k.action, dir}); len(*calls) != 1 || (*calls)[0] != want {
					t.Errorf("calls = %+v, want %+v", *calls, want)
				}
				if m.State() != StateBrowsing || m.Quitting() {
					t.Errorf("state = %v quitting = %v, want browsing", m.State(), m.Quitting())
				}
				if got := m.listing.Entries[m.cursor].Name; got != selected {
					t.Errorf("selection moved to %q", got)
				}
				if !strings.HasPrefix(m.status, k.status) {
					t.Errorf("status = %q, want prefix %q", m.status, k.status)
				}
			})
		}
	}
}

func TestActionsInEmptyDirectory(t *testing.T) {
	m, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	calls := stubActions(&m)
	m = press(t, m, key(tea.KeyF9), runeKey('t'))
	if len(*calls) != 1 || (*calls)[0].target != m.dir {
		t.Errorf("calls = %+v, want the terminal in the current directory", *calls)
	}
}

func TestActionsMenuKeys(t *testing.T) {
	m, _ := newTestModel(t)
	calls := stubActions(&m)

	// Unbound keys do nothing and keep the menu open.
	m = press(t, m, key(tea.KeyF9), runeKey('x'), runeKey('n'), key(tea.KeyDown))
	if m.State() != StateActions || len(*calls) != 0 || m.cursor != 0 {
		t.Fatalf("state=%v calls=%v cursor=%d, want the menu unchanged", m.State(), *calls, m.cursor)
	}
	// Esc and F9 close it.
	m = press(t, m, key(tea.KeyEscape))
	if m.State() != StateBrowsing || m.Quitting() {
		t.Fatalf("Esc: state=%v quitting=%v, want browsing", m.State(), m.Quitting())
	}
	m = press(t, m, key(tea.KeyF9), key(tea.KeyF9))
	if m.State() != StateBrowsing {
		t.Fatalf("second F9: state=%v, want browsing", m.State())
	}
	// Ctrl+C cancels the whole app.
	m = press(t, m, key(tea.KeyF9), ctrlKey('c'))
	if !m.Cancelled() {
		t.Error("Ctrl+C in the menu did not cancel")
	}
}

func TestActionsReportErrors(t *testing.T) {
	m, _ := newTestModel(t)
	stubActions(&m)
	m.actions.terminal = func(string) error { return platform.ErrNoProgram }
	m.actions.explorer = func(string) error { return errors.New("boom") }

	m = press(t, m, key(tea.KeyF9), runeKey('t'))
	if m.status != "could not open in a terminal: no suitable program found" {
		t.Errorf("status = %q", m.status)
	}
	m = press(t, m, key(tea.KeyF9), runeKey('e'))
	if m.status != "could not open in Explorer: boom" {
		t.Errorf("status = %q", m.status)
	}
}

func TestCopyFallsBackToTerminalClipboard(t *testing.T) {
	m, _ := newTestModel(t)
	stubActions(&m)
	m.actions.copyText = func(string) error { return platform.ErrNoProgram }

	// Called directly: through Update the command is batched with a timer.
	if cmd := m.copyPath(); cmd == nil {
		t.Fatal("no OSC 52 fallback command was returned")
	}
	if !strings.Contains(m.status, "via the terminal") {
		t.Errorf("status = %q", m.status)
	}
}

func TestActionsUnavailableInDriveList(t *testing.T) {
	m, _ := newTestModel(t)
	calls := stubActions(&m)
	m.enterDriveSelect()
	if m.State() != StateDriveSelect {
		t.Skip("no drive list on this platform")
	}

	m = press(t, m, key(tea.KeyF9), runeKey('e'))
	if m.State() != StateDriveSelect || len(*calls) != 0 {
		t.Errorf("state = %v calls = %+v, want F9 ignored in the drive list", m.State(), *calls)
	}
	if footer := ansi.Strip(m.renderFooter()); strings.Contains(footer, "F9") {
		t.Errorf("drive list footer %q still offers F9", footer)
	}
}

func TestActionsFooterFits80Columns(t *testing.T) {
	m, _ := newTestModel(t)
	m.width = 80
	m = press(t, m, key(tea.KeyF9))

	want := "This folder: [E]=Explorer [T]=Terminal [C]=VS Code [P]=Copy path [Esc]=Close"
	if got := strings.TrimRight(ansi.Strip(m.renderFooter()), " "); got != want {
		t.Errorf("footer = %q, want %q", got, want)
	}
}

func TestConfiguredOpenersReplaceDefaults(t *testing.T) {
	a := newActionSet(map[string][]string{"editor": {"notepad.exe", "{path}"}})
	if a.editorLabel != "Editor" {
		t.Errorf("editor label = %q, want Editor", a.editorLabel)
	}
	if b := newActionSet(nil); b.editorLabel != "VS Code" {
		t.Errorf("default editor label = %q, want VS Code", b.editorLabel)
	}
}

func TestRefreshKeepsSelectionAndShowsChanges(t *testing.T) {
	m, dir := newTestModel(t)
	m = press(t, m, key(tea.KeyDown)) // beta
	if err := os.Mkdir(filepath.Join(dir, "aardvark"), 0o755); err != nil {
		t.Fatal(err)
	}

	m = press(t, m, key(tea.KeyF5))
	if m.listing.Entries[m.cursor].Name != "beta" {
		t.Errorf("selection = %q, want beta kept", m.listing.Entries[m.cursor].Name)
	}
	if len(m.listing.Entries) != 4 || m.listing.Entries[0].Name != "aardvark" {
		t.Errorf("entries = %v, want the new directory listed", names(m.listing.Entries))
	}
	if m.status != "refreshed" {
		t.Errorf("status = %q", m.status)
	}

	// A removed selection falls back to the first entry.
	if err := os.Remove(filepath.Join(dir, "beta")); err != nil {
		t.Fatal(err)
	}
	m = press(t, m, key(tea.KeyF5))
	if m.cursor != 0 || len(m.listing.Entries) != 3 {
		t.Errorf("after removal: cursor=%d entries=%v", m.cursor, names(m.listing.Entries))
	}
}

func names(entries []fsentry.Entry) []string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.Name
	}
	return out
}
