#!/bin/sh
# Build release archives locally. No network access or vendor SDKs required.
set -eu
cd "$(dirname "$0")/.."
version=${1:?usage: scripts/package.sh v0.1.0}
case "$version" in
  v[0-9]*) ;;
  *) echo "expected a version starting with v and a number" >&2; exit 1 ;;
esac
case "$version" in *[!a-zA-Z0-9.-]*) echo "invalid version" >&2; exit 1 ;; esac

export CGO_ENABLED=0 COPYFILE_DISABLE=1
mkdir -p dist
out=$(mktemp -d "$PWD/dist/.build.XXXXXXXX")
trap 'rmdir "$out" 2>/dev/null || true' EXIT
for pair in darwin-arm64 darwin-amd64 linux-amd64 linux-arm64 windows-amd64 windows-arm64; do
  GOOS=${pair%-*} GOARCH=${pair#*-}
  export GOOS GOARCH
  name=magpie-lite-$version-$pair
  bin=magpie-lite
  if [ "$GOOS" = windows ]; then bin=magpie-lite.exe; fi
  echo "Building $name"
  mkdir "$out/$name"
  go build -buildvcs=false -trimpath -ldflags="-s -w -X main.version=$version" -o "$out/$name/$bin" .
  cp LICENSE README.md "$out/$name/"
  if [ "$GOOS" = windows ]; then
    (cd "$out" && zip -X -q -r "$name.zip" "$name")
    archive=$name.zip
  else
    case "$(tar --version)" in
      *bsdtar*) tar --uid 0 --gid 0 --uname root --gname root -czf "$out/$name.tar.gz" -C "$out" "$name" ;;
      *) tar --owner=0 --group=0 -czf "$out/$name.tar.gz" -C "$out" "$name" ;;
    esac
    archive=$name.tar.gz
  fi
  mv "$out/$archive" dist/
  (cd dist && shasum -a 256 "$archive") >> "$out/SHA256SUMS"
  unlink "$out/$name/$bin"
  unlink "$out/$name/LICENSE"
  unlink "$out/$name/README.md"
  rmdir "$out/$name"
done
mv "$out/SHA256SUMS" dist/
(cd dist && shasum -a 256 -c SHA256SUMS)
