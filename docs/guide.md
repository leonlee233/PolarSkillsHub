# PSH field guide

[English](../README.md) · [简体中文](../README.zh-CN.md) · [Security](../SECURITY.md)

## Command reference

Run `psh version` for the build identifier and `psh help` for supported commands. Flags may come before or after arguments; separate flags and values with spaces. Set `PSH_ROOT` or pass `--root DIR` to select a different checkout (default: `~/.psh/library`). Use a fresh path per repository.

| Command | Effect |
| --- | --- |
| `init` | Terminal wizard: enter an existing private Git URL or local path, or type `new` for GitHub.com. Confirm with `yes`. No discovery, upload, linking or service startup. |
| `init REMOTE` | Non-interactive alternative. Clone a dedicated remote once. A new empty remote starts on `main`. A nonempty remote needs a valid default branch. |
| `doctor` | Local executable path, Git version, agent directories and, once connected, library, tracking, optional macOS or Linux service status and Git commit identity availability. Service diagnostics are read-only. No credential check or remote probe. |
| `update` | Anonymously query the latest 30 public GitHub releases. Stable builds skip prereleases. No download, self-replacement or restart. [Verify and upgrade](releases.md). |
| `scan [--agent A] [--project DIR]` | List paths in standard agent directories. `scan --agent dsh` checks the DSH-specific root; use `scan` to include `.agents`. |
| `save PATH [--profile NAME] [--update]` | Add to a profile (`default` if omitted); replacing different content requires `--update`. A replacement includes **all attachments** and affects every profile that references this skill. |
| `profile` / `profile NAME SKILL...` | List profiles, or replace one profile's membership with a nonempty list of existing names. |
| `list [--profile NAME]` / `search QUERY` / `show NAME` | Browse local descriptions, search plain text in manifests, or print one source manifest. |
| `push` / `sync` | Push all committed changes, or fast-forward from the current branch on `origin`. Neither updates installed files. |
| `track [SKILL...] --agent A --profile NAME` | Authorize two-way updates for these user-wide sources on this device. Omit names to select the profile's **current** members. |
| `notify PATH` | After a completed write, check just this linked edit against Git, or record an unlinked candidate locally. |
| `watch [--once]` | Run continuous checks in the foreground, or perform one real pass immediately. |
| `service start\|stop\|status` | Manage a macOS login watcher, or a Linux systemd user service (source preview), for this checkout. |
| `untrack SKILL...` | Forget links or candidates locally; keep originals and Git snapshots. |
| `install SKILL... --agent A` | Add or refresh only named copies. |
| `use PROFILE --agent A` | Reconcile the entire set managed by this library at this target, including removals. |
| `remove SKILL --agent A` | Uninstall a managed copy without changing the private library. |
| `status [--agent A]` | Show local Git status, links and candidates without fetching. With a target, also compare managed copies with the last install: `ok`, `missing`, `drift`. `ok` does not mean the latest revision is installed. |

Use `--dry-run` on `save`, profile edits, `install`, `use` or `remove`. Both `save` and profile edits normally commit **and push**. Pass `--local` to commit only. PSH refuses to publish a new change automatically if it detects earlier unpublished commits. Review history before `psh push`.

Install, use, remove and status accept `--project DIR` for a Git root. Local entries added to Git's `info/exclude` remain after removal. They do not protect against force-adding files, non-Git backups, other tools or changes to ignore rules. Use only trusted projects.

## Connect a library

`psh init` checks for Git 2.30+ and a free destination before setup. With `new`, an authenticated `gh` looks up your GitHub.com account. Only after confirmation does it request a private repository. PSH checks the returned owner, name and private visibility, then clones over HTTPS. Git must also have HTTPS access. If creation succeeds but cloning fails, check GitHub and retry with the existing address; PSH never deletes a remote. With any existing address, verify privacy yourself.

Use `psh doctor` before the first save. A missing library is normal before setup. To see local paths, run `psh scan` explicitly; to see existing collections use `psh profile`. Neither command uploads skills. [Preview a save or restore](../README.md#use-your-private-repository).

## Try a notification locally

Run this macOS/Linux example from the directory containing the newly built `./psh`. The older `0.1.0-alpha.1` snapshot CLI may still be on `PATH`. Check `notify --help` on the **same executable** your plugin will use; it works before `init`. Only a temporary local Git remote receives this example.

```sh
(
  set -e
  ./psh version
  ./psh notify --help
  demo=$(mktemp -d)
  export HOME="$demo" DSH_HOME="$demo/dsh" PSH_ROOT="$demo/library"
  export GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null GIT_ALLOW_PROTOCOL=file
  export GIT_AUTHOR_NAME=Demo GIT_COMMITTER_NAME=Demo
  export GIT_AUTHOR_EMAIL=demo@example.invalid GIT_COMMITTER_EMAIL=demo@example.invalid
  git init -q --bare -b main "$demo/private.git"
  ./psh init "$demo/private.git"
  mkdir -p "$DSH_HOME/skills"
  file="$DSH_HOME/skills/review.md"
  printf '%s\n' '---' 'name: review' 'description: Review changes' '---' 'Check the diff.' > "$file"
  ./psh notify "$file"
  ./psh status                    # 0 linked, 1 candidate; no Git commit
  ./psh save "$file" --profile work
  ./psh track review --agent dsh --profile work --dry-run
  ./psh track review --agent dsh --profile work
  printf '%s\n' 'Run tests.' >> "$file"
  ./psh notify "$file"            # uploads just this edit to the local remote
  ./psh status                    # 1 linked, 0 candidates
  ./psh show review               # ends with Run tests.
)
```

`save` alone leaves the reminder in place. `track` replaces it with a link. `Last full check` refers to a watcher pass, not a one-file notification or proof that a service is running. An original linked directly can have **zero managed installations**: `install` and `track` are separate operations.

## Check Codex discovery locally

With a recent Codex CLI on `PATH`, run `python3 scripts/smoke_codex.py ./psh` from a macOS or Linux checkout after building PSH. This optional integration test uses two temporary homes, a file-only Git remote and Codex's local `app-server` (`skills/list` with a fresh scan). It does not authenticate, start a model turn or execute skill instructions.

The test converts a DSH-style standalone Markdown skill to a Codex user bundle, checks changes in **both** directions and verifies removal. It also checks project-only discovery, an attachment and the bundled `manage-psh` skill. Discovery means Codex reports the expected path, scope, description and enabled state; it does not guarantee model selection or validate agent-specific instructions. Project scope does not isolate clients sharing the same directory.

On macOS, verify a shared `.agents/skills/<name>/SKILL.md` and its PSH project installation against local readers. Use a private temporary home, the installed Electron executable (not a second Node binary), and Codex CLI on `PATH`:

```sh
python3 scripts/smoke_shared.py ./psh "$DSH_NODE_EXECUTABLE"
```

The test uses a temporary Git remote, sender and receiver libraries, installs a synthetic project skill, and checks that a repeated preview leaves it byte-for-byte unchanged. It then scans the same installed file with the installed DSH registry and file provider and with local Codex. It compares each reader's path, scope, description and loaded body, then removes the file to verify both stop reporting it. It does not load a DSH profile, start a model turn, test two-way tracking or a `dsh`-target install, or check edits made outside PSH; `.dsh/skills/` is a separate destination from Codex's `.agents/skills/`.

## Selected sync

1. Review a user-level `<name>.md` or `<name>/SKILL.md` with matching frontmatter. Attachments, rendered device notes, ambiguous layouts and project copies are not eligible for tracking. Save and publish it first. On a second device, install the saved skill if no original exists. Run `psh sync` to refresh the cache; both copies must agree before linking. Review any mismatch rather than overwriting it.
2. Preview `psh track review --agent dsh --profile work --dry-run`, then repeat without `--dry-run` on each participating device. This pins one source per name, the branch and origin. The selection does not grow when a new file or profile member appears. Missing files and skills outside the saved profile stop syncing; deletion is not propagated. `track`, `untrack`, `notify` and `service` support `--dry-run`. `track` alone does not start a watcher.
3. Choose an event, a watcher, or both:
   - **Event:** a memory plugin or agent decides what to remember and writes the local skill first. Only after the complete edit, call `psh notify PATH` with that skill's path, not a transcript. No edit means no call. A linked edit is checked immediately, without waiting for a second sample. For unlinked skills only the name and path are recorded under `.git/psh` for `psh status`. Review, `save` if needed, then `track` to opt in, or `untrack` to dismiss. If the library is busy, retry the notification after the other operation ends. A watcher cannot discover a missed new candidate. No host plugin is installed by PSH.
   - **Watcher:** `psh watch` samples linked files every 30 seconds and waits for two matching samples before upload. It checks the remote at startup, on stable edits and every five minutes at rest. Use `psh watch --once` for an immediate pass without the stability wait. This also picks up edits made outside the plugin and downloads remote-only changes. On macOS, with a permanent binary location and noninteractive Git access, `psh service start` registers the watcher at login. On Linux with a systemd user manager it is a source preview, not yet accepted as a native login service. Inspect with `psh service status`; `psh service stop` unregisters it but does **not** disable `notify`. Use `untrack` to withdraw permission.
4. **Recovery:** use `psh status` to inspect local edits and issues. When both sides changed differently, back up both, compare the source with `psh show NAME` after refreshing the cache, and reconcile deliberately. To accept the library version, make the local file match it, then `psh watch --once`. To keep a merged version, review and publish it explicitly with `save --update` before reconciling. Stop the watcher and pause notifications during manual recovery. If a watcher push fails, keep the source intact: the next check recomputes from it. The watcher will not publish unrelated local commits.

An integration can set `PSH_NOTIFY_SHA256` for the `notify` child process only: use the lowercase SHA-256 hex digest of the exact bytes just written. PSH refuses a mismatched file before recording a candidate or syncing a link. This optional check does not grant permission to publish anything.

## Library format

The checkout contains `skills/<name>/SKILL.md` and optional attachments, plus `profiles/<name>.yaml` with a sorted `skills` list. Example:

```yaml
skills:
  - review-notes
```

Use `psh init`, not a manual clone: PSH records the format in local Git configuration. The top level accepts `skills`, `profiles`, `README.md`, `LICENSE` and `.gitignore`. Always use a dedicated repository. Set the remote default branch to `main` if your Git server does not do that after the first push.

- Names: 1–64 lowercase ASCII letters or digits with single internal hyphens. Windows device names are reserved. `description` must be a nonempty YAML string (up to 1,024 characters). Other fields and attachments are preserved, not translated.
- Limits: 1,024 files, 10 MiB each, 32 MiB per bundle, 64 KiB frontmatter and 240-byte relative paths. PSH rejects symlinks, empty subdirectories, nonportable paths, case collisions, some credential-like names and recognizable secret patterns. Regular `._*` and `.DS_Store` metadata is skipped.
- Importing a single `.md` file saves only that file as `SKILL.md`. Supply the parent bundle directory for attachments. Check relative paths and agent-specific features manually.
- Ownership hashes cover file names and bytes, not permission changes. Ownership state is local to the checkout; moving a project or deleting the library can orphan existing installations. Uninstall before moving or retiring a checkout.

## Device notes

Create `<library>/.git/psh/device/<name>.md` locally (create parent directories if needed). For instance, one device might say “Build in `~/work/app` using the local container”; another might say “Use the native SDK in `~/src/app`.” Reinstall to apply edits. The user and project copies on this device use the same note, up to 64 KiB. Notes are **visible to the agent**. Do not include secrets. Keep a separate backup; Git does not sync these notes or the local ownership records.

## Management skill

After reviewing [manage-psh](../skills/manage-psh/SKILL.md), put `psh` on `PATH`. From this source checkout you can explicitly save the management skill to your own library and install it, for example:

```sh
psh save skills/manage-psh --profile tools --dry-run
psh save skills/manage-psh --profile tools
psh install manage-psh --agent claude
```

Try: “Show me what switching this project to my work profile would change. Don't install anything yet.” Keep `manage-psh` in your chosen profile if you want it to survive `use` at the same destination. A user-wide install and a project-level profile use separate ownership records.

## Recovery

| Symptom | Safe next step |
| --- | --- |
| Manual save or profile push failed | Your commit remains local. Check the remote and Git authentication, review `git -C ~/.psh/library log -3 --stat`, then `psh push`. |
| Histories diverged | Inspect `git -C ~/.psh/library log --oneline --graph --all`. Reconcile deliberately with Git, verify the result, then push. PSH does not force or automatically merge diverged history. |
| Unmanaged conflict or drift | Back up the existing directory outside the agent root. Review the differences. Move it aside only after verifying the backup, then preview again. Do not reimport a rendered copy with device notes. |
| Wrong revision | Inspect Git history, revert the unwanted commit in the library with Git, review, then `psh push`. Other machines need `psh sync` and a fresh install or profile switch. |
| Skill not visible | Confirm the chosen path, agent discovery settings and frontmatter. Start a new session if needed. PSH checks files, not runtime loading. |
| Interrupted operation | Make a backup and confirm no PSH process is running. Inspect Git status, the `.git/psh.lock` directory and any staged backup directories before manual recovery. |
