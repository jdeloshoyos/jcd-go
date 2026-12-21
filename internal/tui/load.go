package tui

import (
	"os"

	tea "charm.land/bubbletea/v2"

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

// load reads the requested directory and shows it. The current directory and
// listing change only when that succeeds.
func (m *Model) load(req loadRequest) tea.Cmd {
	m.finishLoad(req, runLoad(req, m.sortMode))
	return nil
}

func runLoad(req loadRequest, mode fsentry.SortMode) loadResult {
	if req.link != nil {
		if info, err := os.Stat(req.dir); err != nil || !info.IsDir() {
			return loadResult{notDir: true}
		}
	}
	listing, err := fsentry.ScanDir(req.dir, platform.Attrs, mode)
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

func (m *Model) showListing(listing *fsentry.Listing) {
	m.dir = listing.Dir
	m.listing = listing
	m.cursor = 0
	m.offset = 0
}
