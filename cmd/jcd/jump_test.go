package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"jcd-go/internal/cli"
	"jcd-go/internal/config"
	"jcd-go/internal/history"
	"jcd-go/internal/platform"
	"jcd-go/internal/version"
)

// isolateUserConfig points the per-user config directory at a temporary one
// on every platform, so tests never read or write the real history.
func isolateUserConfig(t *testing.T) {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("APPDATA", tmp)         // Windows
	t.Setenv("XDG_CONFIG_HOME", tmp) // Linux
	t.Setenv("HOME", tmp)            // macOS: ~/Library/Application Support
	t.Setenv("JCD_CONFIG", "")
}

// jumpFixture creates real directories, seeds the tracked history with them,
// and changes into a neutral working directory.
type jumpFixture struct {
	root string
	dirs map[string]string
}

func newJumpFixture(t *testing.T, seed func(f *jumpFixture) []history.TrackedDirectory) *jumpFixture {
	t.Helper()
	isolateUserConfig(t)
	root := platform.CanonicalPath(t.TempDir())
	f := &jumpFixture{root: root, dirs: map[string]string{}}
	for _, rel := range []string{"work/jcd", "old/jcd", "src/jcd-go", "doccompose/backend", "cwd"} {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		f.dirs[rel] = p
	}
	store := history.New(config.HistoryPath())
	store.Replace(seed(f))
	if err := store.Save(); err != nil {
		t.Fatalf("seed history: %v", err)
	}
	t.Chdir(f.dirs["cwd"])
	return f
}

var recent = time.Now().UTC().Add(-time.Minute)

func tracked(path string, visits int, fav bool) history.TrackedDirectory {
	return history.TrackedDirectory{Path: path, VisitCount: visits, LastVisitedUtc: recent, Favorite: fav}
}

func defaultSeed(f *jumpFixture) []history.TrackedDirectory {
	return []history.TrackedDirectory{
		tracked(f.dirs["work/jcd"], 10, false),
		tracked(f.dirs["old/jcd"], 1, false),
		tracked(f.dirs["src/jcd-go"], 50, false),
		tracked(f.dirs["doccompose/backend"], 2, false),
	}
}

func visitsOf(t *testing.T, path string) int {
	t.Helper()
	store := history.New(config.HistoryPath())
	if err := store.Load(); err != nil {
		t.Fatal(err)
	}
	for _, d := range store.All() {
		if history.SamePath(d.Path, path) {
			return d.VisitCount
		}
	}
	return 0
}

func TestJumpToBestMatch(t *testing.T) {
	f := newJumpFixture(t, defaultSeed)

	stdout, stderr, code := captureRun(t, []string{"jcd"})
	if code != cli.ExitOK {
		t.Fatalf("exit code = %d, want 0; stderr: %s", code, stderr)
	}
	want := version.Name + " v" + version.Version + "\n" + f.dirs["work/jcd"] + "\n"
	if stdout != want {
		t.Errorf("stdout = %q, want %q (exact leaf, most used)", stdout, want)
	}
	if got := visitsOf(t, f.dirs["work/jcd"]); got != 11 {
		t.Errorf("visits after jump = %d, want 11", got)
	}
}

func TestJumpPartialAndSeveralTerms(t *testing.T) {
	f := newJumpFixture(t, defaultSeed)

	stdout, _, code := captureRun(t, []string{"doc", "BACK"})
	if code != cli.ExitOK || !strings.HasSuffix(stdout, f.dirs["doccompose/backend"]+"\n") {
		t.Errorf("jcd doc BACK: code=%d stdout=%q, want the backend directory", code, stdout)
	}
}

func TestJumpNoMatch(t *testing.T) {
	newJumpFixture(t, defaultSeed)

	stdout, stderr, code := captureRun(t, []string{"nothing-like-this"})
	if code != cli.ExitNoMatch {
		t.Errorf("exit code = %d, want %d", code, cli.ExitNoMatch)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want nothing", stdout)
	}
	if !strings.Contains(stderr, "is not a directory here, and no tracked directory matches it") {
		t.Errorf("stderr = %q, want a message covering both readings", stderr)
	}
}

func TestJumpSeveralTermsWithoutMatch(t *testing.T) {
	newJumpFixture(t, defaultSeed)
	if _, _, code := captureRun(t, []string{"zz", "yy"}); code != cli.ExitNoMatch {
		t.Errorf("exit code = %d, want %d", code, cli.ExitNoMatch)
	}
}

func TestJumpSkipsCurrentAndMissingDirectories(t *testing.T) {
	f := newJumpFixture(t, func(f *jumpFixture) []history.TrackedDirectory {
		gone := filepath.Join(f.root, "gone", "jcd")
		return []history.TrackedDirectory{
			tracked(gone, 99, true),
			tracked(f.dirs["work/jcd"], 50, false),
			tracked(f.dirs["old/jcd"], 1, false),
		}
	})
	t.Chdir(f.dirs["work/jcd"])

	stdout, stderr, code := captureRun(t, []string{"jcd"})
	if code != cli.ExitOK || !strings.HasSuffix(stdout, f.dirs["old/jcd"]+"\n") {
		t.Errorf("code=%d stdout=%q stderr=%q, want old/jcd (gone favorite and cwd skipped)", code, stdout, stderr)
	}
}

func TestJumpOnlyCurrentMatches(t *testing.T) {
	f := newJumpFixture(t, func(f *jumpFixture) []history.TrackedDirectory {
		return []history.TrackedDirectory{tracked(f.dirs["doccompose/backend"], 3, false)}
	})
	t.Chdir(f.dirs["doccompose/backend"])

	_, stderr, code := captureRun(t, []string{"backend"})
	if code != cli.ExitNoMatch {
		t.Errorf("exit code = %d, want %d", code, cli.ExitNoMatch)
	}
	if !strings.Contains(stderr, "no reachable tracked directory") {
		t.Errorf("stderr = %q, want the unreachable-only message", stderr)
	}
}

func TestJumpExistingDirectoryTakesPrecedence(t *testing.T) {
	f := newJumpFixture(t, defaultSeed)
	local := filepath.Join(f.dirs["cwd"], "jcd")
	if err := os.Mkdir(local, 0o755); err != nil {
		t.Fatal(err)
	}

	dir, jumping, err := resolveTarget(mustParse(t, "jcd"), f.dirs["cwd"])
	if err != nil || jumping || dir != local {
		t.Errorf("resolveTarget(jcd) = (%q, %v, %v), want the local directory", dir, jumping, err)
	}

	// -j forces the jump.
	stdout, _, code := captureRun(t, []string{"-j", "jcd"})
	if code != cli.ExitOK || !strings.HasSuffix(stdout, f.dirs["work/jcd"]+"\n") {
		t.Errorf("jcd -j jcd: code=%d stdout=%q, want the tracked directory", code, stdout)
	}
}

func TestJumpPathLikeArgumentIsNotAJump(t *testing.T) {
	f := newJumpFixture(t, defaultSeed)
	for _, arg := range []string{filepath.Join("missing", "jcd"), filepath.Join(f.root, "nope")} {
		_, stderr, code := captureRun(t, []string{arg})
		if code != cli.ExitUsage || !strings.Contains(stderr, "not a valid directory") {
			t.Errorf("jcd %s: code=%d stderr=%q, want a directory error", arg, code, stderr)
		}
	}
}

func TestResolveTarget(t *testing.T) {
	cwd := platform.CanonicalPath(t.TempDir())

	if dir, jumping, err := resolveTarget(mustParse(t), cwd); err != nil || jumping || dir != cwd {
		t.Errorf("no args = (%q, %v, %v), want cwd", dir, jumping, err)
	}
	if _, jumping, err := resolveTarget(mustParse(t, "proj"), cwd); err != nil || !jumping {
		t.Errorf("missing plain name = (%v, %v), want a jump", jumping, err)
	}
	if _, jumping, err := resolveTarget(mustParse(t, "a", "b"), cwd); err != nil || !jumping {
		t.Errorf("two terms = (%v, %v), want a jump", jumping, err)
	}
	if _, _, err := resolveTarget(mustParse(t, "."), cwd); err != nil {
		t.Errorf("'.' = %v, want cwd", err)
	}
}

func TestJumpList(t *testing.T) {
	f := newJumpFixture(t, func(f *jumpFixture) []history.TrackedDirectory {
		s := defaultSeed(f)
		s[1].Favorite = true // old/jcd
		return s
	})

	stdout, stderr, code := captureRun(t, []string{"--list", "jcd"})
	if code != cli.ExitOK {
		t.Fatalf("exit code = %d; stderr: %s", code, stderr)
	}
	lines := strings.Split(strings.TrimRight(stdout, "\n"), "\n")
	if lines[0] != cli.ModeInfo {
		t.Fatalf("first line = %q, want the %q marker", lines[0], cli.ModeInfo)
	}
	if len(lines) != 4 {
		t.Fatalf("lines = %q, want marker + 3 matches", lines)
	}
	if !strings.HasPrefix(lines[1], "★ "+f.dirs["old/jcd"]) {
		t.Errorf("first match = %q, want the favorite old/jcd", lines[1])
	}
	if !strings.Contains(lines[2], f.dirs["work/jcd"]) || !strings.Contains(lines[3], f.dirs["src/jcd-go"]) {
		t.Errorf("ranking = %q", lines[1:])
	}
	if visitsOf(t, f.dirs["old/jcd"]) != 1 {
		t.Error("--list recorded a visit")
	}
}

func TestJumpListNoMatch(t *testing.T) {
	newJumpFixture(t, defaultSeed)
	stdout, _, code := captureRun(t, []string{"--list", "zzz"})
	if code != cli.ExitNoMatch || stdout != "" {
		t.Errorf("code=%d stdout=%q, want exit 4 and no output", code, stdout)
	}
}

func mustParse(t *testing.T, args ...string) cli.Options {
	t.Helper()
	opts, err := cli.ParseArgs(args)
	if err != nil {
		t.Fatal(err)
	}
	return opts
}
