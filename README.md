<p align="center"><img src="docs/banner.svg" width="100%" alt="PolarSkillsHub"></p>

<h1 align="center">PolarSkillsHub · PSH</h1>
<p align="center"><strong>Bring your skills to a new machine. Leave the unrelated ones out of your agent.</strong></p>
<p align="center">
  <a href="https://github.com/leonlee233/PolarSkillsHub/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/leonlee233/PolarSkillsHub/actions/workflows/ci.yml/badge.svg?branch=main"></a>
  <a href="CHANGELOG.md"><img alt="v0.1 alpha" src="https://img.shields.io/badge/v0.1-alpha-336586"></a>
  <a href="LICENSE"><img alt="MIT" src="https://img.shields.io/badge/license-MIT-239881"></a>
</p>
<p align="center"><a href="README.zh-CN.md">简体中文</a> · <a href="#try-it-locally">Try it locally</a> · <a href="#use-your-private-repository">Quick start</a> · <a href="docs/guide.md">CLI guide</a> · <a href="#roadmap">Roadmap</a></p>

PSH is an open-source command-line tool for **your own private library of [Agent Skills](https://agentskills.io/specification)**. Save a skill once, group it by task, and install it where you work with Claude Code, Codex or DeepSeek Harness. Your Git host stores the history. PSH needs no account, hosted service or background process.

```sh
# Laptop: keep one reviewed skill in your private library
psh save ./review-notes --profile work

# Workstation: refresh the library, then apply only the work profile
psh sync
psh use work --agent claude --project . --dry-run
```

**The distinction that matters:** cloning the library gets you every file. Installing a profile exposes only selected copies to the chosen destination. Your agent decides what it discovers and when it reads the instructions.

## Try it locally

**Alpha: build from source for now.** No signed installer has been published. The [release checklist](docs/release-todo.md) tracks macOS, Windows and Linux packages separately from signing and publication. [Verify a download or upgrade →](docs/releases.md)

Build with **Go 1.23+** and **Git 2.30+**. The resulting `psh` binary needs Git, not Go. The following macOS/Linux demo uses a temporary Git identity, local remote and disposable project. No GitHub account or real agent installation is needed.

```sh
git clone https://github.com/leonlee233/PolarSkillsHub.git
cd PolarSkillsHub
go build -o psh ./cmd/psh
./psh version

# Two checkouts, one local remote. No changes to your agent home.
(
  set -e
  demo=$(mktemp -d)
  export HOME="$demo" GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null GIT_ALLOW_PROTOCOL=file
  export GIT_AUTHOR_NAME=Demo GIT_COMMITTER_NAME=Demo
  export GIT_AUTHOR_EMAIL=demo@example.invalid GIT_COMMITTER_EMAIL=demo@example.invalid
  git init -q --bare -b main "$demo/private.git"
  git init -q "$demo/project"
  export PSH_ROOT="$demo/laptop"
  ./psh doctor
  ./psh init "$demo/private.git"
  ./psh save examples/review-notes --profile work
  export PSH_ROOT="$demo/workstation"
  ./psh init "$demo/private.git"
  ./psh use work --agent claude --project "$demo/project" --dry-run
  ./psh use work --agent claude --project "$demo/project"
  ./psh status --agent claude --project "$demo/project"
  echo "Inspect the restored skill under $demo/project/.claude/skills/review-notes"
)
```

Expect `review-notes` to report `ok`, with its reference template alongside the instructions. Move `psh` onto your `PATH` for the commands below. On Windows build with `go build -o psh.exe ./cmd/psh` and use `./psh.exe` from PowerShell.

## Use your private repository

Start with `psh init` in a terminal. Paste the address of a **dedicated private Git repository** on GitHub or your own server, or type `new` to create one under your GitHub account using an authenticated GitHub CLI (`gh`). Confirm with `yes`. For an existing repository, check visibility yourself. For scripts, use `psh init REMOTE` instead. Neither mode uploads, links skills or starts a service.

Configure your Git author identity and SSH or a credential helper first. Never put tokens in a URL or use the public PSH repository as your library. `psh doctor` checks your local setup, not network access. `psh update` checks GitHub for releases; it never installs anything.

### 1. Save one skill

```sh
psh init                               # skip if already connected
psh doctor
psh scan                               # paths only; nothing uploaded
psh save examples/review-notes --profile work --dry-run
psh save examples/review-notes --profile work
```

The last command commits **and pushes** the bundle and profile. Replace the example with a directory containing `SKILL.md` plus attachments, or a standalone Markdown skill. Review all files first. Prefer to inspect a commit before uploading? Use `--local`, review with `git -C ~/.psh/library show HEAD`, then `psh push`.

### 2. Restore on another machine

```sh
psh init git@github.com:YOUR_ACCOUNT/private-skills.git
psh profile
psh show review-notes
psh use work --agent dsh --dry-run
psh use work --agent dsh
```

`use` reconciles **all PSH-managed skills at that destination**. It removes unchanged managed copies outside the profile. To add just one without pruning others, run `psh install review-notes --agent dsh` instead. Existing unmanaged skills and edited copies block conflicting changes.

### 3. Keep each project focused

```sh
psh sync                                  # fast-forward cache only
psh search review
psh install review-notes --agent codex --project . --dry-run
psh status --agent dsh
```

`--project` takes a Git checkout root. Without it, installs are user-wide. On real project installs PSH adds local Git exclusions for individual skill directories and refuses tracked destinations. Exclusions are not access control. [See profiles, device notes and recovery →](docs/guide.md)

| Target | User destination | Project destination |
| --- | --- | --- |
| [Claude Code](https://code.claude.com/docs/en/skills) · `claude` | `~/.claude/skills/` | `.claude/skills/` |
| [Codex](https://developers.openai.com/codex/skills) · `codex` | `~/.agents/skills/` | `.agents/skills/` |
| DeepSeek Harness · `dsh` | `$DSH_HOME/skills/` or `~/.dsh/skills/` | `.dsh/skills/` |

**Codex and DSH can both discover `.agents/skills/`.** These are file destinations, not isolated runtimes. PSH does not translate platform-specific instructions or test that the agent can run them. Profiles are selection lists, not permissions. Use separate repositories and credentials for separate trust domains.

[Check discovery and two-way sync with the real Codex CLI](docs/guide.md#check-codex-discovery-locally) using disposable libraries on Linux or macOS. The guide also has a no-model check of a PSH-installed shared project skill with installed DSH and Codex readers. Neither check starts a model turn.

## Optional: keep selected edits in sync

**Check the exact binary first.** This unreleased source build reports `psh 0.1.0-alpha.2-dev`. Run `./psh notify --help` from the build directory. If your plugin's executable reports `unknown command`, point it to the absolute path of this build instead of the older snapshot CLI on `PATH`. [Try a local notification without connecting your account →](docs/guide.md#try-a-notification-locally)

`psh status` distinguishes a **candidate** (a local reminder, not permission to upload) from a **link** (permission to sync edits via `notify` or `watch`). `save` publishes a snapshot by default; it does **not** link the original. Dismiss a candidate with `psh untrack NAME` to keep the file but remove the reminder.

For a **single Markdown skill** already saved and published, run this on each device where the user-wide source matches the saved version. The example assumes a skill called `review`; the bundled `review-notes` example has attachments and uses the manual workflow instead.

```sh
psh track review --agent dsh --profile work --dry-run
psh track review --agent dsh --profile work
psh watch --once                # real two-way sync, not a preview
psh status
```

Run `psh watch` for ongoing checks, or explicitly enable `psh service start` on macOS. On Linux with a systemd user manager, the same command is available as a source preview; see [Linux service notes](docs/releases.md#linux-user-service-source-preview). Edits to linked files can be pushed without further approval; remote changes can replace unchanged local instructions. Trust both ends. If both changed differently, PSH keeps both versions for review. `psh service stop` stops the login watcher; `psh untrack review` disconnects the file without deleting it.

An agent or the [PolarMemory plugin for DSH](https://github.com/leonlee233/PolarMemory) can call `psh notify PATH` after finishing a memory edit. PSH only needs the skill path, not the conversation. [Setup, timing and conflict recovery →](docs/guide.md#selected-sync)

## One source, local differences

```text
Private Git library                         This machine only
├── skills/review-notes/                    ├── Optional device notes
│   ├── SKILL.md                            ├── Ownership records per destination
│   └── references/template.md              └── Installed copies for each agent
└── profiles/work.yaml
```

Keep portable instructions in Git and put machine-specific paths or commands in a [local note](docs/guide.md#device-notes). PSH appends that note to the installed copy and blocks reimport of marked copies. Never store credentials in either location. Filename and token checks are heuristic; they cannot replace review. See [Security](SECURITY.md).

**Prefer natural language?** The optional [management skill](skills/manage-psh/SKILL.md) guides an agent through previews and confirmations using the same CLI. It is not installed automatically. [Setup instructions →](docs/guide.md#management-skill)

## Roadmap

| Milestone | Focus | Status |
| --- | --- | --- |
| **v0.1** | Save, restore and switch profiles; Git sync, local device notes and conflict checks | Alpha on `main` |
| **Distribution** | [Native installers, signing, first run and upgrades](docs/release-todo.md) | In progress |
| **v0.2** | Review file-level changes, pin revisions and simplify rollback | Proposed |
| **v0.3** | Platform-specific variants and compatibility checks | Proposed |

Priorities beyond v0.1 are open for discussion. Tell us [which workflow still takes too many steps](https://github.com/leonlee233/PolarSkillsHub/issues) using synthetic examples, not private skill content.

[Contributing](CONTRIBUTING.md) · [Changelog](CHANGELOG.md) · [Security policy](SECURITY.md) · [MIT license](LICENSE)
