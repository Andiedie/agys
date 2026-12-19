# Contributing to agys

Small, reproducible reports are useful, especially when an upstream `agy` update changes behavior. English and Chinese are both welcome. Search [existing issues](https://github.com/Andiedie/agys/issues) before opening a new one. Use the [private reporting route](SECURITY.md) for credential or isolation problems.

## Work locally

Use Go 1.25+, Python 3 and Git on macOS or Linux. You do not need a Google account or an installed `agy` for these checks.

```sh
go mod verify
go fmt ./...
go vet ./...
go test -race -count=1 ./...
CGO_ENABLED=0 go build -trimpath -o agys .
python3 test/terminal.py ./agys
```

The Go tests call the CLI in a separate process. The terminal test uses a pseudo-terminal and a local stand-in so it can check key handling and exit status without signing in. The README illustration uses the actual picker output from disposable `personal` and `work` profiles, not user credentials.

## Before a pull request

- Give a small failing example or a regression test. Keep the existing `agy` executable, host keyring, shell startup files and real account data out of tests.
- Preserve the difference between a nonempty credential file and a valid session. Name the OS, architecture and client version for any native checks. Include the checks you could not run.
- When adding or claiming support for an `agy` version, follow [the native test plan](TESTING.md). Flag parsing alone is not evidence that the client uses the right store. `agys` does not block versions by number; keep version-based launch flags conservative and record tested platforms and versions.
- Keep English and Chinese usage examples in sync. Describe changes to storage, permissions or accepted clients in the [changelog](CHANGELOG.md).

See [community guidelines](CODE_OF_CONDUCT.md) for discussions and reviews.
