![agys · Antigravity CLI profiles. The picker shows two example profiles, with work selected.](docs/assets/agys.png)

[![Test](https://github.com/Andiedie/agys/actions/workflows/test.yml/badge.svg?branch=main)](https://github.com/Andiedie/agys/actions/workflows/test.yml)
[![Release](https://img.shields.io/github/v/release/Andiedie/agys?label=release&color=5e6ab4)](https://github.com/Andiedie/agys/releases/latest)
[![License: MIT](https://img.shields.io/badge/license-MIT-167969)](LICENSE)

**English** · [简体中文](README.zh-CN.md) &nbsp; | &nbsp; [Latest release](https://github.com/Andiedie/agys/releases/latest) · [Changes](CHANGELOG.md) · [Report a bug](https://github.com/Andiedie/agys/issues/new/choose)

# agys

Open `agys work` in one terminal and `agys personal` in another. Both use your installed [Antigravity CLI](https://antigravity.google/docs/cli/reference) in the current project. Open `agys work` again if you want a second session on the same account.

`agys` gives each profile its own data directory without changing `HOME`. Your Git config and SSH agent stay available. The launcher replaces itself with `agy`, so there is no background service to manage. You can still run plain `agy` from your usual shell.

> [!IMPORTANT]
> Profiles store OAuth credentials in local files, outside the system keyring. Offline checks covered directory routing and concurrent startup. Real sign-in, background refresh and sign-out isolation still need [verification](TESTING.md). Start with test accounts.

## Install

[Open the latest release](https://github.com/Andiedie/agys/releases/latest) for macOS (Apple silicon) and Linux (x86-64) packages, checksums and installation instructions. Install the official `agy` CLI on your `PATH`; `agys` does not reject a client by version. Offline checks cover `agy` 1.5.32, 1.6.0 and 1.6.1.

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
| Discover profiles for scripts | `agys ls --json` or `agys list --json` |
| Sign out of a profile | `agys work logout` |
| Remove a profile **and its conversations** | `agys rm work` · type `work` to confirm |

Names use 1–64 lowercase ASCII letters, digits, `_` or `-`, starting with a letter or digit. A typo never creates a profile. Use `--profile` for names that match commands, such as `ls`.

### Move a conversation between profiles

Close the conversation, stay in its original project directory and use the full lowercase ID printed by `agy`. For example, to move a conversation from `work` to `personal` and later back to `work`, run the first command, exit that session, then run the second.

```sh
agys personal -r a456c8d9-67a9-4af8-ad29-9f9c2009d0f6
agys work -r a456c8d9-67a9-4af8-ad29-9f9c2009d0f6
```

`--conversation=ID`, `--conversation ID`, `--resume ID` and `-r ID` select the same conversation. `--profile NAME` works too. A plain launch, `-c` and the native `/resume` picker stay within the selected profile.

- The launcher looks for this ID under `~/.agys` on this machine. It resumes a local match in place or moves the database, annotation and `brain/ID` directory to the selected profile before launching `agy`. The source loses its resumable copy. **Removing the current profile deletes the conversation.** The move remains in effect if `agy` later fails to sign in or start a turn.
- History and attachments travel with the conversation. Only move material you intend to use with the destination account. Credentials, settings, workspace trust, other conversations and profile-wide indexes stay in place. Native search or summary caches can retain information at the source.
- A duplicate stops the move. If the destination and exactly one other profile contain the ID, `agys personal -r ID --force` **discards the copy in `personal`** and moves the other one there. There is no merge or backup. Multiple possible sources, busy sessions, unsafe files and outstanding SQLite journals block moves even with `--force`.
- Moves require the same filesystem. Close the session before switching profiles. If a transfer was interrupted, preserve the indicated `pending` directory and both profiles until you have checked the files. See [verification and recovery](TESTING.md#conversation-moves).

### Use profiles in Orca

Orca can keep its native Antigravity terminal-agent hooks while `agys` chooses the profile at launch time.

```sh
agys orca enable        # merge the installed Orca Antigravity hooks into all current profiles
agys orca status        # inspect hook state for each profile
agys orca sync          # refresh stale hooks for all profiles
agys orca disable       # remove only Orca-managed hooks, preserving your own
```

Set **Settings → Agents → Antigravity → Command** in Orca to:

```text
/Users/andie/.local/bin/agys orca start
```

`agys` does not modify Orca settings and does not copy hook scripts or tokens. Enable and install the Antigravity CLI hooks in Orca once before running `agys orca enable`. Only the CLI / terminal surface is supported; **Orca Chat is not supported**.

- **Empty Antigravity terminal opened by a person:** `agys orca start` shows the existing profile picker, then launches the chosen profile. The picker does not offer profile creation.
- **Scripts and coordinator agents:** name the profile in the model id. Orca passes `--model` through unchanged, including to another computer:

```sh
# a new conversation with the profile "work"
orca orchestration worker-start --agent antigravity \
  --model gemini-4-neon-xhigh@work \
  --worktree path:/path/to/project --spec 'Check the current branch and report'

# continue this workspace's conversation with the profile "kivo"
orca orchestration worker-start --agent antigravity \
  --model gemini-4-neon-xhigh@kivo:resume \
  --worktree path:/path/to/project --spec 'Continue the interrupted task'
```

| `--model` | Result |
| --- | --- |
| `MODEL@NAME` | A new conversation with profile `NAME`. |
| `MODEL@NAME:resume` | The newest conversation of this workspace, continued with profile `NAME`. |

`agys` removes the suffix before `agy` sees the model. The suffix describes the session rather than a one-off move, so the same arguments give the same result when Orca restarts a session:

- With `:resume`, `agys` looks up this workspace's newest top-level conversation in every profile. One held by another profile is moved first, with the same single-copy move as `agys NAME -r UUID`; one already in `NAME` continues in place; if there is none, a new conversation starts.
- Arguments that already name a conversation (`--conversation`, `-r`, `--resume`, `-c`) win, and `:resume` does nothing. A conversation named without any profile opens in the profile that holds it.
- Close the session before switching. A busy, duplicated, ambiguous or unsafe conversation refuses before launch, and `--force` is never implied.

Without `:resume`, a restart that names no conversation looks the same as a first start and opens a new one. In a workspace with several conversations, `:resume` takes the newest.

**Prompt directive (older form).** A first prompt line `[agys-profile=NAME]` also selects the profile and is stripped before the rest of the task reaches `agy`:

```sh
orca agent launch \
  --agent antigravity \
  --surface terminal \
  --worktree path:/path/to/project \
  --prompt $'[agys-profile=work]\nCheck the current branch and report'
```

It only reaches `agys` when the launch itself carries a prompt, so one-step and cross-computer `worker-start` cannot use it. It accepts `resume=PROFILE` (that profile's newest conversation of the workspace, which fails if repeated after the move) or `resume=UUID`; prefer `:resume`.

A directive and a suffix that name different profiles are an error; either one wins over `agys orca start --profile NAME`. A launch with an initial prompt and no profile from any of the three fails immediately instead of waiting in a menu. Stale Orca-managed hooks are refreshed automatically for the launched profile (only that profile, preserving your own hooks and settings, and refusing while it has an active session). `agys orca sync` refreshes every profile. Missing or conflicting hooks still refuse launch; run `agys orca sync` or resolve the conflict first.

Orca also calls the Command for its settings version query, `--version`. `agys orca start` passes that exact query to `agy` unchanged, with the same arguments and environment and without choosing a profile. Orca uses `acp` for Antigravity model discovery (and Chat); `agys orca start` rejects all `acp` calls. Orca's Antigravity model list and model picker are therefore unavailable through this Command, while terminal launches still work and use the profile's own model setting. If Orca Chat is routed through this Command, it is rejected as well.

### Share basic settings

An optional file at `~/.agys/_shared/settings.json` shares a small set of non-secret preferences:

```json
{
  "model": "Gemini 4 Neon (XHigh)",
  "showFeedbackSurvey": false,
  "toolPermission": "always-proceed",
  "trustedWorkspaces": ["/Users/andie/code/project"]
}
```

Values are merged for one session through native `agy --settings` and never written back to a profile. Shared scalar values override the profile; an explicit `--settings` argument has the highest priority. `trustedWorkspaces` is a union, and Orca launches also include the workspaces Orca pre-trusted for plain `agy`. Do not put OAuth data, conversations or hooks in this file. Keep its directory `0700` and the file `0600`.

### Profile discovery

`agys ls --json` inspects local metadata without starting `agy` or opening credentials. It returns a sorted list (`[]` if empty). `saved` is not proof of sign-in. Other states: `missing`, `empty`, `unsafe`. No tokens, paths or email addresses are included. Treat profile names as private.

```json
{"schemaVersion":1,"profiles":[{"name":"work","credentialState":"saved"}]}
```

## What stays separate?

| Scope | Behavior |
| --- | --- |
| Different profiles | Each uses `~/.agys/NAME` instead of `~/.gemini`. Credentials, settings, workspace trust and conversation history can differ. Check your rules and hooks on first use. |
| Same profile | Sessions share credentials and settings. Close other sessions before login or logout. `rm` refuses to delete a profile in use. Local deletion does not revoke Google access. |
| Same OS user | Processes keep your normal filesystem access. Profiles are **not a sandbox**. Keep `~/.agys` out of cloud sync, backups and source control. |

<details>
<summary><strong>Troubleshooting and compatibility</strong></summary>

- **`saved` but signed out?** `ls` checks file metadata only. Use `agys work login --status`. `missing` means no file, `empty` means zero bytes and `unsafe` flags ownership, permissions or links. Never paste credentials into an issue.
- **Newer `agy` version?** `agys` does not reject a version reported by `agy --version`. It adds `--no-server` for 1.6.0 and later. Check [the changelog](CHANGELOG.md) for tested clients; try an untested version with a disposable profile. Run `agys doctor` after upgrades. It checks a temporary read path, not every keyring operation.
- **Nested terminal?** Use `agys NAME` inside a profile. A bare `agy` launched by that session can inherit the file-storage environment without the directory argument.
- **Profile still in use?** A child process may hold a shared lock after the terminal closes. Close that process before retrying. Removing a profile does not follow symlinks inside it.
- **Login method:** use Google OAuth, unset `AGY_ADC_AUTH` and avoid API-key provider settings. The child runs without `GEMINI_HOME`.
- **Native options:** `agys` passes `--gemini_dir`, `AGY_CLI_FORCE_FILE_TOKEN_STORAGE=true` and `AGY_CLI_DISABLE_AUTO_UPDATE=true` only to its own processes. Versions 1.6.0 and later also get `--no-server`; unfamiliar version strings get it too. Run updates separately with `agy update` only after checking compatibility.
- **Argument handling:** shared servers, ACP, hub, remote control, installation, updates and directory overrides are excluded. `--` does not bypass checks. To send a restricted flag as prompt text use `--prompt=--server`. Wrapper errors exit with 2; after launch the client controls the exit code.

</details>

[Contribute](CONTRIBUTING.md) · [Test coverage](TESTING.md) · [Report a security issue privately](SECURITY.md) · [MIT license](LICENSE)

Independent project. Not affiliated with Google.
