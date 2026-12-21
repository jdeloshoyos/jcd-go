// Package history persists the directories the user has selected through JCD
// so the Quick Access popup can offer favorites, recent, and frequent paths.
//
// The package keeps a single collection and derives every view from it. It has
// no terminal dependencies and stores a small JSON file next to the config.
package history

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// MaxTracked is the maximum number of directories kept in the collection.
const MaxTracked = 100

// Limits for the derived Recent and Frequent sections.
const (
	RecentLimit   = 10
	FrequentLimit = 10
)

// ErrCorrupt reports that the history file exists but cannot be parsed.
var ErrCorrupt = errors.New("history file is corrupt")

// ErrReadOnly reports that Save was refused because the store could not be
// loaded safely and writing would discard the existing file.
var ErrReadOnly = errors.New("history store is read-only")

// TrackedDirectory is one persisted directory entry.
type TrackedDirectory struct {
	Path           string    `json:"path"`
	VisitCount     int       `json:"visit_count"`
	LastVisitedUtc time.Time `json:"last_visited_utc"`
	Favorite       bool      `json:"favorite"`
}

// fileData is the on-disk representation. The wrapper object leaves room for
// future fields without breaking existing files.
type fileData struct {
	Directories []TrackedDirectory `json:"directories"`
}

// Store owns the in-memory collection and its backing file.
type Store struct {
	path     string
	dirs     []TrackedDirectory
	readOnly bool

	// base is the collection as last loaded from or saved to disk. Save merges
	// the changes made since then into the current file contents, so separate
	// JCD instances do not overwrite each other's visits and favorites.
	base map[string]TrackedDirectory
}

// New returns an empty store backed by path. An empty path makes Save a no-op.
func New(path string) *Store {
	return &Store{path: path}
}

// Path returns the backing file path.
func (s *Store) Path() string { return s.path }

// Len returns the number of tracked directories.
func (s *Store) Len() int { return len(s.dirs) }

// ReadOnly reports whether Save is disabled for this store.
func (s *Store) ReadOnly() bool { return s.readOnly }

// Load reads the collection from disk. A missing or empty file yields an empty
// store. A file that exists but cannot be parsed yields an error wrapping
// ErrCorrupt.
func (s *Store) Load() error {
	s.dirs = nil
	s.base = nil
	dirs, err := readFile(s.path)
	if err != nil {
		return err
	}
	s.dirs = dirs
	s.base = indexByKey(dirs)
	return nil
}

// LoadOrRecover loads the store and never fails: history is best effort and
// must not prevent navigation. It returns a human-readable notice when the file
// could not be used as-is, or "" when everything loaded normally.
//
//   - A corrupt file is renamed to "<name>.corrupt-<timestamp>" so its contents
//     are kept, and the store starts empty.
//   - Any other read failure (or a corrupt file that cannot be renamed) leaves
//     the file untouched and makes the store read-only, so nothing overwrites
//     it during this session.
func (s *Store) LoadOrRecover() string {
	err := s.Load()
	if err == nil {
		return ""
	}
	if errors.Is(err, ErrCorrupt) {
		backup := fmt.Sprintf("%s.corrupt-%s", s.path, time.Now().UTC().Format("20060102T150405Z"))
		if rerr := os.Rename(s.path, backup); rerr == nil {
			return fmt.Sprintf("the Quick Access history was unreadable and has been reset; the old file was kept as %s", backup)
		}
	}
	s.readOnly = true
	return fmt.Sprintf("the Quick Access history could not be loaded (%v); changes will not be saved this session", err)
}

// Save merges the in-memory changes into the file on disk and writes the
// result atomically (a temporary file renamed over the original), creating the
// parent directory if needed.
//
// Changes are merged per directory relative to the state this store last
// loaded or saved: new visits are added to the visit count on disk, the newest
// visit time wins, and a favorite flag changed here overrides the one on disk.
// Entries added by another instance are kept.
func (s *Store) Save() error {
	if s.path == "" {
		return nil
	}
	if s.readOnly {
		return ErrReadOnly
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}

	disk, err := readFile(s.path)
	if err != nil {
		// The file changed into something unreadable since it was loaded. Do
		// not replace it.
		return err
	}

	merged := s.merge(disk)
	s.dirs = merged
	s.prune()

	data, err := json.MarshalIndent(fileData{Directories: nonNil(s.dirs)}, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := writeAtomic(s.path, data); err != nil {
		return err
	}
	s.base = indexByKey(s.dirs)
	return nil
}

// merge combines the current file contents with the changes made in memory
// since the last load or save.
func (s *Store) merge(disk []TrackedDirectory) []TrackedDirectory {
	out := make([]TrackedDirectory, 0, len(disk)+len(s.dirs))
	pos := make(map[string]int, len(disk)+len(s.dirs))
	for _, d := range disk {
		k := pathKey(d.Path)
		if _, dup := pos[k]; dup {
			continue
		}
		pos[k] = len(out)
		out = append(out, d)
	}

	mem := make(map[string]bool, len(s.dirs))
	for _, d := range s.dirs {
		k := pathKey(d.Path)
		mem[k] = true
		base, inBase := s.base[k]

		i, onDisk := pos[k]
		if !onDisk {
			if inBase && !changed(base, d) {
				// Removed by another instance and untouched here.
				continue
			}
			pos[k] = len(out)
			out = append(out, d)
			continue
		}

		cur := out[i]
		if d.Path != base.Path {
			cur.Path = d.Path // respelled here (see Record)
		}
		cur.VisitCount += d.VisitCount - base.VisitCount
		if cur.VisitCount < 1 {
			cur.VisitCount = 1
		}
		if d.LastVisitedUtc.After(cur.LastVisitedUtc) {
			cur.LastVisitedUtc = d.LastVisitedUtc
		}
		if !inBase || d.Favorite != base.Favorite {
			cur.Favorite = d.Favorite
		}
		out[i] = cur
	}

	// Entries removed here (pruned) that were loaded from disk are dropped,
	// unless another instance has changed them since.
	kept := out[:0]
	for _, d := range out {
		k := pathKey(d.Path)
		if base, inBase := s.base[k]; inBase && !mem[k] && !changed(base, d) {
			continue
		}
		kept = append(kept, d)
	}
	return kept
}

func changed(a, b TrackedDirectory) bool {
	return a.VisitCount != b.VisitCount || a.Favorite != b.Favorite || !a.LastVisitedUtc.Equal(b.LastVisitedUtc)
}

// Record registers a completed directory selection: it increments the visit
// count and refreshes the timestamp, or inserts a new entry. It then trims the
// collection to MaxTracked entries.
func (s *Store) Record(path string) {
	now := time.Now().UTC()
	key := pathKey(path)
	for i := range s.dirs {
		if pathKey(s.dirs[i].Path) == key {
			// The latest spelling wins, so old "c:\users\..." variants are
			// replaced by the canonical one as directories are revisited.
			s.dirs[i].Path = path
			s.dirs[i].VisitCount++
			s.dirs[i].LastVisitedUtc = now
			s.prune()
			return
		}
	}

	s.dirs = append(s.dirs, TrackedDirectory{
		Path:           path,
		VisitCount:     1,
		LastVisitedUtc: now,
	})
	s.prune()
}

// ToggleFavorite flips the favorite flag for path and returns the new value.
// It returns false when the path is not tracked.
func (s *Store) ToggleFavorite(path string) bool {
	key := pathKey(path)
	for i := range s.dirs {
		if pathKey(s.dirs[i].Path) == key {
			s.dirs[i].Favorite = !s.dirs[i].Favorite
			return s.dirs[i].Favorite
		}
	}
	return false
}

// IsFavorite reports whether path is tracked as a favorite.
func (s *Store) IsFavorite(path string) bool {
	key := pathKey(path)
	for _, d := range s.dirs {
		if pathKey(d.Path) == key {
			return d.Favorite
		}
	}
	return false
}

// SetFavorite marks or unmarks path as a favorite. An untracked path is added
// (with no visits) when it is marked, so any directory can be bookmarked
// without leaving it first.
func (s *Store) SetFavorite(path string, favorite bool) {
	key := pathKey(path)
	for i := range s.dirs {
		if pathKey(s.dirs[i].Path) == key {
			s.dirs[i].Favorite = favorite
			return
		}
	}
	if !favorite {
		return
	}
	s.dirs = append(s.dirs, TrackedDirectory{
		Path:           path,
		LastVisitedUtc: time.Now().UTC(),
		Favorite:       true,
	})
	s.prune()
}

// Remove forgets path and reports whether it was tracked. The removal is
// carried into the file by the next Save, like any other change.
func (s *Store) Remove(path string) bool {
	key := pathKey(path)
	for i := range s.dirs {
		if pathKey(s.dirs[i].Path) == key {
			s.dirs = append(s.dirs[:i], s.dirs[i+1:]...)
			return true
		}
	}
	return false
}

// Replace sets the whole collection, copying dirs. It is useful for importing
// data and for deterministic tests.
func (s *Store) Replace(dirs []TrackedDirectory) {
	s.dirs = append([]TrackedDirectory(nil), dirs...)
}

// All returns a copy of the tracked directories in collection order.
func (s *Store) All() []TrackedDirectory {
	return append([]TrackedDirectory(nil), s.dirs...)
}

// SamePath reports whether a and b name the same directory, comparing
// case-insensitively on Windows as the store does.
func SamePath(a, b string) bool {
	return pathKey(a) == pathKey(b)
}

// Paths returns the tracked paths in collection order.
func (s *Store) Paths() []string {
	out := make([]string, len(s.dirs))
	for i, d := range s.dirs {
		out[i] = d.Path
	}
	return out
}

// PruneGone removes non-favorite entries whose directories are known to be
// gone. Favorites are never removed automatically. Each path is classified by
// probe, concurrently; a probe that has not answered within timeout counts as
// PathUnknown, so unreachable locations (offline shares, unplugged drives) are
// kept.
func (s *Store) PruneGone(probe Probe, timeout time.Duration) {
	if probe == nil {
		return
	}
	var candidates []string
	for _, d := range s.dirs {
		if !d.Favorite {
			candidates = append(candidates, d.Path)
		}
	}
	states := ProbeAll(candidates, probe, timeout)

	kept := s.dirs[:0]
	for _, d := range s.dirs {
		if !d.Favorite && states[d.Path] == PathGone {
			continue
		}
		kept = append(kept, d)
	}
	s.dirs = kept
}

// Sections derives the three popup views from the single collection. Favorites
// are ordered by recency. Recent and Frequent exclude favorites, so a directory
// appears in Favorites or in those sections, but never in both: Recent holds the
// most recently visited non-favorites and Frequent holds the most visited
// non-favorites.
func (s *Store) Sections() (favorites, recent, frequent []TrackedDirectory) {
	nonFavorites := make([]TrackedDirectory, 0, len(s.dirs))
	for _, d := range s.dirs {
		if d.Favorite {
			favorites = append(favorites, d)
		} else {
			nonFavorites = append(nonFavorites, d)
		}
	}
	sortNewestFirst(favorites)

	recent = append([]TrackedDirectory(nil), nonFavorites...)
	sortNewestFirst(recent)
	recent = limit(recent, RecentLimit)

	frequent = append([]TrackedDirectory(nil), nonFavorites...)
	sort.SliceStable(frequent, func(i, j int) bool {
		if frequent[i].VisitCount != frequent[j].VisitCount {
			return frequent[i].VisitCount > frequent[j].VisitCount
		}
		return frequent[i].LastVisitedUtc.After(frequent[j].LastVisitedUtc)
	})
	frequent = limit(frequent, FrequentLimit)

	return favorites, recent, frequent
}

func (s *Store) prune() {
	if len(s.dirs) <= MaxTracked {
		return
	}
	sort.SliceStable(s.dirs, func(i, j int) bool {
		return rankBefore(s.dirs[i], s.dirs[j])
	})
	s.dirs = s.dirs[:MaxTracked]
}

// rankBefore reports whether a should be kept before b when trimming the
// collection: favorites first, then more visits, then more recent.
func rankBefore(a, b TrackedDirectory) bool {
	if a.Favorite != b.Favorite {
		return a.Favorite
	}
	if a.VisitCount != b.VisitCount {
		return a.VisitCount > b.VisitCount
	}
	return a.LastVisitedUtc.After(b.LastVisitedUtc)
}

func sortNewestFirst(dirs []TrackedDirectory) {
	sort.SliceStable(dirs, func(i, j int) bool {
		return dirs[i].LastVisitedUtc.After(dirs[j].LastVisitedUtc)
	})
}

func limit(dirs []TrackedDirectory, n int) []TrackedDirectory {
	if len(dirs) <= n {
		return dirs
	}
	return dirs[:n]
}

func nonNil(dirs []TrackedDirectory) []TrackedDirectory {
	if dirs == nil {
		return []TrackedDirectory{}
	}
	return dirs
}

func indexByKey(dirs []TrackedDirectory) map[string]TrackedDirectory {
	m := make(map[string]TrackedDirectory, len(dirs))
	for _, d := range dirs {
		m[pathKey(d.Path)] = d
	}
	return m
}

// readFile reads and parses the history file. A missing or empty file, or an
// empty path, yields no entries.
func readFile(path string) ([]TrackedDirectory, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return nil, nil
	}
	var fd fileData
	if err := json.Unmarshal(data, &fd); err != nil {
		return nil, fmt.Errorf("%w: %s: %v", ErrCorrupt, path, err)
	}
	return fd.Directories, nil
}

// writeAtomic writes data to a temporary file next to path and renames it over
// path, so a crash or a concurrent reader never observes a partial file.
func writeAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}

	// On Windows the rename can fail briefly while another process has the
	// target open; retry a few times before giving up.
	for attempt := 0; ; attempt++ {
		err = os.Rename(tmpName, path)
		if err == nil || attempt >= 4 {
			break
		}
		time.Sleep(time.Duration(attempt+1) * 20 * time.Millisecond)
	}
	if err != nil {
		cleanup()
		return err
	}
	return nil
}

// pathKey normalizes a path for comparison. Windows paths are compared
// case-insensitively because the filesystem is.
func pathKey(p string) string {
	clean := filepath.Clean(p)
	if filepath.Separator == '\\' {
		return strings.ToLower(clean)
	}
	return clean
}
