package history

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// PathState classifies a tracked directory for display and pruning.
type PathState int

const (
	// PathPresent means the directory exists.
	PathPresent PathState = iota
	// PathGone means the directory is known not to exist any more.
	PathGone
	// PathUnknown means existence could not be determined, for example
	// because its drive, share, or server is unavailable or did not answer in
	// time.
	PathUnknown
)

// Probe classifies a single path.
type Probe func(path string) PathState

// StatProbe classifies path with os.Stat. A path is reported as gone only when
// the filesystem positively says it does not exist (or is no longer a
// directory) while its volume root is reachable. When the root itself is not
// reachable (an unplugged drive, a disconnected mapped drive, or an offline
// share) the state is PathUnknown, so the entry is kept.
func StatProbe(path string) PathState {
	return statProbe(path, os.Stat)
}

func statProbe(path string, stat func(string) (os.FileInfo, error)) PathState {
	info, err := stat(path)
	if err == nil {
		if info.IsDir() {
			return PathPresent
		}
		// Something else now lives at this path.
		return PathGone
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return PathUnknown
	}
	root := volumeRoot(path)
	if root == "" {
		return PathUnknown
	}
	if rootInfo, rerr := stat(root); rerr != nil || !rootInfo.IsDir() {
		return PathUnknown
	}
	return PathGone
}

// volumeRoot returns the root of the volume holding path: "C:\" for a drive
// path, "\\server\share\" for a UNC path, and "/" on Unix.
func volumeRoot(path string) string {
	if !filepath.IsAbs(path) {
		return ""
	}
	vol := filepath.VolumeName(path)
	return vol + string(filepath.Separator)
}

// ProbeAll classifies every path concurrently. Probes that have not returned
// within timeout are reported as PathUnknown; a non-positive timeout waits for
// every probe.
func ProbeAll(paths []string, probe Probe, timeout time.Duration) map[string]PathState {
	states := make(map[string]PathState, len(paths))
	if len(paths) == 0 {
		return states
	}

	type result struct {
		path  string
		state PathState
	}
	results := make(chan result, len(paths))
	for _, p := range paths {
		states[p] = PathUnknown
		go func(p string) {
			results <- result{p, probe(p)}
		}(p)
	}

	var deadline <-chan time.Time
	if timeout > 0 {
		timer := time.NewTimer(timeout)
		defer timer.Stop()
		deadline = timer.C
	}

	for remaining := len(paths); remaining > 0; remaining-- {
		select {
		case r := <-results:
			states[r.path] = r.state
		case <-deadline:
			return states
		}
	}
	return states
}
