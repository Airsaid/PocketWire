# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Removed

- **Breaking change.** PocketWire now focuses on connecting Android devices, deploying apps, and reading logs. The `screenshot`, `ui`, `tap`, `wait`, `type`, `keyboard`, `key`, `swipe`, `scroll`, `mirror`, `shell`, `adb`, and `open` commands have been removed. Automatic confirmation of recognized system install prompts remains part of APK installation.

## [0.1.1] - 2026-12-01

### Changed

- Install hints for adb, Tailscale, and scrcpy now match the current OS: Homebrew on macOS, apt or the Tailscale install script on Linux, and winget on Windows.
- PocketWire now requires Go 1.26. Release binaries are built with a supported Go version that includes the latest standard library security fixes.

### Fixed

- Tailscale is found at its default install location on Windows when it is not on `PATH`.

## [0.1.0] - 2026-11-30

### Added

- `setup` enables adb network debugging over USB and records the phone's Tailscale and LAN addresses.
- Automatic connection for every command, in the order USB > manual address > Tailscale > LAN, with serial-number verification.
- `up [--watch]`, `down [--close]`, `status`, `devices`, `default`, `remove`, and `doctor` for connection management.
- `run` builds, installs, and launches the app module; network installs resume after drops and send only changed bytes against a local APK cache.
- Automatic confirmation of system install prompts such as Xiaomi / HyperOS "USB install".
- `logs`, `screenshot`, `ui`, `tap`, `wait`, `type`, `keyboard`, `key`, `swipe`, `scroll`, `mirror`, `shell`, and `adb` for operating the phone.
- `--json` output, stable exit codes, and fix hints for AI agents.
- `guide` and `init` to print or install the bundled `pocketwire` agent skill.

[Unreleased]: https://github.com/Airsaid/PocketWire/compare/v0.1.1...HEAD
[0.1.1]: https://github.com/Airsaid/PocketWire/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/Airsaid/PocketWire/releases/tag/v0.1.0
