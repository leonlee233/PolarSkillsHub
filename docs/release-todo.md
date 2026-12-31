# From source checkout to first sync

[English](../README.md) · [简体中文](../README.zh-CN.md) · [Verification and release runbook](releases.md)

**当前阶段：三平台预览构建已通过，尚未签名发布。** 已在 macOS 展开通用包，用包内程序在两个临时目录间完成保存和恢复。下一步是在干净系统验证安装、升级和卸载。证书、公证、正式发布和包管理器上架独立验收。

Work in order. A checked box means there is an implementation with a repeatable check. A working build script is not a signed release. No installer may read skills, initialize a repository, register a service or enable uploads.

## 1 · Package the CLI — alpha.2

- [x] Produce a macOS Universal 2 package. Expand it in a temporary directory, check both architectures, the install path, executable mode and version. Include no install scripts.
- [x] Build portable archives for macOS, Linux and Windows on amd64 and arm64. Include the license and getting-started instructions.
- [x] Add [MSI](../packaging/windows/build.ps1) and [DEB/RPM](../packaging/linux/build.sh) packaging scripts with payload extraction and comparison.
- [x] Verify native builds, payload checks and the final 19-file manifest on macOS, Windows and Linux. Evidence for `872b615`: [three-OS tests](https://github.com/leonlee233/PolarSkillsHub/actions/runs/52897282990) and [unsigned preview](https://github.com/leonlee233/PolarSkillsHub/actions/runs/52897283121). These workflows do not run a system-wide install.
- [x] Run [Codex discovery and two-way sync](../scripts/smoke_codex.py) with the Linux x86-64 portable CLI (Codex 0.180.0) and the extracted macOS ARM64 CLI (Codex 0.166.0). A separate Mac → Linux → Mac Git bundle round trip preserved a synthetic UTF-8 skill and its Linux edit. No model invocation or system installation.
- [ ] Run the installed CLI on both CPU families on each OS. Cross-compilation and payload inspection do not establish runtime compatibility.
- [ ] Exercise fresh install, upgrade, uninstall and PATH precedence on disposable OS images; preserve the private library, plugin settings and login-service state.

## 2 · Verify and stage releases

- [x] Configure [CI](../.github/workflows/release.yml) to test before packaging. Require a versioned tag, complete asset set, final SHA-256 checksums and GitHub build provenance before creating a draft. Mark alpha/beta/rc releases as pre-releases.
- [x] Implement Developer ID binary signing, installer signing, notarization, stapling and Gatekeeper checks. Reject partial signing configurations.
- [x] Implement Windows Authenticode signing and verification for both executables and installers.
- [ ] Provision isolated signing identities, protect release tags and environments, and run signed builds. Never commit keys, passwords, private libraries or machine-specific configuration.
- [ ] Validate a draft on clean machines, verify provenance as a consumer and explicitly approve publication. Never promote an unsigned preview as a signed release.

## 3 · First run and upgrades — v0.2 track

- [x] Support `psh init` without breaking `psh init REMOTE`. Test cancellation, existing libraries and a temporary local remote. Never infer upload consent from discovery.
- [ ] Accept the Linux systemd user-service implementation with native manager tests, including restart/login lifecycle, failure recovery, stop after moving the executable and preservation of unrelated units. The source draft now has path/parse tests, native unit validation, and an isolated fake-manager lifecycle/rollback harness covering rollback refusal, ambiguous registration/disable errors, retries and foreign-unit preservation; it still lacks real user-manager acceptance. Do not treat it as an enrolled AMD service.
- [x] Add `psh doctor` for read-only diagnostics and actionable next steps. Do not print secrets or require a live remote.
- [x] Add an explicit update check with a trusted release link. Do not replace a running executable or restart services silently.
- [x] Test extracted CLI → first save → restore with attachments on a second simulated device ([smoke test](../scripts/smoke.sh)). Keep automatic tracking opt-in.
- [ ] Verify the optional `gh` creation path in a dedicated test account with consent. Test live update checks against the first published tag.
- [ ] Guide users through optional skill selection, tracking previews and separate service consent after setup. Add an explicit remote-access diagnostic, never an automatic credential probe.
- [ ] Offer a reviewed, verified upgrade path through a Homebrew tap and WinGet. Submit only after stable assets have immutable URLs and digests.
- [ ] Validate PolarMemory discovery of a trusted installer path, preserving explicit overrides. Bare-name discovery now includes `/usr/bin` and Windows Program Files after existing choices, with Node tests; actual signed-installer validation remains open.
