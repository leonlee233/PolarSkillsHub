#!/usr/bin/env python3
"""Exercise PSH with Codex's real skills/list, without a model or a real library."""
import json
import os
from pathlib import Path
import shutil
import signal
import subprocess
import sys
import tempfile


def check(condition, message):
    if not condition:
        raise RuntimeError(message)


def skills(codex, env, project):
    # Each observation is a fresh local client. Never create a thread or start a turn.
    with subprocess.Popen([codex, 'app-server', '--stdio'], env=env, cwd=project,
                          stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                          stderr=subprocess.DEVNULL, text=True) as proc:
        def call(method, params=None, request_id=None):
            msg = {'method': method}
            if request_id is not None:
                msg.update(id=request_id, params=params)
            proc.stdin.write(json.dumps(msg) + '\n')
            proc.stdin.flush()
            if request_id is None:
                return
            for line in proc.stdout:
                reply = json.loads(line)
                if reply.get('id') == request_id:
                    check('result' in reply, f'Codex rejected {method}')
                    return reply['result']
            raise RuntimeError(f'Codex exited during {method}')

        try:
            signal.alarm(25)
            info = call('initialize', {'clientInfo': {'name': 'psh-smoke', 'version': '1'}}, 1)
            check(Path(info['codexHome']).resolve() == Path(env['CODEX_HOME']), 'Unexpected Codex home')
            call('initialized')
            result = call('skills/list', {'cwds': [str(project)], 'forceReload': True}, 2)
            entry, = result['data']
            check(Path(entry['cwd']).resolve() == project and not entry['errors'], 'Skill scan failed')
            return entry['skills']
        finally:
            signal.alarm(0)
            proc.stdin.close()
            try:
                proc.wait(timeout=5)
            except subprocess.TimeoutExpired:
                proc.kill()


def exercise(cli, codex, root):
    sender, receiver = root / 'sender', root / 'receiver'
    remote, project = root / 'library.git', receiver / 'project'
    for home in (sender, receiver):
        (home / '.codex').mkdir(parents=True)
    project.mkdir()

    def environment(home):
        return dict(PATH=os.environ['PATH'], HOME=str(home), USERPROFILE=str(home),
                    CODEX_HOME=str(home / '.codex'), DSH_HOME=str(home / '.dsh'),
                    PSH_ROOT=str(home / 'library'), GIT_ALLOW_PROTOCOL='file',
                    GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM='1', GIT_TERMINAL_PROMPT='0',
                    GIT_AUTHOR_NAME='Demo', GIT_COMMITTER_NAME='Demo',
                    GIT_AUTHOR_EMAIL='demo@example.invalid', GIT_COMMITTER_EMAIL='demo@example.invalid')

    def run(home, *args):
        subprocess.run(args, cwd=home, env=environment(home), timeout=25, check=True,
                       stdout=subprocess.DEVNULL)

    def expect(cwd, name, path=None, scope=None, description=None):
        listed = [s for s in skills(codex, environment(receiver), cwd) if s['name'] == name]
        check(len(listed) == int(path is not None), f'Unexpected discovery count: {name}, {len(listed)}')
        if path is not None:
            item, = listed
            check(item['enabled'] and item['scope'] == scope and Path(item['path']).resolve() == path
                  and item['description'] == description, f'Wrong scope, path, enablement or description: {name}')

    git = ['git', '-c', 'core.hooksPath=' + os.devnull, 'init', '-q', '-b', 'main']
    run(sender, *git, '--bare', remote)
    run(receiver, *git, project)
    run(sender, cli, 'init', remote)
    name = 'psh-portable-check'
    source = sender / '.dsh/skills' / (name + '.md')
    source.parent.mkdir(parents=True)
    source.write_text(f'---\nname: {name}\ndescription: Portable note A\n---\nSynthetic fixture.\n')
    target = receiver / '.agents/skills' / name / 'SKILL.md'
    run(sender, cli, 'save', source, '--profile', 'work')
    run(sender, cli, 'track', name, '--agent', 'dsh', '--profile', 'work')
    run(receiver, cli, 'init', remote)
    run(receiver, cli, 'use', 'work', '--agent', 'codex', '--dry-run')
    check(not target.exists(), 'Preview wrote a skill')
    expect(project, name)
    run(receiver, cli, 'use', 'work', '--agent', 'codex')
    expect(project, name, target, 'user', 'Portable note A')
    check(source.read_bytes() == target.read_bytes(), 'Initial copy differs')
    print('PASS: dry run, DSH-layout Markdown -> Codex user skill')

    run(receiver, cli, 'track', name, '--agent', 'codex', '--profile', 'work')
    source.write_text(source.read_text().replace('note A', 'note B'))
    run(sender, cli, 'notify', source)
    run(receiver, cli, 'watch', '--once')
    expect(project, name, target, 'user', 'Portable note B')
    target.write_text(target.read_text().replace('note B', 'note C'))
    run(receiver, cli, 'notify', target)
    run(sender, cli, 'watch', '--once')
    check(source.read_bytes() == target.read_bytes() and 'note C' in source.read_text(), 'Return sync failed')
    run(receiver, cli, 'untrack', name)
    run(receiver, cli, 'remove', name, '--agent', 'codex')
    expect(project, name)
    print('PASS: two-way linked updates, untrack and user removal')

    bundle = sender / 'psh-project-check'
    (bundle / 'references').mkdir(parents=True)
    (bundle / 'SKILL.md').write_text(f'---\nname: {bundle.name}\ndescription: Project note\n---\nSee [note](references/note.md).\n')
    (bundle / 'references/note.md').write_text('Synthetic attachment.\n')
    run(sender, cli, 'save', bundle, '--profile', 'project')
    run(receiver, cli, 'sync')
    scope = ['--agent', 'codex', '--project', project]
    run(receiver, cli, 'install', bundle.name, *scope)
    installed = project / '.agents/skills' / bundle.name
    expect(project, bundle.name, installed / 'SKILL.md', 'repo', 'Project note')
    expect(receiver, bundle.name)
    for file in ('SKILL.md', 'references/note.md'):
        check((installed / file).read_bytes() == (bundle / file).read_bytes(), 'Bundle differs')
    run(receiver, cli, 'remove', bundle.name, *scope)
    expect(project, bundle.name)
    print('PASS: project skill, attached note, scope isolation and project removal')

    manager = Path(__file__).resolve().parents[1] / 'skills/manage-psh/SKILL.md'
    run(sender, cli, 'save', manager, '--profile', 'tools')
    run(receiver, cli, 'sync')
    run(receiver, cli, 'install', 'manage-psh', *scope)
    copy = project / '.agents/skills/manage-psh/SKILL.md'
    check(copy.read_bytes() == manager.read_bytes(), 'Management skill changed')
    description = next(line for line in manager.read_text().splitlines() if line.startswith('description: '))
    expect(project, 'manage-psh', copy, 'repo', description[len('description: '):])
    print('PASS: bundled manage-psh skill enabled in Codex')


if __name__ == '__main__':
    if len(sys.argv) != 2 or not shutil.which('codex'):
        sys.exit('Usage: python3 scripts/smoke_codex.py PATH_TO_PSH (requires Codex CLI on PATH)')

    def timeout(*_):
        raise TimeoutError('Codex app-server timed out')

    signal.signal(signal.SIGALRM, timeout)
    with tempfile.TemporaryDirectory(prefix='psh-codex-') as temp:
        exercise(Path(sys.argv[1]).resolve(strict=True), shutil.which('codex'), Path(temp).resolve())
