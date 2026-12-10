#!/bin/bash
# AXiS/3K release builder. Cross-compiles every target from one Linux box
# (AXiS/3K is pure Go, no cgo) and writes the bundles to dist/.
#
#   scripts/release.sh 1.3000.001
#
# Targets: Linux x86_64/ARM64, Windows x86_64, macOS Intel/Apple Silicon.
# Apple Silicon binaries are ad-hoc signed by Go's linker. Intel Mac binaries
# need no signature to run; if rcodesign is on PATH every Mac binary is
# ad-hoc signed with it. None are notarized: setup.sh clears the quarantine
# flag so Gatekeeper lets them run.
set -euo pipefail

VERSION="${1:?usage: scripts/release.sh <version, e.g. 1.3000.001>}"
VERSION="${VERSION#v}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

MODULE="$(go list -m)"
LDFLAGS="-s -w -X ${MODULE}/internal/version.Number=${VERSION}"
BINS=(vision3 helper v3mail strings ue config menuedit wfc axisimport)
TARGETS=("linux amd64" "linux arm64" "windows amd64" "darwin amd64" "darwin arm64")
# Third-party programs each bundle ships in bin/ (not built here): sexyz and
# binkd for every platform, plus Info-ZIP zip/unzip on Windows. Taken from the
# upstream ViSiON/3 v0.9.8 bundles (checked against upstream SHA256SUMS), one
# folder per target, e.g. $THIRDPARTY/linux-amd64/{sexyz,binkd}.
THIRDPARTY="${AXIS3K_THIRDPARTY:-$HOME/axis3k-thirdparty/v0.9.8}"
# Tracked files every bundle carries next to the binaries.
PAYLOAD=(LICENSE THIRD_PARTY_NOTICES.md README.md setup.sh setup.ps1 setup.bat
         templates menus menus.d ziplab scripts/examples scripts/data docs/sysop)

rm -rf dist && mkdir -p dist
for t in "${TARGETS[@]}"; do
    read -r goos goarch <<<"$t"
    name="axis3k-${goos}-${goarch}-v${VERSION}"
    stage="dist/${name}"
    mkdir -p "$stage"
    ext=""; [ "$goos" = windows ] && ext=".exe"
    bins=("${BINS[@]}"); [ "$goos" = windows ] && bins+=(axisdoor)
    for b in "${bins[@]}"; do
        echo "  build ${goos}/${goarch} ${b}"
        CGO_ENABLED=0 GOOS="$goos" GOARCH="$goarch" \
            go build -trimpath -ldflags "$LDFLAGS" -o "${stage}/${b}${ext}" "./cmd/${b}"
    done
    if [ "$goos" = darwin ] && command -v rcodesign >/dev/null; then
        for b in "${bins[@]}"; do rcodesign sign "${stage}/${b}" >/dev/null; done
    fi
    tp="${THIRDPARTY}/${goos}-${goarch}"
    for need in "sexyz${ext}" "binkd${ext}"; do
        [ -f "${tp}/${need}" ] || { echo "missing ${tp}/${need}" >&2; exit 1; }
    done
    mkdir -p "${stage}/bin"
    cp -p "${tp}"/* "${stage}/bin/"
    if git rev-parse --git-dir >/dev/null 2>&1; then
        git archive --format=tar HEAD "${PAYLOAD[@]}" | tar -x -C "$stage"
    else
        tar -c "${PAYLOAD[@]}" | tar -x -C "$stage"
    fi
    if [ "$goos" = windows ]; then
        (cd dist && python3 -c 'import shutil,sys; shutil.make_archive(sys.argv[1], "zip", ".", sys.argv[1])' "$name")
    else
        tar -czf "dist/${name}.tar.gz" -C dist "$name"
    fi
    rm -rf "$stage"
done
(cd dist && sha256sum ./*.tar.gz ./*.zip > SHA256SUMS)
ls -la dist
