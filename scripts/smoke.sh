#!/usr/bin/env bash
# Run the packaged program against two disposable homes and a file-only remote.
set -euo pipefail
cli=${1:?Usage: bash scripts/smoke.sh PATH_TO_PSH}
tmp=$(mktemp -d /tmp/psh-smoke.XXXXXXXX)
trap '[[ $tmp == /tmp/psh-smoke.???????? && -d $tmp && ! -L $tmp ]] && rm -rf -- "$tmp"' EXIT
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1 GIT_ALLOW_PROTOCOL=file GIT_TERMINAL_PROMPT=0
export GIT_AUTHOR_NAME=Demo GIT_COMMITTER_NAME=Demo
export GIT_AUTHOR_EMAIL=demo@example.invalid GIT_COMMITTER_EMAIL=demo@example.invalid
device() {
  export HOME="$tmp/$1" USERPROFILE="$tmp/$1" DSH_HOME="$tmp/$1/dsh" PSH_ROOT="$tmp/$1/library"
  mkdir "$HOME"
}
device laptop
git -c core.hooksPath=/dev/null init -q --bare -b main "$tmp/private.git"
"$cli" doctor
"$cli" init "$tmp/private.git"
"$cli" doctor
"$cli" save examples/review-notes --profile work --dry-run
test -z "$(git --git-dir="$tmp/private.git" for-each-ref)"
"$cli" save examples/review-notes --profile work
device workstation
"$cli" init "$tmp/private.git"
"$cli" use work --agent dsh --dry-run
test ! -e "$DSH_HOME/skills/review-notes"
"$cli" use work --agent dsh
for file in SKILL.md references/template.md; do
  cmp "examples/review-notes/$file" "$DSH_HOME/skills/review-notes/$file"
done
"$cli" status --agent dsh
