#!/usr/bin/env bash
# Cross-compile one OS at a time. The version is validated before it enters ldflags.
set -euo pipefail
tag=${1:?Usage: bash scripts/build.sh vX.Y.Z OS DIST}
system=${2:?Missing OS}
dist=${3:?Missing DIST}
python3 scripts/release.py receipt "$tag" >/dev/null
case "$system" in
  linux|darwin) ext= ;;
  windows) ext=.exe ;;
  *) echo 'Expected darwin, linux or windows' >&2; exit 1 ;;
esac
mkdir -p "$dist"
for arch in amd64 arm64; do
  output="$dist/psh-$system-$arch$ext"
  CGO_ENABLED=0 GOOS="$system" GOARCH="$arch" go build -trimpath -buildvcs=false \
    -ldflags="-s -w -X github.com/leonlee233/PolarSkillsHub/internal/psh.Version=$tag" \
    -o "$output" ./cmd/psh
done
