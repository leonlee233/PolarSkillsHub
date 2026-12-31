"""Run from the repository root: python3 -m unittest discover -s scripts."""
import hashlib
import tempfile
import unittest
from pathlib import Path

import release


class Packaging(unittest.TestCase):
    def test_tag_and_upgrade_order(self):
        versions = ['v0.1.0-alpha.1', 'v0.1.0-alpha.249', 'v0.1.0-beta.1',
                    'v0.1.0-rc.1', 'v0.1.0', 'v0.1.1-alpha.1', 'v0.2.0', 'v255.255.64']
        receipts = [tuple(map(int, release.receipt(v, 'signed').split('.'))) for v in versions]
        self.assertEqual(receipts, sorted(set(receipts)))
        self.assertEqual(release.receipt('v0.1.0-alpha.2', 'preview'), '0.1.2')
        for tag in ['v0.01.1', 'v2', 'v1.2.3-alpha.0', 'v1.2.3-alpha.250', 'v1.2.3-dev',
                    'v1.2.3\n', 'v1.2.3 -X foo', 'v1.2.65', 'v256.0.0', 'v1.256.0']:
            with self.assertRaises(ValueError, msg=tag):
                release.receipt(tag, 'signed')
        for mode in ['preview', '', 'yes']:
            with self.assertRaises(ValueError):
                release.receipt('v1.0.0', mode)

    def test_exact_final_set(self):
        with tempfile.TemporaryDirectory() as temp:
            dist = Path(temp)
            for name in release.assets():
                if not name.endswith(('.zip', '.tar.gz')):
                    (dist / name).write_bytes(name.encode())
            for system in release.PLATFORMS:
                release.archive(system, dist)
            for extra in ['personal.md', 'psh-old', '._psh']:
                path = dist / extra
                path.touch()
                with self.assertRaises(ValueError):
                    release.checksum(dist)
                path.unlink()
            raw = dist / 'psh-windows-amd64.exe'
            data = raw.read_bytes()
            raw.write_bytes(b'changed after archiving')
            with self.assertRaises(ValueError):
                release.checksum(dist)
            raw.unlink()
            with self.assertRaises(ValueError):
                release.checksum(dist)
            raw.write_bytes(data)
            release.checksum(dist)
            with self.assertRaises(ValueError):
                release.checksum(dist)  # never replace an existing manifest
            manifest = (dist / 'SHA256SUMS').read_text().splitlines()
            self.assertEqual(len(manifest), 19)
            for line in manifest:
                digest, name = line.split('  ')
                self.assertEqual(digest, hashlib.sha256((dist / name).read_bytes()).hexdigest())
