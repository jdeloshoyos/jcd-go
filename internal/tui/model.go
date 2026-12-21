// Package tui implements the Bubble Tea interface of the directory navigator.
package tui

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"jcd-go/internal/fsentry"
	"jcd-go/internal/history"
	"jcd-go/internal/platform"
)

// Minimum terminal dimensions required by the interface.
const (
	MinWidth  = 80
	MinHeight = 20
)

const (
	defaultWidth  = 80
	defaultHeight = 24
)

// State is the active interaction mode.
type State int

const (
	// StateBrowsing is normal directory navigation.
	StateBrowsing State = iota
	// StateSearching is the explicit search-input mode.
	StateSearching
	// StateHelp is the scrollable help screen.
	StateHelp
	// StateDriveSelect is the Windows-style drive list.
	StateDriveSelect
	// StateQuickAccess is the Quick Access popup.
	StateQuickAccess
	// StateConfirmRun asks for confirmation before launching an executable.
	StateConfirmRun
	// StateActions offers actions on the current directory (F9).
	StateActions
)

// Options configures a new model.
type Options struct {
	Theme   string // "default" or "mono"; empty selects the default
	Sort    fsentry.SortMode
	Mouse   bool
	History *history.Store // Quick Access data; nil uses a disabled store
	// QuickAccessQuery, when not empty, opens Quick Access at start filtered
	// by it (jcd -i <terms>).
	QuickAccessQuery string
	// Openers overrides the programs of the directory actions; see
	// config.Config.Openers.
	Openers map[string][]string
}

// DefaultOptions returns the default model options.
func DefaultOptions() Options {
	return Options{Theme: "default", Sort: fsentry.SortNameAsc}
}

// Model is the Bubble Tea model for the navigator.
type Model struct {
	dir      string
	listing  *fsentry.Listing
	cursor   int
	offset   int
	sortMode fsentry.SortMode
	state    State
	search   textinput.Model
	help     viewport.Model

	helpReturn State

	history     *history.Store
	quickRows   []quickRow
	quickCursor int
	quickOffset int
	quickReturn State
	// quickQuery filters Quick Access; empty shows the three sections.
	quickQuery string
	// quickStates holds the existence checks made when the popup opened, and
	// quickSeq numbers the openings so late answers reach only their own.
	quickStates map[string]history.PathState
	quickSeq    int
	// quickRemove is the favorite awaiting confirmation before it is forgotten.
	quickRemove string

	// initCmd finishes work started before the program runs.
	initCmd tea.Cmd

	width  int
	height int

	// status is shown in the footer; set it with setStatus or setError, which
	// also number it (statusSeq) so that it expires. See status.go.
	status      string
	statusSeq   int
	statusError bool

	quitting  bool
	cancelled bool
	chosen    string

	// confirmPath is the executable awaiting confirmation in StateConfirmRun.
	confirmPath string

	// loading is the load shown in the footer, or nil; see load.go. It is not a
	// State because the previous state stays on screen underneath.
	loading   *pendingLoad
	loadSeq   int
	loadEnded time.Time // when the last visible load ended; zero disarms the guard
	loadGrace time.Duration
	scan      scanFunc
	now       func() time.Time

	// actions runs the directory actions (F9).
	actions actionSet

	theme Theme
	mouse bool

	// probePath classifies tracked directories for Quick Access. Only
	// directories known to be gone are hidden; unreachable ones are shown.
	probePath history.Probe

	openFile func(string) error
	// isExecutable reports whether opening a file would launch a program, in
	// which case Enter asks for confirmation first.
	isExecutable func(string) bool
}

// New creates a model rooted at dir with the default options.
func New(dir string) (Model, error) {
	return NewWithOptions(dir, DefaultOptions())
}

// NewWithOptions creates a model rooted at dir and performs the initial scan.
func NewWithOptions(dir string, opts Options) (Model, error) {
	theme, ok := ThemeByName(opts.Theme)
	if !ok {
		theme = DefaultTheme()
	}
	m := Model{
		dir:          dir,
		sortMode:     opts.Sort.Normalize(),
		state:        StateBrowsing,
		width:        defaultWidth,
		height:       defaultHeight,
		search:       newSearchInput(),
		help:         viewport.New(),
		history:      opts.History,
		theme:        theme,
		mouse:        opts.Mouse,
		probePath:    history.StatProbe,
		openFile:     platform.OpenFile,
		isExecutable: platform.IsExecutable,
		actions:      newActionSet(opts.Openers),
		loadGrace:    loadGrace,
		scan:         scanDir,
		now:          time.Now,
	}
	if m.history == nil {
		m.history = history.New("")
	}
	listing, err := m.scan(context.Background(), dir, m.sortMode)
	if err != nil {
		return Model{}, err
	}
	m.showListing(listing)
	if opts.QuickAccessQuery != "" {
		m.initCmd = m.openQuickAccessWith(opts.QuickAccessQuery)
	}
	return m, nil
}

func newSearchInput() textinput.Model {
	ti := textinput.New()
	ti.Prompt = ""
	ti.Placeholder = "type to search"
	ti.CharLimit = 120
	ti.SetVirtualCursor(true)
	return ti
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	return m.initCmd
}

// Dir returns the directory currently being browsed.
func (m Model) Dir() string { return m.dir }

// ChosenDir returns the directory to hand back to the shell after quitting.
func (m Model) ChosenDir() string { return m.chosen }

// Quitting reports whether the user asked to quit.
func (m Model) Quitting() bool { return m.quitting }

// Cancelled reports whether the user quit with Ctrl+C. A cancelled session
// reports no directory, so the shell stays where it is.
func (m Model) Cancelled() bool { return m.cancelled }

// State returns the active interaction mode.
func (m Model) State() State { return m.state }

// Cursor returns the zero-based cursor index.
func (m Model) Cursor() int { return m.cursor }

// SortMode returns the active sort mode.
func (m Model) SortMode() fsentry.SortMode { return m.sortMode }

// Listing returns the current listing.
func (m Model) Listing() *fsentry.Listing { return m.listing }

func (m *Model) visibleRows() int {
	rows := m.height - 3
	if rows < 1 {
		rows = 1
	}
	return rows
}

func (m *Model) ensureVisible() {
	if m.listing == nil {
		return
	}
	rows := m.visibleRows()
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+rows {
		m.offset = m.cursor - rows + 1
	}
	maxOffset := len(m.listing.Entries) - rows
	if maxOffset < 0 {
		maxOffset = 0
	}
	if m.offset > maxOffset {
		m.offset = maxOffset
	}
	if m.offset < 0 {
		m.offset = 0
	}
}

func (m *Model) setCursor(i int) {
	if m.listing == nil || len(m.listing.Entries) == 0 {
		m.cursor = 0
		m.offset = 0
		return
	}
	if i < 0 {
		i = 0
	}
	if i >= len(m.listing.Entries) {
		i = len(m.listing.Entries) - 1
	}
	m.cursor = i
	m.ensureVisible()
}

func (m *Model) move(delta int) {
	m.setCursor(m.cursor + delta)
}

func (m *Model) enter() tea.Cmd {
	if m.listing == nil || len(m.listing.Entries) == 0 {
		return nil
	}
	e := m.listing.Entries[m.cursor]
	switch e.Kind {
	case fsentry.KindDir, fsentry.KindDrive:
		return m.load(loadRequest{dir: e.Path})
	case fsentry.KindSymlink:
		return m.load(loadRequest{dir: e.Path, link: &e})
	default:
		m.openEntry(e)
		return nil
	}
}

// openSelected opens the highlighted entry in the drive list.
func (m *Model) openSelected() tea.Cmd {
	if m.listing == nil || len(m.listing.Entries) == 0 {
		return nil
	}
	return m.load(loadRequest{dir: m.listing.Entries[m.cursor].Path})
}

// openEntry opens a file with its default handler. Files that would launch a
// program ask for confirmation first (see StateConfirmRun).
func (m *Model) openEntry(e fsentry.Entry) {
	if m.isExecutable != nil && m.isExecutable(e.Path) {
		m.confirmPath = e.Path
		m.state = StateConfirmRun
		m.status = ""
		return
	}
	m.launch(e.Path)
}

func (m *Model) launch(path string) {
	if err := m.openFile(path); err != nil {
		m.setError("open: " + err.Error())
	}
}

// confirmRun launches the executable awaiting confirmation.
func (m *Model) confirmRun() {
	path := m.confirmPath
	m.confirmPath = ""
	m.state = StateBrowsing
	m.status = ""
	m.launch(path)
}

// declineRun abandons the pending launch.
func (m *Model) declineRun() {
	m.confirmPath = ""
	m.state = StateBrowsing
	m.setStatus("not launched")
}

// goUp moves to the parent directory and selects the directory it came from,
// so repeated Backspace presses keep the user's place.
func (m *Model) goUp() tea.Cmd {
	child := filepath.Base(m.dir)
	parent := filepath.Dir(m.dir)
	if parent == m.dir {
		m.enterDriveSelect()
		return nil
	}
	return m.load(loadRequest{dir: parent, selectName: child})
}

// selectName moves the cursor to the entry called name, if present. Names are
// compared case-insensitively on Windows, where the filesystem is.
func (m *Model) selectName(name string) {
	if m.listing == nil || name == "" {
		return
	}
	for i, e := range m.listing.Entries {
		if sameName(e.Name, name) {
			m.setCursor(i)
			return
		}
	}
}

func sameName(a, b string) bool {
	if filepath.Separator == '\\' {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func (m *Model) enterDriveSelect() {
	drives, err := platform.Drives()
	if err != nil {
		m.setError(err.Error())
		return
	}
	listing := &fsentry.Listing{
		Entries:  drives,
		SortMode: fsentry.SortNameAsc,
		NumDirs:  len(drives),
	}
	fsentry.Sort(listing.Entries, listing.SortMode)
	m.listing = listing
	m.cursor = 0
	m.offset = 0
	m.state = StateDriveSelect
	m.status = ""
	// Select the drive that was just left.
	m.selectName(filepath.VolumeName(m.dir))
}

func (m *Model) cycleSort() {
	m.sortMode = m.sortMode.Next()
	if m.listing != nil {
		m.listing.SortMode = m.sortMode
		fsentry.Sort(m.listing.Entries, m.sortMode)
	}
	m.setCursor(0)
	m.setStatus("sorted by " + m.sortMode.String())
}

func (m *Model) startSearch() {
	m.state = StateSearching
	m.search.Reset()
	m.search.SetWidth(m.searchInputWidth())
	m.search.Focus()
	m.status = ""
}

// exitSearch leaves search mode and clears the query.
func (m *Model) exitSearch() {
	m.state = StateBrowsing
	m.search.Blur()
	m.search.Reset()
	m.status = ""
}

// startSearchWith enters search mode with text pre-filled as the query and
// immediately selects the first match. It is used for type-to-search, where
// the character that started the search becomes its first character.
func (m *Model) startSearchWith(text string) {
	m.startSearch()
	if text != "" {
		m.search.SetValue(text)
	}
	m.followFirstMatch()
}

// followFirstMatch moves the cursor to the first match for the current query so
// that typing in search mode selects the first matching entry immediately. It
// leaves the selection unchanged when nothing matches.
func (m *Model) followFirstMatch() {
	if m.listing == nil {
		return
	}
	matches := fsentry.Matches(m.listing.Entries, m.search.Value())
	if len(matches) == 0 {
		return
	}
	m.setCursor(matches[0] - 1)
}

func (m Model) searchInputWidth() int {
	// Reserve room for the "Search: " prefix and the match/help text shown on
	// the right side of the footer.
	w := m.width - len("Search: ") - 50
	if w < 12 {
		w = 12
	}
	return w
}

func (m *Model) jumpNextMatch(direction int) {
	if m.listing == nil {
		return
	}
	matches := fsentry.Matches(m.listing.Entries, m.search.Value())
	if len(matches) == 0 {
		m.setStatus("no matches")
		return
	}
	current := -1
	for i, oneBased := range matches {
		if oneBased-1 == m.cursor {
			current = i
			break
		}
	}
	var next int
	if current < 0 {
		if direction >= 0 {
			next = 0
		} else {
			next = len(matches) - 1
		}
	} else {
		next = (current + direction + len(matches)) % len(matches)
	}
	m.setCursor(matches[next] - 1)
	m.status = ""
}

func (m *Model) startHelp(returnTo State) {
	m.helpReturn = returnTo
	m.state = StateHelp
	m.help.SetContent(helpText())
	m.help.SetWidth(m.helpViewportWidth())
	m.help.SetHeight(m.helpViewportHeight())
	m.help.GotoTop()
}

func (m *Model) closeHelp() {
	m.state = m.helpReturn
}

func (m Model) helpViewportWidth() int {
	w := m.width - 4 // border (2) + horizontal padding (2)
	if w < 10 {
		w = 10
	}
	return w
}

func (m Model) helpViewportHeight() int {
	h := m.height - 4 // border (2) + title and footer (2)
	if h < 1 {
		h = 1
	}
	return h
}
