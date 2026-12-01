#!/bin/sh
# Run fineprint: bundled binary, then PATH, then a checksum-verified download.
set -eu
version="v0.1.1"
here="$(cd "$(dirname "$0")/.." && pwd)"
os="$(uname -s | tr '[:upper:]' '[:lower:]')"
arch="$(uname -m)"
case "$arch" in x86_64|amd64) arch=amd64 ;; arm64|aarch64) arch=arm64 ;; esac

bundled="$here/bin/fineprint_${os}_${arch}"
if [ -x "$bundled" ]; then exec "$bundled" "$@"; fi
if command -v fineprint >/dev/null 2>&1; then exec fineprint "$@"; fi

case "$os-$arch" in
    linux-amd64|linux-arm64|darwin-amd64|darwin-arm64) ;;
    *) echo "fineprint: no release binary for $os-$arch; run: go install github.com/RazinAleksandr/fineprint@latest" >&2; exit 2 ;;
esac
cache="${XDG_CACHE_HOME:-$HOME/.cache}/fineprint/$version"
if [ ! -x "$cache/fineprint" ]; then
    asset="fineprint_${os}_${arch}.tar.gz"
    base="https://github.com/RazinAleksandr/fineprint/releases/download/$version"
    mkdir -p "$cache"
    curl -fsSL -o "$cache/$asset" "$base/$asset"
    curl -fsSL -o "$cache/checksums.txt" "$base/checksums.txt"
    (cd "$cache" && grep " $asset\$" checksums.txt | shasum -a 256 -c - >/dev/null) || {
        echo "fineprint: checksum mismatch for $asset" >&2; rm -f "$cache/$asset"; exit 2; }
    tar -xzf "$cache/$asset" -C "$cache"
fi
exec "$cache/fineprint" "$@"
