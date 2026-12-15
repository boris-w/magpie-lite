#!/usr/bin/env bash
# Build once on the hosted runner. Only the archives reach the release job.
set -euo pipefail
version=v0.0.0
if [[ "$GITHUB_REF" == refs/tags/v* ]]; then
  version="$GITHUB_REF_NAME"
  [[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]
fi

mkdir -p release-files
prefix="$PWD/release-files/magpie-lite-$version"
docs=(LICENSE THIRD_PARTY_NOTICES README.md README.zh-CN.md)
case "$1" in
  darwin-amd64|darwin-arm64)
    arch="${1#darwin-}"
    make VERSION="$version" APP_GOARCH="$arch" app
    [[ "$arch" == amd64 ]] && arch=x86_64
    [[ "$(lipo -archs magpie.app/Contents/MacOS/magpie)" == "$arch" ]]
    mv magpie.app "Magpie Lite.app"
    plutil -lint "Magpie Lite.app/Contents/Info.plist"
    codesign --force --sign - --timestamp=none "Magpie Lite.app"
    codesign --verify --deep --strict --verbose=2 "Magpie Lite.app"
    COPYFILE_DISABLE=1 zip -qr -X -y "$prefix-$1.zip" "Magpie Lite.app" "${docs[@]}"
    unzip -tq "$prefix-$1.zip"
    ;;
  windows)
    make VERSION="$version" release-windows
    for arch in amd64 arm64; do
      cp "dist/magpie-windows-$arch.exe" magpie.exe
      file magpie.exe | grep 'PE32+'
      zip -q -X "$prefix-windows-$arch.zip" magpie.exe "${docs[@]}"
      unzip -tq "$prefix-windows-$arch.zip"
    done
    ;;
  linux)
    make VERSION="$version" TARGETS='linux/amd64 linux/arm64' release-cli
    for arch in amd64 arm64; do
      cp "dist/magpie-cli-linux-$arch" magpie
      file magpie | grep 'ELF 64-bit'
      tar -czf "$prefix-linux-$arch.tar.gz" --owner=0 --group=0 magpie "${docs[@]}"
      tar -tzf "$prefix-linux-$arch.tar.gz"
    done
    ;;
  *) exit 1 ;;
esac
