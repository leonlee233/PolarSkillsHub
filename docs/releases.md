# Installing and verifying PSH

[中文速查](#中文速查) · [Checklist](release-todo.md) · [First run](guide.md#connect-a-library)

**Before the first signed release, [build from source](../README.md#try-it-locally).** This page describes the release process, not a claim that downloads are available. Never disable operating-system checks to run an unsigned preview.

## Choose one download

Use the [project's Releases page](https://github.com/leonlee233/PolarSkillsHub/releases), not a CI artifact. Check the tag, status and publisher. `amd64` means Intel/AMD x64; `arm64` means ARM64. The native installers are system-wide. They do not connect a library, enable a service or configure Git credentials.

| Platform | Asset | Destination |
| --- | --- | --- |
| macOS, either CPU | `psh-macos-universal.pkg` | `/usr/local/bin/psh` |
| Windows | `psh-windows-ARCH.msi` | `PolarSkillsHub` under Program Files; reopen your terminal for PATH changes |
| Linux | `psh-linux-ARCH.deb` or `.rpm` | `/usr/bin/psh`, package `polarskillshub` |

Portable alternatives: `psh-{darwin,linux}-ARCH.tar.gz` or `psh-windows-ARCH.zip`. Extract into a clean directory. The executable, both READMEs and license are included, not the example skill tree. Standalone binaries are also provided by the workflow; on Unix the raw download may not retain its execute bit. Git 2.30+ is required for library operations. Go is only needed to build from source.

## Verify before installing

Download the asset and `SHA256SUMS` for the **same tag**. A matching digest alone does not identify a publisher. Use a recent GitHub CLI and check the provenance for the chosen tag. For example, on macOS, replace `vX.Y.Z` with the actual release tag:

```sh
tag=vX.Y.Z
asset=psh-macos-universal.pkg
for file in "$asset" SHA256SUMS; do
  gh attestation verify "$file" --repo leonlee233/PolarSkillsHub \
    --signer-workflow leonlee233/PolarSkillsHub/.github/workflows/release.yml \
    --source-ref "refs/tags/$tag" || exit 1
done
awk -v f="$asset" '$2 == f' SHA256SUMS | shasum -a 256 -c -
pkgutil --check-signature "$asset"
spctl --assess --type install --verbose=2 "$asset"
```

Stop on any failed check. Compare the signing identity with the one documented for that release. Only then open the PKG. On Linux, use the same provenance checks and `sha256sum -c -` instead of `shasum -a 256 -c -`. Use your distribution's package manager for the verified local package. GitHub provenance is **not** an RPM or repository GPG signature; respect local signing policy.

On Windows, verify the selected MSI and checksum file with `gh attestation verify` as above. In PowerShell, compare the hash to the corresponding line and check for `Valid`, the expected publisher and a timestamp before opening the installer:

```powershell
$asset = 'psh-windows-amd64.msi'
$hash = (Get-FileHash -Algorithm SHA256 $asset).Hash
if ((Get-Content SHA256SUMS) -notcontains "$hash  $asset") { throw 'Hash mismatch' }
Get-AuthenticodeSignature $asset | Format-List Status, SignerCertificate, TimeStamperCertificate
```

## First run and upgrades

1. Open a new terminal. Check `psh version` and `psh doctor`. Use `type -a psh` or `Get-Command psh -All` to spot an older executable taking precedence. Never overwrite an unrelated tool named `psh`.
2. On a new machine, run `psh init` and follow the [connection guide](guide.md#connect-a-library). Existing users do **not** reinitialize. `psh update` only reports recent public releases; it does not download or change files.
3. Before upgrading or removing a running macOS watcher or Linux systemd service, check `psh service status` and stop it with the **old** executable (`psh service stop`), using the same `--root` as before. Stop foreground watchers too. Verify the replacement before installing. Check any explicit PolarMemory `pshCommand`; installation cannot change plugin settings. Restart only a previously enabled watcher, with the intended executable and library. `service start` enables real synchronization, not a preview.
4. For removal, use Windows Installed Apps or the Linux package manager. On macOS confirm ownership with `pkgutil --files com.leonlee233.polarskillshub.cli` and check the path and digest before removing only the installed CLI. Forgetting a receipt alone does not remove the executable. Removing a CLI does not revoke tracking on other devices; untrack separately if desired. Keep the library and device data.

### Linux user service (source preview)

On a Linux host with a systemd user manager, update the binary at the same persistent path before restarting its service. Keep the service executable's own path free of quotes, dollar signs, percent signs and backslashes: systemd applies its own escaping to `$` and `%` even in an absolute binary path, and rejects an escaped executable whose resolved path does not exist. The library path may contain these characters. Exercise `psh service status --root "/path/to/library"`, then `psh service start --root ...` only when you want real sync. The user-level service runs `psh watch` with that library and enables the user manager's default target. `psh service stop` stops and disables the service, then removes its unit. It does not untrack skills, stop another foreground watcher, or delete your library. Preview (`--dry-run`) validates and prints the intended unit path; it does not write the unit or contact a manager. Refuse to overwrite or stop edited, foreign or unexpectedly registered units. If starting a newly created unit fails, PSH attempts to stop and disable it and removes the unit file. When the manager cannot confirm that cleanup, PSH keeps the file for inspection and reports the failure.

If your user manager is only running in a terminal session, disconnecting may remove the watcher even when enabled. `systemctl --user status` shows this. Confirm a deliberate `loginctl enable-linger` decision separately if you need a user service without a login session; do not enable it during testing. This source preview is not a substitute for an actual Linux service acceptance test or a signed package.

## 中文速查

正式签名包尚未发布，当前请按[源码步骤](../README.zh-CN.md#快速开始)试用。发版后，从 [GitHub Releases](https://github.com/leonlee233/PolarSkillsHub/releases) 选择对应平台的安装包和同一版本的 `SHA256SUMS`。macOS 用通用 PKG，Windows 用对应架构的 MSI，Linux 用 DEB 或 RPM。便携压缩包不含示例技能，示例中的路径需换成自己的技能路径。

按上面的命令核对构建来源、版本标签和 SHA-256；macOS 还需核对 Developer ID 与系统公证检查结果，Windows 需核对签名发布者和时间戳。GitHub 来源证明不能替代系统签名。验证失败请停止，不要绕过系统保护。

安装后新开终端，运行 `psh doctor` 检查实际路径和 Git。首次连接用 `psh init`，已有库无需重新初始化。`psh update` 只查版本。升级前如已启用 macOS 或 Linux 后台服务，先用旧程序执行 `psh service stop`；核对新程序、原库路径和 PolarMemory 的 `pshCommand` 后，再按原设置启动。不要删除私库，也不要在未授权的机器上开启同步。

## Maintainer runbook

1. **Preview.** Packaging changes on `main` or a PR, and manual workflow runs, use hosted runners and a synthetic `v0.0.0-alpha.1`. No release, signing identity or attestation is requested. Inspect all three native jobs and `release-set`. Locally, from a clean checkout with an empty `dist`:

   ```sh
   go test ./... && go vet ./...
   python3 -B -m unittest discover -s scripts
   bash scripts/build.sh v0.0.0-alpha.1 darwin dist
   bash packaging/macos/build.sh v0.0.0-alpha.1 dist
   python3 scripts/release.py archive darwin dist
   ```

   The Mac build expands the package and runs the extracted CLI against a temporary file-only Git remote. No real installation occurs. Linux needs `binutils`, `dpkg`, `rpm`, `rpm2cpio` and `cpio`; Windows needs PowerShell 7.4+, .NET 8 and WiX 5.0.2. See the [workflow](../.github/workflows/release.yml) for the corresponding commands.
2. **Protect release access before provisioning.** Restrict creation, movement and deletion of `v*` tags. Require reviewers and protected tag restrictions on `release-signing` and `release`. Use disposable, isolated signing runners with runner-group restrictions to the trusted release workflow and approved refs only. Never connect a credentialed runner to untrusted PRs or rely on a label as an access control. If those restrictions are unavailable, leave signing disabled. Review the exact commit, dependencies and workflow before granting access.
3. **Configure signing outside Git.** Set repository variable `PSH_RELEASE_SIGNING=signed` only when **both** platforms are ready. In `release-signing`, set `PSH_MAC_APP` and `PSH_MAC_INSTALLER` to full Developer ID Application and Installer identity names and `PSH_MAC_NOTARY` to the preconfigured notarytool keychain profile name on `psh-sign-darwin`. Set `PSH_WINDOWS_THUMBPRINT` to the matching code-signing certificate thumbprint in `CurrentUser\My` on `psh-sign-windows`. Preinstall SignTool, WiX, Git Bash and Python 3 there. No private key, PFX, password or token belongs in source or these variables. Follow [Apple's notarization guidance](https://developer.apple.com/documentation/security/notarizing-macos-software-before-distribution).
4. **Stage only with approval.** A new `vX.Y.Z` tag requires `signed`. A `-alpha.N`, `-beta.N` or `-rc.N` tag may instead stage an explicitly **unsigned preview**. Use `X,Y ≤ 255`, `Z ≤ 64`, `1 ≤ N ≤ 249`. MSI and PKG receipts use `X.Y.(1000×Z + stage)`, where stage is `N`, `250+N`, `500+N` or `999` respectively. Linux uses `~` before the prerelease. Never reuse a preview tag to ship different bytes.
5. **Review the draft.** The workflow checks 19 assets (six binaries, six archives, seven installers), hashes the final bytes and attests the files plus manifest. It creates a draft only for a tag push. Confirm the commit, signatures, publisher identities, checksums, provenance, first run, upgrade and uninstall in disposable environments. Include expected publisher names in release notes. Publish only after explicit review; Homebrew and WinGet submissions are separate.
