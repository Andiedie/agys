# Changelog

[All releases](https://github.com/Andiedie/agys/releases) · [Compatibility checks](TESTING.md)

## [v0.7.0](https://github.com/Andiedie/agys/releases/tag/v0.7.0) · 2026-12-31

`agys orca start` refreshes stale Orca-managed hooks automatically for the profile it is launching and prints a one-line notice, instead of refusing until `agys orca sync` is run manually. Only the launched profile is updated, user hooks and settings are preserved, and refresh refuses while that profile has an active session. Missing or conflicting hooks still refuse launch. `agys orca sync` remains available to refresh every profile or repair after reviewing a conflict.

## [v0.6.0](https://github.com/Andiedie/agys/releases/tag/v0.6.0) · 2026-12-27

`agys orca start` reads the profile from the model id: `--model MODEL@NAME` starts a new conversation with that profile, and `--model MODEL@NAME:resume` continues the newest conversation of the current workspace, moving it from whichever profile holds it. Unlike the first-line prompt directive, this works with one-step and cross-computer `orca orchestration worker-start`, and repeating the same arguments is safe. A conversation named in the arguments without a profile now opens in the profile that holds it. The `[agys-profile=NAME]` directive keeps working.

## [v0.5.0](https://github.com/Andiedie/agys/releases/tag/v0.5.0) · 2026-12-21

Add optional conversation takeover to `agys orca start`: `[agys-profile=kivo resume=andie]` selects the newest top-level conversation in the exact current workspace from the source Profile, moves it to the target Profile using the existing single-copy move, and resumes it with native `agy --conversation <UUID>`. `resume=<UUID>` names an explicit conversation. Plain Profile markers never auto-resume; active, ambiguous, stale, unsafe or duplicate conversations refuse before launch.

## [v0.4.0](https://github.com/Andiedie/agys/releases/tag/v0.4.0) · 2026-12-20

Add optional Orca terminal-Agent integration without changing Orca or supporting Orca Chat. `agys orca enable`, `sync`, `status` and `disable` merge the Orca-managed Antigravity hooks into `agys` profiles, preserving user hooks and refusing active or conflicting profiles. `agys orca start` is the fixed Orca Command entry: prompt launches select a profile from a first-line `[agys-profile=NAME]` directive (or `--profile`), while empty interactive launches show an existing-profile menu. Shared non-secret settings in `~/.agys/_shared/settings.json` are applied per launch through native `--settings` with a merged `trustedWorkspaces` union; Orca launches also include Orca's pre-trusted workspaces. `agys orca start` passes Orca's `--version` query through to `agy` unchanged and rejects all `acp` calls, so Orca's Antigravity model list/model picker is unavailable through this Command; terminal launches are unaffected.

## [v0.3.1](https://github.com/Andiedie/agys/releases/tag/v0.3.1) · 2026-12-20

Remove the hard-coded `agy` version allowlist. `agys` now launches whatever version the installed client reports and adds `--no-server` for 1.6.0 and later; `1.5.32` still works without that flag. Unrecognised version strings are not blocked either. Native compatibility probes cover `agy` 1.6.1 on Linux. Existing profiles and storage are unchanged.

## [v0.3.0](https://github.com/Andiedie/agys/releases/tag/v0.3.0) · 2026-12-19

Resume a conversation by its full ID in another local profile. `agys` moves the selected conversation and its files on the same filesystem, leaving a single resumable copy. Active sessions and ambiguous sources block the move. `--force` can discard a duplicate at the destination when the source is unique. See [conversation moves](README.md#move-a-conversation-between-profiles) before deleting a profile.

## [v0.2.0](https://github.com/Andiedie/agys/releases/tag/v0.2.0) · 2026-12-19

`agys ls --json` and `agys list --json` let tools such as [QuotaPace](https://github.com/Andiedie/QuotaPace) discover profiles offline. Schema 1 exposes names and credential file states only. Text output, launch behavior and existing profiles are unchanged.

## [v0.1.0](https://github.com/Andiedie/agys/releases/tag/v0.1.0) · 2026-12-19

First standard release for Apple silicon and Linux x86-64. Setup instructions and checksums now live on the release page. Both READMEs point to the latest release.

Profile storage and launch behavior are unchanged from the first beta. `agy` 1.5.32 and 1.6.0 are supported. [Verification notes](TESTING.md) distinguish offline tests from the outstanding live OAuth checks.

## [v0.1.0-beta.1](https://github.com/Andiedie/agys/releases/tag/v0.1.0-beta.1) · 2026-12-19

First public beta. Download the standalone launcher for Apple silicon or Linux x86-64. The official `agy` binary is not included.

- Pick a profile interactively or use `agys NAME` in a project. Open multiple sessions on the same profile or different profiles at the same time.
- Create a profile with `add`, inspect local credential metadata with `ls`, and confirm removal by typing the name. A shared directory lock prevents removal while a session holds it.
- Keep `HOME`, working directory, terminal, input, output and the native exit status. Run `doctor` to check how the installed client reads a disposable credential marker.

**Compatibility:** `agy` 1.5.32 and 1.6.0 only. Unknown versions stop before profile launch. Native offline checks covered macOS arm64 with 1.6.0 and Linux amd64 with 1.5.32. Live OAuth and refresh isolation are not verified.
