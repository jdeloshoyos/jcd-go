package tui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"jcd-go/internal/fsentry"
	"jcd-go/internal/history"
)

// heldScan is a directory reader that blocks until released.
type heldScan struct {
	started chan string
	release chan error
	ctx     context.Context
}

// hold makes every load of m visible: it stays pending until released.
func hold(t *testing.T, m *Model) *heldScan {
	t.Helper()
	h := &heldScan{started: make(chan string, 10), release: make(chan error, 10)}
	m.loadGrace = 0
	m.scan = func(ctx context.Context, dir string, mode fsentry.SortMode) (*fsentry.Listing, error) {
		h.ctx = ctx
		h.started <- dir
		if err := <-h.release; err != nil {
			return nil, err
		}
		return scanDir(context.Background(), dir, mode)
	}
	return h
}

// fakeClock replaces the model's clock and returns a function to advance it.
func fakeClock(m *Model) func(time.Duration) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	m.now = func() time.Time { return now }
	return func(d time.Duration) { now = now.Add(d) }
}

func update(t *testing.T, m Model, msg tea.Msg) (Model, tea.Cmd) {
	t.Helper()
	next, cmd := m.Update(msg)
	return next.(Model), cmd
}

// startLoad presses k, which must leave a visible load, and returns the
// command that delivers its result.
func startLoad(t *testing.T, m Model, k tea.KeyPressMsg) (Model, tea.Cmd) {
	t.Helper()
	m, cmd := update(t, m, k)
	if m.loading == nil || cmd == nil {
		t.Fatalf("%s: loading = %v, command = %v; want a visible load", k, m.loading, cmd != nil)
	}
	batch, ok := cmd().(tea.BatchMsg)
	if !ok || len(batch) != 2 {
		t.Fatalf("want the result and the clock commands")
	}
	return m, batch[0]
}

func selected(m Model) string {
	if m.listing == nil || len(m.listing.Entries) == 0 {
		return ""
	}
	return m.listing.Entries[m.cursor].Name
}

// TestVisibleLoads covers every way to load a directory: the old listing stays
// until the result arrives, and the follow-up of each one is applied then.
func TestVisibleLoads(t *testing.T) {
	tests := []struct {
		name     string
		key      tea.KeyPressMsg
		setup    func(m *Model, dir string)
		wantDir  func(dir string) string
		selected string
		status   string
	}{
		{"enter", key(tea.KeyEnter), func(m *Model, _ string) { m.selectName("beta") },
			func(d string) string { return filepath.Join(d, "beta") }, "", ""},
		{"go up", key(tea.KeyBackspace), func(m *Model, d string) {
			l, _ := scanDir(context.Background(), filepath.Join(d, "beta"), m.sortMode)
			m.showListing(l)
		}, func(d string) string { return d }, "beta", ""},
		{"refresh", key(tea.KeyF5), func(m *Model, _ string) { m.selectName("charlie.txt") },
			func(d string) string { return d }, "charlie.txt", "refreshed"},
		{"drive list", key(tea.KeyEnter), func(m *Model, d string) {
			m.state = StateDriveSelect
			m.listing = &fsentry.Listing{Entries: []fsentry.Entry{{Name: "Z:", Path: d, Kind: fsentry.KindDrive}}}
		}, func(d string) string { return d }, "alpha", ""},
		{"search", key(tea.KeyEnter), func(m *Model, _ string) { m.startSearchWith("beta") },
			func(d string) string { return filepath.Join(d, "beta") }, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, dir := newTestModel(t)
			tt.setup(&m, dir)
			h := hold(t, &m)
			before, beforeDir := m.listing, m.dir

			m, result := startLoad(t, m, tt.key)
			if m.listing != before || m.dir != beforeDir {
				t.Fatal("the listing changed before the load finished")
			}
			if tt.name == "drive list" && m.State() != StateDriveSelect {
				t.Fatalf("state = %v, want the drive list kept while loading", m.State())
			}
			if footer := ansi.Strip(m.renderFooter()); !strings.Contains(footer, "Loading ") || !strings.Contains(footer, "[Esc]=Cancel") {
				t.Errorf("footer = %q, want the loading message", footer)
			}

			h.release <- nil
			m, _ = update(t, m, result())
			if m.loading != nil || m.State() != StateBrowsing {
				t.Errorf("loading = %v state = %v, want browsing", m.loading, m.State())
			}
			if want := tt.wantDir(dir); m.dir != want {
				t.Errorf("dir = %q, want %q", m.dir, want)
			}
			if got := selected(m); got != tt.selected {
				t.Errorf("selection = %q, want %q", got, tt.selected)
			}
			if m.status != tt.status {
				t.Errorf("status = %q, want %q", m.status, tt.status)
			}
		})
	}
}

func TestFastLoadIsNeverVisible(t *testing.T) {
	m, dir := newTestModel(t)
	m, cmd := update(t, m, key(tea.KeyEnter))
	if m.loading != nil || cmd != nil || m.dir != filepath.Join(dir, "alpha") {
		t.Errorf("loading = %v, command = %v, dir = %q; want it applied at once", m.loading, cmd != nil, m.dir)
	}
}

func TestFailedLoadKeepsEverything(t *testing.T) {
	m, dir := newTestModel(t)
	h := hold(t, &m)
	m.selectName("beta")
	m, result := startLoad(t, m, key(tea.KeyEnter))
	h.release <- errors.New("network path not found")

	m, timer := update(t, m, result())
	if m.dir != dir || selected(m) != "beta" || m.loading != nil {
		t.Errorf("dir = %q selection = %q loading = %v, want nothing changed", m.dir, selected(m), m.loading)
	}
	if m.status != "network path not found" || m.statusLifetime() != statusErrorDuration || timer == nil {
		t.Errorf("status = %q (%v, timer %v), want the error for 5s", m.status, m.statusLifetime(), timer != nil)
	}
}

func TestEscCancelsLoadAndLateResultIsDropped(t *testing.T) {
	m, dir := newTestModel(t)
	h := hold(t, &m)
	m, result := startLoad(t, m, key(tea.KeyEnter))
	<-h.started

	m, _ = update(t, m, key(tea.KeyEscape))
	if m.loading != nil || m.Quitting() || m.dir != dir || m.status != "loading canceled" {
		t.Fatalf("after Esc: loading=%v quitting=%v dir=%q status=%q", m.loading, m.Quitting(), m.dir, m.status)
	}
	if h.ctx.Err() == nil {
		t.Error("the scan was not told to stop")
	}

	// The result still arrives, both when idle and during a newer load.
	h.release <- nil
	late := result()
	if after, _ := update(t, m, late); after.dir != dir || after.listing != m.listing {
		t.Error("a canceled load was applied")
	}
	m.selectName("beta")
	m, second := startLoad(t, m, key(tea.KeyEnter))
	m, _ = update(t, m, late)
	if m.loading == nil || m.dir != dir {
		t.Fatal("the result of a canceled load ended a newer one")
	}
	h.release <- nil
	if m, _ = update(t, m, second()); m.dir != filepath.Join(dir, "beta") {
		t.Errorf("dir = %q, want the newer load applied", m.dir)
	}

	// A second Esc quits as usual (once the late-Esc protection is over).
	m.loadEnded = time.Time{}
	if m, _ = update(t, m, key(tea.KeyEscape)); !m.Quitting() {
		t.Error("Esc no longer quits")
	}
}

func TestSecondEscAfterCancelQuits(t *testing.T) {
	m, dir := newTestModel(t)
	h := hold(t, &m)
	m, _ = startLoad(t, m, key(tea.KeyEnter))
	defer func() { h.release <- nil }()
	m = press(t, m, key(tea.KeyEscape), key(tea.KeyEscape))
	if !m.Quitting() || m.ChosenDir() != dir {
		t.Errorf("quitting = %v chosen = %q, want the folder the user stayed in", m.Quitting(), m.ChosenDir())
	}
}

func TestCtrlCWhileLoadingCancelsSession(t *testing.T) {
	m, _ := newTestModel(t)
	h := hold(t, &m)
	m, _ = startLoad(t, m, key(tea.KeyEnter))
	defer func() { h.release <- nil }()
	if m = press(t, m, ctrlKey('c')); !m.Cancelled() || m.ChosenDir() != "" {
		t.Errorf("cancelled = %v chosen = %q", m.Cancelled(), m.ChosenDir())
	}
}

func TestInputIsIgnoredWhileLoading(t *testing.T) {
	m, dir := newTestModel(t)
	m.mouse = true
	h := hold(t, &m)
	calls := stubActions(&m)
	m, result := startLoad(t, m, key(tea.KeyEnter))

	inputs := []tea.Msg{
		key(tea.KeyDown), key(tea.KeyEnd), key(tea.KeyEnter), key(tea.KeyBackspace), key(tea.KeyTab),
		key(tea.KeyF1), key(tea.KeyF2), key(tea.KeyF3), key(tea.KeyF4), key(tea.KeyF5), key(tea.KeyF9),
		ctrlKey('d'), runeKey('b'), runeKey('?'),
		tea.PasteMsg{Content: "beta"},
		tea.MouseWheelMsg{Button: tea.MouseWheelDown},
		tea.MouseClickMsg{Button: tea.MouseLeft, Y: 3},
	}
	for _, in := range inputs {
		var cmd tea.Cmd
		m, cmd = update(t, m, in)
		if m.loading == nil || m.State() != StateBrowsing || m.cursor != 0 || m.sortMode != fsentry.SortNameAsc || cmd != nil {
			t.Fatalf("%T %v acted while loading", in, in)
		}
	}
	if len(*calls) != 0 || m.history.IsFavorite(dir) || len(h.started) > 1 {
		t.Error("an ignored key had an effect")
	}

	// Resizing still works.
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 70, Height: 20})
	if m.width != 70 || m.height != 20 || ansi.StringWidth(m.renderFooter()) != 70 {
		t.Errorf("size = %dx%d, footer %d wide", m.width, m.height, ansi.StringWidth(m.renderFooter()))
	}
	h.release <- nil
	if m, _ = update(t, m, result()); m.dir != filepath.Join(dir, "alpha") {
		t.Errorf("dir = %q after loading", m.dir)
	}
}

func TestLateEscDoesNotQuit(t *testing.T) {
	load := func(t *testing.T) (Model, func(time.Duration)) {
		m, _ := newTestModel(t)
		h := hold(t, &m)
		advance := fakeClock(&m)
		m, result := startLoad(t, m, key(tea.KeyEnter))
		h.release <- nil
		m, _ = update(t, m, result())
		return m, advance
	}

	m, advance := load(t)
	advance(loadEscGuard - time.Millisecond)
	if m = press(t, m, key(tea.KeyEscape)); m.Quitting() {
		t.Fatal("an Esc right after the load quit the app")
	}
	advance(time.Millisecond)
	if m = press(t, m, key(tea.KeyEscape)); !m.Quitting() {
		t.Error("Esc is still ignored after the protection ended")
	}

	m, _ = load(t)
	if m = press(t, m, key(tea.KeyDown), key(tea.KeyEscape)); !m.Quitting() {
		t.Error("another key did not end the protection")
	}
}

func TestLoadingFooterElapsedAndTruncation(t *testing.T) {
	m, _ := newTestModel(t)
	m.width = 80
	advance := fakeClock(&m)
	m.loading = &pendingLoad{id: 1, req: loadRequest{dir: filepath.Join("x", "docs")}, started: m.now(), cancel: func() {}}

	if got := ansi.Strip(m.renderFooter()); !strings.HasPrefix(got, `Loading "docs"… `) || strings.Contains(got, "0s") {
		t.Errorf("footer = %q", got)
	}
	advance(4500 * time.Millisecond)
	if got := ansi.Strip(m.renderFooter()); !strings.HasPrefix(got, `Loading "docs"… 4s`) {
		t.Errorf("footer = %q, want the elapsed seconds", got)
	}
	m.loading.req.dir = filepath.Join("x", strings.Repeat("long", 50))
	if got := ansi.Strip(m.renderFooter()); ansi.StringWidth(got) != 80 || !strings.Contains(got, "4s") || !strings.HasSuffix(got, "[Esc]=Cancel") {
		t.Errorf("long name: footer = %q", got)
	}

	// The clock runs only for the current load.
	if _, cmd := update(t, m, loadTickMsg{id: 1}); cmd == nil {
		t.Error("the clock stopped")
	}
	if _, cmd := update(t, m, loadTickMsg{id: 0}); cmd != nil {
		t.Error("the clock of an old load is still running")
	}
}

func TestLinkToFileOpensAfterVisibleLoad(t *testing.T) {
	m, dir := newTestModel(t)
	hold(t, &m)
	opened := ""
	m.openFile = func(p string) error { opened = p; return nil }
	m.isExecutable = nil
	link := fsentry.Entry{Name: "link", Path: filepath.Join(dir, "charlie.txt"), Kind: fsentry.KindSymlink}

	res := runLoad(context.Background(), m.scan, loadRequest{dir: link.Path, link: &link}, m.sortMode)
	m.loading = &pendingLoad{id: 7, req: loadRequest{dir: link.Path, link: &link}, cancel: func() {}}
	m, _ = update(t, m, loadDoneMsg{id: 7, res: res})
	if opened != link.Path || m.dir != dir {
		t.Errorf("opened = %q dir = %q, want the link opened as a file", opened, m.dir)
	}
}

func TestPanicWhileLoadingIsReported(t *testing.T) {
	m, dir := newTestModel(t)
	m.scan = func(context.Context, string, fsentry.SortMode) (*fsentry.Listing, error) { panic("boom") }
	if m = press(t, m, key(tea.KeyEnter)); !strings.Contains(m.status, "boom") || m.dir != dir {
		t.Errorf("status = %q dir = %q", m.status, m.dir)
	}
}

// watchedModel reports when a load has been applied in the real program loop.
type watchedModel struct {
	Model
	applied chan struct{}
}

func (w watchedModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := w.Model.Update(msg)
	w.Model = next.(Model)
	if _, ok := msg.(loadDoneMsg); ok {
		w.applied <- struct{}{}
	}
	return w, cmd
}

func TestProgramLoadsInBackground(t *testing.T) {
	m, dir := newTestModel(t)
	h := hold(t, &m)
	var out strings.Builder
	w := watchedModel{Model: m, applied: make(chan struct{}, 1)}
	p := tea.NewProgram(w, tea.WithInput(nil), tea.WithOutput(&out), tea.WithWindowSize(100, 30))
	go func() {
		p.Send(key(tea.KeyEnter))
		<-h.started
		p.Send(key(tea.KeyDown)) // ignored: the loop is alive, not blocked
		h.release <- nil
		<-w.applied
		p.Send(key(tea.KeyDown)) // ends the late-Esc protection
		p.Send(key(tea.KeyEscape))
	}()
	final, err := p.Run()
	if err != nil {
		t.Fatal(err)
	}
	if got := final.(watchedModel).ChosenDir(); got != filepath.Join(dir, "alpha") {
		t.Errorf("chosen = %q, want alpha", got)
	}
}

// --- Quick Access ------------------------------------------------------------

// quickFixture tracks three directories; slow answers only once released.
func quickFixture(t *testing.T) (m Model, slow string, release chan history.PathState, probes chan string) {
	t.Helper()
	m, dir := newTestModel(t)
	slow = filepath.Join(dir, "slow")
	now := time.Now()
	m.history.Replace([]history.TrackedDirectory{
		{Path: filepath.Join(dir, "alpha"), VisitCount: 1, LastVisitedUtc: now},
		{Path: slow, VisitCount: 1, LastVisitedUtc: now.Add(-time.Minute)},
		{Path: filepath.Join(dir, "beta"), VisitCount: 1, LastVisitedUtc: now.Add(-time.Hour)},
	})
	release = make(chan history.PathState)
	probes = make(chan string, 100)
	m.probePath = func(p string) history.PathState {
		probes <- p
		if p == slow {
			return <-release
		}
		return history.PathPresent
	}
	m.loadGrace = 20 * time.Millisecond
	return m, slow, release, probes
}

func quickShown(m Model, path string) bool {
	for _, r := range m.quickRows {
		if r.path == path {
			return true
		}
	}
	return false
}

func TestQuickAccessChecksOncePerOpening(t *testing.T) {
	m, slow, release, probes := quickFixture(t)
	defer close(release)

	m, cmd := update(t, m, key(tea.KeyF4))
	if cmd == nil || !quickShown(m, slow) {
		t.Fatalf("command = %v, slow entry shown = %v; want it shown while it is checked", cmd != nil, quickShown(m, slow))
	}
	after := len(probes)
	m = press(t, m, runeKey('s'), runeKey('l'), key(tea.KeyBackspace), key(tea.KeyBackspace), key(tea.KeyF2), key(tea.KeyDown))
	if len(probes) != after {
		t.Errorf("typing ran %d more checks, want none", len(probes)-after)
	}
}

func TestQuickAccessLateAnswerHidesGoneEntry(t *testing.T) {
	m, slow, release, _ := quickFixture(t)
	defer close(release)
	m, _ = update(t, m, key(tea.KeyF4))
	seq := m.quickSeq
	gone := quickProbeMsg{seq: seq, states: map[string]history.PathState{slow: history.PathGone}}

	m = press(t, m, key(tea.KeyEnd))
	want := m.quickRows[m.quickCursor].path
	m, _ = update(t, m, gone)
	if quickShown(m, slow) {
		t.Error("the entry is still shown after it was found gone")
	}
	if got := m.quickRows[m.quickCursor].path; got != want {
		t.Errorf("selection moved from %q to %q", want, got)
	}

	// Answers for a popup that was closed or reopened are ignored.
	m = press(t, m, key(tea.KeyEscape))
	if m, _ = update(t, m, gone); m.State() != StateBrowsing {
		t.Errorf("state = %v after a late answer", m.State())
	}
	m, _ = update(t, m, key(tea.KeyF4))
	if m, _ = update(t, m, gone); !quickShown(m, slow) {
		t.Error("the answer of an earlier opening was applied")
	}
}

func TestQuickAccessBackgroundCheckDelivers(t *testing.T) {
	m, slow, release, _ := quickFixture(t)
	m, cmd := update(t, m, key(tea.KeyF4))
	go func() {
		// The first check was abandoned and a second one asks again.
		release <- history.PathGone
		release <- history.PathGone
	}()
	m, _ = update(t, m, cmd())
	if quickShown(m, slow) {
		t.Error("the background check did not hide the entry")
	}
}

func TestQuickAccessAtStartFinishesChecks(t *testing.T) {
	store := history.New("")
	present := filepath.Join(t.TempDir(), "jcd-present")
	if err := os.Mkdir(present, 0o755); err != nil {
		t.Fatal(err)
	}
	store.Record(present)
	m, err := NewWithOptions(t.TempDir(), Options{History: store, QuickAccessQuery: "jcd"})
	if err != nil {
		t.Fatal(err)
	}
	if m.Init() != nil {
		t.Error("every check was answered, yet Init still has work")
	}
	m.probePath = func(string) history.PathState { return history.PathUnknown }
	m.initCmd = m.openQuickAccessWith("jcd")
	if m.Init() == nil {
		t.Error("Init drops the checks that are still pending")
	}
}
