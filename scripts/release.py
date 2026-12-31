#!/usr/bin/env python3
"""Build portable archives and verify the exact set of public release assets."""
import argparse
import hashlib
import re
import sys
import tarfile
import zipfile
from pathlib import Path

TAG = re.compile(r'v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-(alpha|beta|rc)\.([1-9]\d*))?', re.ASCII)
ARCHES = ('amd64', 'arm64')
PLATFORMS = ('darwin', 'linux', 'windows')
DOCS = ('LICENSE', 'README.md', 'README.zh-CN.md')


def receipt(tag, signing=None):
    m = TAG.fullmatch(tag)
    if not m:
        raise ValueError('expected vX.Y.Z or vX.Y.Z-{alpha,beta,rc}.N')
    major, minor, patch, stage, number = m.groups()
    # Keep MSI and PKG upgrades monotonic, including the transition to stable.
    if max(int(major), int(minor)) > 255 or int(patch) > 64 or int(number or 0) > 249:
        raise ValueError('maximum version v255.255.64; prerelease number 1..249')
    if signing is not None:
        if signing not in ('preview', 'signed') or (not stage and signing != 'signed'):
            raise ValueError('choose preview or signed; stable releases require signing')
    offset = {'alpha': 0, 'beta': 250, 'rc': 500, None: 999}[stage]
    return f'{major}.{minor}.{int(patch) * 1000 + offset + int(number or 0)}'


def names(system, arch):
    stem = f'psh-{system}-{arch}'
    if system == 'windows':
        return stem + '.exe', stem + '.zip', 'psh.exe'
    return stem, stem + '.tar.gz', 'psh'


def archive(system, dist):
    for arch in ARCHES:
        raw, packed, exe = names(system, arch)
        members = [(dist / raw, exe)] + [(Path(name), name) for name in DOCS]
        if system == 'windows':
            with zipfile.ZipFile(dist / packed, 'x', zipfile.ZIP_DEFLATED) as z:
                for source, dest in members:
                    z.write(source, dest)
        else:
            with tarfile.open(dist / packed, 'x:gz') as t:
                for source, dest in members:
                    meta = t.gettarinfo(str(source), arcname=dest)
                    meta.uid = meta.gid = 0
                    meta.uname = meta.gname = ''
                    meta.mode = 0o755 if dest == exe else 0o644
                    with source.open('rb') as data:
                        t.addfile(meta, data)


def assets():
    result = {'psh-macos-universal.pkg'}
    for arch in ARCHES:
        result.update((f'psh-windows-{arch}.msi', f'psh-linux-{arch}.deb', f'psh-linux-{arch}.rpm'))
        for system in PLATFORMS:
            result.update(names(system, arch)[:2])
    return result


def check_archives(dist):
    for system in PLATFORMS:
        for arch in ARCHES:
            raw, packed, exe = names(system, arch)
            expected = {exe: (dist / raw).read_bytes(), **{n: Path(n).read_bytes() for n in DOCS}}
            if system == 'windows':
                with zipfile.ZipFile(dist / packed) as z:
                    valid = sorted(z.namelist()) == sorted(expected) and all(
                        z.read(name) == data for name, data in expected.items())
            else:
                with tarfile.open(dist / packed) as t:
                    valid = (sorted(t.getnames()) == sorted(expected) and t.getmember(exe).mode == 0o755
                             and all(t.getmember(n).isfile() and t.extractfile(n).read() == data
                                     for n, data in expected.items()))
            if not valid:
                raise ValueError('unexpected archive contents: ' + packed)


def checksum(dist):
    expected = assets()
    actual = {p.name for p in dist.iterdir()}
    if actual != expected:
        raise ValueError('unexpected or missing assets: ' + ', '.join(sorted(actual ^ expected)))
    lines = []
    for name in sorted(expected):
        path = dist / name
        if path.is_symlink() or not path.is_file() or not path.stat().st_size:
            raise ValueError('invalid asset: ' + name)
        lines.append(hashlib.sha256(path.read_bytes()).hexdigest() + '  ' + name + '\n')
    check_archives(dist)
    with (dist / 'SHA256SUMS').open('xb') as manifest:
        manifest.write(''.join(lines).encode('ascii'))
    print(f'Checked {len(lines)} assets and wrote SHA256SUMS')


def main():
    parser = argparse.ArgumentParser()
    sub = parser.add_subparsers(dest='command', required=True)
    for name in ('validate', 'receipt'):
        p = sub.add_parser(name)
        p.add_argument('tag')
        if name == 'validate':
            p.add_argument('signing')
    p = sub.add_parser('archive')
    p.add_argument('system', choices=PLATFORMS)
    p.add_argument('dist', type=Path)
    sub.add_parser('checksum').add_argument('dist', type=Path)
    args = parser.parse_args()
    if args.command == 'checksum':
        checksum(args.dist)
    elif args.command == 'archive':
        archive(args.system, args.dist)
    else:
        print(receipt(args.tag, getattr(args, 'signing', None)))


if __name__ == '__main__':
    try:
        main()
    except (OSError, ValueError, tarfile.TarError, zipfile.BadZipFile) as error:
        sys.exit(f'release: {error}')
