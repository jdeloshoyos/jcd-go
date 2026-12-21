// Package cli contains command-line helpers for the jcd entry point.
package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/x/term"
)

// Exit codes used by the command.
const (
	ExitOK       = 0
	ExitError    = 1
	ExitUsage    = 2
	ExitTooSmall = 3
	// ExitNoMatch means a directory jump found no matching tracked directory.
	ExitNoMatch = 4
)

// ModeInfo is the mode-selector line printed first on stdout for informational
// output (--help, --version). The shell wrappers detect it to tell
// informational output apart from a directory-change result and relay the
// rest verbatim. Keep it in sync with scripts/jcd.ps1, jcd.cmd, and jcd.sh.
const ModeInfo = "Information"

// Action selects what the command should do after parsing arguments.
type Action int

const (
	// ActionRun starts the interactive navigator.
	ActionRun Action = iota
	// ActionVersion prints the version and exits.
	ActionVersion
	// ActionHelp prints usage and exits.
	ActionHelp
)

// Options is the result of parsing the command line.
type Options struct {
	Action Action
	// Dir is the single positional argument, when there is exactly one and no
	// jump option was given. It names the start directory; when no such
	// directory exists and it does not look like a path, it is used as a jump
	// term instead (Terms then holds it too).
	Dir string
	// Terms are the directory-jump search terms.
	Terms      []string
	ConfigPath string
	// Jump (-j, --jump) forces a jump even when a directory named like the
	// term exists.
	Jump bool
	// List (--list) prints the ranked jump candidates instead of jumping.
	List bool
	// Interactive (-i, --interactive) opens Quick Access filtered by Terms.
	Interactive bool
}

// ErrNoTerms is returned when a jump option is given without search terms.
var ErrNoTerms = errors.New("a jump needs at least one search term")

// ParseArgs parses the command line (without the program name).
//
// With exactly one positional argument and no jump option, that argument is
// the start directory (or, if no such directory exists, a jump term; see
// LooksLikePath). Several positional arguments, or any jump option, make every
// positional argument a jump term. A leading "--" terminates option parsing,
// so directories whose names begin with "-" can be reached with
// `jcd -- -dirname`.
func ParseArgs(args []string) (Options, error) {
	opts := Options{Action: ActionRun}
	var positional []string

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--":
			positional = append(positional, args[i+1:]...)
			i = len(args)

		case arg == "--version" || arg == "-v":
			return Options{Action: ActionVersion}, nil

		case arg == "--help" || arg == "-h":
			return Options{Action: ActionHelp}, nil

		case arg == "--config" || arg == "-c":
			if i+1 >= len(args) {
				return Options{}, fmt.Errorf("option %q requires a path", arg)
			}
			opts.ConfigPath = args[i+1]
			i++

		case strings.HasPrefix(arg, "--config="):
			opts.ConfigPath = strings.TrimPrefix(arg, "--config=")

		case arg == "--jump" || arg == "-j":
			opts.Jump = true

		case arg == "--list":
			opts.List = true

		case arg == "--interactive" || arg == "-i":
			opts.Interactive = true

		case strings.HasPrefix(arg, "-") && arg != "-":
			return Options{}, fmt.Errorf("unknown option %q", arg)

		default:
			positional = append(positional, arg)
		}
	}

	jumpOption := opts.Jump || opts.List || opts.Interactive
	if jumpOption && len(positional) == 0 {
		return Options{}, ErrNoTerms
	}
	if len(positional) == 0 {
		return opts, nil
	}
	opts.Terms = positional
	if len(positional) == 1 && !jumpOption {
		opts.Dir = positional[0]
	}
	return opts, nil
}

// LooksLikePath reports whether arg was clearly meant as a path rather than a
// jump term: it contains a path separator, starts with a drive ("C:"), or is
// "." or "..". Such an argument that names no directory is an error, never a
// jump.
func LooksLikePath(arg string) bool {
	if arg == "." || arg == ".." {
		return true
	}
	if strings.ContainsAny(arg, `/\`) {
		return true
	}
	return len(arg) >= 2 && arg[1] == ':' &&
		((arg[0] >= 'a' && arg[0] <= 'z') || (arg[0] >= 'A' && arg[0] <= 'Z'))
}

// NotFoundError reports that a start directory does not exist.
type NotFoundError struct{ Path string }

func (e *NotFoundError) Error() string {
	return fmt.Sprintf("%s is not a valid directory or does not exist", e.Path)
}

// Usage writes the help text to w.
func Usage(w io.Writer, version string) {
	fmt.Fprintf(w, `jcd %s - terminal directory navigator

Usage:
  jcd [directory]
  jcd <terms...>            jump to the best matching tracked directory
  jcd -j|--jump <terms...>  jump even if a directory with that name exists
  jcd --list <terms...>     list the matching tracked directories, best first
  jcd -i <terms...>         open Quick Access filtered by the terms
  jcd --config <path> [directory]
  jcd --version
  jcd --help

Navigate with the arrow keys, Home/End, and PgUp/PgDn. Press Enter to open a
directory or file, Backspace to go up (the drive list at a drive root), F2 to
cycle sort modes, F3 to search (or just start typing), F4 for Quick Access,
and F1 (or ?) for help.

Esc quits and prints the final directory to stdout so the shell wrapper
(jcd.ps1, jcd.cmd, or jcd.sh) can change into it. Ctrl+C cancels: it quits without
printing a directory, so the shell stays where it was.

Jump:
  A single argument that names an existing directory opens it, as before.
  Otherwise the arguments are search terms matched against the directories in
  Quick Access (favorites, recent, and frequent), ignoring case and accents.
  Every term must appear in the path in order, and the last one must appear in
  the final folder name. The best match wins: exact folder name, then prefix,
  then substring; favorites first; then the most used and recent. When nothing
  matches, jcd exits with status 4.

Configuration:
  An optional JSON file selects the theme, initial sort, and mouse support.
  It is read from --config <path>, JCD_CONFIG, or <UserConfigDir>/jcd/config.json
  (missing files are ignored).
`, version)
}

// ResolveStartDir resolves arg into an absolute, existing directory path.
// An empty arg yields cwd. Relative paths are resolved against cwd.
func ResolveStartDir(arg, cwd string) (string, error) {
	if arg == "" {
		return filepath.Clean(cwd), nil
	}

	// On Windows a path beginning with a single separator is rooted on the
	// current drive; leave UNC paths (\\server\share) untouched.
	if filepath.Separator == '\\' &&
		strings.HasPrefix(arg, `\`) &&
		!strings.HasPrefix(arg, `\\`) {
		if vol := filepath.VolumeName(cwd); vol != "" {
			arg = vol + arg
		}
	}

	if !filepath.IsAbs(arg) {
		arg = filepath.Join(cwd, arg)
	}
	abs, err := filepath.Abs(arg)
	if err != nil {
		return "", err
	}
	abs = filepath.Clean(abs)

	info, err := os.Stat(abs)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", &NotFoundError{Path: abs}
		}
		return "", fmt.Errorf("%s: %w", abs, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s is not a directory", abs)
	}
	return abs, nil
}

// TerminalSize returns the size of the terminal attached to stderr, which is
// where the interface is rendered.
func TerminalSize() (width, height int, err error) {
	return term.GetSize(os.Stderr.Fd())
}
