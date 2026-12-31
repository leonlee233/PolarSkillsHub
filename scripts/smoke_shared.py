#!/usr/bin/env python3
"""Check native DSH and Codex readers on the same disposable project skill.

Does not call a model, read a profile, touch an agent's real skill directory,
or create a PSH library. It exercises the shared `.agents/skills` file format.
"""
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile

from smoke_codex import check, skills


def exercise(codex, electron, dsh_install, probe, root):
    codex_home, dsh_home = root / 'codex-home', root / 'dsh-home'
    for directory in (codex_home, dsh_home):
        directory.mkdir(mode=0o700)
    project = dsh_home / 'project'
    (project / '.git').mkdir(parents=True)
    skill = project / '.agents/skills/shared-synthetic'
    skill.mkdir(parents=True)
    manifest = skill / 'SKILL.md'
    manifest.write_text('---\nname: shared-synthetic\ndescription: Shared test only\n---\nFirst synthetic body.\n')

    def dsh():
        env = dict(PATH=os.defpath, HOME=str(root), DSH_HOME=str(dsh_home),
                   DSH_INSTALL_DIR=dsh_install, ELECTRON_RUN_AS_NODE='1',
                   TMPDIR=str(root), TMP=str(root), TEMP=str(root))
        result = subprocess.run([electron, str(probe), str(dsh_home)], env=env,
                                stdout=subprocess.PIPE, stderr=subprocess.PIPE,
                                text=True, timeout=20, check=True)
        info = json.loads(result.stdout)
        check(info['versions']['dsh'].startswith('0.4.'), f"Unexpected DSH runtime: {info['versions']}")
        scan, _ = info['results']
        check(scan['complete'] and not scan['shadowed'], f'DSH scan was incomplete: {scan}')
        return scan

    def expect(body):
        codex_env = dict(HOME=str(root), CODEX_HOME=str(codex_home), PATH=os.environ['PATH'],
                         TMPDIR=str(root), TMP=str(root))
        found = [s for s in skills(codex, codex_env, project) if s['name'] == 'shared-synthetic']
        check(len(found) == 1, f'Codex shared skill count: {found}')
        item, = found
        check(item['enabled'] and item['scope'] == 'repo' and
              Path(item['path']).resolve() == manifest and item['description'] == 'Shared test only',
              f'Wrong Codex skill metadata: {item}')
        scan = dsh()
        listed = [s for s in scan['skills'] if s['name'] == 'shared-synthetic']
        check(len(listed) == 1, f'DSH shared skill count: {listed}')
        item, = listed
        check(item['source'] == 'project-agents' and item['provider'] == 'psh-smoke-filesystem'
              and Path(item['path']).resolve() == manifest and item['description'] == 'Shared test only',
              f'Wrong DSH skill metadata: {item}')
        loaded = [v for v in scan['loaded'] if v['name'] == 'shared-synthetic']
        check(len(loaded) == 1 and loaded[0]['content'] == body and Path(loaded[0]['path']).resolve() == manifest,
              f'Wrong DSH body: {loaded}')

    expect('First synthetic body.')
    print('PASS: both real local readers discover the same disposable project skill')
    manifest.write_text(manifest.read_text() + '\nA second synthetic revision.\n')
    expect(manifest.read_text().split('---\n', 2)[2].strip())
    print('PASS: both readers see the changed body from the same file')
    manifest.unlink()
    scan = dsh()
    check(scan['complete'] and not scan['shadowed'], f'DSH scan incomplete after removal: {scan}')
    check(not any(s['name'] == 'shared-synthetic' and s['source'] == 'project-agents'
                  for s in scan['skills']), 'DSH kept removed project skill')
    codex_env = dict(PATH=os.environ['PATH'], HOME=str(root), CODEX_HOME=str(codex_home),
                     TMPDIR=str(root), TMP=str(root))
    check(not any(s['name'] == 'shared-synthetic' for s in skills(codex, codex_env, project)),
          'Codex kept removed skill')
    print('PASS: both readers lose the removed project skill in a fresh scan')


if __name__ == '__main__':
    if len(sys.argv) != 2 or not shutil.which('codex'):
        sys.exit('Usage: python3 scripts/smoke_shared.py PATH_TO_ELECTRON '
                 '(requires Codex CLI, DSH_INSTALL_DIR and installed DSH 0.4)')
    electron = Path(sys.argv[1]).resolve(strict=True)
    install = os.environ.get('DSH_INSTALL_DIR')
    if not install:
        sys.exit('Set DSH_INSTALL_DIR to the installed @deepseek-ai/dsh directory')
    probe = Path(__file__).with_name('probe_dsh_skills.mjs')
    with tempfile.TemporaryDirectory(prefix='psh-shared-') as temp:
        root = Path(temp).resolve(strict=True)
        root.chmod(0o700)
        exercise(shutil.which('codex'), electron, install, probe, root)
