<p align="center"><img src="docs/banner.svg" width="100%" alt="PolarSkillsHub"></p>

<h1 align="center">PolarSkillsHub · PSH</h1>
<p align="center"><strong>换台电脑，带走积累的经验。切换项目，只装这次需要的技能。</strong></p>
<p align="center"><a href="README.md">English</a> · <a href="#快速开始">快速开始</a> · <a href="docs/guide.md">命令手册</a> · <a href="CHANGELOG.md">版本记录</a> · <a href="LICENSE">MIT</a></p>

PSH 是一款开源的个人 [Agent Skills](https://agentskills.io/specification) 管理工具。把值得复用的技能保存到**你自己的私有 Git 仓库**，再按工作场景安装到 Claude Code、Codex 或 DeepSeek Harness。无需注册 PSH 账号，也不用额外部署服务。

```sh
# 在笔记本上保存一个技能，加入 work 场景
psh save ./review-notes --profile work

# 在另一台已连接的电脑上拉取，再预览当前项目需要的技能
psh sync
psh use work --agent claude --project . --dry-run
```

`sync` 只更新本地技能库，不会把所有技能塞进 Agent 的发现目录。安装之后，Agent 何时读取正文，仍由各客户端决定。

## 快速开始

**v0.1 Alpha** 目前从源码构建。需要 Git 2.30+ 和 Go 1.23+。构建后，运行 `psh` 只需要 Git。

```sh
git clone https://github.com/leonlee233/PolarSkillsHub.git
cd PolarSkillsHub
go build -o psh ./cmd/psh
./psh version
```

将 `psh` 放到 `PATH`，或在下面的命令中使用 `./psh`。Windows 使用 `go build -o psh.exe ./cmd/psh`。如果想先在本机试用，[离线演示](README.md#try-it-locally) 用临时目录模拟两台电脑，不需要 GitHub，也不改动真实 Agent 目录。

### 1. 选择一个技能保存

在 GitHub 或自建服务上单独创建一个**空的私有仓库**，自行确认可见性。不要把开源工具仓库当作技能仓库。先配置好 Git 作者身份和 SSH 或系统凭据助手，不要在地址里写令牌。

```sh
psh init git@github.com:YOUR_ACCOUNT/private-skills.git
psh scan
psh save examples/review-notes --profile work --dry-run
psh save examples/review-notes --profile work
```

`scan` 只列路径，不读取正文或上传。示例可换成包含 `SKILL.md` 的目录或带 YAML 头的独立 Markdown 文件。目录下的附件会一并保存，请先检查文件清单与内容。**最后一条命令会提交并推送**。想先审核提交，加 `--local`，用 `git -C ~/.psh/library show HEAD` 检查后再执行 `psh push`。

### 2. 换机后恢复

```sh
psh init git@github.com:YOUR_ACCOUNT/private-skills.git
psh profile
psh show review-notes
psh use work --agent dsh --dry-run
psh use work --agent dsh
```

每台设备只需连接一次。`use` 会把**同一目标下由 PSH 管理的集合**切换到所选场景，多余且未修改的托管副本会被移除。只想加一个技能，用 `psh install review-notes --agent dsh`。遇到同名非托管文件或需要覆盖本地修改时，PSH 会停下来。

### 3. 按项目分开使用

```sh
psh sync
psh search review
psh install review-notes --agent codex --project . --dry-run
psh status --agent dsh
```

`--project` 指向 Git 项目根目录。实际安装时，PSH 会在本地 Git 排除规则中加入对应技能目录，拒绝安装到已跟踪的位置。不指定项目时，目标是用户目录。

| 客户端 | 用户级 | 项目级 |
| --- | --- | --- |
| Claude Code · `claude` | `~/.claude/skills/` | `.claude/skills/` |
| Codex · `codex` | `~/.agents/skills/` | `.agents/skills/` |
| DeepSeek Harness · `dsh` | `$DSH_HOME/skills/` 或 `~/.dsh/skills/` | `.dsh/skills/` |

**Codex 与 DSH 都可能发现 `.agents/skills/`。** 指定目标目录不等于运行时隔离。Profile 也不是权限边界，连接仓库就会克隆完整内容。不同保密级别的技能请分仓，并分别控制访问权限。

## 一份源文件，设备差异留在本机

例如两台机器的工作路径不同，把通用步骤写进技能库，将各自路径写到本机 `~/.psh/library/.git/psh/device/review-notes.md`。重新执行 `install` 或 `use` 时，PSH 会把这段说明追加到安装副本；带本机标记的副本不能直接保存回库。路径差异不用再维护两份技能。请勿把凭据写进任何一份文件。

想让 Agent 帮你管理？可选的 [PSH 管理技能](skills/manage-psh/SKILL.md) 会引导 Agent 先预览、再确认上传或切换。它不会自动安装。[使用方法与冲突处理](docs/guide.md) · [安全说明](SECURITY.md)

## 版本路线

| 版本 | 重点 | 状态 |
| --- | --- | --- |
| **v0.1** | 私库保存与恢复、场景切换、设备说明、三端目录适配、冲突保护 | Alpha |
| **v0.2** | 文件级变更预览、固定版本、简化回滚 | 提案 |
| **v0.3** | 平台差异配置及兼容性检查 | 提案 |

欢迎用虚构示例在 [Issues](https://github.com/leonlee233/PolarSkillsHub/issues) 描述最想简化的操作。请不要上传私人技能、客户信息或真实凭据。[参与贡献](CONTRIBUTING.md) · [MIT 许可](LICENSE)
