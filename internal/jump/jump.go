// Package jump ranks tracked directories against search terms, for the
// command-line jump (`jcd <terms>`) and the Quick Access filter.
//
// Matching follows the same case- and diacritic-insensitive folding as the
// listing search, with two structural rules:
//
//   - every term must occur in the path, in the order given;
//   - the last term must occur in the last path component (the leaf), so
//     `jcd back` finds `...\doccompose\backend` but `jcd projects` does not
//     jump into `C:\projects\deep\other`.
//
// Matches are ranked by how well the last term fits the leaf (exact name,
// then prefix, then substring), then favorites first, then frecency (visit
// count weighted by how recently the directory was visited).
package jump

import (
	"sort"
	"strings"
	"time"

	"jcd-go/internal/fsentry"
	"jcd-go/internal/history"
)

// LeafFit describes how the last term fits the last path component.
type LeafFit int

const (
	// LeafContains means the leaf contains the last term.
	LeafContains LeafFit = iota + 1
	// LeafPrefix means the leaf starts with the last term.
	LeafPrefix
	// LeafExact means the leaf equals the last term.
	LeafExact
)

// Match is a tracked directory that satisfies the terms.
type Match struct {
	history.TrackedDirectory
	Fit      LeafFit
	Frecency float64
}

// Terms splits raw arguments into folded search terms, dropping empty ones.
// Each argument may itself contain several space-separated terms.
func Terms(args []string) []string {
	var out []string
	for _, a := range args {
		for _, f := range strings.Fields(a) {
			if t := fsentry.Fold(f); t != "" {
				out = append(out, t)
			}
		}
	}
	return out
}

// Find returns the directories in dirs that match the folded terms, best
// first. It returns nil when terms is empty. now is the reference time for
// frecency.
func Find(dirs []history.TrackedDirectory, terms []string, now time.Time) []Match {
	if len(terms) == 0 {
		return nil
	}
	var out []Match
	for _, d := range dirs {
		fit, ok := match(d.Path, terms)
		if !ok {
			continue
		}
		out = append(out, Match{TrackedDirectory: d, Fit: fit, Frecency: Frecency(d, now)})
	}
	sort.SliceStable(out, func(i, j int) bool { return better(out[i], out[j]) })
	return out
}

func better(a, b Match) bool {
	if a.Fit != b.Fit {
		return a.Fit > b.Fit
	}
	if a.Favorite != b.Favorite {
		return a.Favorite
	}
	if a.Frecency != b.Frecency {
		return a.Frecency > b.Frecency
	}
	return a.Path < b.Path
}

// match reports whether path satisfies terms and how the last term fits the
// leaf.
func match(path string, terms []string) (LeafFit, bool) {
	folded := fsentry.Fold(path)
	leafStart := leafIndex(folded)
	leaf := strings.TrimRight(folded[leafStart:], `\/`)
	if leaf == "" {
		return 0, false
	}

	pos := 0
	for _, t := range terms[:len(terms)-1] {
		i := strings.Index(folded[pos:], t)
		if i < 0 {
			return 0, false
		}
		pos += i + len(t)
	}

	last := terms[len(terms)-1]
	from := max(pos, leafStart)
	if from > len(folded) || !strings.Contains(folded[from:], last) {
		return 0, false
	}

	switch {
	case leaf == last:
		return LeafExact, true
	case strings.HasPrefix(leaf, last):
		return LeafPrefix, true
	default:
		return LeafContains, true
	}
}

// leafIndex returns the byte offset where the last component of path starts,
// ignoring trailing separators.
func leafIndex(path string) int {
	trimmed := strings.TrimRight(path, `\/`)
	i := strings.LastIndexAny(trimmed, `\/`)
	if i < 0 {
		// A bare drive ("c:") has no leaf. Checked by hand rather than with
		// filepath.VolumeName so the rule is the same on every platform.
		if len(trimmed) == 2 && trimmed[1] == ':' {
			return len(trimmed)
		}
		return 0
	}
	return i + 1
}

// Frecency weights the visit count by recency, as popular directory jumpers
// do: within the last hour ×4, the last day ×2, the last week ×0.5, older
// ×0.25.
func Frecency(d history.TrackedDirectory, now time.Time) float64 {
	age := now.Sub(d.LastVisitedUtc)
	weight := 0.25
	switch {
	case age < time.Hour:
		weight = 4
	case age < 24*time.Hour:
		weight = 2
	case age < 7*24*time.Hour:
		weight = 0.5
	}
	return float64(d.VisitCount) * weight
}
