#!/bin/sh
set -eu

fail() { printf '%s\n' "$*" >&2; exit 1; }

[ "$#" -eq 0 ] || fail "Usage: ./install.sh (from an extracted release archive)"
bundle=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
case "$(uname -s)/$(uname -m)" in
    Darwin/arm64) platform=macos-arm64 ;;
    Darwin/x86_64) platform=macos-x86_64 ;;
    Linux/aarch64|Linux/arm64) platform=linux-arm64 ;;
    Linux/x86_64) platform=linux-x86_64 ;;
    *) fail "SSH Links supports macOS and Linux on ARM64 and x86-64." ;;
esac
[ -f "$bundle/platform" ] || fail "Run this installer from an extracted release archive, not the source checkout."
IFS= read -r built_for < "$bundle/platform"
[ "$built_for" = "$platform" ] || fail "This archive is for $built_for. Download the $platform archive."

name=herdr-app-ssh-links
source="$bundle/mods/$name"
[ -x "$source/ssh-links-helper" ] || fail "The archive is missing its executable helper."
for file in mod.json main.js link.js mod-lib.js; do
    [ -f "$source/$file" ] || fail "The archive is missing $file."
done

app_home=${HERDR_APP_HOME:-${XDG_CONFIG_HOME:-$HOME/.config}/herdr-app}
case "$app_home" in /*) ;; *) fail "HERDR_APP_HOME must be an absolute path." ;; esac
mods="$app_home/mods"
destination="$mods/$name"
[ ! -e "$destination" ] && [ ! -L "$destination" ] || fail "Already installed at $destination; nothing was overwritten."
mkdir -p -- "$mods"
work=$(mktemp -d "$mods/.ssh-links-install.XXXXXX")
trap 'rm -rf -- "$work"' EXIT
trap 'exit 1' HUP INT TERM
install -m 0644 "$source/mod.json" "$source/main.js" "$source/link.js" "$source/mod-lib.js" "$work/"
install -m 0755 "$source/ssh-links-helper" "$work/ssh-links-helper"
[ ! -e "$destination" ] && [ ! -L "$destination" ] || fail "Already installed at $destination; nothing was overwritten."
mv -- "$work" "$destination"
printf 'Installed SSH Links in %s\nOpen the Herdr App command palette and search for SSH Tunnels.\n' "$destination"
