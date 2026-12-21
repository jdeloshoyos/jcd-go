//go:build windows

package platform

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"jcd-go/internal/fsentry"
)

// TestScanDirJunctionIsNavigableDirectory covers NTFS junctions, which Go
// reports as irregular files rather than symlinks. Creating one needs no
// special privileges.
func TestScanDirJunctionIsNavigableDirectory(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	junction := filepath.Join(dir, "junction")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", junction, target).CombinedOutput(); err != nil {
		t.Skipf("cannot create a junction: %v\n%s", err, out)
	}

	listing, err := fsentry.ScanDir(dir, Attrs, fsentry.SortNameAsc)
	if err != nil {
		t.Fatalf("ScanDir: %v", err)
	}

	var entry *fsentry.Entry
	for i := range listing.Entries {
		if listing.Entries[i].Name == "junction" {
			entry = &listing.Entries[i]
		}
	}
	if entry == nil {
		t.Fatal("junction is missing from the listing")
	}
	if entry.Kind != fsentry.KindDir {
		t.Errorf("junction kind = %v, want dir", entry.Kind)
	}
	if !entry.Attrs.Directory || !entry.Attrs.Symlink {
		t.Errorf("junction attrs = %+v, want Directory and Symlink (reparse point)", entry.Attrs)
	}
	if listing.NumDirs != 2 {
		t.Errorf("NumDirs = %d, want 2", listing.NumDirs)
	}
	if mask := entry.Attrs.Mask(); mask[0] != 'd' || mask[1] != 'l' {
		t.Errorf("mask = %q, want it to start with \"dl\"", mask)
	}
}
