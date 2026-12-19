# agys

[简体中文](README.zh-CN.md) · MIT · macOS arm64 / Linux x86-64

Run [Antigravity CLI](https://antigravity.google/docs/cli/reference) in several terminals with different Google accounts, or open the same profile more than once. `agys` chooses a directory and replaces itself with the installed `agy`. No daemon, container, account swapping, or change to your shell's `HOME`.

**Experimental.** Profiles use file credentials instead of the system keyring. Offline tests cover routing and concurrency, **not** real sign-in, token refresh, or logout of a valid account. Read [the isolation limits](#isolation-limits) before using a valuable account.

## Try it from source

Install the official `agy` separately and make sure it is on `PATH`. Build with Go 1.25 or newer. The resulting executable does not require Go.

```sh
git clone https://github.com/Andiedie/agys.git
cd agys
go build -trimpath -o agys .
./agys doctor
./agys add work
./agys add personal
./agys
```

Use ↑/↓ or `j`/`k`, Enter to start, Esc to cancel. Select **New profile** to create one. For SSH use `./agys add work --no-browser` instead of the regular `add` command. Complete OAuth only in the official client. If interrupted, the directory remains; retry with `./agys work login`.

```sh
./agys work                      # terminal 1
./agys work                      # terminal 2, same account and settings
./agys --profile personal        # terminal 3, different account
./agys work models
./agys work usage
./agys work -c
./agys work -- -p 'Review this project'
./agys work login --status
./agys work logout               # affects this entire profile
```

- `agys ls` / `agys list` work offline, even without `agy`. `saved` means a nonempty file, not a valid login. Other states are `missing`, `empty`, and `unsafe`.
- `agys rm work` requires typing `work` again. This deletes the local directory **including conversations** without following symlinks. It does not revoke Google access. Running sessions share a directory lock; removal needs an exclusive lock. A child inheriting the lock can delay removal after the session exits.
- `agys --help` / `agys --version` describe the wrapper. Prefix a native argument with the profile name. Use `--profile NAME` in scripts or for names like `ls`. Names match `^[a-z0-9][a-z0-9_-]{0,63}$`. A typo never auto-creates a profile.

## Isolation limits

- Requires `agy` **1.5.32 or 1.6.0**. Other versions are refused because `--gemini_dir` and `AGY_CLI_FORCE_FILE_TOKEN_STORAGE=true` are internal interfaces. `agys` sets `AGY_CLI_DISABLE_AUTO_UPDATE=true` for its processes. Update separately with native `agy update` only after checking compatibility. Re-run `agys doctor` after upgrades. It tests a malformed marker in a disposable directory, not a live account or every keyring operation.
- The selected root is `~/.agys/NAME`, not `~/.gemini`. Global instructions, trust, hooks, settings and conversations may differ. The launcher checks ownership, tightens private directories to `0700` and existing credential files to `0600`. Keep `~/.agys` out of backups, sync, version control and shared workspaces. Do not link profile state to another profile or home.
- For Google OAuth only. Unset `AGY_ADC_AUTH` and avoid API-key provider settings. `GEMINI_HOME` is removed in the launched process. The current directory, Git configuration, SSH agent and standard streams stay in place. `agys` returns 2 for wrapper errors; otherwise the client owns the exit status.
- `agy` owns refresh and shared state. Avoid login/logout while another session uses the same profile. A bare `agy` started **inside** a session can inherit the file-storage switch but not the directory flag. Use `agys NAME` for nested launches. This is not a sandbox: programs running as your OS user can read your files.
- Shared servers, ACP, hub, remote control, installation/update and directory overrides are outside this launcher's scope. On 1.6.0 it adds `--no-server`. The `--` separator does not disable the isolation checks. If a prompt is itself a restricted option, use the inline form (e.g. `--prompt=--server` rather than `-p --server`).

## Development

```sh
go test -race ./...
go vet ./...
go build -o agys .
python3 test/terminal.py ./agys
```

CI uses an isolated test client, not Google credentials. See [verification notes](TESTING.md) for native checks and remaining tests. Independent project, not affiliated with Google.
