# Verification

The Go tests start the real `agys` entry point under a temporary home with a small local `agy` stand-in. They check exit status, literal argument boundaries, process replacement, permissions, lock lifetime, Git configuration, preservation of the SSH socket variable, and safe deletion. The Python PTY test checks the interactive selector against a local stand-in. Neither uses accounts.

## Native offline checks

Development checks used the installed `agy` on macOS arm64 (1.6.0) and Linux x86-64 (1.5.32). The tests restricted external network and host credential access and used temporary homes. They are not equivalent to a signed-in session.

- `doctor`: the client reported the expected parse failure for the temporary marker.
- With malformed markers in the native home, selected profile and another profile, `login --status` reported a parse error; `models` and `usage` required authentication. `logout` cleared only the selected malformed marker. No valid credentials were used.
- Two terminals for one profile and a third for a different profile reached native onboarding concurrently. Removal was blocked while each profile was open.

## Conversation moves

`go test -count=1 ./...` exercises the command with disposable profiles. The checks cover round trips with the same file identity, different IDs running concurrently, both native lock types, unresolved duplicates, interrupted transfers, late SQLite writes and rollback on a final rename collision. Use `go test -run '^$' -bench '^BenchmarkMove$' -benchtime=100x` to measure lookup, locks, validation and same-filesystem moves of sparse 1 MiB and 128 MiB fixtures with 18 attachments each. This excludes `agy` startup and model latency.

Native offline conversation checks covered macOS arm64 with `agy` 1.6.0 and Linux x86-64 in a container with `agy` 1.5.32 and 1.6.0. Each run used a temporary HOME, a clean environment, blocked external network access, a dummy Gemini API key and two disposable profiles. A short print timeout let the client save each test input before exiting with code 3 without a model reply.

Linux x86-64 compatibility probes with `agy` 1.6.1 covered version reporting, the `--no-server` flag, directory routing and the temporary credential-read check used by `agys doctor`. A full 1.6.1 offline conversation round-trip was not run.

After A → B → A → B, all four input markers and the preceding steps were present under a single ID. The database kept the same file identity and only the current profile held the database and attachment directory. A native process holding its presence lock blocked a forced move until it exited. The Linux checks also ran SQLite `quick_check` on each closed database. On macOS the old profile no longer listed the conversation, though a separate check found a cached summary at the source after reopening. The launcher leaves native indexes alone.

Signed-in cross-account replies and interactive `/resume` cache refresh still need verification. For a live check use the disposable accounts described below. Send a unique test phrase in A. Close A, resume by ID in B from the same project and ask for the phrase. Add a second phrase in B and repeat in A. Verify the account, both phrases, attachments, workspace trust and unrelated history in each profile.

### Interrupted moves

The empty `~/.agys/.resume/ID` directory provides the per-ID lock. During a move `pending/` marks work in progress. On a normal rename error the launcher reverses the completed moves. A crash or rollback failure can leave `pending/` in place. Further moves for that ID stop until the files have been reconciled.

Close both sessions and preserve the affected files first. Compare `conversations/ID.db`, `annotations/ID.pbtxt` and `brain/ID/` under each profile's `antigravity-cli/`. During a forced move `pending/` may hold the previous destination files under their base names. Keep each version together. Do not discard journals or overwrite files to unblock the launcher. Once you have verified one complete set and saved any conflicting version, remove the empty `pending/` directory. If unsure, keep everything and report the error without posting private data.

## Before claiming signed-in compatibility

Use dedicated test accounts and a disposable OS user with a test keyring. Never copy production tokens, print keyring contents, check credentials into Git or send authorization codes to CI.

1. Record the native client's identity privately, the installed binary's digest and existing `.old` files. On macOS record the keychain database size and modification time, plus metadata of the target item; database timestamps alone are inconclusive. On Linux observe calls to the test Secret Service.
2. Run `agys doctor`. Run `agys add work` and `agys add personal` and sign in to different accounts. Check file ownership, mode and directory without printing content. Check the native identity and keyring again.
3. Open `agys work` twice and `agys personal` once in the same project. Check each signed-in account indicator, then run `models` for each profile. Verify `pwd`, a project file, `git status` and a read-only Git operation against an authorized SSH remote from the sessions.
4. Keep sessions open through a real refresh. Verify successful authenticated requests after refresh, the expected account on each terminal and profile-local credential writes. Check the client digest, leftover `.old` files and native keyring again.
5. Close the work sessions; run `agys work logout`. Confirm `personal` and the native client still work under their original identities. Repeat the exercise on both platforms before reporting a passed release gate.
