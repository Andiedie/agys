![agys · Antigravity CLI 账号选择器。图中为两个示例 Profile，当前选中 work。](docs/assets/agys.png)

[![Test](https://github.com/Andiedie/agys/actions/workflows/test.yml/badge.svg?branch=main)](https://github.com/Andiedie/agys/actions/workflows/test.yml)
[![Release](https://img.shields.io/github/v/release/Andiedie/agys?label=release&color=5e6ab4)](https://github.com/Andiedie/agys/releases/latest)
[![License: MIT](https://img.shields.io/badge/license-MIT-167969)](LICENSE)

[English](README.md) · **简体中文** &nbsp; | &nbsp; [最新版本](https://github.com/Andiedie/agys/releases/latest) · [更新记录](CHANGELOG.md) · [反馈](https://github.com/Andiedie/agys/issues/new/choose)

# agys

在一个终端运行 `agys work`，另一个终端运行 `agys personal`，就能在同一个项目里分别使用两个 [Antigravity CLI](https://antigravity.google/docs/cli/reference) 账号。想让工作账号再开一个会话？再运行一次 `agys work` 即可。

每个 Profile 有自己的数据目录。`agys` 不改 `HOME`，Git 配置和 SSH Agent 沿用当前环境。选好账号后进程直接交给原生 `agy`，无需后台服务。平时在普通终端输入 `agy`，仍按原来的方式启动。

> [!IMPORTANT]
> Profile 的登录凭据保存在本地文件中，不受系统钥匙串保护。已离线验证目录选择和并发启动。真实账号登录、后台刷新及退出隔离仍[待验收](TESTING.md)，建议先用测试账号。

## 安装

前往[最新版本发布页](https://github.com/Andiedie/agys/releases/latest)查看 macOS（Apple 芯片）和 Linux（x86-64）的安装包、校验值和安装步骤。请在 `PATH` 中安装官方 `agy`。`agys` 不再按版本号拒绝启动；离线检查覆盖 `agy` 1.5.32、1.6.0 和 1.6.1。

## 第一次使用

```sh
agys doctor
agys add work
agys work login --status
```

按官方客户端提示完成授权。再从普通终端新开一个 `agy` 会话，确认仍是原来的账号，然后添加第二个 Profile。通过 SSH 操作时，可将创建命令换成 `agys add work --no-browser`。

```sh
agys add personal
agys ls
agys
```

用 **↑/↓** 或 **j/k** 切换，**回车**启动，**Esc** 退出。选择 **New profile** 可创建并登录新账号。在脚本里直接指定名字，跳过交互界面。

| 想做什么 | 命令 |
| --- | --- |
| 明确指定账号 | `agys --profile work` |
| 继续上一次会话 | `agys work -c` |
| 查看模型或用量 | `agys work models` · `agys work usage` |
| 执行一条提示词 | `agys work -- -p '检查当前项目'` |
| 继续中断的登录 | `agys work login` |
| 离线查看凭据文件状态 | `agys ls` 或 `agys list` |
| 脚本发现账号 | `agys ls --json` 或 `agys list --json` |
| 退出某个账号 | `agys work logout` |
| 删除本地 Profile **及其历史会话** | `agys rm work`，再次输入 `work` 确认 |

名称由 1–64 个小写英文字母、数字、下划线或连字符组成，首位须为字母或数字。拼错不会自动新建。遇到 `ls` 这样的同名命令，用 `agys --profile ls` 指定账号。

### 跨 Profile 移动会话

先关闭这条会话，留在原项目目录，用 `agy` 退出时给出的完整小写 ID。例如，从 `work` 切换到 `personal` 时执行第一行，退出后再执行第二行切回 `work`。

```sh
agys personal -r a456c8d9-67a9-4af8-ad29-9f9c2009d0f6
agys work -r a456c8d9-67a9-4af8-ad29-9f9c2009d0f6
```

也可以写成 `--conversation=ID`、`--conversation ID` 或 `--resume ID`，账号可以用 `--profile NAME` 指定。普通启动、`-c` 和原生 `/resume` 仍只使用当前 Profile。

- `agys` 只在本机 `~/.agys` 下查找这个 ID。会话在当前账号就直接打开，在其他账号就先移动数据库、注释和 `brain/ID` 目录，再启动 `agy`。原账号不再保留可恢复的副本。**删除当前存放会话的 Profile 会一并删除这条会话。** 如果移动后 `agy` 登录或发消息失败，会话仍在目标账号。
- 移动前，请确认会话内容和附件可以给目标账号使用。两个账号各自保留登录凭据、设置、工作区信任、其他会话和索引。原账号的搜索或摘要缓存可能仍有相关记录。
- 遇到重复 ID 会停止。如果目标账号和另外一个账号都有这条会话，`agys personal -r ID --force` 会**丢弃 `personal` 中的版本**，把另一份移进来。不会合并，也不保留备份。来源不唯一、会话占用、文件不安全或 SQLite 写入日志未清理时，加 `--force` 也会停止。
- 两个 Profile 须在同一文件系统上。切换前先退出这条会话。若移动被中断，请保留提示中的 `pending` 目录和两个 Profile，按[验证与恢复说明](TESTING.md#conversation-moves)核对文件。

### 在 Orca 中使用多个 Profile

让 Orca 终端 Agent 继续走原生 Antigravity hooks，但不把某个固定 Profile 写死在 Orca 命令里。

```sh
agys orca enable        # 读取 Orca 已安装的 Antigravity hooks，合并到当前所有 Profile
agys orca status        # 查看每个 Profile 的 hooks 状态
agys orca sync          # 刷新全部 Profile 的过期 hooks
agys orca disable       # 只移除 Orca 管理的 hook，保留自己的 hooks
```

在 Orca 的 **Settings → Agents → Antigravity → Command** 填入：

```text
/Users/andie/.local/bin/agys orca start
```

`agys` 不修改 Orca 的设置，也不复制 hook 脚本或令牌；首次启用前先在 Orca 中启用并安装 Antigravity CLI hooks。Antigravity 只走 CLI / terminal，**不支持 Orca Chat**。

- **人在 Orca 中新开空的 Antigravity 终端**：`agys orca start` 显示已有 Profile 的菜单，选中后启动。这里不提供新建 Profile。
- **脚本或主协调 Agent**：把账号写在模型名后面。Orca 会原样传递 `--model`，跨机器时也一样：

```sh
# 用 work 账号开一个新会话
orca orchestration worker-start --agent antigravity \
  --model gemini-4-neon-xhigh@work \
  --worktree path:/path/to/project --spec '检查当前分支并汇报'

# 用 kivo 账号接着做这个工作区的会话
orca orchestration worker-start --agent antigravity \
  --model gemini-4-neon-xhigh@kivo:resume \
  --worktree path:/path/to/project --spec '继续刚才中断的任务'
```

| `--model` | 结果 |
| --- | --- |
| `模型@账号` | 用这个账号开一个新会话。 |
| `模型@账号:resume` | 用这个账号接着做当前工作区里最新的会话。 |

传给 `agy` 之前，`agys` 会去掉后缀。后缀描述的是这个会话要什么，而不是一次性的搬移动作，所以 Orca 重启会话时带着同样的参数，结果不变：

- 带 `:resume` 时，`agys` 在所有 Profile 里找当前工作区最新的顶层会话。在别的账号里就先搬过来（和 `agys 账号 -r UUID` 一样，只保留一份）；已经在目标账号里就直接接着；一条都没有就开新会话。
- 参数里已经指明了会话（`--conversation`、`-r`、`--resume`、`-c`）时，以指明的为准，`:resume` 不起作用。只给了会话、没给账号时，用保存着这条会话的账号打开。
- 切换前先退出原会话。会话仍在使用、有重复副本、最新候选不唯一或文件不安全时，启动前就拒绝，绝不自动加 `--force`。

没有 `:resume` 时，一次不带会话编号的重启和第一次启动没有区别，会开新会话。一个工作区里有多条会话时，`:resume` 取最新的那条。

**提示词首行指令（旧写法）**：首行 `[agys-profile=NAME]` 同样能选账号，`agys` 读取后删掉这一行，其余任务原样交给 `agy`：

```sh
orca agent launch \
  --agent antigravity \
  --surface terminal \
  --worktree path:/path/to/project \
  --prompt $'[agys-profile=work]\n检查当前分支并汇报'
```

只有启动时就带着提示词，`agys` 才看得到它，所以一步派单和跨机器的 `worker-start` 用不了。它支持 `resume=账号`（取那个账号在当前工作区的最新会话，搬走以后再执行一次会失败）和 `resume=UUID`；优先用 `:resume`。

首行指令和模型后缀指向不同账号时报错；两者都优先于 `agys orca start --profile NAME`。带初始提示词、三处都没给账号时直接报错，不会停在菜单里。Orca 管理的 hooks 过期（stale）时，启动前会自动刷新所用的这个 Profile（只更新它，保留自己的 hooks 和设置；该 Profile 有会话在用时拒绝修改）。`agys orca sync` 刷新全部 Profile。hooks 缺失或冲突时仍拒绝启动，需要先运行 `agys orca sync` 或解决冲突。

Orca 还会用 Command 查询自己的版本（`--version`）。`agys orca start` 只把这一种调用原样交给 `agy`：参数和环境不变，不选择 Profile。Orca 的 Antigravity 模型发现（以及 Chat）使用 `acp`；`agys orca start` 会拒绝所有 `acp` 调用。因此经这条 Command 时 Orca 的 Antigravity 模型列表和模型选择不可用，但终端启动不受影响，模型按 Profile 自己的设置；若 Orca Chat 经由这个 Command 启动，也会被拒绝。

### 共享基础设置

可选文件 `~/.agys/_shared/settings.json` 可让所有 Profile 共用少量非秘密设置：

```json
{
  "model": "Gemini 4 Neon (XHigh)",
  "showFeedbackSurvey": false,
  "toolPermission": "always-proceed",
  "trustedWorkspaces": ["/Users/andie/code/project"]
}
```

这些值只在本次启动时通过原生 `agy --settings` 叠加，不会写回 Profile 文件。共享标量值覆盖 Profile 自己的值，命令行显式 `--settings` 优先。`trustedWorkspaces` 取并集；Orca 启动时还会把 Orca 给默认 `agy` 预信任的工作区并入。不要让共享文件存放 OAuth、会话数据或 hooks。文件须保持 `0600`，目录保持 `0700`。

### 发现 Profile

`agys ls --json` 只检查本地文件状态，不启动 `agy`，也不打开凭据文件。列表按名称排序，无 Profile 时返回空数组 `[]`。`saved` 不代表登录有效，其他状态为 `missing`、`empty`、`unsafe`。输出不包含凭据、路径和邮箱。请注意保护自己命名的 Profile。

```json
{"schemaVersion":1,"profiles":[{"name":"work","credentialState":"saved"}]}
```

## 哪些数据会共享？

| 使用场景 | 实际行为 |
| --- | --- |
| 不同 Profile | 分别使用 `~/.agys/NAME`，而非 `~/.gemini`。凭据、设置、工作区信任和历史会话可能不同，首次使用请检查个人指令和 hooks。 |
| 同一个 Profile 多开 | 共享凭据和设置。重新登录或退出前请关闭该 Profile 的其他会话。运行中不能用 `rm` 删除。删除本地目录不会撤销 Google 授权。 |
| 同一个系统用户 | 各进程仍能访问该用户的文件。Profile **不是安全沙箱**。请让云同步、备份和版本管理工具排除 `~/.agys`。 |

<details>
<summary><strong>常见问题与兼容性</strong></summary>

- **显示 `saved` 却不能用？** `ls` 只检查文件状态。请运行 `agys work login --status`。`missing` 表示未发现凭据，`empty` 表示文件为空，`unsafe` 表示归属、权限或链接异常。不要在反馈中粘贴凭据。
- **遇到较新的 `agy`？** `agys` 不会因为 `agy --version` 报告的版本号而拒绝启动，1.6.0 及更新版本会加上 `--no-server`。查看[更新记录](CHANGELOG.md)了解已测试的客户端；试用未验证版本时建议使用临时 Profile。升级后运行 `agys doctor`。它仅验证临时目录的读取路径，不能证明所有钥匙串操作都已隔离。
- **在会话里再次启动客户端？** 请用 `agys NAME`。直接运行 `agy` 可能继承文件存储开关，却没继承指定目录的参数。
- **关闭终端后仍提示占用？** 子进程可能还持有共享锁，请等它退出后重试。删除时不会跟随目录内的软链接。
- **登录方式：** 仅面向 Google OAuth，需取消 `AGY_ADC_AUTH`，不要启用 API Key 模式。子进程不继承 `GEMINI_HOME`。
- **原生参数：** `agys` 只为自己启动的进程设置 `--gemini_dir`、`AGY_CLI_FORCE_FILE_TOKEN_STORAGE=true` 和 `AGY_CLI_DISABLE_AUTO_UPDATE=true`，1.6.0 及更新版本还会加上 `--no-server`；无法识别的版本字符串也按此处理。确认新版本兼容后，再单独执行原生 `agy update`。
- **参数透传：** 不支持共享服务、ACP、Hub、远程控制、安装更新或覆盖数据目录。`--` 不绕过隔离检查。如果提示词本身就是受限选项，请用 `--prompt=--server`。包装器报错返回 2，启动后由原生程序决定退出码。

</details>

[参与开发](CONTRIBUTING.md) · [测试范围](TESTING.md) · [私下报告安全问题](SECURITY.md) · [MIT 许可](LICENSE)

本项目独立开发，与 Google 无隶属关系。
