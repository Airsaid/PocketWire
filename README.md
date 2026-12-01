# PocketWire

English | [中文](README.zh-CN.md)

[![CI](https://github.com/Airsaid/PocketWire/actions/workflows/ci.yml/badge.svg)](https://github.com/Airsaid/PocketWire/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/Airsaid/PocketWire)](https://github.com/Airsaid/PocketWire/releases)
[![Go](https://img.shields.io/github/go-mod/go-version/Airsaid/PocketWire)](go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

Run and debug apps on your Android phone, even when it’s somewhere else. Use Android Studio as usual, or build, install, and launch your app with one command: `pocketwire run`.

## Ask your AI agent to install PocketWire

Copy this prompt into Codex, Claude Code, or another coding agent:

> Install PocketWire for me using the README at <https://github.com/Airsaid/PocketWire>. Prefer the official prebuilt binary for my OS and architecture, and reuse adb if it’s already installed. Verify the installation with `pocketwire version`, then run `pocketwire init` to install the agent guide. When you’re done, tell me how to run my current Android project on my phone.

`pocketwire init` installs the skill in the agent directories it detects. Other agents can run `pocketwire guide` to read the guide for the installed version in the current session.

Once installed, try asking: “Run my current Android project on my phone, then check the app’s crash logs.”

## Manual installation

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
- For connections across different networks, install **Tailscale** on the computer and phone and sign both in to the same tailnet. USB and same-LAN connections work without Tailscale. [Tailscale downloads](https://tailscale.com/download)

| | macOS | Linux | Windows |
|---|---|---|---|
| adb | `brew install --cask android-platform-tools` | `sudo apt install adb` (or your distribution's package) | `winget install Google.PlatformTools` |
| Tailscale | `brew install --cask tailscale` | `curl -fsSL https://tailscale.com/install.sh \| sh` | `winget install Tailscale.Tailscale` |

Primarily tested on macOS. Linux and Windows builds are provided but have not been tested yet; feedback is welcome.

## Run on your phone

Enable **Developer options › USB debugging**, connect the phone to the computer by USB, and accept the debugging authorization on the phone.

| Where is the phone? | How to connect |
|---|---|
| Plugged in by USB | With one authorized device connected, run `pocketwire run` from the project directory. You can skip `setup`. |
| On the same LAN | Connect the computer and phone to the same LAN. While USB is connected, run `pocketwire setup` once to enable network debugging and save the LAN address. Then unplug USB. |
| On another network | Before leaving the phone, connect both devices to the same Tailscale tailnet and keep Tailscale active on the phone. With USB connected, run `pocketwire setup` once to save the phone’s Tailscale address. Then unplug USB. |

After setup, choose how to run the app over the network.

- **Android Studio** — Run `pocketwire up`, select the phone in Android Studio, then click **Run** or **Debug**. Use `pocketwire up --watch` to reconnect after drops during a long session.
- **CLI** — Run `pocketwire run` from the Gradle project directory. It connects automatically, builds the app, installs the APK, and launches the app. Use the package name from the result to read its logs.

```sh
pocketwire run
pocketwire logs com.example.app --level W
pocketwire logs com.example.app --crash
```

**After the phone reboots**, reconnect USB and run `pocketwire up` to enable network debugging again. Use `pocketwire status` to see the current route or `pocketwire doctor` to diagnose a connection problem.

## Commands

| Category | Commands |
|---|---|
| Connection | `setup` `up [--watch]` `down [--close]` `status` `devices` `default <name>` `remove <name>` `doctor` |
| App | `run [--module M] [--variant debug] [--no-build]`, `install <apk>`, `launch <pkg> [--restart]`, `stop <pkg>` |
| Logs | `logs [pkg] [--lines 200] [--level E] [--crash] [--follow] [--clear]` |
| Agent guide | `guide` prints the usage guide. `init` installs it as a skill for agents such as Codex and Claude Code. |
| CLI information | `help` lists commands. `version` prints the installed version. |

Use `--json` for machine-readable results. With several devices, select one by configured name or adb serial, for example `pocketwire -d emulator-5554 run`. Emulators need no setup. You can also select the target with `POCKETWIRE_DEVICE` or `ANDROID_SERIAL`.

| Exit code | Meaning |
|---|---|
| `0` | Success |
| `1` | Other error |
| `2` | Invalid usage |
| `3` | Cannot reach the phone |
| `4` | No matching APK or launchable app found |

## How it works

Android's adb can connect directly to `IP:port`, so no Bonjour records or traffic relay are needed. PocketWire automates the steps you would otherwise do by hand:

1. `setup` runs `adb tcpip 5555` over USB, then reads the Tailscale address (`100.64.0.0/10` or `fd7a:115c:a1e0::/48` on `tun*`) and the LAN address from the phone's `ip addr`, and saves them to the config file.
2. Commands that need a configured phone try USB, a manually configured address, Tailscale, then LAN.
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

- **Security**: with network debugging on, the phone listens on port 5555 on all network interfaces. Connections still need this computer's authorized adb key, but on public Wi‑Fi the exposure is higher. Run `pocketwire down --close` when you are done.
- **Only one VPN**: if another VPN or proxy app is active on the phone, Tailscale cannot run at the same time and the remote address is unavailable.
- **Relayed connections** — When Tailscale uses a DERP relay, APK transfers can take longer. `pocketwire status` shows whether Tailscale is connected directly or through a relay.
- **Plugging or unplugging USB drops the network connection**: some phones (for example Xiaomi / HyperOS) restart adbd when USB is plugged or unplugged, briefly dropping the network connection. The next command reconnects automatically.
- **Xiaomi / HyperOS**: every `adb install` may show a "USB install" prompt on the phone, and the install is rejected if it is not confirmed within 10 seconds. PocketWire taps "continue install" automatically, but the phone must be unlocked with the screen on.
- **Network state**: Tailscale may pause when the screen is off for a long time or the app is restricted by battery saving. For remote debugging, keep the screen on and exempt Tailscale from battery optimization.

## Contributing

Issues and pull requests are welcome. See [CONTRIBUTING.md](CONTRIBUTING.md) for the development workflow.

## Security

Please do not report security vulnerabilities in public issues. See [SECURITY.md](SECURITY.md).

## License

[MIT](LICENSE)
