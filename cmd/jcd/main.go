package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"jcd-go/internal/cli"
	"jcd-go/internal/config"
	"jcd-go/internal/history"
	"jcd-go/internal/jump"
	"jcd-go/internal/platform"
	"jcd-go/internal/tui"
	"jcd-go/internal/version"
)

// pruneTimeout bounds the existence checks made on exit, so an offline share
// cannot delay the directory change.
const pruneTimeout = 2 * time.Second

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	opts, err := cli.ParseArgs(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "jcd: %v\n", err)
		cli.Usage(os.Stderr, version.Version)
		return cli.ExitUsage
	}

	switch opts.Action {
	case cli.ActionVersion:
		fmt.Println(cli.ModeInfo)
		fmt.Printf("jcd %s\n", version.Version)
		return cli.ExitOK
	case cli.ActionHelp:
		fmt.Println(cli.ModeInfo)
		cli.Usage(os.Stdout, version.Version)
		return cli.ExitOK
	}

	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "jcd: cannot determine the current directory: %v\n", err)
		return cli.ExitError
	}

	dir, jumping, err := resolveTarget(opts, cwd)
	if err != nil {
		fmt.Fprintf(os.Stderr, "jcd: %v\n", err)
		return cli.ExitUsage
	}

	cfgPath := opts.ConfigPath
	if cfgPath == "" {
		cfgPath = os.Getenv("JCD_CONFIG")
	}
	if cfgPath == "" {
		cfgPath = config.DefaultPath()
	}

	cfg, err := config.Load(cfgPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "jcd: %v\n", err)
		return cli.ExitUsage
	}
	sortMode, err := cfg.SortMode()
	if err != nil {
		fmt.Fprintf(os.Stderr, "jcd: %v\n", err)
		return cli.ExitUsage
	}
	if err := cfg.ValidateOpeners(); err != nil {
		fmt.Fprintf(os.Stderr, "jcd: config: %v\n", err)
		return cli.ExitUsage
	}
	if _, ok := tui.ThemeByName(cfg.Theme); !ok {
		fmt.Fprintf(os.Stderr, "jcd: unknown theme %q\n", cfg.Theme)
		return cli.ExitUsage
	}

	// A corrupt or unreadable history must not prevent navigation, and must
	// never be silently overwritten: LoadOrRecover keeps a copy of a corrupt
	// file and makes the store read-only when the file cannot be read.
	store := history.New(config.HistoryPath())
	if notice := store.LoadOrRecover(); notice != "" {
		fmt.Fprintf(os.Stderr, "jcd: warning: %s\n", notice)
	}

	if jumping {
		return runJump(os.Stdout, os.Stderr, store, opts, cwd, time.Now().UTC())
	}

	if w, h, err := cli.TerminalSize(); err == nil && (w < tui.MinWidth || h < tui.MinHeight) {
		fmt.Fprintf(os.Stderr, "jcd: terminal too small (%dx%d); at least %dx%d required\n",
			w, h, tui.MinWidth, tui.MinHeight)
		return cli.ExitTooSmall
	}

	tuiOpts := tui.Options{
		Theme:   cfg.Theme,
		Sort:    sortMode,
		Mouse:   cfg.Mouse,
		History: store,
		Openers: cfg.Openers,
	}
	if opts.Interactive {
		tuiOpts.QuickAccessQuery = strings.Join(opts.Terms, " ")
	}
	model, err := tui.NewWithOptions(dir, tuiOpts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "jcd: %v\n", err)
		return cli.ExitError
	}

	// The interface renders to stderr so stdout stays clean for the shell
	// wrapper, which captures the final directory from stdout.
	program := tea.NewProgram(model, tea.WithOutput(os.Stderr))
	final, err := program.Run()
	if err != nil {
		if errors.Is(err, tea.ErrInterrupted) {
			return cli.ExitOK
		}
		fmt.Fprintf(os.Stderr, "jcd: %v\n", err)
		return cli.ExitError
	}

	m, ok := final.(tui.Model)
	if !ok {
		fmt.Fprintln(os.Stderr, "jcd: internal error: unexpected final model")
		return cli.ExitError
	}
	if m.Cancelled() {
		// Ctrl+C: leave the shell where it is and record nothing.
		return cli.ExitOK
	}
	if m.ChosenDir() == "" {
		return cli.ExitError
	}

	if err := checkReportable(m.ChosenDir()); err != nil {
		fmt.Fprintf(os.Stderr, "jcd: %v\n", err)
		return cli.ExitError
	}

	// Record the completed selection so Quick Access can offer it later, and
	// drop non-favorite entries whose directories are known to be gone.
	// History is best effort: a failure must not stop the shell from changing
	// directory.
	store.PruneGone(history.StatProbe, pruneTimeout)
	store.Record(m.ChosenDir())
	_ = store.Save()

	writeResult(os.Stdout, m.ChosenDir())
	return cli.ExitOK
}

// resolveTarget decides between opening the interface in a directory and
// jumping. A single argument that names an existing directory opens it,
// exactly as before jumps existed. A plain name that is not a directory
// becomes a jump term; something that looks like a path stays a path error.
// Several arguments or a jump option always jump.
func resolveTarget(opts cli.Options, cwd string) (dir string, jumping bool, err error) {
	if opts.Interactive {
		// jcd -i <terms>: browse here, with Quick Access filtered.
		resolved, err := cli.ResolveStartDir("", cwd)
		if err != nil {
			return "", false, err
		}
		return platform.CanonicalPath(resolved), false, nil
	}
	if len(opts.Terms) > 0 && opts.Dir == "" {
		return "", true, nil
	}
	resolved, err := cli.ResolveStartDir(opts.Dir, cwd)
	var notFound *cli.NotFoundError
	switch {
	case err == nil:
		// Spell the start directory as it is stored on disk, so a location
		// typed as "c:\users\me" is shown, recorded, and reported as
		// "C:\Users\Me".
		return platform.CanonicalPath(resolved), false, nil
	case errors.As(err, &notFound) && !cli.LooksLikePath(opts.Dir):
		return "", true, nil
	default:
		return "", false, err
	}
}

// runJump resolves a directory jump without starting the interface. It
// either lists the ranked candidates (--list) or reports the best usable one
// exactly like a normal exit: banner and path on stdout, visit recorded.
func runJump(stdout, stderr io.Writer, store *history.Store, opts cli.Options, cwd string, now time.Time) int {
	terms := jump.Terms(opts.Terms)
	query := strings.Join(opts.Terms, " ")
	if len(terms) == 0 {
		fmt.Fprintf(stderr, "jcd: %v\n", cli.ErrNoTerms)
		return cli.ExitUsage
	}

	matches := jump.Find(store.All(), terms, now)
	candidates := make([]string, len(matches))
	for i, m := range matches {
		candidates[i] = m.Path
	}
	states := history.ProbeAll(candidates, history.StatProbe, pruneTimeout)

	// The current directory is never a jump target, and neither is one that
	// is gone or cannot be reached right now: the shell could not enter it.
	usable := func(m jump.Match) (bool, string) {
		switch {
		case history.SamePath(m.Path, cwd):
			return false, "current directory"
		case states[m.Path] == history.PathGone:
			return false, "missing"
		case states[m.Path] != history.PathPresent:
			return false, "unavailable"
		}
		return true, ""
	}

	if opts.List {
		if len(matches) == 0 {
			fmt.Fprintf(stderr, "jcd: no tracked directory matches %q\n", query)
			return cli.ExitNoMatch
		}
		fmt.Fprintln(stdout, cli.ModeInfo)
		for _, m := range matches {
			mark := " "
			if m.Favorite {
				mark = "★"
			}
			note := fmt.Sprintf("%d visits, last %s", m.VisitCount, m.LastVisitedUtc.Local().Format("2006-01-02"))
			if ok, why := usable(m); !ok {
				note += "; " + why
			}
			fmt.Fprintf(stdout, "%s %s  (%s)\n", mark, m.Path, note)
		}
		return cli.ExitOK
	}

	for _, m := range matches {
		if ok, _ := usable(m); !ok {
			continue
		}
		if err := checkReportable(m.Path); err != nil {
			continue
		}
		store.PruneGone(history.StatProbe, pruneTimeout)
		store.Record(m.Path)
		_ = store.Save()
		writeResult(stdout, m.Path)
		return cli.ExitOK
	}

	switch {
	case len(matches) == 0 && opts.Dir != "":
		// A single plain name: it was neither a directory here nor a match.
		fmt.Fprintf(stderr, "jcd: %q is not a directory here, and no tracked directory matches it\n", opts.Dir)
	case len(matches) == 0:
		fmt.Fprintf(stderr, "jcd: no tracked directory matches %q\n", query)
	default:
		fmt.Fprintf(stderr, "jcd: no reachable tracked directory matches %q (only the current or unavailable ones do; see jcd --list %s)\n", query, query)
	}
	return cli.ExitNoMatch
}

// checkReportable rejects a target the line-based stdout protocol cannot carry.
// Only Unix filesystems allow line breaks in names.
func checkReportable(dir string) error {
	if strings.ContainsAny(dir, "\r\n") {
		return fmt.Errorf("cannot report %q to the shell: the path contains a line break", dir)
	}
	return nil
}

// writeResult prints the banner and the target path. The shell wrapper turns
// these into a human-readable confirmation and applies the path with
// Set-Location.
func writeResult(w io.Writer, dir string) {
	fmt.Fprintf(w, "%s v%s\n", version.Name, version.Version)
	fmt.Fprintln(w, dir)
}
