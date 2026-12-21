package fsentry

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func mustWrite(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func mustMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
}

func findEntry(entries []Entry, name string) *Entry {
	for i := range entries {
		if entries[i].Name == name {
			return &entries[i]
		}
	}
	return nil
}

func TestScanDirEmpty(t *testing.T) {
	dir := t.TempDir()

	listing, err := ScanDir(dir, nil, SortNameAsc)
	if err != nil {
		t.Fatalf("ScanDir: %v", err)
	}
	if len(listing.Entries) != 0 {
		t.Errorf("len(Entries) = %d, want 0", len(listing.Entries))
	}
	if listing.NumDirs != 0 {
		t.Errorf("NumDirs = %d, want 0", listing.NumDirs)
	}
	if listing.NumFiles() != 0 {
		t.Errorf("NumFiles() = %d, want 0", listing.NumFiles())
	}
	if listing.TotalBytes != 0 {
		t.Errorf("TotalBytes = %d, want 0", listing.TotalBytes)
	}
	if listing.Dir != dir {
		t.Errorf("Dir = %q, want %q", listing.Dir, dir)
	}
	if listing.SortMode != SortNameAsc {
		t.Errorf("SortMode = %v, want %v", listing.SortMode, SortNameAsc)
	}
}

func TestScanDirCountsAndSort(t *testing.T) {
	dir := t.TempDir()
	mustMkdir(t, filepath.Join(dir, "sub"))
	mustWrite(t, filepath.Join(dir, "a.txt"), []byte("hello"))  // 5 bytes
	mustWrite(t, filepath.Join(dir, "B.txt"), []byte("world!")) // 6 bytes
	mustWrite(t, filepath.Join(dir, ".hidden"), []byte("x"))    // 1 byte

	listing, err := ScanDir(dir, nil, SortNameAsc)
	if err != nil {
		t.Fatalf("ScanDir: %v", err)
	}

	want := []string{"sub", ".hidden", "a.txt", "B.txt"}
	if got := names(listing.Entries); !slices.Equal(got, want) {
		t.Errorf("entry order = %v, want %v", got, want)
	}
	if listing.NumDirs != 1 {
		t.Errorf("NumDirs = %d, want 1", listing.NumDirs)
	}
	if listing.NumFiles() != 3 {
		t.Errorf("NumFiles() = %d, want 3", listing.NumFiles())
	}
	if listing.TotalBytes != 12 {
		t.Errorf("TotalBytes = %d, want 12 (regular files only)", listing.TotalBytes)
	}
}

func TestScanDirKinds(t *testing.T) {
	dir := t.TempDir()
	mustMkdir(t, filepath.Join(dir, "sub"))
	mustWrite(t, filepath.Join(dir, "file.txt"), []byte("data"))

	listing, err := ScanDir(dir, nil, SortNameAsc)
	if err != nil {
		t.Fatalf("ScanDir: %v", err)
	}

	sub := findEntry(listing.Entries, "sub")
	if sub == nil {
		t.Fatal("missing sub directory")
	}
	if sub.Kind != KindDir || !sub.Attrs.Directory {
		t.Errorf("sub kind = %v, Directory = %v; want dir/true", sub.Kind, sub.Attrs.Directory)
	}

	file := findEntry(listing.Entries, "file.txt")
	if file == nil {
		t.Fatal("missing file.txt")
	}
	if file.Kind != KindFile {
		t.Errorf("file kind = %v, want file", file.Kind)
	}
	if file.Size != 4 {
		t.Errorf("file size = %d, want 4", file.Size)
	}
}

func TestScanDirInjectedAttributes(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, ".secret"), []byte("x"))
	mustWrite(t, filepath.Join(dir, "public.txt"), []byte("y"))

	fake := func(_ string, info os.FileInfo) Attributes {
		return Attributes{Hidden: strings.HasPrefix(info.Name(), ".")}
	}

	listing, err := ScanDir(dir, fake, SortNameAsc)
	if err != nil {
		t.Fatalf("ScanDir: %v", err)
	}

	secret := findEntry(listing.Entries, ".secret")
	if secret == nil {
		t.Fatal("missing .secret")
	}
	if !secret.Attrs.Hidden {
		t.Errorf(".secret Hidden = false, want true")
	}
	if got, want := secret.Attrs.Mask(), "---h-----"; got != want {
		t.Errorf(".secret mask = %q, want %q", got, want)
	}

	public := findEntry(listing.Entries, "public.txt")
	if public == nil {
		t.Fatal("missing public.txt")
	}
	if public.Attrs.Hidden {
		t.Errorf("public.txt Hidden = true, want false")
	}
}

func TestScanDirSortModeApplied(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "b.txt"), []byte("22")) // size 2
	mustWrite(t, filepath.Join(dir, "a.txt"), []byte("1"))  // size 1

	listing, err := ScanDir(dir, nil, SortSizeDesc)
	if err != nil {
		t.Fatalf("ScanDir: %v", err)
	}
	want := []string{"b.txt", "a.txt"}
	if got := names(listing.Entries); !slices.Equal(got, want) {
		t.Errorf("entry order = %v, want %v", got, want)
	}
	if listing.SortMode != SortSizeDesc {
		t.Errorf("SortMode = %v, want %v", listing.SortMode, SortSizeDesc)
	}
}

func TestScanDirSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.txt")
	mustWrite(t, target, []byte("x"))

	link := filepath.Join(dir, "link.txt")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks not supported on this platform: %v", err)
	}

	listing, err := ScanDir(dir, nil, SortNameAsc)
	if err != nil {
		t.Fatalf("ScanDir: %v", err)
	}

	entry := findEntry(listing.Entries, "link.txt")
	if entry == nil {
		t.Fatal("missing link.txt")
	}
	if entry.Kind != KindSymlink {
		t.Errorf("link kind = %v, want symlink", entry.Kind)
	}
	if !entry.Attrs.Symlink {
		t.Errorf("link Symlink = false, want true")
	}
}

func TestScanDirMissing(t *testing.T) {
	dir := t.TempDir()
	_, err := ScanDir(filepath.Join(dir, "does-not-exist"), nil, SortNameAsc)
	if err == nil {
		t.Fatal("ScanDir on a missing directory returned nil error")
	}
}

func TestScanDirHiddenAndSystemEntriesListed(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, ".gitignore"), []byte("x"))
	mustWrite(t, filepath.Join(dir, "visible.txt"), []byte("y"))

	listing, err := ScanDir(dir, nil, SortNameAsc)
	if err != nil {
		t.Fatalf("ScanDir: %v", err)
	}
	if findEntry(listing.Entries, ".gitignore") == nil {
		t.Error("hidden dotfile was not listed")
	}
	if findEntry(listing.Entries, "visible.txt") == nil {
		t.Error("visible file was not listed")
	}
}

func TestScanDirUnicodeName(t *testing.T) {
	dir := t.TempDir()
	name := "café-Δ-日本.txt"
	mustWrite(t, filepath.Join(dir, name), []byte("hello"))

	listing, err := ScanDir(dir, nil, SortNameAsc)
	if err != nil {
		t.Fatalf("ScanDir: %v", err)
	}

	entry := findEntry(listing.Entries, name)
	if entry == nil {
		t.Fatalf("unicode entry %q was not listed", name)
	}
	if entry.Size != 5 {
		t.Errorf("size = %d, want 5", entry.Size)
	}
}

func TestScanDirStarName(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("'*' is not a valid filename character on Windows")
	}

	dir := t.TempDir()
	name := "star*name.txt"
	mustWrite(t, filepath.Join(dir, name), []byte("x"))

	listing, err := ScanDir(dir, nil, SortNameAsc)
	if err != nil {
		t.Fatalf("ScanDir: %v", err)
	}
	if findEntry(listing.Entries, name) == nil {
		t.Errorf("entry %q was not listed", name)
	}
}

func TestScanDirSpecialCharacters(t *testing.T) {
	dir := t.TempDir()
	name := "amp & (paren) 'quote';,=.txt"
	mustWrite(t, filepath.Join(dir, name), []byte("x"))

	listing, err := ScanDir(dir, nil, SortNameAsc)
	if err != nil {
		t.Fatalf("ScanDir: %v", err)
	}
	if findEntry(listing.Entries, name) == nil {
		t.Errorf("entry %q was not listed", name)
	}
}

func TestScanDirSymlinkToDirectoryIsDirectory(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real")
	mustMkdir(t, target)
	mustWrite(t, filepath.Join(target, "inside.txt"), []byte("x"))
	mustWrite(t, filepath.Join(dir, "afile.txt"), []byte("12345"))

	link := filepath.Join(dir, "zlink")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks not supported on this platform: %v", err)
	}

	listing, err := ScanDir(dir, nil, SortNameAsc)
	if err != nil {
		t.Fatalf("ScanDir: %v", err)
	}

	entry := findEntry(listing.Entries, "zlink")
	if entry == nil {
		t.Fatal("missing zlink")
	}
	if entry.Kind != KindDir || !entry.IsDirLike() {
		t.Errorf("link kind = %v, want dir", entry.Kind)
	}
	if !entry.Attrs.Directory || !entry.Attrs.Symlink {
		t.Errorf("link attrs = %+v, want Directory and Symlink", entry.Attrs)
	}
	if listing.NumDirs != 2 {
		t.Errorf("NumDirs = %d, want 2 (real + link)", listing.NumDirs)
	}
	if listing.TotalBytes != 5 {
		t.Errorf("TotalBytes = %d, want 5 (the link is not a file)", listing.TotalBytes)
	}

	// Directories (including the link) sort before files.
	names := make([]string, len(listing.Entries))
	for i, e := range listing.Entries {
		names[i] = e.Name
	}
	if want := []string{"real", "zlink", "afile.txt"}; !slices.Equal(names, want) {
		t.Errorf("order = %v, want %v", names, want)
	}
}

func TestScanDirBrokenSymlinkKeepsKind(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "dangling")
	if err := os.Symlink(filepath.Join(dir, "missing-target"), link); err != nil {
		t.Skipf("symlinks not supported on this platform: %v", err)
	}

	listing, err := ScanDir(dir, nil, SortNameAsc)
	if err != nil {
		t.Fatalf("ScanDir: %v", err)
	}
	entry := findEntry(listing.Entries, "dangling")
	if entry == nil {
		t.Fatal("missing dangling link")
	}
	if entry.Kind != KindSymlink || !entry.Attrs.Symlink {
		t.Errorf("broken link = %v %+v, want a symlink entry", entry.Kind, entry.Attrs)
	}
}

func TestScanDirContextStopsWhenCanceled(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a", "b", "c"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	seen := 0
	attr := func(string, os.FileInfo) Attributes {
		seen++
		cancel()
		return Attributes{}
	}
	if l, err := ScanDirContext(ctx, dir, attr, SortNameAsc); l != nil || !errors.Is(err, context.Canceled) {
		t.Errorf("result = (%v, %v), want context.Canceled", l, err)
	}
	if seen != 1 {
		t.Errorf("read %d entries after cancellation, want it to stop", seen-1)
	}
}
