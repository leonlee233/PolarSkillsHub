#!/usr/bin/env bash
# Run on Ubuntu with binutils, dpkg, rpm, rpm2cpio and cpio. Never install the packages.
set -euo pipefail
export LC_ALL=C
if [[ $# != 2 || ! $1 =~ ^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-(alpha|beta|rc)\.[1-9][0-9]*)?$ ]]; then
  echo 'Usage: bash packaging/linux/build.sh vX.Y.Z[-alpha.N|-beta.N|-rc.N] DIST' >&2
  exit 2
fi
# A tilde sorts before the final release in both dpkg and RPM.
version=${1#v}
version=${version/-/\~}
dist=$(cd "$2" && pwd -P)
license=$(cd "$(dirname "$0")/../.." && pwd -P)/LICENSE
stage=$(mktemp -d /tmp/psh-linux.XXXXXXXX)
trap '[[ $stage == /tmp/psh-linux.???????? && -d $stage && ! -L $stage ]] && rm -rf -- "$stage"' EXIT

for arch in amd64 arm64; do
  case $arch in
    amd64) rpmarch=x86_64; machine='Advanced Micro Devices X86-64' ;;
    arm64) rpmarch=aarch64; machine='AArch64' ;;
  esac
  input="$dist/psh-linux-$arch"
  [[ -f $input && ! -L $input ]] || { echo "Missing binary: $input" >&2; exit 1; }
  readelf -h "$input" | grep -F "$machine" >/dev/null
  work="$stage/$arch"
  root="$work/deb"
  mkdir -p "$root/DEBIAN" "$work/SOURCES" "$work/rpm-check"
  install -Dm755 "$input" "$root/usr/bin/psh"
  install -Dm644 "$license" "$root/usr/share/doc/polarskillshub/copyright"
  cat >"$root/DEBIAN/control" <<EOF
Package: polarskillshub
Version: $version-1
Section: utils
Priority: optional
Architecture: $arch
Depends: git (>= 1:2.30)
Maintainer: PolarSkillsHub contributors <leonlee233@users.noreply.github.com>
Description: Personal Git-backed Agent Skills library CLI
 Save and install reviewed skills across machines with psh.
EOF
  deb="$dist/psh-linux-$arch.deb"
  dpkg-deb --root-owner-group --build "$root" "$deb"
  [[ $(dpkg-deb -f "$deb" Architecture) == "$arch" && $(dpkg-deb -f "$deb" Version) == "$version-1" ]]
  dpkg-deb -x "$deb" "$work/deb-check"
  cmp "$license" "$work/deb-check/usr/share/doc/polarskillshub/copyright"

  # Package the exact cross-built binary: no stripping, debug packages or scriptlets.
  install -m755 "$input" "$work/SOURCES/psh"
  install -m644 "$license" "$work/SOURCES/LICENSE"
  cat >"$work/psh.spec" <<'SPEC'
%global debug_package %{nil}
%global __os_install_post %{nil}
%global _build_id_links none
Name: polarskillshub
Version: %{psh_version}
Release: 1
Summary: Personal Git-backed Agent Skills library CLI
License: MIT
Requires: git >= 2.30
Source0: psh
Source1: LICENSE

%description
Save and install reviewed skills across machines with psh.

%install
install -Dm755 %{SOURCE0} %{buildroot}/usr/bin/psh
install -Dm644 %{SOURCE1} %{buildroot}/usr/share/licenses/polarskillshub/LICENSE

%files
/usr/bin/psh
%license /usr/share/licenses/polarskillshub/LICENSE
SPEC
  rpmbuild --target "$rpmarch" --define "_topdir $work" --define "psh_version $version" -bb "$work/psh.spec"
  rpmfile="$dist/psh-linux-$arch.rpm"
  install -m644 "$work/RPMS/$rpmarch/polarskillshub-$version-1.$rpmarch.rpm" "$rpmfile"
  [[ $(rpm -qp --qf '%{ARCH} %{VERSION}-%{RELEASE}' "$rpmfile") == "$rpmarch $version-1" ]]
  (cd "$work/rpm-check" && rpm2cpio "$rpmfile" | cpio --quiet -id --no-absolute-filenames)
  cmp "$license" "$work/rpm-check/usr/share/licenses/polarskillshub/LICENSE"

  for format in deb rpm; do
    exe="$work/$format-check/usr/bin/psh"
    cmp "$input" "$exe"
    [[ -x $exe ]]
    if [[ $(uname -m) == "$rpmarch" ]]; then
      [[ $("$exe" version) == "psh $1" ]]
    fi
  done
  echo "Verified $arch DEB and RPM payloads (unsigned)"
done
