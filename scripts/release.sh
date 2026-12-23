#!/bin/sh
# Build from a clean, locally tagged commit into a fresh directory.
set -eu
if [ "$#" -ne 2 ] || ! printf '%s\n' "$1" | grep -Eq '^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'; then
    echo 'usage: sh scripts/release.sh vX.Y.Z NEW_DIRECTORY' >&2
    exit 2
fi
version=$1
out=$2
test "$(git rev-parse --show-toplevel)" = "$(pwd -P)"
test -z "$(git status --porcelain)" || { echo 'release requires a clean checkout' >&2; exit 1; }
test "$(git rev-parse "refs/tags/$version^{commit}")" = "$(git rev-parse HEAD)" || {
    echo 'release tag must point at HEAD' >&2
    exit 1
}
mkdir "$out"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export CGO_ENABLED=0 COPYFILE_DISABLE=1
for os in darwin linux; do
    for arch in amd64 arm64; do
        artifact="updawg_${version}_${os}_${arch}.tar.gz"
        GOOS=$os GOARCH=$arch go build -trimpath -buildvcs=true \
            -ldflags "-s -w -X github.com/downstairs-dawgs/updawg/internal/cli.version=$version" \
            -o "$tmp/updawg" ./cmd/updawg
        tar -czf "$out/$artifact" LICENSE README.md -C "$tmp" updawg
    done
done
cd "$out"
if command -v sha256sum >/dev/null 2>&1; then
    sha256sum ./*.tar.gz > checksums.txt
else
    shasum -a 256 ./*.tar.gz > checksums.txt
fi
