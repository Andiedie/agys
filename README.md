![agys · Antigravity CLI profiles. The picker shows two example profiles, with work selected.](docs/assets/agys.png)

[![Test](https://github.com/Andiedie/agys/actions/workflows/test.yml/badge.svg?branch=main)](https://github.com/Andiedie/agys/actions/workflows/test.yml)
[![Release](https://img.shields.io/github/v/release/Andiedie/agys?include_prereleases&label=release&color=5e6ab4)](https://github.com/Andiedie/agys/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-167969)](LICENSE)

**English** · [简体中文](README.zh-CN.md) &nbsp; | &nbsp; [Downloads](https://github.com/Andiedie/agys/releases/tag/v0.1.0-beta.1) · [Changes](CHANGELOG.md) · [Report a bug](https://github.com/Andiedie/agys/issues/new/choose)

# agys

Open `agys work` in one terminal and `agys personal` in another. Both use your installed [Antigravity CLI](https://antigravity.google/docs/cli/reference) in the current project. Open `agys work` again if you want a second session on the same account.

`agys` gives each profile its own data directory without changing `HOME`. Your Git config and SSH agent stay available. The launcher replaces itself with `agy`, so there is no background service to manage. You can still run plain `agy` from your usual shell.

> [!IMPORTANT]
> **Beta:** profiles store OAuth credentials in files, outside the system keyring. Offline tests checked directory routing and concurrent startup. Real sign-in, background refresh and sign-out with valid accounts still need [verification](TESTING.md). Start with test accounts.

## Install

Install [the official `agy` client](https://antigravity.google/docs/getting-started) separately. `agys` accepts only `agy` **1.5.32** and **1.6.0** because the storage options are internal. Choose your build and download [SHA256SUMS](https://github.com/Andiedie/agys/releases/download/v0.1.0-beta.1/SHA256SUMS) into the same empty folder.

| Platform | Download · v0.1.0-beta.1 | Native offline check |
| --- | --- | --- |
| macOS · Apple silicon | [darwin-arm64](https://github.com/Andiedie/agys/releases/download/v0.1.0-beta.1/agys_0.1.0-beta.1_darwin_arm64.tar.gz) | `agy 1.6.0` |
| Linux · x86-64 | [linux-amd64](https://github.com/Andiedie/agys/releases/download/v0.1.0-beta.1/agys_0.1.0-beta.1_linux_amd64.tar.gz) | `agy 1.5.32` |

<details>
<summary><strong>Verify and install the downloaded file</strong></summary>

Run this from the download folder. It installs or replaces only `~/.local/bin/agys`. You need `shasum`, `tar` and `install`. The macOS binary is ad hoc signed, not notarized. If macOS blocks it, build from source instead.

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

If `~/.local/bin` is not on `PATH`, use `~/.local/bin/agys` in the examples.

</details>

<details>
<summary>Build from source (Go 1.25+)</summary>

```sh
git clone --branch v0.1.0-beta.1 --depth 1 https://github.com/Andiedie/agys.git
cd agys
go build -trimpath -o agys .
./agys doctor
```

Run `./agys` from this directory or put the executable on `PATH`. The binary does not need Go at runtime.

</details>

## Open two profiles

```sh
agys doctor
agys add work
agys work login --status
```

Finish the first sign-in in the official client. Check the identity in a fresh `agy` session from your normal shell before adding the second profile. Over SSH, use `agys add work --no-browser` instead of `agys add work`.

```sh
agys add personal
agys ls
agys
```

In the picker, use **↑/↓** or **j/k**, **Enter** to open and **Esc** to cancel. **New profile** starts a fresh login. For scripts, specify a name rather than opening the picker.

| Task | Command |
| --- | --- |
| Select a profile explicitly | `agys --profile work` |
| Continue a conversation | `agys work -c` |
| List models or check usage | `agys work models` · `agys work usage` |
| Run one prompt | `agys work -- -p 'Review this project'` |
| Resume an interrupted login | `agys work login` |
| Check local files without network access | `agys ls` or `agys list` |
| Sign out of a profile | `agys work logout` |
| Remove a profile **and its conversations** | `agys rm work` · type `work` to confirm |

Names use 1–64 lowercase ASCII letters, digits, `_` or `-`, starting with a letter or digit. A typo never creates a profile. Use `--profile` for names that match commands, such as `ls`.

## What stays separate?

| Scope | Behavior |
| --- | --- |
| Different profiles | Each uses `~/.agys/NAME` instead of `~/.gemini`. Credentials, settings, workspace trust and conversation history can differ. Check your rules and hooks on first use. |
| Same profile | Sessions share credentials and settings. Close other sessions before login or logout. `rm` refuses to delete a profile in use. Local deletion does not revoke Google access. |
| Same OS user | Processes keep your normal filesystem access. Profiles are **not a sandbox**. Keep `~/.agys` out of cloud sync, backups and source control. |

<details>
<summary><strong>Troubleshooting and compatibility</strong></summary>

- **`saved` but signed out?** `ls` checks file metadata only. Use `agys work login --status`. `missing` means no file, `empty` means zero bytes and `unsafe` flags ownership, permissions or links. Never paste credentials into an issue.
- **Unsupported `agy` version?** Stop before signing in. Check [the changelog](CHANGELOG.md) or [request support](https://github.com/Andiedie/agys/issues/new/choose). Run `agys doctor` after upgrades. It checks a temporary read path, not every keyring operation.
- **Nested terminal?** Use `agys NAME` inside a profile. A bare `agy` launched by that session can inherit the file-storage environment without the directory argument.
- **Profile still in use?** A child process may hold a shared lock after the terminal closes. Close that process before retrying. Removing a profile does not follow symlinks inside it.
- **Login method:** use Google OAuth, unset `AGY_ADC_AUTH` and avoid API-key provider settings. The child runs without `GEMINI_HOME`.
- **Native options:** `agys` passes `--gemini_dir`, `AGY_CLI_FORCE_FILE_TOKEN_STORAGE=true` and `AGY_CLI_DISABLE_AUTO_UPDATE=true` only to its own processes. Version 1.6.0 also gets `--no-server`. Run updates separately with `agy update` only after checking compatibility.
- **Argument handling:** shared servers, ACP, hub, remote control, installation, updates and directory overrides are excluded. `--` does not bypass checks. To send a restricted flag as prompt text use `--prompt=--server`. Wrapper errors exit with 2; after launch the client controls the exit code.

</details>

[Contribute](CONTRIBUTING.md) · [Test coverage](TESTING.md) · [Report a security issue privately](SECURITY.md) · [MIT license](LICENSE)

Independent project. Not affiliated with Google.
