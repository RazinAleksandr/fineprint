#!/bin/sh
# Build release archives into dist/. Usage: scripts/release.sh v0.1.0
set -eu
version="${1:-dev}"
cd "$(dirname "$0")/.."
rm -rf dist && mkdir -p dist
for target in darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64; do
    os="${target%/*}" arch="${target#*/}"
    name="fineprint_${os}_${arch}"
    bin=fineprint; [ "$os" = windows ] && bin=fineprint.exe
    mkdir -p "dist/$name"
    CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath \
        -ldflags "-s -w -X main.version=$version" -o "dist/$name/$bin" .
    cp LICENSE README.md "dist/$name/"
    if [ "$os" = windows ]; then
        (cd "dist/$name" && zip -q "../$name.zip" ./*)
    else
        tar -czf "dist/$name.tar.gz" -C "dist/$name" .
    fi
    rm -rf "dist/$name"
done
# The skill as one zip, with binaries inside, for upload to Claude or ChatGPT.
skill=dist/skill/fineprint
mkdir -p "$skill/bin"
cp -R skills/fineprint/. "$skill/"
for target in darwin/arm64 darwin/amd64 linux/amd64 linux/arm64; do
    os="${target%/*}" arch="${target#*/}"
    CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath \
        -ldflags "-s -w -X main.version=$version" -o "$skill/bin/fineprint_${os}_${arch}" .
done
(cd dist/skill && zip -qr ../fineprint-skill.zip fineprint)
rm -rf dist/skill
(cd dist && shasum -a 256 fineprint_* fineprint-skill.zip > checksums.txt)
ls -l dist
