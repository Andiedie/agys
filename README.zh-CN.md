# agys

[English](README.md) · MIT · macOS arm64 / Linux x86-64

在不同终端同时使用多个 [Antigravity CLI](https://antigravity.google/docs/cli/reference) 账号，也可以多次打开同一个账号。`agys` 选好目录后直接把进程交给原生 `agy`，不常驻、不切换系统账号、不修改 `HOME`。

**实验版。** 登录凭据改存本地文件，不享受系统钥匙串的保护。已做离线目录和并发测试，尚未验证真实账号登录、后台刷新或有效账号退出。使用重要账号前请先阅读下方的隔离范围。

## 从源码运行

提前安装官方 `agy`，确保能从 `PATH` 找到。编译需要 Go 1.25 或更高版本，运行时不需要 Go。

```sh
git clone https://github.com/Andiedie/agys.git
cd agys
go build -trimpath -o agys .
./agys doctor
./agys add work
./agys add personal
./agys
```

用 ↑/↓ 或 `j`/`k` 切换，回车启动，Esc 退出。选择 **New profile** 可新建账号目录。通过 SSH 登录时，可将创建命令换成 `./agys add work --no-browser`。只在官方客户端完成授权。中途取消会保留目录，可用 `./agys work login` 重试。

```sh
./agys work                       # 终端 1
./agys work                       # 终端 2，同一账号
./agys --profile personal         # 终端 3，另一个账号
./agys work models
./agys work usage
./agys work -c
./agys work -- -p '检查当前项目'
./agys work login --status
./agys work logout                # 影响该 Profile 的所有会话
```

- `agys ls` 和 `agys list` 离线查看本地状态，无需安装 `agy`。`saved` 只表示存在非空凭据文件，不表示登录有效。`missing` 表示未发现，`empty` 表示空文件，`unsafe` 表示路径或权限异常。
- `agys rm work` 要求再次输入 `work`，删除本地目录，**包括历史会话**。不会跟随目录内的软链接，也不会撤销 Google 授权。多个会话共用目录锁，只有删除需要独占。若子进程继承了锁，需等它退出后才能删除。
- `agys --help` 和 `agys --version` 查看包装器本身。脚本中请明确指定 Profile，名字与 `ls` 等管理命令冲突时用 `--profile NAME`。名称为 1–64 位小写英文字母、数字、下划线或连字符，首位须为字母或数字。拼写错误不会自动新建。

## 隔离范围

- 当前只接受 `agy` **1.5.32 和 1.6.0**。目录参数 `--gemini_dir` 和文件凭据开关 `AGY_CLI_FORCE_FILE_TOKEN_STORAGE=true` 是内部接口，因此未知版本默认停止启动。`agys` 仅为启动的进程设置 `AGY_CLI_DISABLE_AUTO_UPDATE=true`。确认新版本兼容后，另行运行原生 `agy update`。升级后用 `agys doctor` 检查，它通过临时目录内的无效标记检测读取路径，不验证真实登录或全部钥匙串行为。
- `~/.agys/NAME` 代替 `~/.gemini`，全局指令、工作区信任、hooks、设置和历史可能与原生环境不同。检查目录归属，私有目录权限收紧为 `0700`，已有凭据文件收紧为 `0600`。请让备份、云同步和版本管理工具排除 `~/.agys`，不要把账号目录放在共享工作区，也不要把凭据链接到其他 Profile。
- 仅面向 Google OAuth。使用前取消 `AGY_ADC_AUTH`，不要启用 API Key 认证模式。启动时移除 `GEMINI_HOME`。保留工作目录、Git 环境、SSH Agent 和标准输入输出。包装器报错时退出码为 2，启动成功后由 `agy` 决定退出码。
- 同一 Profile 的刷新与共享状态由原生客户端负责。切换账号或退出登录前，先关闭该 Profile 的其他会话。会话内如果直接运行裸 `agy`，可能只继承文件存储开关，没有继承目录参数，请使用 `agys NAME`。这不是安全沙箱，同一系统用户运行的程序仍能访问彼此的文件。
- 不支持共享服务、ACP、Hub、远程控制、安装更新和覆盖数据目录。1.6.0 自动加 `--no-server`。`--` 只分隔参数，不绕过隔离检查。如果提示词本身就是受限选项，使用 `--prompt=--server`，不要用 `-p --server`。

[验收说明](TESTING.md) · 本项目与 Google 无隶属关系。
