package history

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadCorruptFileReportsErrCorrupt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tracked.json")
	if err := os.WriteFile(path, []byte(`{"directories": [`), 0o644); err != nil {
		t.Fatal(err)
	}

	err := New(path).Load()
	if !errors.Is(err, ErrCorrupt) {
		t.Fatalf("Load() = %v, want ErrCorrupt", err)
	}
}

func TestLoadOrRecoverKeepsCorruptFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tracked.json")
	corrupt := []byte(`{"directories": [ {"path": "C:\\keep-me"`)
	if err := os.WriteFile(path, corrupt, 0o644); err != nil {
		t.Fatal(err)
	}

	s := New(path)
	notice := s.LoadOrRecover()
	if notice == "" {
		t.Fatal("LoadOrRecover() returned no notice for a corrupt file")
	}
	if s.ReadOnly() {
		t.Error("store is read-only after a successful recovery")
	}

	matches, _ := filepath.Glob(filepath.Join(dir, "tracked.json.corrupt-*"))
	if len(matches) != 1 {
		t.Fatalf("backups = %v, want exactly one", matches)
	}
	if !strings.Contains(notice, matches[0]) {
		t.Errorf("notice %q does not name the backup %q", notice, matches[0])
	}
	data, err := os.ReadFile(matches[0])
	if err != nil || string(data) != string(corrupt) {
		t.Errorf("backup contents = %q (%v), want the original bytes", data, err)
	}

	// Saving after recovery writes a fresh, valid file and leaves the backup.
	s.Record(`C:\new`)
	if err := s.Save(); err != nil {
		t.Fatalf("Save after recovery: %v", err)
	}
	if err := New(path).Load(); err != nil {
		t.Errorf("Load after recovery: %v", err)
	}
	if _, err := os.Stat(matches[0]); err != nil {
		t.Errorf("backup disappeared: %v", err)
	}
}

func TestLoadOrRecoverUnreadableFileIsReadOnly(t *testing.T) {
	// A directory at the history path cannot be read as a file; that is not
	// corruption, so the store must not touch it.
	path := filepath.Join(t.TempDir(), "tracked.json")
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}

	s := New(path)
	if notice := s.LoadOrRecover(); notice == "" {
		t.Fatal("LoadOrRecover() returned no notice for an unreadable file")
	}
	if !s.ReadOnly() {
		t.Fatal("store is not read-only after an unreadable load")
	}
	s.Record(`C:\x`)
	if err := s.Save(); !errors.Is(err, ErrReadOnly) {
		t.Errorf("Save() = %v, want ErrReadOnly", err)
	}
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		t.Errorf("history path was modified: %v", err)
	}
}

func TestLoadOrRecoverNormalFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tracked.json")
	s := New(path)
	s.Record("/a")
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	loaded := New(path)
	if notice := loaded.LoadOrRecover(); notice != "" {
		t.Errorf("notice = %q, want none", notice)
	}
	if loaded.Len() != 1 {
		t.Errorf("Len() = %d, want 1", loaded.Len())
	}
}

func TestSaveRefusesToOverwriteFileCorruptedSinceLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tracked.json")
	s := New(path)
	if err := s.Load(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("not json"), 0o644); err != nil {
		t.Fatal(err)
	}

	s.Record("/a")
	if err := s.Save(); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("Save() = %v, want ErrCorrupt", err)
	}
	data, _ := os.ReadFile(path)
	if string(data) != "not json" {
		t.Errorf("file was overwritten: %q", data)
	}
}

func TestSaveIsAtomicAndLeavesNoTempFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tracked.json")
	s := New(path)
	for i := 0; i < 5; i++ {
		s.Record(filepath.Join(dir, "d", string(rune('a'+i))))
		if err := s.Save(); err != nil {
			t.Fatalf("Save %d: %v", i, err)
		}
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != "tracked.json" {
			t.Errorf("unexpected leftover file %q", e.Name())
		}
	}
}

// TestSaveMergesConcurrentInstances simulates two JCD instances that load the
// same file, make different changes, and save one after the other.
func TestSaveMergesConcurrentInstances(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tracked.json")
	seed := New(path)
	seed.Record("/shared")
	seed.Record("/fav-me")
	if err := seed.Save(); err != nil {
		t.Fatal(err)
	}

	a := New(path)
	b := New(path)
	if err := a.Load(); err != nil {
		t.Fatal(err)
	}
	if err := b.Load(); err != nil {
		t.Fatal(err)
	}

	a.ToggleFavorite("/fav-me")
	a.Record("/shared")
	a.Record("/only-a")
	if err := a.Save(); err != nil {
		t.Fatal(err)
	}

	b.Record("/shared")
	b.Record("/only-b")
	if err := b.Save(); err != nil {
		t.Fatal(err)
	}

	final := New(path)
	if err := final.Load(); err != nil {
		t.Fatal(err)
	}
	got := byPath(final.dirs)

	if got["/shared"].VisitCount != 3 {
		t.Errorf("/shared visits = %d, want 3 (1 seed + 1 per instance)", got["/shared"].VisitCount)
	}
	if !got["/fav-me"].Favorite {
		t.Error("favorite set by instance A was lost when instance B saved")
	}
	if _, ok := got["/only-a"]; !ok {
		t.Error("entry added by instance A was lost")
	}
	if _, ok := got["/only-b"]; !ok {
		t.Error("entry added by instance B was lost")
	}
}

func TestSaveMergeRespectsFavoriteClearedElsewhere(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tracked.json")
	seed := New(path)
	seed.Record("/x")
	seed.ToggleFavorite("/x")
	if err := seed.Save(); err != nil {
		t.Fatal(err)
	}

	a, b := New(path), New(path)
	_ = a.Load()
	_ = b.Load()

	a.ToggleFavorite("/x") // clear
	if err := a.Save(); err != nil {
		t.Fatal(err)
	}
	b.Record("/y") // does not touch /x's favorite flag
	if err := b.Save(); err != nil {
		t.Fatal(err)
	}

	final := New(path)
	_ = final.Load()
	if byPath(final.dirs)["/x"].Favorite {
		t.Error("favorite cleared by A was restored by B's unrelated save")
	}
}

func TestSaveMergeKeepsRemovalByOtherInstance(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tracked.json")
	seed := New(path)
	seed.Record("/gone")
	seed.Record("/stay")
	if err := seed.Save(); err != nil {
		t.Fatal(err)
	}

	a, b := New(path), New(path)
	_ = a.Load()
	_ = b.Load()

	a.PruneGone(func(p string) PathState {
		if p == "/gone" {
			return PathGone
		}
		return PathPresent
	}, 0)
	if err := a.Save(); err != nil {
		t.Fatal(err)
	}
	b.Record("/stay")
	if err := b.Save(); err != nil {
		t.Fatal(err)
	}

	final := New(path)
	_ = final.Load()
	got := byPath(final.dirs)
	if _, ok := got["/gone"]; ok {
		t.Error("entry pruned by A was resurrected by B")
	}
	if got["/stay"].VisitCount != 2 {
		t.Errorf("/stay visits = %d, want 2", got["/stay"].VisitCount)
	}
}

func TestPruneGoneKeepsFavoritesAndUnknown(t *testing.T) {
	s := New("")
	s.Record("/present")
	s.Record("/gone")
	s.Record("/offline")
	s.Record("/fav-gone")
	s.ToggleFavorite("/fav-gone")

	states := map[string]PathState{
		"/present":  PathPresent,
		"/gone":     PathGone,
		"/offline":  PathUnknown,
		"/fav-gone": PathGone,
	}
	s.PruneGone(func(p string) PathState { return states[p] }, 0)

	got := byPath(s.dirs)
	if _, ok := got["/gone"]; ok {
		t.Error("/gone was kept, want it removed")
	}
	for _, p := range []string{"/present", "/offline", "/fav-gone"} {
		if _, ok := got[p]; !ok {
			t.Errorf("%s was removed, want it kept", p)
		}
	}
}

func TestPruneGoneTimeoutKeepsSlowPaths(t *testing.T) {
	s := New("")
	s.Record("/fast-gone")
	s.Record("/slow")

	release := make(chan struct{})
	defer close(release)
	s.PruneGone(func(p string) PathState {
		if p == "/slow" {
			<-release // never answers before the timeout
			return PathGone
		}
		return PathGone
	}, 50*time.Millisecond)

	got := byPath(s.dirs)
	if _, ok := got["/fast-gone"]; ok {
		t.Error("/fast-gone was kept, want it removed")
	}
	if _, ok := got["/slow"]; !ok {
		t.Error("/slow was removed although its probe timed out")
	}
}

type fakeInfo struct {
	fs.FileInfo
	dir bool
}

func (f fakeInfo) IsDir() bool { return f.dir }

func TestStatProbe(t *testing.T) {
	root := string(filepath.Separator)
	if v := filepath.VolumeName(os.TempDir()); v != "" {
		root = v + string(filepath.Separator)
	}
	target := filepath.Join(root, "some", "dir")

	tests := []struct {
		name string
		stat func(string) (os.FileInfo, error)
		want PathState
	}{
		{"present", func(string) (os.FileInfo, error) { return fakeInfo{dir: true}, nil }, PathPresent},
		{"replaced by a file", func(string) (os.FileInfo, error) { return fakeInfo{dir: false}, nil }, PathGone},
		{"missing on a reachable volume", func(p string) (os.FileInfo, error) {
			if p == root {
				return fakeInfo{dir: true}, nil
			}
			return nil, fs.ErrNotExist
		}, PathGone},
		{"volume unreachable", func(string) (os.FileInfo, error) { return nil, fs.ErrNotExist }, PathUnknown},
		{"other error", func(string) (os.FileInfo, error) { return nil, fs.ErrPermission }, PathUnknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := statProbe(target, tt.stat); got != tt.want {
				t.Errorf("statProbe = %v, want %v", got, tt.want)
			}
		})
	}

	if got := statProbe("relative", func(string) (os.FileInfo, error) { return nil, fs.ErrNotExist }); got != PathUnknown {
		t.Errorf("relative path = %v, want unknown", got)
	}
}

func TestStatProbeRealFilesystem(t *testing.T) {
	dir := t.TempDir()
	if got := StatProbe(dir); got != PathPresent {
		t.Errorf("existing dir = %v, want present", got)
	}
	if got := StatProbe(filepath.Join(dir, "missing")); got != PathGone {
		t.Errorf("missing dir = %v, want gone", got)
	}
}

func TestProbeAll(t *testing.T) {
	states := ProbeAll([]string{"/a", "/b"}, func(p string) PathState {
		if p == "/a" {
			return PathPresent
		}
		return PathGone
	}, time.Second)
	if states["/a"] != PathPresent || states["/b"] != PathGone {
		t.Errorf("ProbeAll = %v", states)
	}
	if got := ProbeAll(nil, StatProbe, time.Second); len(got) != 0 {
		t.Errorf("ProbeAll(nil) = %v, want empty", got)
	}
}

func byPath(dirs []TrackedDirectory) map[string]TrackedDirectory {
	m := make(map[string]TrackedDirectory, len(dirs))
	for _, d := range dirs {
		m[d.Path] = d
	}
	return m
}

func TestSetFavoriteAddsUntrackedDirectory(t *testing.T) {
	s := New("")
	s.SetFavorite("/new", true)
	if s.Len() != 1 || !s.IsFavorite("/new") {
		t.Fatalf("after SetFavorite: %+v", s.dirs)
	}
	if s.dirs[0].VisitCount != 0 || s.dirs[0].LastVisitedUtc.IsZero() {
		t.Errorf("new favorite = %+v, want no visits and a timestamp", s.dirs[0])
	}

	s.SetFavorite("/new", false)
	if s.IsFavorite("/new") || s.Len() != 1 {
		t.Errorf("unfavorite should keep the entry and clear the flag: %+v", s.dirs)
	}

	s.SetFavorite("/untracked", false)
	if s.Len() != 1 {
		t.Error("unfavoriting an untracked path added it")
	}
}

func TestRemove(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tracked.json")
	s := New(path)
	s.Record("/a")
	s.Record("/b")
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	if !s.Remove("/a") {
		t.Fatal("Remove(/a) = false")
	}
	if s.Remove("/missing") {
		t.Error("Remove(/missing) = true")
	}
	if err := s.Save(); err != nil {
		t.Fatal(err)
	}

	final := New(path)
	_ = final.Load()
	got := byPath(final.dirs)
	if _, ok := got["/a"]; ok {
		t.Error("removed entry is back after saving")
	}
	if _, ok := got["/b"]; !ok {
		t.Error("unrelated entry was lost")
	}
}
