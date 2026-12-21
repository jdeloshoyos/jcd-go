# shellcheck shell=bash
# jcd.sh - change the bash directory using the jcd terminal navigator.
#
# Source this file from ~/.bashrc; it defines the function
#
#   jcd [directory]
#
# A script runs in its own process and could not change the directory of your
# shell, so this must be sourced rather than executed.
#
# jcd renders its interface on stderr. On exit it prints a banner and the final
# directory to stdout. --help and --version print an "Information" line first,
# then text to show. Keep that marker in sync with internal/cli.ModeInfo in the
# Go code.
#
# Set JCD_BIN to override the executable. Works with bash 3.2 and later.

__jcd_dir="$(builtin cd -- "$(dirname -- "${BASH_SOURCE[0]}")" >/dev/null && pwd)"

jcd() {
    local bin="${JCD_BIN:-}" out='' rc=0 target
    if [ -z "$bin" ]; then
        bin="$__jcd_dir/jcd_bin"
        [ -x "$bin" ] || bin="$(type -P jcd_bin)" || {
            printf 'jcd: jcd_bin was not found\n' >&2
            return 1
        }
    fi

    # The final dot keeps $( ) from removing trailing blank lines.
    out="$("$bin" "$@"; rc=$?; printf .; exit "$rc")" || rc=$?
    # On failure jcd already wrote a diagnostic to stderr.
    [ "$rc" -eq 0 ] || return "$rc"
    out="${out%.}"

    case "$out" in
        '') return 0 ;; # canceled
        Information$'\n'*)
            printf '%s' "${out#*$'\n'}"
            return 0
            ;;
    esac

    out="${out%$'\n'}"
    target="${out##*$'\n'}"
    [ "$target" = "$out" ] || printf '%s\n' "${out%%$'\n'*}"
    if [ ! -d "$target" ]; then
        printf "jcd: '%s' is not a valid directory\n" "$target" >&2
        return 1
    fi
    printf 'Changing current directory to %s\n' "$target"
    builtin cd -- "$target"
}
