#!/usr/bin/env python3
"""Check native DSH/Codex readers and PSH project install in disposable storage.

Does not call a model, read a profile, touch an agent's real skill directory,
or connect the default library. It creates temporary sender/receiver libraries,
the shared `.agents/skills` format, and managed project copies. It does not
track a project source.
"""
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tempfile

from smoke_codex import check, skills


def exercise(cli, codex, electron, dsh_install, probe, root):
    codex_home, dsh_home = root / 'codex-home', root / 'dsh-home'
    library = root / 'projects'
    cli_home = root / 'psh-home'
    for directory in (codex_home, dsh_home, library, cli_home):
        directory.mkdir(mode=0o700)
    project = dsh_home / 'sample-project'
    project.mkdir()
    skill = root / 'source/shared-synthetic'
    skill.mkdir(parents=True)
    manifest = skill / 'SKILL.md'
    manifest.write_text('---\nname: shared-synthetic\ndescription: Shared test only\n---\nFirst synthetic body.\n')
    remote = library / 'private.git'

    def environment():
        return dict(PATH=os.environ['PATH'], HOME=str(cli_home), PSH_ROOT=str(library / 'receiver'),
                    TMPDIR=str(root), TMP=str(root), TEMP=str(root), GIT_ALLOW_PROTOCOL='file',
                    GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM='1', GIT_TERMINAL_PROMPT='0',
                    GIT_AUTHOR_NAME='Fixture', GIT_COMMITTER_NAME='Fixture',
                    GIT_AUTHOR_EMAIL='fixture@example.invalid', GIT_COMMITTER_EMAIL='fixture@example.invalid')

    def run(*args):
        result = subprocess.run(args, cwd=cli_home, env=environment(), stdout=subprocess.PIPE,
                                stderr=subprocess.PIPE, text=True, timeout=25)
        return result

    def successful(*args):
        result = run(*args)
        check(result.returncode == 0, f'Command failed: {args[:3]}: {result.stdout} {result.stderr}')
        return result.stdout

    def psh(*args):
        successful(cli, *args)

    def git(directory, *args):
        return successful('git', '-c', 'core.hooksPath=' + os.devnull, '-C', str(directory), *args)

    git(project, 'init', '-q', '-b', 'main')
    git(library, 'init', '-q', '--bare', '-b', 'main', remote)
    psh('init', remote, '--root', str(library / 'sender'))
    psh('save', skill, '--profile', 'work', '--root', str(library / 'sender'))
    psh('init', remote, '--root', str(library / 'receiver'))
    manifest = project / '.agents/skills/shared-synthetic/SKILL.md'
    scoped = ['--agent', 'codex', '--root', str(library / 'receiver'), '--project', project]
    psh('install', 'shared-synthetic', *scoped)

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
    managed = manifest.read_bytes()
    second_install = run(cli, 'install', 'shared-synthetic', *scoped, '--dry-run')
    check(second_install.returncode == 0 and manifest.read_bytes() == managed,
          'PSH preview changed the installed project skill')
    print('PASS: PSH install preview keeps the managed project skill')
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
    if len(sys.argv) != 3 or not shutil.which('codex'):
        sys.exit('Usage: python3 scripts/smoke_shared.py PATH_TO_PSH PATH_TO_ELECTRON '
                 '(requires Codex CLI, DSH_INSTALL_DIR and installed DSH 0.4)')
    cli = Path(sys.argv[1]).resolve(strict=True)
    electron = Path(sys.argv[2]).resolve(strict=True)
    install = os.environ.get('DSH_INSTALL_DIR')
    if not install:
        sys.exit('Set DSH_INSTALL_DIR to the installed @deepseek-ai/dsh directory')
    probe = Path(__file__).with_name('probe_dsh_skills.mjs')
    with tempfile.TemporaryDirectory(prefix='psh-shared-') as temp:
        root = Path(temp).resolve(strict=True)
        root.chmod(0o700)
        exercise(cli, shutil.which('codex'), electron, install, probe, root)
