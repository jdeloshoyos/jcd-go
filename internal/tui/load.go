package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"jcd-go/internal/fsentry"
	"jcd-go/internal/platform"
)

// loadRequest describes a directory to load and what to do when it arrives.
type loadRequest struct {
	dir string
	// link is set when dir is reached through a link whose target is not known
	// to be a directory. When it is not one, the link is opened as a file.
	link *fsentry.Entry
	// selectName is the entry to select in the new listing, if present.
	selectName string
	// status is shown when the directory has loaded.
	status string
}

// loadResult is the outcome of a loadRequest.
type loadResult struct {
	listing *fsentry.Listing
	err     error
	// notDir reports that the request's link does not lead to a directory.
	notDir bool
}

// scanFunc reads a directory. Tests replace it to control when and how a load
// finishes.
type scanFunc func(ctx context.Context, dir string, mode fsentry.SortMode) (*fsentry.Listing, error)

func scanDir(ctx context.Context, dir string, mode fsentry.SortMode) (*fsentry.Listing, error) {
	return fsentry.ScanDirContext(ctx, dir, platform.Attrs, mode)
}

// loadGrace is how long Update waits for background work (a directory or the
// Quick Access checks) before carrying on without it. Within it, results apply
// immediately, so fast directories cause no flicker and keys typed ahead act
// on the listing the user expects. It is a variable so tests can wait longer.
var loadGrace = 100 * time.Millisecond

// loadEscGuard is how long Esc is ignored after a visible load ends, so that a
// press meant to cancel it does not quit instead.
const loadEscGuard = 300 * time.Millisecond

// pendingLoad is a load that outlived loadGrace and is shown in the footer.
type pendingLoad struct {
	id      int
	req     loadRequest
	started time.Time
	cancel  context.CancelFunc
}

// loadDoneMsg delivers the result of pending load number id.
type loadDoneMsg struct {
	id  int
	res loadResult
}

// loadTickMsg refreshes the elapsed time of pending load number id.
type loadTickMsg struct{ id int }

// load reads the requested directory in the background and shows it. The
// current directory and listing change only when that succeeds.
func (m *Model) load(req loadRequest) tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	scan, mode := m.scan, m.sortMode
	// Buffered, so an abandoned load can still finish and be collected.
	results := make(chan loadResult, 1)
	go func() { results <- runLoad(ctx, scan, req, mode) }()

	grace := time.NewTimer(m.loadGrace)
	defer grace.Stop()
	select {
	case res := <-results:
		cancel()
		m.finishLoad(req, res)
		return nil
	case <-grace.C:
	}

	m.loadSeq++
	id := m.loadSeq
	m.loading = &pendingLoad{id: id, req: req, started: m.now(), cancel: cancel}
	m.status = ""
	return tea.Batch(
		func() tea.Msg { return loadDoneMsg{id: id, res: <-results} },
		loadTick(id),
	)
}

func loadTick(id int) tea.Cmd {
	return tea.Tick(time.Second, func(time.Time) tea.Msg { return loadTickMsg{id: id} })
}

// runLoad performs the request. It runs outside Update, so it must not touch
// the model. A panic is reported as an error: escaping from this goroutine it
// would end the process without restoring the terminal.
func runLoad(ctx context.Context, scan scanFunc, req loadRequest, mode fsentry.SortMode) (res loadResult) {
	defer func() {
		if r := recover(); r != nil {
			res = loadResult{err: fmt.Errorf("internal error reading %s: %v", req.dir, r)}
		}
	}()
	if req.link != nil {
		if info, err := os.Stat(req.dir); err != nil || !info.IsDir() {
			return loadResult{notDir: true}
		}
	}
	listing, err := scan(ctx, req.dir, mode)
	return loadResult{listing: listing, err: err}
}

// finishLoad applies the outcome of a load.
func (m *Model) finishLoad(req loadRequest, res loadResult) {
	switch {
	case res.notDir:
		m.openEntry(*req.link)
	case res.err != nil:
		m.setError(res.err.Error())
	default:
		m.showListing(res.listing)
		m.state = StateBrowsing
		m.selectName(req.selectName)
		if req.status != "" {
			m.setStatus(req.status)
		}
	}
}

// loadDone applies the result of the pending load; results of canceled loads
// are dropped.
func (m *Model) loadDone(msg loadDoneMsg) {
	if m.loading == nil || msg.id != m.loading.id {
		return
	}
	req := m.loading.req
	m.loading.cancel()
	m.loading = nil
	m.loadEnded = m.now()
	m.finishLoad(req, msg.res)
}

// updateLoading handles keys while a load is pending. Everything but the two
// ways out is ignored, so no key acts on the outdated listing.
func (m Model) updateLoading(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		m.loading.cancel()
		m.loading = nil
		return m.cancel()
	case "esc":
		m.loading.cancel()
		m.loading = nil
		m.setStatus("loading canceled")
	}
	return m, nil
}

// lateEsc reports whether msg is an Esc that was probably meant to cancel a
// load that has just ended. Any other key ends the protection.
func (m *Model) lateEsc(msg tea.KeyPressMsg) bool {
	if m.loadEnded.IsZero() {
		return false
	}
	if msg.String() == "esc" && m.now().Sub(m.loadEnded) < loadEscGuard {
		return true
	}
	m.loadEnded = time.Time{}
	return false
}

// renderLoadingFooter shows what is loading. The hint stays visible; the name
// is truncated first when space is short.
func (m Model) renderLoadingFooter() string {
	name := filepath.Base(m.loading.req.dir)
	if name == string(filepath.Separator) {
		name = m.loading.req.dir // a drive or share root
	}
	elapsed := ""
	if s := int(m.now().Sub(m.loading.started) / time.Second); s > 0 {
		elapsed = fmt.Sprintf(" %ds", s)
	}
	right := "[Esc]=Cancel"
	avail := m.width - lipgloss.Width(right) - lipgloss.Width(`Loading ""…`+elapsed) - 1
	left := fmt.Sprintf(`Loading "%s"…%s`, truncate(displaySafe(name), max(1, avail), "…"), elapsed)
	return m.theme.Status.Width(m.width).Render(twoColumn(left, right, m.width))
}

func (m *Model) showListing(listing *fsentry.Listing) {
	m.dir = listing.Dir
	m.listing = listing
	m.cursor = 0
	m.offset = 0
}
