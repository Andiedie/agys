# Security

**If a session shows the wrong account, stop using it.** Do not run `logout` to see which account it affects. Close the sessions and avoid further writes until you know which profile was selected. If a credential may have been exposed, review access and revoke it through your Google account.

## Private reports

[Open a private security report](https://github.com/Andiedie/agys/security/advisories/new) for credential exposure, a keyring write you did not expect, a profile mix-up or deletion outside the selected profile. Please do not open a public issue for these cases.

Include the OS and architecture, `agys --version`, the `agy` version, steps using fictional profile names, and what changed. State whether another session was open. **Never include tokens, OAuth links or codes, keyring dumps, account identifiers, terminal recordings or files from `~/.agys`.** Reports in English or Chinese are welcome.

## What profiles protect

The launcher selects a different client data directory, not a different OS user. Processes with your privileges can access those files, including commands run by a coding agent. Use separate OS accounts if you need a security boundary.

- Keep `~/.agys` on a private local filesystem. Exclude it from cloud sync, backups and source control. Do not mount or link external data inside a profile.
- `agys` checks directory ownership, tightens profile directories to `0700` on launch and checks existing credential files for links, ownership and `0600` permissions. `agy` writes new credentials. Treat them as secrets even if an access token has expired.
- `agys` does not copy tokens from the system keyring or manage refresh itself. The client storage switches are internal. A successful `doctor` checks the read path, not the full OAuth lifecycle.
- The latest release is the review target. If you see a problem on another version, include that version rather than reproducing on a valuable account.

## Distribution

Use archives from [GitHub Releases](https://github.com/Andiedie/agys/releases). Compare the archive's SHA-256 to `SHA256SUMS` before extraction. The checksum detects corruption; it is not an independent signature. The macOS build has an ad hoc signature, not an Apple Developer ID signature or notarization.
