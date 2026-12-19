# Verification

The Go tests start the real `agys` entry point under a temporary home with a small local `agy` stand-in. They check exit status, literal argument boundaries, process replacement, permissions, lock lifetime, Git configuration, preservation of the SSH socket variable, and safe deletion. The Python PTY test checks the interactive selector against a local stand-in. Neither uses accounts.

## Native offline checks

Development checks used the installed `agy` on macOS arm64 (1.6.0) and Linux x86-64 (1.5.32). The tests restricted external network and host credential access and used temporary homes. They are not equivalent to a signed-in session.

- `doctor`: the client reported the expected parse failure for the temporary marker.
- With malformed markers in the native home, selected profile and another profile, `login --status` reported a parse error; `models` and `usage` required authentication. `logout` cleared only the selected malformed marker. No valid credentials were used.
- Two terminals for one profile and a third for a different profile reached native onboarding concurrently. Removal was blocked while each profile was open.

## Before claiming signed-in compatibility

Use dedicated test accounts and a disposable OS user with a test keyring. Never copy production tokens, print keyring contents, check credentials into Git or send authorization codes to CI.

1. Record the native client's identity privately, the installed binary's digest and existing `.old` files. On macOS record the keychain database size and modification time, plus metadata of the target item; database timestamps alone are inconclusive. On Linux observe calls to the test Secret Service.
2. Run `agys doctor`. Run `agys add work` and `agys add personal` and sign in to different accounts. Check file ownership, mode and directory without printing content. Check the native identity and keyring again.
3. Open `agys work` twice and `agys personal` once in the same project. Check each signed-in account indicator, then run `models` for each profile. Verify `pwd`, a project file, `git status` and a read-only Git operation against an authorized SSH remote from the sessions.
4. Keep sessions open through a real refresh. Verify successful authenticated requests after refresh, the expected account on each terminal and profile-local credential writes. Check the client digest, leftover `.old` files and native keyring again.
5. Close the work sessions; run `agys work logout`. Confirm `personal` and the native client still work under their original identities. Repeat the exercise on both platforms before reporting a passed release gate.
