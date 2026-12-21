#!/usr/bin/env bash
# Installs JCD for the current user. Run it from an extracted release package;
# it expects jcd_bin and jcd.sh next to it.
#
# The installer:
#   * copies both files to ~/.local/share/jcd;
#   * adds a block to ~/.bashrc that defines the jcd function.
#
# It needs no root rights and is safe to run again, which upgrades the files.
# It never touches your configuration and history in ~/.config/jcd.

set -eu

ok() { printf '[OK] %s\n' "$1"; }
fail() {
    printf 'Error: %s\n' "$1" >&2
    exit 1
}

# --- Check everything before changing anything --------------------------------

system="$(uname -s) $(uname -m)"
[ "$system" = 'Linux x86_64' ] ||
    fail "this package is for Linux x86_64, but this system is $system."
[ -n "${HOME:-}" ] && [ -d "$HOME" ] || fail 'could not determine your home directory.'

source_dir="$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)"
for name in jcd_bin jcd.sh; do
    [ -f "$source_dir/$name" ] ||
        fail "$name was not found next to install.sh. Extract the full package and run install.sh from there."
done
ok 'Found all the files'

# --- Install the files --------------------------------------------------------

install_dir="$HOME/.local/share/jcd"
mkdir -p -- "$install_dir"

# Copies $1 with mode $2. Renaming the finished copy over the old file is
# atomic and works even while the old program is running.
install_file() {
    cp -- "$source_dir/$1" "$install_dir/.$1.new"
    chmod "$2" "$install_dir/.$1.new"
    mv -f -- "$install_dir/.$1.new" "$install_dir/$1"
}
install_file jcd_bin 755
install_file jcd.sh 644
ok "Installed jcd_bin and jcd.sh in $install_dir"

"$install_dir/jcd_bin" --version >/dev/null ||
    fail "the installed program does not run: $install_dir/jcd_bin"

# --- Add the integration block to ~/.bashrc -----------------------------------

bashrc="$HOME/.bashrc"
marker='# JCD integration'
if [ -f "$bashrc" ] && grep -qF -- "$marker" "$bashrc"; then
    ok "$bashrc is already configured"
else
    # Appending keeps the permissions, and the symbolic link if it is one.
    {
        if [ -s "$bashrc" ]; then
            [ -z "$(tail -c 1 -- "$bashrc")" ] || echo
            echo
        fi
        printf '%s\n' "$marker"
        # shellcheck disable=SC2016 # $HOME must be expanded by ~/.bashrc.
        printf '%s\n' 'if [ -f "$HOME/.local/share/jcd/jcd.sh" ]; then' \
            '    . "$HOME/.local/share/jcd/jcd.sh"' 'fi'
    } >>"$bashrc"
    ok "Added JCD to $bashrc"
fi

printf '\nInstallation complete.\n\nOpen a new bash terminal and run:\n\n    jcd\n'
