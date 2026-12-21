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
type actionCall struct{ action, target, dir string }

// stubActions replaces every launcher with a recorder.
func stubActions(m *Model) *[]actionCall {
	var calls []actionCall
	rec := func(name string) func(target, dir string) error {
		return func(target, dir string) error {
			calls = append(calls, actionCall{name, target, dir})
			return nil
		}
	}
	m.actions = actionSet{
		explorer: rec("explorer"),
		terminal: rec("terminal"),
		editor:   rec("editor"),
		copyText: func(s string) error {
			calls = append(calls, actionCall{"copy", s, ""})
			return nil
		},
		editorLabel: "Code",
	}
	return &calls
}

func TestActionsOnHighlightedDirectory(t *testing.T) {
	keys := []struct {
		key          rune
		action       string
		wantTarget   func(dir string) string
		statusPrefix string
	}{
		{'e', "explorer", func(d string) string { return filepath.Join(d, "alpha") }, "opened in Explorer: alpha"},
		{'t', "terminal", func(d string) string { return filepath.Join(d, "alpha") }, "opened a terminal in: alpha"},
		{'C', "editor", func(d string) string { return filepath.Join(d, "alpha") }, "opened in VS Code: alpha"},
		{'p', "copy", func(d string) string { return filepath.Join(d, "alpha") }, "copied path: "},
		{'n', "copy", func(string) string { return "alpha" }, "copied name: alpha"},
	}
	for _, k := range keys {
		t.Run(string(k.key), func(t *testing.T) {
			m, dir := newTestModel(t)
			calls := stubActions(&m)

			m = press(t, m, key(tea.KeyF9))
			if m.State() != StateActions {
				t.Fatalf("F9: state = %v, want actions", m.State())
			}
			m = press(t, m, runeKey(k.key))

			if len(*calls) != 1 {
				t.Fatalf("calls = %+v, want one", *calls)
			}
			c := (*calls)[0]
			if c.action != k.action || c.target != k.wantTarget(dir) {
				t.Errorf("call = %+v, want %s on %s", c, k.action, k.wantTarget(dir))
			}
			if k.action != "copy" && c.dir != filepath.Join(dir, "alpha") {
				t.Errorf("working dir = %q, want the directory itself", c.dir)
			}
			if m.State() != StateBrowsing {
				t.Errorf("state after action = %v, want browsing", m.State())
			}
			if !strings.HasPrefix(m.status, k.statusPrefix) {
				t.Errorf("status = %q, want prefix %q", m.status, k.statusPrefix)
			}
			if m.Quitting() {
				t.Error("an action quit the app")
			}
		})
	}
}

func TestActionsOnFileUseItsFolder(t *testing.T) {
	m, dir := newTestModel(t)
	calls := stubActions(&m)
	file := filepath.Join(dir, "charlie.txt")

	m = press(t, m, key(tea.KeyEnd), key(tea.KeyF9), runeKey('e'))
	m = press(t, m, key(tea.KeyF9), runeKey('c'))

	want := []actionCall{
		{"explorer", dir, dir},
		{"editor", file, dir},
	}
	if len(*calls) != 2 || (*calls)[0] != want[0] || (*calls)[1] != want[1] {
		t.Errorf("calls = %+v, want %+v", *calls, want)
	}
}

func TestActionsOnEmptyDirectoryTargetCurrent(t *testing.T) {
	dir := t.TempDir()
	m, err := New(dir)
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
	m = press(t, m, key(tea.KeyF9), runeKey('x'), key(tea.KeyDown))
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
	m.actions.terminal = func(string, string) error { return platform.ErrNoProgram }
	m.actions.explorer = func(string, string) error { return errors.New("boom") }

	m = press(t, m, key(tea.KeyF9), runeKey('t'))
	if m.status != "opened a terminal in: no suitable program found" {
		t.Errorf("status = %q", m.status)
	}
	m = press(t, m, key(tea.KeyF9), runeKey('e'))
	if m.status != "opened in Explorer: boom" {
		t.Errorf("status = %q", m.status)
	}
}

func TestCopyFallsBackToTerminalClipboard(t *testing.T) {
	m, _ := newTestModel(t)
	stubActions(&m)
	m.actions.copyText = func(string) error { return platform.ErrNoProgram }

	m = press(t, m, key(tea.KeyF9))
	next, cmd := m.Update(runeKey('n'))
	m = next.(Model)
	if cmd == nil {
		t.Fatal("no OSC 52 fallback command was returned")
	}
	if !strings.Contains(m.status, "via the terminal") {
		t.Errorf("status = %q", m.status)
	}
}

func TestActionsFromDriveList(t *testing.T) {
	m, _ := newTestModel(t)
	calls := stubActions(&m)
	m.enterDriveSelect()
	if m.listing == nil || len(m.listing.Entries) == 0 {
		t.Skip("no drives to act on")
	}
	drive := m.listing.Entries[m.cursor].Path

	m = press(t, m, key(tea.KeyF9), runeKey('e'))
	if len(*calls) != 1 || (*calls)[0].target != drive {
		t.Errorf("calls = %+v, want Explorer on %s", *calls, drive)
	}
	if m.State() != StateDriveSelect {
		t.Errorf("state = %v, want back in the drive list", m.State())
	}
}

func TestActionsFooter(t *testing.T) {
	m, _ := newTestModel(t)
	stubActions(&m)
	m.width = 80
	m = press(t, m, key(tea.KeyF9))

	footer := ansi.Strip(m.renderFooter())
	for _, want := range []string{"Actions: alpha", "[E]=Explorer", "[T]=Terminal", "[C]=Code", "[P]=Path", "[N]=Name", "[Esc]"} {
		if !strings.Contains(footer, want) {
			t.Errorf("footer %q lacks %q", footer, want)
		}
	}

	m.target.name = strings.Repeat("very-long-name-", 10)
	footer = ansi.Strip(m.renderFooter())
	if !strings.Contains(footer, "[Esc]") || !strings.Contains(footer, "…") {
		t.Errorf("long name: footer %q should truncate the name and keep the keys", footer)
	}
}

func TestConfiguredOpenersReplaceDefaults(t *testing.T) {
	a := newActionSet(map[string][]string{"editor": {"notepad.exe", "{path}"}})
	if a.editorLabel != "Editor" {
		t.Errorf("editor label = %q, want Editor", a.editorLabel)
	}
	if b := newActionSet(nil); b.editorLabel != "Code" {
		t.Errorf("default editor label = %q, want Code", b.editorLabel)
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
