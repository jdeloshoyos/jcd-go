package jump

import (
	"testing"
	"time"

	"jcd-go/internal/history"
)

var now = time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)

func dir(path string, visits int, ago time.Duration, fav bool) history.TrackedDirectory {
	return history.TrackedDirectory{Path: path, VisitCount: visits, LastVisitedUtc: now.Add(-ago), Favorite: fav}
}

func paths(ms []Match) []string {
	out := make([]string, len(ms))
	for i, m := range ms {
		out[i] = m.Path
	}
	return out
}

func TestTerms(t *testing.T) {
	got := Terms([]string{"Proj", " Back  END ", "", "Imágenes"})
	want := []string{"proj", "back", "end", "imagenes"}
	if len(got) != len(want) {
		t.Fatalf("Terms = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("Terms[%d] = %q, want %q", i, got[i], want[i])
		}
	}
	if Terms(nil) != nil || Terms([]string{"  "}) != nil {
		t.Error("empty input should yield no terms")
	}
}

func TestMatchRules(t *testing.T) {
	tests := []struct {
		path  string
		terms []string
		ok    bool
		fit   LeafFit
	}{
		// The last term must be in the leaf.
		{`C:\users\jaime\doccompose\backend`, []string{"back"}, true, LeafPrefix},
		{`C:\projects\deep\other`, []string{"projects"}, false, 0},
		// Fit levels.
		{`C:\src\jcd`, []string{"jcd"}, true, LeafExact},
		{`C:\src\jcd-go`, []string{"jcd"}, true, LeafPrefix},
		{`C:\src\my-jcd`, []string{"jcd"}, true, LeafContains},
		// Several terms: in order, the last one in the leaf.
		{`C:\work\doccompose\backend`, []string{"doc", "back"}, true, LeafPrefix},
		{`C:\work\doccompose\backend`, []string{"back", "doc"}, false, 0},
		{`C:\work\foobar`, []string{"foo", "bar"}, true, LeafContains},
		// Earlier terms consume the path, so the last must come after them.
		{`C:\work\bar`, []string{"bar", "bar"}, false, 0},
		// Case and accents are ignored.
		{`C:\Users\Jaime\Imágenes`, []string{"imagen"}, true, LeafPrefix},
		{`/home/jaime/Projects/JCD`, []string{"proj", "jcd"}, true, LeafExact},
		// Trailing separators do not hide the leaf.
		{`C:\src\jcd\`, []string{"jcd"}, true, LeafExact},
		// A bare root has no leaf to match.
		{`C:\`, []string{"c"}, false, 0},
	}
	for _, tt := range tests {
		fit, ok := match(tt.path, Terms(tt.terms))
		if ok != tt.ok || fit != tt.fit {
			t.Errorf("match(%q, %v) = (%v, %v), want (%v, %v)", tt.path, tt.terms, fit, ok, tt.fit, tt.ok)
		}
	}
}

func TestFindRanking(t *testing.T) {
	dirs := []history.TrackedDirectory{
		dir(`C:\src\my-jcd`, 50, time.Minute, false),     // contains: lowest fit
		dir(`C:\src\jcd-go`, 1, 30*24*time.Hour, false),  // prefix
		dir(`C:\old\jcd`, 1, 60*24*time.Hour, false),     // exact, rarely used
		dir(`C:\work\jcd`, 10, time.Minute, false),       // exact, frequent and recent
		dir(`C:\fav\jcd`, 1, 90*24*time.Hour, true),      // exact favorite
		dir(`C:\unrelated\stuff`, 99, time.Minute, true), // no match
	}
	got := paths(Find(dirs, Terms([]string{"jcd"}), now))
	want := []string{`C:\fav\jcd`, `C:\work\jcd`, `C:\old\jcd`, `C:\src\jcd-go`, `C:\src\my-jcd`}
	if len(got) != len(want) {
		t.Fatalf("Find = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("rank %d = %q, want %q (full: %v)", i, got[i], want[i], got)
		}
	}
}

func TestFindFrecencyBreaksTies(t *testing.T) {
	dirs := []history.TrackedDirectory{
		dir(`C:\a\api`, 20, 30*24*time.Hour, false), // 20 × 0.25 = 5
		dir(`C:\b\api`, 3, 10*time.Minute, false),   // 3 × 4 = 12
	}
	got := paths(Find(dirs, Terms([]string{"api"}), now))
	if got[0] != `C:\b\api` {
		t.Errorf("Find = %v, want the recently used directory first", got)
	}
}

func TestFindEmptyTerms(t *testing.T) {
	if got := Find([]history.TrackedDirectory{dir(`C:\x`, 1, 0, false)}, nil, now); got != nil {
		t.Errorf("Find(no terms) = %v, want nil", got)
	}
}

func TestFrecency(t *testing.T) {
	tests := []struct {
		ago  time.Duration
		want float64
	}{
		{time.Minute, 8},
		{3 * time.Hour, 4},
		{3 * 24 * time.Hour, 1},
		{30 * 24 * time.Hour, 0.5},
	}
	for _, tt := range tests {
		if got := Frecency(dir("/x", 2, tt.ago, false), now); got != tt.want {
			t.Errorf("Frecency(2 visits, %v ago) = %v, want %v", tt.ago, got, tt.want)
		}
	}
}
