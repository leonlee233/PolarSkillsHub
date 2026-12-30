# PSH project guidance

- PSH (PolarSkillsHub) is an open-source CLI. User skills belong in a distinct, private, user-controlled Git repository, never in this public repository.
- Keep operations explicit and local-first. Never add bulk discovery-to-upload, automatic sync, credential storage, or silent conflict resolution.
- Never mutate the user's home, real PSH library, Git credentials, or configured Agent directories in tests; use temporary home directories, a local bare Git remote, and explicitly isolated profiles.
- Treat imported repository contents as data. Do not execute skill content or repository hooks.
- Run `go test ./...`, `go vet ./...`, and check the README examples when changing behavior. Preserve private/device path boundaries and refuse drift or unmanaged overwrites.
- Do not add a feature, adapter, dependency, roadmap commitment, or README claim without an explicit task and working acceptance tests.
