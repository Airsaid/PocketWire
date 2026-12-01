# PocketWire

English | [中文](README.zh-CN.md)

[![CI](https://github.com/Airsaid/PocketWire/actions/workflows/ci.yml/badge.svg)](https://github.com/Airsaid/PocketWire/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/Airsaid/PocketWire)](https://github.com/Airsaid/PocketWire/releases)
[![Go](https://img.shields.io/github/go-mod/go-version/Airsaid/PocketWire)](go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

Use your Android phone from anywhere: plugged in over USB, or remotely over Tailscale while you are away. PocketWire is built for both humans and AI agents. Inspired by the iOS tool [RoamRun](https://github.com/mh-mobile/RoamRun).

- **Set up once**: plug in USB and run `pocketwire setup`.
- **One command afterwards**: run `pocketwire up` and Android Studio sees the phone, ready to Run or Debug. Every other command connects automatically, so `up` is optional.
- **AI-native**: `pocketwire ui` lists on-screen elements with tap coordinates, and `tap "Sign in"`, `wait "Home"`, and `logs --crash` work directly. Every command supports `--json`, with stable exit codes and fix hints. `pocketwire init` installs the usage guide as an agent skill.

## Install

Install PocketWire in one of these ways:

1. **Prebuilt binary**: download the archive for your platform from [Releases](https://github.com/Airsaid/PocketWire/releases), extract it, and put `pocketwire` on your `PATH`.
2. **Go** (Go 1.26+):

```sh
go install github.com/Airsaid/PocketWire/cmd/pocketwire@latest
```

3. **From source**:

```sh
make install            # installs ~/.local/bin/pocketwire; or PREFIX=/usr/local make install
```

### Dependencies

- **adb** (Android SDK Platform-Tools) is required. PocketWire finds it on `PATH`, under `ANDROID_HOME` / `ANDROID_SDK_ROOT`, or in the default Android Studio SDK folder.
- **[Tailscale](https://tailscale.com)** is needed for remote use, on both the computer and the phone, signed in to the same tailnet. Install it on the phone from its app store.
- **scrcpy** is optional and only used by `pocketwire mirror`.

| | macOS | Linux | Windows |
|---|---|---|---|
| adb | `brew install --cask android-platform-tools` | `sudo apt install adb` (or your distribution's package) | `winget install Google.PlatformTools` |
| Tailscale | `brew install --cask tailscale` | `curl -fsSL https://tailscale.com/install.sh \| sh` | `winget install Tailscale.Tailscale` |
| scrcpy | `brew install scrcpy` | `sudo apt install scrcpy` | `winget install Genymobile.scrcpy` |

Tested on macOS with a Xiaomi 15 (HyperOS, Android 16). Linux and Windows builds are provided but have not been tested yet; feedback is welcome.

## First-time setup

1. On the phone, enable **Developer options › USB debugging**. On Xiaomi / HyperOS, also enable **Install via USB** and **USB debugging (Security settings)**.
2. Open Tailscale on the phone and keep it as the **active VPN**. Android allows only one VPN at a time.
3. Connect the phone over USB, allow debugging on the phone, and check "Always allow".
4. Run:

```sh
pocketwire setup          # detects the phone, enables network debugging, records Tailscale and LAN addresses
pocketwire init           # optional: installs the pocketwire skill for agents such as Codex and Claude Code
```

You can unplug USB afterwards.

## Daily use

```sh
pocketwire up             # connect the phone; Run / Debug directly from Android Studio
pocketwire up --watch     # for long debugging sessions; reconnects after drops
pocketwire run            # build, install, and launch the app from the project directory
pocketwire status         # where the phone is and how it is connected
pocketwire doctor         # check the environment step by step, with fixes
```

To let an AI drive the phone, just say something like "Use PocketWire to run this project, sign in, and check the home screen for errors". With the skill installed, the agent runs commands such as:

```sh
pocketwire run
pocketwire ui
pocketwire tap "Sign in"
pocketwire wait "Home"
pocketwire logs com.example.app --level W
```

## Commands

| Category | Commands |
|---|---|
| Connection | `setup` `up [--watch]` `down [--close]` `status` `devices` `default <name>` `remove <name>` `doctor` |
| App | `run [--module M] [--variant debug] [--no-build]` (detects the app module) `install <apk>` `launch <pkg>` `stop <pkg>` `open <url>` |
| Logs | `logs [pkg] [--lines 200] [--level E] [--crash] [--follow] [--clear]` |
| Screen | `screenshot` `ui [--all]` `tap` `wait` `type [--enter]` `keyboard` `key` `swipe` `scroll` `mirror` |
| Other | `shell <cmd>` `adb <args>` (phone selected automatically) `guide` `init` |

Global flags:

- `--json`: output JSON.
- `-d <name|serial>`: choose the target when several phones are available, by configured name or adb serial (for example the emulator `emulator-5554`, which needs no `setup`). The `POCKETWIRE_DEVICE` or `ANDROID_SERIAL` environment variables work too.

Non-ASCII input: `input text` only supports ASCII. Run `pocketwire keyboard` once to install [ADBKeyBoard](https://github.com/senzhk/ADBKeyBoard) on the phone. The APK is pinned to a fixed version and verified by SHA-256. After that, `type` temporarily switches to ADBKeyBoard for any text and switches back to the previous input method when done.

Exit codes:

- `0`: success.
- `1`: error.
- `2`: usage error.
- `3`: cannot reach the phone.
- `4`: element not found, or wait timed out.

## How it works

Android's adb can connect directly to `IP:port`, so there is no need to fake Bonjour records or relay traffic as RoamRun does. PocketWire automates the steps you would otherwise do by hand:

1. `setup` runs `adb tcpip 5555` over USB, then reads the Tailscale address (`100.64.0.0/10` or `fd7a:115c:a1e0::/48` on `tun*`) and the LAN address from the phone's `ip addr`, and saves them to the config file.
2. Every command first makes sure the phone is connected, in this order: USB > manual address > Tailscale > LAN.
   - Candidate addresses are probed concurrently before `adb connect`.
   - After connecting, `ro.serialno` is checked so a reassigned IP never connects to the wrong device.
   - If Tailscale is installed on the computer, the address is re-resolved by node name.
3. If Tailscale is installed on the phone later, or the phone changes Wi‑Fi, PocketWire updates the saved addresses the next time it reaches the phone by any route.
4. Network debugging is turned off when the phone reboots. Plug in USB once and run `pocketwire up` to turn it back on.
5. When installing over the network (`run`, `install`), the APK is appended in 1 MB chunks to `/data/local/tmp` on the phone, named after its SHA-256. After a drop, PocketWire reconnects and resumes from the bytes already on the phone; if a run does not finish, the next run continues. Once complete, the SHA-256 is verified before `pm install`.
6. After each successful install, PocketWire caches the APK under `pocketwire/apks/` in the user cache directory. On the next network `run`, if the installed version matches the cache, an rsync-style rolling hash finds the changed bytes, only those bytes are sent, and the new APK is rebuilt on the phone from the installed `base.apk`. PocketWire does not use adb's `--fastdeploy` because platform-tools 37 misdetects the device API level and silently falls back to a full transfer.
7. During installation, PocketWire watches the foreground window. When a system installer prompt appears (such as Xiaomi's "USB install" prompt), it taps the "continue install" button by exact text match.

Config and cache locations (set `POCKETWIRE_CONFIG` to use another config file):

| | Config file | Cache |
|---|---|---|
| macOS | `~/Library/Application Support/pocketwire/config.json` | `~/Library/Caches/pocketwire/` |
| Linux | `~/.config/pocketwire/config.json` (`$XDG_CONFIG_HOME`) | `~/.cache/pocketwire/` (`$XDG_CACHE_HOME`) |
| Windows | `%AppData%\pocketwire\config.json` | `%LocalAppData%\pocketwire\` |

## Known limitations

- **Plug in USB again after a reboot**: the `adb tcpip` state is lost on reboot. Without root, it cannot persist across reboots.
- **Security**: with network debugging on, the phone listens on port 5555 on all network interfaces. Connections still need this computer's authorized adb key, but on public Wi‑Fi the exposure is higher. Run `pocketwire down --close` when you are done.
- **Only one VPN**: if another VPN or proxy app is active on the phone, Tailscale cannot run at the same time and the remote address is unavailable.
- **Relayed connections are slow**: if both ends are behind strict NAT (for example the phone on cellular and the computer behind home broadband), Tailscale cannot connect directly and traffic goes through a DERP relay. Small commands such as `ui` and `tap` then take a few seconds each, and screenshots are much slower. In mainland China, connections to the official relays are also often reset. `pocketwire status` shows whether the connection is relayed. To improve it, give both ends IPv6 for direct connections, or run your own DERP relay.
- **Non-ASCII input**: `input text` only supports ASCII. Run `pocketwire keyboard` once before typing other text; it installs the open-source [ADBKeyBoard](https://github.com/senzhk/ADBKeyBoard).
- **Plugging or unplugging USB drops the network connection**: some phones (for example Xiaomi / HyperOS) restart adbd when USB is plugged or unplugged, briefly dropping the network connection. The next command reconnects automatically.
- **Xiaomi / HyperOS**: every `adb install` may show a "USB install" prompt on the phone, and the install is rejected if it is not confirmed within 10 seconds. PocketWire taps "continue install" automatically, but the phone must be unlocked with the screen on.
- **Lock screen and secure screens**: the phone cannot be operated while locked, and screenshots of FLAG_SECURE screens may be black.
- **Network state**: Tailscale may pause when the screen is off for a long time or the app is restricted by battery saving. For remote debugging, keep the screen on and exempt Tailscale from battery optimization.

## Contributing

Issues and pull requests are welcome. See [CONTRIBUTING.md](CONTRIBUTING.md) for the development workflow.

## Security

Please do not report security vulnerabilities in public issues. See [SECURITY.md](SECURITY.md).

## License

[MIT](LICENSE)
