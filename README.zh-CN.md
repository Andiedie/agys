![agys · Antigravity CLI 账号选择器。图中为两个示例 Profile，当前选中 work。](docs/assets/agys.png)

[![Test](https://github.com/Andiedie/agys/actions/workflows/test.yml/badge.svg?branch=main)](https://github.com/Andiedie/agys/actions/workflows/test.yml)
[![Release](https://img.shields.io/github/v/release/Andiedie/agys?include_prereleases&label=release&color=5e6ab4)](https://github.com/Andiedie/agys/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-167969)](LICENSE)

[English](README.md) · **简体中文** &nbsp; | &nbsp; [下载](https://github.com/Andiedie/agys/releases/tag/v0.1.0-beta.1) · [更新记录](CHANGELOG.md) · [反馈](https://github.com/Andiedie/agys/issues/new/choose)

# agys

在一个终端运行 `agys work`，另一个终端运行 `agys personal`，就能在同一个项目里分别使用两个 [Antigravity CLI](https://antigravity.google/docs/cli/reference) 账号。想让工作账号再开一个会话？再运行一次 `agys work` 即可。

每个 Profile 有自己的数据目录。`agys` 不改 `HOME`，Git 配置和 SSH Agent 沿用当前环境。选好账号后进程直接交给原生 `agy`，无需后台服务。平时在普通终端输入 `agy`，仍按原来的方式启动。

> [!IMPORTANT]
> **测试版：** Profile 将登录凭据保存为本地文件，不受系统钥匙串保护。已离线验证目录选择和并发启动。真实账号登录、后台刷新及退出隔离仍[待验收](TESTING.md)，建议先用测试账号。

## 安装

先单独安装[官方 `agy`](https://antigravity.google/docs/getting-started)。由于隔离依赖内部参数，本版只接受 `agy` **1.5.32** 和 **1.6.0**。选择对应的压缩包，再把 [SHA256SUMS](https://github.com/Andiedie/agys/releases/download/v0.1.0-beta.1/SHA256SUMS) 下载到同一个空文件夹。

| 平台 | 下载 · v0.1.0-beta.1 | 已做原生离线验证 |
| --- | --- | --- |
| macOS · Apple 芯片 | [darwin-arm64](https://github.com/Andiedie/agys/releases/download/v0.1.0-beta.1/agys_0.1.0-beta.1_darwin_arm64.tar.gz) | `agy 1.6.0` |
| Linux · x86-64 | [linux-amd64](https://github.com/Andiedie/agys/releases/download/v0.1.0-beta.1/agys_0.1.0-beta.1_linux_amd64.tar.gz) | `agy 1.5.32` |

<details>
<summary><strong>校验并安装下载的文件</strong></summary>

在下载目录运行以下命令。它只安装或替换 `~/.local/bin/agys`，需要 `shasum`、`tar` 和 `install`。macOS 版本只有本地临时签名，未经 Apple 公证。如果系统拦截，请从源码编译。

```sh
(
  set -eu
  case "$(uname -sm)" in
    'Darwin arm64') file='agys_0.1.0-beta.1_darwin_arm64.tar.gz' ;;
    'Linux x86_64') file='agys_0.1.0-beta.1_linux_amd64.tar.gz' ;;
    *) echo 'Unsupported platform' >&2; exit 1 ;;
  esac
  grep -F "  $file" SHA256SUMS | shasum -a 256 -c -
  tar -xzf "$file" agys
  mkdir -p "$HOME/.local/bin"
  install -m 755 agys "$HOME/.local/bin/agys"
  "$HOME/.local/bin/agys" doctor
)
```

如果 `~/.local/bin` 不在 `PATH`，请把示例里的 `agys` 换成 `~/.local/bin/agys`。

</details>

<details>
<summary>从源码编译（Go 1.25 及以上）</summary>

```sh
git clone --branch v0.1.0-beta.1 --depth 1 https://github.com/Andiedie/agys.git
cd agys
go build -trimpath -o agys .
./agys doctor
```

可以在当前目录运行 `./agys`，也可以把可执行文件放到 `PATH` 中。运行时不需要 Go。

</details>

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
| 退出某个账号 | `agys work logout` |
| 删除本地 Profile **及其历史会话** | `agys rm work`，再次输入 `work` 确认 |

名称由 1–64 个小写英文字母、数字、下划线或连字符组成，首位须为字母或数字。拼错不会自动新建。遇到 `ls` 这样的同名命令，用 `agys --profile ls` 指定账号。

## 哪些数据会共享？

| 使用场景 | 实际行为 |
| --- | --- |
| 不同 Profile | 分别使用 `~/.agys/NAME`，而非 `~/.gemini`。凭据、设置、工作区信任和历史会话可能不同，首次使用请检查个人指令和 hooks。 |
| 同一个 Profile 多开 | 共享凭据和设置。重新登录或退出前请关闭该 Profile 的其他会话。运行中不能用 `rm` 删除。删除本地目录不会撤销 Google 授权。 |
| 同一个系统用户 | 各进程仍能访问该用户的文件。Profile **不是安全沙箱**。请让云同步、备份和版本管理工具排除 `~/.agys`。 |

<details>
<summary><strong>常见问题与兼容性</strong></summary>

- **显示 `saved` 却不能用？** `ls` 只检查文件状态。请运行 `agys work login --status`。`missing` 表示未发现凭据，`empty` 表示文件为空，`unsafe` 表示归属、权限或链接异常。不要在反馈中粘贴凭据。
- **版本不支持？** 先别登录。查看[更新记录](CHANGELOG.md)或[提交兼容性反馈](https://github.com/Andiedie/agys/issues/new/choose)。升级后运行 `agys doctor`。它仅验证临时目录的读取路径，不能证明所有钥匙串操作都已隔离。
- **在会话里再次启动客户端？** 请用 `agys NAME`。直接运行 `agy` 可能继承文件存储开关，却没继承指定目录的参数。
- **关闭终端后仍提示占用？** 子进程可能还持有共享锁，请等它退出后重试。删除时不会跟随目录内的软链接。
- **登录方式：** 仅面向 Google OAuth，需取消 `AGY_ADC_AUTH`，不要启用 API Key 模式。子进程不继承 `GEMINI_HOME`。
- **原生参数：** `agys` 只为自己启动的进程设置 `--gemini_dir`、`AGY_CLI_FORCE_FILE_TOKEN_STORAGE=true` 和 `AGY_CLI_DISABLE_AUTO_UPDATE=true`，1.6.0 还会加 `--no-server`。确认新版本兼容后，再单独执行原生 `agy update`。
- **参数透传：** 不支持共享服务、ACP、Hub、远程控制、安装更新或覆盖数据目录。`--` 不绕过隔离检查。如果提示词本身就是受限选项，请用 `--prompt=--server`。包装器报错返回 2，启动后由原生程序决定退出码。

</details>

[参与开发](CONTRIBUTING.md) · [测试范围](TESTING.md) · [私下报告安全问题](SECURITY.md) · [MIT 许可](LICENSE)

本项目独立开发，与 Google 无隶属关系。
