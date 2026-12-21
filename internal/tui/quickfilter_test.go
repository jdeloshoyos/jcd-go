package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"jcd-go/internal/history"
)

func typeText(t *testing.T, m Model, text string) Model {
	t.Helper()
	for _, r := range text {
		m = press(t, m, runeKey(r))
	}
	return m
}

func entryPaths(m Model) []string {
	var out []string
	for _, r := range m.quickRows {
		if !r.section {
			out = append(out, r.path)
		}
	}
	return out
}

// newFilterModel tracks more directories than Recent/Frequent show, so the
// filter is proven to search the whole collection.
func newFilterModel(t *testing.T) (Model, map[string]string) {
	t.Helper()
	root := t.TempDir()
	dirs := map[string]string{}
	var tracked []history.TrackedDirectory
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	names := []string{"work/jcd", "src/jcd-go", "doccompose/backend", "doccompose/frontend"}
	for i := 0; i < 15; i++ {
		names = append(names, "filler/f"+string(rune('a'+i)))
	}
	for i, rel := range names {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := mkdirAll(p); err != nil {
			t.Fatal(err)
		}
		dirs[rel] = p
		tracked = append(tracked, history.TrackedDirectory{Path: p, VisitCount: 1, LastVisitedUtc: base.Add(time.Duration(-i) * time.Hour)})
	}
	m, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	m.history.Replace(tracked)
	return m, dirs
}

func TestQuickAccessTypingFilters(t *testing.T) {
	m, dirs := newFilterModel(t)
	m = press(t, m, key(tea.KeyF4))

	m = typeText(t, m, "jcd")
	got := entryPaths(m)
	if len(got) != 2 || got[0] != dirs["work/jcd"] || got[1] != dirs["src/jcd-go"] {
		t.Fatalf("filtered rows = %v, want work/jcd (exact) then src/jcd-go (prefix)", got)
	}
	if m.quickRows[0].title != "🔎 Matches" {
		t.Errorf("section = %q, want the Matches section", m.quickRows[0].title)
	}
	if m.quickRows[m.quickCursor].path != dirs["work/jcd"] {
		t.Error("the best match is not selected")
	}
}

func TestQuickAccessFilterSearchesWholeHistory(t *testing.T) {
	m, dirs := newFilterModel(t)
	m = press(t, m, key(tea.KeyF4))

	// filler/fo is older than the 10 most recent, so Recent alone misses it.
	m = typeText(t, m, "fo")
	if got := entryPaths(m); len(got) != 1 || got[0] != dirs["filler/fo"] {
		t.Errorf("rows = %v, want only filler/fo", got)
	}
}

func TestQuickAccessFilterSeveralTermsAndEditing(t *testing.T) {
	m, dirs := newFilterModel(t)
	m = press(t, m, key(tea.KeyF4))

	m = typeText(t, m, "doc front")
	if got := entryPaths(m); len(got) != 1 || got[0] != dirs["doccompose/frontend"] {
		t.Fatalf("rows = %v, want doccompose/frontend", got)
	}

	// Backspace edits the filter; Enter jumps to the selected match.
	for range "front" {
		m = press(t, m, key(tea.KeyBackspace))
	}
	m = typeText(t, m, "back")
	next, cmd := m.Update(key(tea.KeyEnter))
	m = next.(Model)
	if m.ChosenDir() != dirs["doccompose/backend"] || cmd == nil {
		t.Errorf("Enter chose %q, want doccompose/backend", m.ChosenDir())
	}
}

func TestQuickAccessLetterFTypesInsteadOfToggling(t *testing.T) {
	m, _ := newFilterModel(t)
	m = press(t, m, key(tea.KeyF4))
	m = press(t, m, runeKey('f'))
	if m.quickQuery != "f" {
		t.Errorf("query = %q, want %q", m.quickQuery, "f")
	}
	for _, d := range m.history.All() {
		if d.Favorite {
			t.Errorf("'f' favorited %s; F2 toggles favorites now", d.Path)
		}
	}
}

func TestQuickAccessLeadingSpaceIgnored(t *testing.T) {
	m, _ := newFilterModel(t)
	m = press(t, m, key(tea.KeyF4))
	m = press(t, m, tea.KeyPressMsg{Code: ' ', Text: " "})
	if m.quickQuery != "" {
		t.Errorf("query = %q, want empty (a leading space adds nothing)", m.quickQuery)
	}
}

func TestQuickAccessEscClearsFilterThenCloses(t *testing.T) {
	m, _ := newFilterModel(t)
	m = press(t, m, key(tea.KeyF4))
	m = typeText(t, m, "jcd")

	m = press(t, m, key(tea.KeyEscape))
	if m.State() != StateQuickAccess || m.quickQuery != "" {
		t.Fatalf("first Esc: state=%v query=%q, want the popup open with no filter", m.State(), m.quickQuery)
	}
	if len(entryPaths(m)) < 10 {
		t.Error("clearing the filter did not restore the sections")
	}
	m = press(t, m, key(tea.KeyEscape))
	if m.State() != StateBrowsing {
		t.Errorf("second Esc: state=%v, want browsing", m.State())
	}
}

func TestQuickAccessFilterNoMatchMessage(t *testing.T) {
	m, _ := newFilterModel(t)
	m.width, m.height = 100, 30
	m = press(t, m, key(tea.KeyF4))
	m = typeText(t, m, "zzz")

	out := ansi.Strip(m.render())
	if !strings.Contains(out, `No tracked directory matches "zzz".`) {
		t.Errorf("render lacks the no-match message:\n%s", out)
	}
	if !strings.Contains(out, "Filter: zzz_") {
		t.Errorf("render lacks the filter line:\n%s", out)
	}
	// Enter with nothing selected does nothing.
	m = press(t, m, key(tea.KeyEnter))
	if m.Quitting() {
		t.Error("Enter quit with no match")
	}
}

func TestQuickAccessDeleteForgetsEntry(t *testing.T) {
	m, paths := newQuickModel(t)
	m = press(t, m, key(tea.KeyF4), key(tea.KeyDown)) // beta (not a favorite)
	if m.quickRows[m.quickCursor].path != paths[1] {
		t.Fatalf("selection = %q, want beta", m.quickRows[m.quickCursor].path)
	}

	m = press(t, m, key(tea.KeyDelete))
	for _, d := range m.history.All() {
		if d.Path == paths[1] {
			t.Fatal("beta is still tracked after Del")
		}
	}
	for _, p := range entryPaths(m) {
		if p == paths[1] {
			t.Error("beta is still listed after Del")
		}
	}
	if m.quickCursor < 0 || m.quickRows[m.quickCursor].section {
		t.Error("the selection was lost after Del")
	}
}

func TestQuickAccessDeleteFavoriteAsksFirst(t *testing.T) {
	m, paths := newQuickModel(t)
	m.width, m.height = 100, 30
	m = press(t, m, key(tea.KeyF4)) // alpha, a favorite

	m = press(t, m, key(tea.KeyDelete))
	if m.quickRemove != paths[0] {
		t.Fatalf("quickRemove = %q, want alpha pending", m.quickRemove)
	}
	if !strings.Contains(ansi.Strip(m.render()), "Forget this favorite? [Y]=Forget [N]/[Esc]=Keep") {
		t.Error("the confirmation prompt is not shown")
	}

	// Other keys (including Del and letters) do nothing while asking.
	m = press(t, m, key(tea.KeyDelete), runeKey('x'))
	if m.quickRemove != paths[0] || m.quickQuery != "" || !m.history.IsFavorite(paths[0]) {
		t.Fatal("a key other than Y/N changed something while confirming")
	}

	m = press(t, m, runeKey('n'))
	if m.quickRemove != "" || !m.history.IsFavorite(paths[0]) {
		t.Fatal("N did not keep the favorite")
	}

	m = press(t, m, key(tea.KeyDelete), runeKey('y'))
	for _, d := range m.history.All() {
		if d.Path == paths[0] {
			t.Error("Y did not forget the favorite")
		}
	}
}

func TestCtrlDTogglesCurrentDirectoryFavorite(t *testing.T) {
	m, dir := newTestModel(t)
	if m.history.IsFavorite(dir) {
		t.Fatal("test setup: already a favorite")
	}

	m = press(t, m, ctrlKey('d'))
	if !m.history.IsFavorite(dir) {
		t.Fatal("Ctrl+D did not favorite the current directory")
	}
	if !strings.Contains(m.status, "added to favorites") {
		t.Errorf("status = %q", m.status)
	}
	if header := ansi.Strip(m.renderPath()); !strings.HasPrefix(header, "★ ") {
		t.Errorf("header = %q, want a ★ prefix for a favorite", header)
	}

	m = press(t, m, ctrlKey('d'))
	if m.history.IsFavorite(dir) {
		t.Error("second Ctrl+D did not remove the favorite")
	}
	if header := ansi.Strip(m.renderPath()); strings.HasPrefix(header, "★ ") {
		t.Errorf("header = %q, want no ★ after removal", header)
	}
}

func TestNewWithQuickAccessQueryOpensFiltered(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "proj", "jcd")
	if err := mkdirAll(target); err != nil {
		t.Fatal(err)
	}
	store := history.New("")
	store.Record(target)

	m, err := NewWithOptions(root, Options{History: store, QuickAccessQuery: "jcd"})
	if err != nil {
		t.Fatal(err)
	}
	if m.State() != StateQuickAccess || m.quickQuery != "jcd" {
		t.Fatalf("state=%v query=%q, want Quick Access filtered by jcd", m.State(), m.quickQuery)
	}
	if got := entryPaths(m); len(got) != 1 || got[0] != target {
		t.Errorf("rows = %v, want [%s]", got, target)
	}
}

func mkdirAll(p string) error { return os.MkdirAll(p, 0o755) }
