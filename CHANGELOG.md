# Changelog

All notable changes to PolarSkillsHub are recorded here. This project is in pre-release development; Git history remains the source of truth until the first tagged release.

## Unreleased — v0.1 development

- Added an optional `psh init` wizard, local `psh doctor` diagnostics and a check-only `psh update`. `psh init REMOTE` still works in scripts.
- Added native installer builds, portable archives, explicit preview/signing modes and a tag-only draft workflow with checksums and provenance. See the [release checklist](docs/release-todo.md) for outstanding native verification and signing work. No signed installer has been published.
- Source builds now identify as `0.1.0-alpha.2-dev` to distinguish them from the earlier snapshot CLI. `status` separates local candidates, linked sources and managed installations and shows preview commands.
- Added opt-in two-way tracking for selected single-file skills, post-write notifications and local candidates, conflict reporting, a foreground watcher and an optional macOS login service.
- Added `psh` CLI for a user-owned Git library, explicit skill import, profile collections, fast-forward-only library sync, and explicit Claude Code/Codex/DSH installation destinations.
- Added conservative ownership-aware install, remove and project-scope behavior, dry-run previews, portable bundle validation and staged backups.
- Added bilingual project documentation, local bare-repository integration tests, cross-platform CI and tagged binary release workflow.
- No stable release has been published yet. Refer to Git commit IDs for exact contents.
