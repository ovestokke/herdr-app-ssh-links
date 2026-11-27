#!/bin/sh
set -eu

repo=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
[ "$#" -le 1 ] || { printf 'Usage: %s [output-directory]\n' "$0" >&2; exit 1; }
out=${1:-"$repo/dist"}
mkdir -p -- "$out"
out=$(CDPATH= cd -- "$out" && pwd)
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
trap 'exit 1' HUP INT TERM
name=herdr-app-ssh-links

cd -- "$repo"
for platform in macos-arm64 macos-x86_64 linux-arm64 linux-x86_64; do
    case $platform in macos-*) os=darwin ;; linux-*) os=linux ;; esac
    case $platform in *-arm64) arch=arm64 ;; *-x86_64) arch=amd64 ;; esac
    dir="$name-$platform"
    bundle="$work/$dir"
    mod="$bundle/mods/$name"
    mkdir -p -- "$mod"
    CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -o "$mod/ssh-links-helper" .
    install -m 0644 "mods/$name/mod.json" "mods/$name/main.js" "mods/$name/link.js" "mods/$name/mod-lib.js" "$mod/"
    install -m 0755 install.sh "$bundle/install.sh"
    install -m 0644 README.md LICENSE "$bundle/"
    printf '%s\n' "$platform" > "$bundle/platform"
    COPYFILE_DISABLE=1 tar -czf "$work/$dir.tar.gz" -C "$work" "$dir"
done

(
    cd -- "$work"
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum ./*.tar.gz > SHA256SUMS
    else
        shasum -a 256 ./*.tar.gz > SHA256SUMS
    fi
)
for asset in "$work"/*.tar.gz "$work/SHA256SUMS"; do
    mv -f -- "$asset" "$out/"
done
printf 'Release packages and checksums: %s\n' "$out"
