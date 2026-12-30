# PSH field guide

[English](../README.md) · [简体中文](../README.zh-CN.md) · [Security](../SECURITY.md)

## Command reference

Run `psh help` for the installed version. Flags may come before or after arguments; separate flags and values with spaces. Set `PSH_ROOT` or pass `--root DIR` to select a different checkout (default: `~/.psh/library`). Use a fresh path per repository.

| Command | Effect |
| --- | --- |
| `init REMOTE` | Clone a dedicated remote once. A new empty remote starts on `main`. A nonempty remote needs a valid default branch. |
| `scan [--agent A] [--project DIR]` | List paths in standard agent directories. `scan --agent dsh` checks the DSH-specific root; use `scan` to include `.agents`. |
| `save PATH [--profile NAME] [--update]` | Add to a profile (`default` if omitted); replacing different content requires `--update`. A replacement includes **all attachments** and affects every profile that references this skill. |
| `profile` / `profile NAME SKILL...` | List profiles, or replace one profile's membership with a nonempty list of existing names. |
| `list [--profile NAME]` / `search QUERY` / `show NAME` | Browse local descriptions, search plain text in manifests, or print one source manifest. |
| `push` / `sync` | Push all committed changes, or fast-forward from the current branch on `origin`. Neither updates installed files. |
| `install SKILL... --agent A` | Add or refresh only named copies. |
| `use PROFILE --agent A` | Reconcile the entire set managed by this library at this target, including removals. |
| `remove SKILL --agent A` | Uninstall a managed copy without changing the private library. |
| `status [--agent A]` | Show Git status. With a target, compare installed copies with the last install: `ok`, `missing`, `drift`. `ok` does not mean the latest revision is installed. |

Use `--dry-run` on `save`, profile edits, `install`, `use` or `remove`. Both `save` and profile edits normally commit **and push**. Pass `--local` to commit only. PSH refuses to publish a new change automatically if it detects earlier unpublished commits. Review history before `psh push`.

Install, use, remove and status accept `--project DIR` for a Git root. Local entries added to Git's `info/exclude` remain after removal. They do not protect against force-adding files, non-Git backups, other tools or changes to ignore rules. Use only trusted projects.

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
| Push failed or offline | Your commit remains local. Check the remote and Git authentication, review `git -C ~/.psh/library log -3 --stat`, then `psh push`. |
| Histories diverged | Inspect `git -C ~/.psh/library log --oneline --graph --all`. Reconcile deliberately with Git, verify the result, then push. PSH does not force or automatically merge diverged history. |
| Unmanaged conflict or drift | Back up the existing directory outside the agent root. Review the differences. Move it aside only after verifying the backup, then preview again. Do not reimport a rendered copy with device notes. |
| Wrong revision | Inspect Git history, revert the unwanted commit in the library with Git, review, then `psh push`. Other machines need `psh sync` and a fresh install or profile switch. |
| Skill not visible | Confirm the chosen path, agent discovery settings and frontmatter. Start a new session if needed. PSH checks files, not runtime loading. |
| Interrupted operation | Make a backup and confirm no PSH process is running. Inspect Git status, the `.git/psh.lock` directory and any staged backup directories before manual recovery. |
