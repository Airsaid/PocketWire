# Contributing to PocketWire

Thanks for your interest in PocketWire! Bug reports, feature requests, and pull requests are welcome.

## Development

Requirements: Go 1.26+ and Android SDK Platform-Tools (`adb`). A real phone or an emulator is useful for manual testing.

```sh
make build      # builds bin/pocketwire
make check      # gofmt check, go vet, and go test -race
make lint       # golangci-lint (downloaded on first run)
make install    # installs to ~/.local/bin/pocketwire (override with PREFIX=...)
```

PocketWire has no third-party Go dependencies. Please keep it that way unless a dependency clearly reduces complexity, and explain the reason in the pull request.

## Commit messages

Follow [Conventional Commits](https://www.conventionalcommits.org/en/v1.0.0/). Write the subject as `<type>[optional scope]: <description>`. Use a short imperative description and put the scope in parentheses when it helps identify the affected component.

Use `feat` for new features, `fix` for bug fixes, `docs` for documentation, `test` for changes to tests, and `ci` for CI workflows. For example:

```text
fix(adb): reconnect after a dropped connection
```

For a breaking change, add `!` before the colon (as in `feat(cli)!: rename the device flag`), add a `BREAKING CHANGE:` footer explaining the impact, or use both.

## Pull requests

- Open an issue first for larger changes so the approach can be discussed.
- Keep each pull request focused on one change.
- Format code with `gofmt` and make sure `make check` and `make lint` pass.
- Add tests for parsing and decision logic; device-dependent behavior can be described with manual test steps instead.
- Mention the phone model and Android version you tested on, if any.
- Update `README.md`, `README.zh-CN.md`, `skill/SKILL.md`, and `CHANGELOG.md` when user-visible behavior changes.

## Reporting bugs

Use the bug report template and include the output of `pocketwire doctor --json`, the phone model, and the Android version.

Security issues should be reported privately; see [SECURITY.md](SECURITY.md).
