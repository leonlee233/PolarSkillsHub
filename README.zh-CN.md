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

**v0.1 Alpha 目前从源码构建，尚未发布签名安装包。** 需要 Git 2.30+ 和 Go 1.23+，构建后只需保留 Git。[各平台发行进度](docs/release-todo.md) · [下载验签与升级](docs/releases.md#中文速查)

```sh
git clone https://github.com/leonlee233/PolarSkillsHub.git
cd PolarSkillsHub
go build -o psh ./cmd/psh
./psh version
```

将 `psh` 放到 `PATH`，或在下面的命令中使用 `./psh`。Windows 使用 `go build -o psh.exe ./cmd/psh`。如果想先在本机试用，[离线演示](README.md#try-it-locally) 用临时目录模拟两台电脑，不需要 GitHub，也不改动真实 Agent 目录。

### 1. 选择一个技能保存

在终端运行 `psh init`，输入已确认私有的**独立技能仓库**地址（GitHub 或自建），也可以输入 `new`，通过已登录的 GitHub CLI（`gh`）在本人账号下新建私库。输入 `yes` 确认。脚本仍可用 `psh init REMOTE`。初始化不会上传、绑定技能或启动服务。

先配置好 Git 作者身份和 SSH 或系统凭据助手。不要在地址里写令牌，也不要把开源工具仓库当作技能仓库。`psh doctor` 检查本地环境，不验证网络访问权限；`psh update` 只查询 GitHub 发行版本，不会安装或替换程序。

```sh
psh init                               # 已连接则跳过
psh doctor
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

Linux 或 macOS 上可以[用真实 Codex CLI 检查技能发现和双向同步](docs/guide.md#check-codex-discovery-locally)。指南还提供用已安装的 DSH 和 Codex 读取器检查共享 `.agents/skills` 格式的测试；两者都不调用模型。

## 可选：让选定的技能自动同步

**先确认插件实际调用的是哪个 `psh`。** 这份尚未发布的试用源码构建后，`./psh version` 显示 `psh 0.1.0-alpha.2-dev`。用 `./psh notify --help` 检查支持情况。如果插件使用的旧版提示 `unknown command`，请把插件中的命令改成这次构建的可执行文件绝对路径。[用临时目录试一次通知，无需连接私库 →](docs/guide.md#try-a-notification-locally)

在 `psh status` 里，**候选（Candidate）** 只是本机记录的技能名和路径，不会因此上传；**绑定（Linked）** 才允许 `notify` 或 `watch` 同步修改。`save` 默认推送一次快照，不会自动绑定原件。暂时不想同步？用 `psh untrack 名称` 清除候选，原件仍保留。

假设你已将单文件技能 `review` 保存并推送到 `work`，在每台需要同步的设备上，先确认用户级原件与库内版本一致。上面的 `review-notes` 示例带附件，仍用手动流程。

```sh
psh track review --agent dsh --profile work --dry-run
psh track review --agent dsh --profile work
psh watch --once                 # 立即双向同步，不是预览
psh status
```

持续检查可用 `psh watch`；macOS 也可显式运行 `psh service start`，以后登录自动启动。Linux 上配置了 systemd 用户管理器时，同一命令以源码预览形式提供，见 [Linux 服务说明](docs/releases.md#linux-user-service-source-preview)。**绑定意味着允许后续修改直接推送，也允许远端更新本机未改动的原件**，只选两端都可信的技能。两端各自改了不同内容时，保留两份，等待你处理。`psh service stop` 停止登录服务；`psh untrack review` 解除绑定，不删除文件。

DSH 的 [PolarMemory 插件](https://github.com/leonlee233/PolarMemory) 或 Agent 可以在**写完技能后**调用 `psh notify PATH`，只检查这一项。无需把对话交给 PSH，也不会因场景新增成员而自动扩大范围。[触发时机与冲突处理](docs/guide.md#selected-sync)

## 一份源文件，设备差异留在本机

例如两台机器的工作路径不同，把通用步骤写进技能库，将各自路径写到本机 `~/.psh/library/.git/psh/device/review-notes.md`。重新执行 `install` 或 `use` 时，PSH 会把这段说明追加到安装副本；带本机标记的副本不能直接保存回库。路径差异不用再维护两份技能。请勿把凭据写进任何一份文件。

想让 Agent 帮你管理？可选的 [PSH 管理技能](skills/manage-psh/SKILL.md) 会引导 Agent 先预览、再确认上传或切换。它不会自动安装。[使用方法与冲突处理](docs/guide.md) · [安全说明](SECURITY.md)

## 版本路线

| 版本 | 重点 | 状态 |
| --- | --- | --- |
| **v0.1** | 私库保存与恢复、场景切换、设备说明、三端目录适配、冲突保护 | Alpha |
| **发行体验** | [原生安装包、签名、首次配置和升级](docs/release-todo.md) | 进行中 |
| **v0.2** | 文件级变更预览、固定版本、简化回滚 | 提案 |
| **v0.3** | 平台差异配置及兼容性检查 | 提案 |

欢迎用虚构示例在 [Issues](https://github.com/leonlee233/PolarSkillsHub/issues) 描述最想简化的操作。请不要上传私人技能、客户信息或真实凭据。[参与贡献](CONTRIBUTING.md) · [MIT 许可](LICENSE)
