package cli

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestResolveStartDir(t *testing.T) {
	base := t.TempDir()
	sub := filepath.Join(base, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		arg  string
		want string
	}{
		{"empty uses cwd", "", base},
		{"absolute", sub, sub},
		{"relative", "sub", sub},
		{"current directory", ".", base},
		{"trailing separator", "sub" + string(filepath.Separator), sub},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ResolveStartDir(tt.arg, base)
			if err != nil {
				t.Fatalf("ResolveStartDir(%q) error: %v", tt.arg, err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ResolveStartDir(%q) = %q, want %q", tt.arg, got, tt.want)
			}
		})
	}
}

func TestResolveStartDirErrors(t *testing.T) {
	base := t.TempDir()
	file := filepath.Join(base, "file.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := ResolveStartDir("missing", base)
	var nf *NotFoundError
	if !errors.As(err, &nf) {
		t.Errorf("missing directory error = %v, want a *NotFoundError", err)
	}
	if _, err := ResolveStartDir(file, base); err == nil {
		t.Error("expected an error for a file")
	}
}

func TestResolveStartDirWindowsRootedPath(t *testing.T) {
	if filepath.Separator != '\\' {
		t.Skip("Windows-only path semantics")
	}

	base := t.TempDir()
	got, err := ResolveStartDir(`\`, base)
	if err != nil {
		t.Fatalf(`ResolveStartDir("\\") error: %v`, err)
	}
	want := filepath.VolumeName(base) + `\`
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestResolveStartDirSpecialPaths(t *testing.T) {
	base := t.TempDir()
	names := []string{
		"target with spaces",
		"café-Δ-日本",
		"amp & (paren) 'quote';,=",
	}

	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(base, name)
			if err := os.Mkdir(dir, 0o755); err != nil {
				t.Fatalf("mkdir: %v", err)
			}

			if got, err := ResolveStartDir(name, base); err != nil {
				t.Errorf("relative resolve: %v", err)
			} else if got != dir {
				t.Errorf("relative resolve = %q, want %q", got, dir)
			}

			if got, err := ResolveStartDir(dir, base); err != nil {
				t.Errorf("absolute resolve: %v", err)
			} else if got != dir {
				t.Errorf("absolute resolve = %q, want %q", got, dir)
			}
		})
	}
}

func TestParseArgs(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		want    Options
		wantErr bool
	}{
		{"no args", nil, Options{Action: ActionRun}, false},
		{"directory", []string{"some/dir"}, Options{Action: ActionRun, Dir: "some/dir", Terms: []string{"some/dir"}}, false},
		{"version long", []string{"--version"}, Options{Action: ActionVersion}, false},
		{"version short", []string{"-v"}, Options{Action: ActionVersion}, false},
		{"help long", []string{"--help"}, Options{Action: ActionHelp}, false},
		{"help short", []string{"-h"}, Options{Action: ActionHelp}, false},
		{"end of options", []string{"--", "-weird"}, Options{Action: ActionRun, Dir: "-weird", Terms: []string{"-weird"}}, false},
		{"end of options only", []string{"--"}, Options{Action: ActionRun}, false},
		{"single dash path", []string{"-"}, Options{Action: ActionRun, Dir: "-", Terms: []string{"-"}}, false},
		{"config long", []string{"--config", "cfg.json"}, Options{Action: ActionRun, ConfigPath: "cfg.json"}, false},
		{"config short", []string{"-c", "cfg.json"}, Options{Action: ActionRun, ConfigPath: "cfg.json"}, false},
		{"config equals", []string{"--config=cfg.json"}, Options{Action: ActionRun, ConfigPath: "cfg.json"}, false},
		{
			"config and directory",
			[]string{"--config", "cfg.json", "some/dir"},
			Options{Action: ActionRun, Dir: "some/dir", Terms: []string{"some/dir"}, ConfigPath: "cfg.json"},
			false,
		},
		{
			"directory then config",
			[]string{"some/dir", "--config", "cfg.json"},
			Options{Action: ActionRun, Dir: "some/dir", Terms: []string{"some/dir"}, ConfigPath: "cfg.json"},
			false,
		},
		{"config before help", []string{"--config", "cfg.json", "--help"}, Options{Action: ActionHelp}, false},
		{"config after end of options", []string{"--", "--config"}, Options{Action: ActionRun, Dir: "--config", Terms: []string{"--config"}}, false},
		{"config missing value", []string{"--config"}, Options{}, true},
		{"config short missing value", []string{"-c"}, Options{}, true},
		{"several terms", []string{"doc", "back"}, Options{Action: ActionRun, Terms: []string{"doc", "back"}}, false},
		{"jump long", []string{"--jump", "jcd"}, Options{Action: ActionRun, Terms: []string{"jcd"}, Jump: true}, false},
		{"jump short", []string{"-j", "jcd"}, Options{Action: ActionRun, Terms: []string{"jcd"}, Jump: true}, false},
		{"list", []string{"--list", "a", "b"}, Options{Action: ActionRun, Terms: []string{"a", "b"}, List: true}, false},
		{"interactive", []string{"-i", "jcd"}, Options{Action: ActionRun, Terms: []string{"jcd"}, Interactive: true}, false},
		{"interactive long", []string{"jcd", "--interactive"}, Options{Action: ActionRun, Terms: []string{"jcd"}, Interactive: true}, false},
		{"jump without terms", []string{"-j"}, Options{}, true},
		{"list without terms", []string{"--list"}, Options{}, true},
		{"unknown option", []string{"-x"}, Options{}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ParseArgs(tt.args)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("ParseArgs(%v) = %+v, want error", tt.args, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseArgs(%v): %v", tt.args, err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ParseArgs(%v) = %+v, want %+v", tt.args, got, tt.want)
			}
		})
	}
}

func TestUsage(t *testing.T) {
	var b strings.Builder
	Usage(&b, "9.9.9")
	out := b.String()

	for _, want := range []string{"jcd 9.9.9", "Usage:", "[directory]", "--version", "--config"} {
		if !strings.Contains(out, want) {
			t.Errorf("usage missing %q:\n%s", want, out)
		}
	}
}

func TestLooksLikePath(t *testing.T) {
	tests := []struct {
		arg  string
		want bool
	}{
		{".", true},
		{"..", true},
		{`proj\back`, true},
		{"proj/back", true},
		{`C:`, true},
		{`c:\x`, true},
		{"jcd", false},
		{"jcd-go", false},
		{".config", false},
		{"-dash", false},
		{"1:", false},
	}
	for _, tt := range tests {
		if got := LooksLikePath(tt.arg); got != tt.want {
			t.Errorf("LooksLikePath(%q) = %v, want %v", tt.arg, got, tt.want)
		}
	}
}
