#!/bin/bash
# Input: two versioned Go binaries. Build in a private staging area, never install.
set -euo pipefail
export COPYFILE_DISABLE=1
version=${1:?Usage: bash packaging/macos/build.sh vX.Y.Z DIST}
dist=$(cd "${2:?Missing DIST}" && pwd -P)
mode=${PSH_SIGNING:-preview}
receipt=$(python3 scripts/release.py validate "$version" "$mode")
case "$mode" in
  preview)
    if [[ -n ${PSH_MAC_APP:-}${PSH_MAC_INSTALLER:-}${PSH_MAC_NOTARY:-} ]]; then
      echo 'Signing configuration present; explicitly select PSH_SIGNING=signed.' >&2; exit 1
    fi
    echo 'Preview only: no Developer ID or notarization.' ;;
  signed)
    [[ ${PSH_MAC_APP:-} == 'Developer ID Application: '* && ${PSH_MAC_INSTALLER:-} == 'Developer ID Installer: '* && -n ${PSH_MAC_NOTARY:-} ]] || {
      echo 'Both Developer ID identities and a notarytool keychain profile are required.' >&2; exit 1;
    } ;;
  *) echo 'Expected preview or signed' >&2; exit 1 ;;
esac
work=$(mktemp -d "${TMPDIR:-/tmp}/psh-mac.XXXXXXXX")
trap '[[ -d "$work" && ${work##*/} == psh-mac.???????? ]] && rm -rf -- "$work"' EXIT
mkdir "$work/payload"
cli=$work/payload/psh
pkg=$work/psh.pkg
sign=()
if [[ $mode == signed ]]; then
  sign=(--sign "$PSH_MAC_INSTALLER" --timestamp)
  for arch in amd64 arm64; do
    thin="$dist/psh-darwin-$arch"
    codesign --force --timestamp --options runtime --sign "$PSH_MAC_APP" "$thin"
    codesign --verify --strict "$thin"
  done
fi
lipo -create "$dist/psh-darwin-amd64" "$dist/psh-darwin-arm64" -output "$cli"
chmod 755 "$cli"
if [[ $mode == signed ]]; then
  codesign --verify --strict --all-architectures "$cli"
  # Notarize the stand-alone slices too. Bare CLI tools cannot carry a stapled ticket.
  /usr/bin/zip -qj "$work/portable.zip" "$dist/psh-darwin-amd64" "$dist/psh-darwin-arm64"
  notarize() {
    xcrun notarytool submit "$1" --keychain-profile "$PSH_MAC_NOTARY" --wait --output-format json > "$work/notary.json"
    python3 -c 'import json,sys; sys.exit(0 if json.load(sys.stdin)["status"] == "Accepted" else "Notarization rejected")' < "$work/notary.json"
  }
  notarize "$work/portable.zip"
else
  # Ad hoc is for local execution only, not publisher authentication.
  codesign --force --sign - "$cli"
fi
pkgbuild --root "$work/payload" --install-location /usr/local/bin --ownership recommended \
  --identifier com.leonlee233.polarskillshub.cli --version "$receipt" "${sign[@]+"${sign[@]}"}" "$pkg"
if [[ $mode == signed ]]; then
  notarize "$pkg"
  xcrun stapler staple "$pkg"
  xcrun stapler validate "$pkg"
  pkgutil --check-signature "$pkg"
  spctl --assess --type install --verbose=2 "$pkg"
fi
pkgutil --expand-full "$pkg" "$work/expanded"
extracted=$work/expanded/Payload/psh
python3 - "$work/expanded" "$receipt" <<'PY'
from pathlib import Path
import sys, xml.etree.ElementTree as ET
root = Path(sys.argv[1])
info = ET.parse(root / 'PackageInfo').getroot()
if (info.get('identifier') != 'com.leonlee233.polarskillshub.cli' or
        info.get('version') != sys.argv[2] or info.get('install-location') != '/usr/local/bin' or
        info.find('scripts') is not None or (root / 'Scripts').exists() or
        list((root / 'Payload').iterdir()) != [root / 'Payload/psh']):
    sys.exit('Unexpected installer metadata or payload')
PY
cmp "$cli" "$extracted"
test -x "$extracted"
lipo "$extracted" -verify_arch x86_64 arm64
codesign --verify --strict --all-architectures "$extracted"
test "$("$extracted" version)" = "psh $version"
bash scripts/smoke.sh "$extracted"
cp "$pkg" "$dist/psh-macos-universal.pkg"
echo "Verified $version Universal 2 installer ($mode); no installation performed."
