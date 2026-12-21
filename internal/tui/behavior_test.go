package tui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"jcd-go/internal/fsentry"
	"jcd-go/internal/history"
)

// --- Ctrl+C cancels ---------------------------------------------------------

func TestCtrlCCancelsFromEveryState(t *testing.T) {
	setups := map[string]func(t *testing.T, m Model) Model{
		"browsing":  func(t *testing.T, m Model) Model { return m },
		"searching": func(t *testing.T, m Model) Model { return press(t, m, runeKey('a')) },
		"help":      func(t *testing.T, m Model) Model { return press(t, m, key(tea.KeyF1)) },
		"quick access": func(t *testing.T, m Model) Model {
			return press(t, m, key(tea.KeyF4))
		},
		"drive select": func(t *testing.T, m Model) Model {
			m.state = StateDriveSelect
			return m
		},
		"confirm run": func(t *testing.T, m Model) Model {
			m.state = StateConfirmRun
			m.confirmPath = filepath.Join(m.dir, "setup.exe")
			return m
		},
	}

	for name, setup := range setups {
		t.Run(name, func(t *testing.T) {
			m, _ := newTestModel(t)
			m = setup(t, m)

			next, cmd := m.Update(ctrlKey('c'))
			m = next.(Model)
			if !m.Cancelled() || !m.Quitting() || m.ChosenDir() != "" {
				t.Errorf("cancelled=%v quitting=%v chosen=%q, want a cancel with no directory",
					m.Cancelled(), m.Quitting(), m.ChosenDir())
			}
			if cmd == nil {
				t.Error("expected a quit command")
			}
		})
	}
}

func TestEscStillReportsDirectory(t *testing.T) {
	m, dir := newTestModel(t)
	next, _ := m.Update(key(tea.KeyEscape))
	m = next.(Model)
	if m.Cancelled() {
		t.Error("Esc cancelled; it must report the directory")
	}
	if m.ChosenDir() != dir {
		t.Errorf("ChosenDir() = %q, want %q", m.ChosenDir(), dir)
	}
}

// --- Backspace keeps the user's place ---------------------------------------

func TestBackspaceSelectsDirectoryItCameFrom(t *testing.T) {
	m, dir := newTestModel(t)

	m = press(t, m, key(tea.KeyDown), key(tea.KeyEnter)) // beta
	if want := filepath.Join(dir, "beta"); m.Dir() != want {
		t.Fatalf("Dir() = %q, want %q", m.Dir(), want)
	}

	m = press(t, m, key(tea.KeyBackspace))
	if m.Dir() != dir {
		t.Fatalf("after backspace: Dir() = %q, want %q", m.Dir(), dir)
	}
	if got := m.Listing().Entries[m.Cursor()].Name; got != "beta" {
		t.Errorf("selected %q after backspace, want beta", got)
	}
}

func TestBackspaceSelectsOriginOffscreen(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 60; i++ {
		mustMkdir(t, filepath.Join(dir, "d"+string(rune('A'+i/26))+string(rune('a'+i%26))))
	}
	m, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	m = press(t, m, key(tea.KeyEnd), key(tea.KeyEnter))
	child := m.Dir()

	m = press(t, m, key(tea.KeyBackspace))
	sel := m.Listing().Entries[m.Cursor()]
	if sel.Path != child {
		t.Fatalf("selected %q, want %q", sel.Path, child)
	}
	if m.Cursor() < m.offset || m.Cursor() >= m.offset+m.visibleRows() {
		t.Errorf("cursor %d is outside the view [%d, %d)", m.Cursor(), m.offset, m.offset+m.visibleRows())
	}
}

func TestBackspaceWhenOriginIsGoneSelectsFirst(t *testing.T) {
	m, dir := newTestModel(t)
	m.dir = filepath.Join(dir, "vanished")

	m = press(t, m, key(tea.KeyBackspace))
	if m.Dir() != dir {
		t.Fatalf("Dir() = %q, want %q", m.Dir(), dir)
	}
	if m.Cursor() != 0 {
		t.Errorf("cursor = %d, want 0 when the origin is not listed", m.Cursor())
	}
}

func TestDriveSelectSelectsCurrentDrive(t *testing.T) {
	vol := filepath.VolumeName(t.TempDir())
	if vol == "" {
		t.Skip("drive letters are a Windows concept")
	}
	m, _ := newTestModel(t)
	m.dir = vol + string(filepath.Separator)

	m = press(t, m, key(tea.KeyBackspace))
	if m.State() != StateDriveSelect {
		t.Fatalf("state = %v, want drive-select", m.State())
	}
	if got := m.Listing().Entries[m.Cursor()].Name; !strings.EqualFold(got, vol) {
		t.Errorf("selected drive %q, want %q", got, vol)
	}
}

func TestSameName(t *testing.T) {
	if !sameName("Docs", "Docs") {
		t.Error("identical names differ")
	}
	if got, want := sameName("Docs", "docs"), filepath.Separator == '\\'; got != want {
		t.Errorf("sameName(Docs, docs) = %v, want %v on this platform", got, want)
	}
}

// --- Search Enter never opens an unmatched entry ----------------------------

func TestSearchEnterWithNoMatchesOpensNothing(t *testing.T) {
	m, dir := newTestModel(t)
	opened := ""
	m.openFile = func(p string) error { opened = p; return nil }

	m = press(t, m, key(tea.KeyEnd)) // charlie.txt is selected
	m = press(t, m, runeKey('z'), runeKey('z'), key(tea.KeyEnter))

	if opened != "" {
		t.Errorf("opened %q although nothing matched", opened)
	}
	if m.Dir() != dir {
		t.Errorf("Dir() = %q, want %q", m.Dir(), dir)
	}
	if m.State() != StateSearching {
		t.Errorf("state = %v, want searching (the query can still be corrected)", m.State())
	}
	if m.status != "no matches" {
		t.Errorf("status = %q, want %q", m.status, "no matches")
	}
}

func TestSearchEnterWithEmptyQueryOpensNothing(t *testing.T) {
	m, dir := newTestModel(t)
	opened := ""
	m.openFile = func(p string) error { opened = p; return nil }

	m = press(t, m, key(tea.KeyEnd), key(tea.KeyF3), key(tea.KeyEnter))

	if opened != "" {
		t.Errorf("opened %q with an empty query", opened)
	}
	if m.Dir() != dir {
		t.Errorf("Dir() = %q, want %q", m.Dir(), dir)
	}
	if m.State() != StateBrowsing {
		t.Errorf("state = %v, want browsing", m.State())
	}
}

// --- Launch confirmation ----------------------------------------------------

// newExecModel lists setup.exe and readme.txt, treating .exe as executable.
func newExecModel(t *testing.T) (Model, string, *[]string) {
	t.Helper()
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "readme.txt"), []byte("x"))
	mustWrite(t, filepath.Join(dir, "setup.exe"), []byte("MZ"))

	m, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	var opened []string
	m.openFile = func(p string) error { opened = append(opened, p); return nil }
	m.isExecutable = func(p string) bool { return strings.HasSuffix(p, ".exe") }
	return m, dir, &opened
}

func selectByName(t *testing.T, m Model, name string) Model {
	t.Helper()
	for i, e := range m.Listing().Entries {
		if e.Name == name {
			m.setCursor(i)
			return m
		}
	}
	t.Fatalf("no entry named %q", name)
	return m
}

func TestEnterExecutableAsksForConfirmation(t *testing.T) {
	m, dir, opened := newExecModel(t)
	m = selectByName(t, m, "setup.exe")

	m = press(t, m, key(tea.KeyEnter))
	if m.State() != StateConfirmRun {
		t.Fatalf("state = %v, want confirm-run", m.State())
	}
	if len(*opened) != 0 {
		t.Fatalf("launched %v before confirmation", *opened)
	}

	// Unrelated keys, including Enter, do not confirm.
	m = press(t, m, key(tea.KeyEnter), runeKey('x'), key(tea.KeyDown))
	if m.State() != StateConfirmRun || len(*opened) != 0 {
		t.Fatalf("state=%v opened=%v, want still waiting", m.State(), *opened)
	}

	m = press(t, m, runeKey('y'))
	if m.State() != StateBrowsing {
		t.Errorf("state = %v, want browsing after confirming", m.State())
	}
	want := filepath.Join(dir, "setup.exe")
	if len(*opened) != 1 || (*opened)[0] != want {
		t.Errorf("opened = %v, want [%s]", *opened, want)
	}
}

func TestDeclineExecutableLaunch(t *testing.T) {
	for _, k := range []tea.KeyPressMsg{runeKey('n'), runeKey('N'), key(tea.KeyEscape)} {
		t.Run(k.String(), func(t *testing.T) {
			m, _, opened := newExecModel(t)
			m = selectByName(t, m, "setup.exe")
			m = press(t, m, key(tea.KeyEnter), k)

			if m.State() != StateBrowsing {
				t.Errorf("state = %v, want browsing", m.State())
			}
			if m.Quitting() {
				t.Error("declining quit the app")
			}
			if len(*opened) != 0 {
				t.Errorf("launched %v after declining", *opened)
			}
			if m.status != "not launched" {
				t.Errorf("status = %q, want %q", m.status, "not launched")
			}
		})
	}
}

func TestEnterNonExecutableOpensImmediately(t *testing.T) {
	m, dir, opened := newExecModel(t)
	m = selectByName(t, m, "readme.txt")

	m = press(t, m, key(tea.KeyEnter))
	if m.State() != StateBrowsing {
		t.Errorf("state = %v, want browsing", m.State())
	}
	if want := filepath.Join(dir, "readme.txt"); len(*opened) != 1 || (*opened)[0] != want {
		t.Errorf("opened = %v, want [%s]", *opened, want)
	}
}

func TestSearchEnterOnExecutableAsksForConfirmation(t *testing.T) {
	m, _, opened := newExecModel(t)
	m = press(t, m, runeKey('s'), runeKey('e'), runeKey('t'), key(tea.KeyEnter))

	if m.State() != StateConfirmRun {
		t.Fatalf("state = %v, want confirm-run", m.State())
	}
	if len(*opened) != 0 {
		t.Errorf("launched %v before confirmation", *opened)
	}
}

func TestConfirmFooterNamesTheProgram(t *testing.T) {
	m, _, _ := newExecModel(t)
	m.width, m.height = 80, 24
	m = selectByName(t, m, "setup.exe")
	m = press(t, m, key(tea.KeyEnter))

	lines := strings.Split(ansi.Strip(m.render()), "\n")
	footer := lines[len(lines)-1]
	for _, want := range []string{`Run "setup.exe"?`, "[Y]=Run", "[N]/[Esc]=Cancel"} {
		if !strings.Contains(footer, want) {
			t.Errorf("footer %q does not contain %q", footer, want)
		}
	}
}

func TestConfirmFooterTruncatesLongNames(t *testing.T) {
	m, _, _ := newExecModel(t)
	m.width = 80
	m.state = StateConfirmRun
	m.confirmPath = filepath.Join(m.dir, strings.Repeat("very-long-name-", 10)+".exe")

	footer := ansi.Strip(m.renderConfirmFooter())
	if !strings.Contains(footer, "[Y]=Run [N]/[Esc]=Cancel") {
		t.Errorf("footer lost its key hint: %q", footer)
	}
	if w := ansi.StringWidth(footer); w > 80 {
		t.Errorf("footer width = %d, want <= 80", w)
	}
}

// --- Quick Access hides only directories known to be gone -------------------

func TestQuickAccessHidesOnlyGoneEntries(t *testing.T) {
	m, paths := newQuickModel(t)
	// alpha is gone, beta's share is offline (unknown), gamma is present.
	m.probePath = func(p string) history.PathState {
		switch p {
		case paths[0]:
			return history.PathGone
		case paths[1]:
			return history.PathUnknown
		}
		return history.PathPresent
	}

	m = press(t, m, key(tea.KeyF4))
	shown := map[string]bool{}
	for _, r := range m.quickRows {
		if !r.section {
			shown[r.path] = true
		}
	}
	if shown[paths[0]] {
		t.Error("a directory known to be gone is shown")
	}
	if !shown[paths[1]] {
		t.Error("an unreachable directory was hidden; it must stay visible")
	}
	if !shown[paths[2]] {
		t.Error("a present directory is missing")
	}
}

// --- Directory links ---------------------------------------------------------

func TestDirectoryLinkUsesLinkStyle(t *testing.T) {
	m, _ := newTestModel(t)
	m.theme = DefaultTheme()

	link := fsentry.Entry{Kind: fsentry.KindDir, Attrs: fsentry.Attributes{Directory: true, Symlink: true}}
	if got, want := m.nameStyle(link).GetForeground(), m.theme.Link.GetForeground(); got != want {
		t.Errorf("directory link foreground = %v, want the link color %v", got, want)
	}
	plain := fsentry.Entry{Kind: fsentry.KindDir, Attrs: fsentry.Attributes{Directory: true}}
	if got, want := m.nameStyle(plain).GetForeground(), m.theme.Dir.GetForeground(); got != want {
		t.Errorf("directory foreground = %v, want the directory color %v", got, want)
	}
	if m.theme.Link.GetForeground() == m.theme.Dir.GetForeground() {
		t.Fatal("test setup: link and directory colors are identical")
	}
}
