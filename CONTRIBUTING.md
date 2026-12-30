# Contributing to PolarSkillsHub

Thank you for helping build PSH. The project is early; please discuss substantial changes in an issue before opening a PR.

## Principles

- The public project ships no user's skill library. Keep tests and examples synthetic; never commit private Skills, customer data, tokens, local device paths, or screenshots that may reveal them.
- Keep the private-library workflow explicit. Do not introduce bulk upload, background sync, service-side content storage, or destructive overwrite without a separately discussed security design.
- Treat skill repositories as untrusted instruction content. Never execute a skill, run a source repo's Git hooks, or evaluate a repository script as part of ordinary PSH commands.
- Keep scenario collections distinct from access control and show which filesystem target a client may discover.
- Prefer small standard-library Go changes with focused acceptance tests. New dependencies require a clear security/maintenance case.

## Development

1. Use Go 1.26.x and Git. A Go workspace file, `replace`, and module root outside this directory are not supported.
2. Make tests hermetic: temporary directories, a local bare remote, environment-scoped Git config, and fake homes. Never use a real agent skill folder or user's Git credentials.
3. Run `go test ./...`, `go vet ./...`, and test on macOS, Linux and Windows when the change touches filesystem behavior.
4. Confirm README command examples match the executable and that `--dry-run` has no filesystem side effects.
5. Keep compatibility with tagged release assets and version injection.

## Pull requests

Explain the user-visible behavior, the security implications, supported client/OS assumptions, and tests run. Keep diffs focused. Documentation-only and CI changes are welcome. Do not promise roadmap items as shipped features.
