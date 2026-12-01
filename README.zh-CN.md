# PocketWire

[English](README.md) | 中文

[![CI](https://github.com/Airsaid/PocketWire/actions/workflows/ci.yml/badge.svg)](https://github.com/Airsaid/PocketWire/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/Airsaid/PocketWire)](https://github.com/Airsaid/PocketWire/releases)
[![Go](https://img.shields.io/github/go-mod/go-version/Airsaid/PocketWire)](go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

即使手机不在身边，也能在 Android 真机上运行和调试应用。用 Android Studio 照常调试，或用 `pocketwire run` 一条命令构建、安装并启动应用。

## 让 AI 帮你安装

把这段话复制给 Codex、Claude Code 或其他编程智能体：

> 请按 <https://github.com/Airsaid/PocketWire> 的 README 为我安装 PocketWire。优先使用适合当前系统和架构的官方预编译版本，复用已有的 adb。安装后运行 `pocketwire version` 验证，并用 `pocketwire init` 安装使用指南。完成后告诉我，怎么把当前 Android 工程运行到手机上。

`pocketwire init` 会把技能安装到检测到的智能体目录。其他智能体可以直接运行 `pocketwire guide`，在当前会话中读取与已安装版本配套的指南。

安装好后可以直接说：“把当前 Android 工程运行到我的手机上，启动后看看有没有崩溃日志。”

## 手动安装

任选一种方式安装 PocketWire：

1. **预编译二进制**：从 [Releases](https://github.com/Airsaid/PocketWire/releases) 下载对应平台的压缩包，解压后把 `pocketwire` 放进 `PATH`。
2. **Go**（需要 Go 1.26+）：

```sh
go install github.com/Airsaid/PocketWire/cmd/pocketwire@latest
```

3. **源码**：

```sh
make install            # 安装到 ~/.local/bin/pocketwire；也可以用 PREFIX=/usr/local make install
```

### 依赖

- **adb**（Android SDK Platform-Tools）：必需。PocketWire 会依次在 `PATH`、`ANDROID_HOME` / `ANDROID_SDK_ROOT` 和 Android Studio 默认 SDK 目录中查找。
- **Tailscale** 用于异地连接。电脑和手机都要安装，并登录同一个 tailnet。通过 USB 或同一局域网连接时，无需安装 Tailscale。[下载 Tailscale](https://tailscale.com/download)

| | macOS | Linux | Windows |
|---|---|---|---|
| adb | `brew install --cask android-platform-tools` | `sudo apt install adb`（或发行版对应的包） | `winget install Google.PlatformTools` |
| Tailscale | `brew install --cask tailscale` | `curl -fsSL https://tailscale.com/install.sh \| sh` | `winget install Tailscale.Tailscale` |

主要在 macOS 上测试。Linux 和 Windows 提供预编译版本，但还没有实测，欢迎反馈。

## 在手机上运行应用

在手机上打开 **开发者选项 › USB 调试**，用 USB 连接电脑，并在手机上允许这台电脑调试。

| 手机在哪里？ | 如何连接 |
|---|---|
| 通过 USB 连接电脑 | 如果只连接了一台已授权的设备，在工程目录运行 `pocketwire run` 即可，可以跳过 `setup`。 |
| 在同一局域网 | 将电脑和手机连入同一局域网。保持 USB 连接，运行一次 `pocketwire setup`，开启网络调试并保存局域网地址，然后拔掉 USB。 |
| 在异地 | 离开手机前，让电脑和手机登录同一个 Tailscale tailnet，并保持手机上的 Tailscale 处于启用状态。通过 USB 运行一次 `pocketwire setup`，保存手机的 Tailscale 地址，然后拔掉 USB。 |

配置完成后，可以选择以下方式通过网络运行应用。

- **Android Studio** — 运行 `pocketwire up`，在 Android Studio 里选择手机，点击 **Run** 或 **Debug**。长时间调试时，可以用 `pocketwire up --watch` 在断线后自动重连。
- **命令行** — 在 Gradle 工程目录运行 `pocketwire run`。它会自动连接手机，构建、安装并启动应用。使用运行结果中的包名即可查看应用日志。

```sh
pocketwire run
pocketwire logs com.example.app --level W
pocketwire logs com.example.app --crash
```

**手机重启后**，重新插上 USB，运行 `pocketwire up` 恢复网络调试。用 `pocketwire status` 可以查看当前连接方式，遇到连接问题时用 `pocketwire doctor` 排查。

## 命令

| 类别 | 命令 |
|---|---|
| 连接 | `setup` `up [--watch]` `down [--close]` `status` `devices` `default <name>` `remove <name>` `doctor` |
| 应用 | `run [--module M] [--variant debug] [--no-build]`、`install <apk>`、`launch <pkg> [--restart]`、`stop <pkg>` |
| 日志 | `logs [pkg] [--lines 200] [--level E] [--crash] [--follow] [--clear]` |
| 智能体指南 | `guide` 输出使用指南。`init` 将指南安装为 Codex、Claude Code 等智能体的技能。 |
| CLI 信息 | `help` 列出命令。`version` 显示已安装的版本。 |

使用 `--json` 可获得机器可读的结果。有多台设备时，按配置名或 adb 序列号指定目标，例如 `pocketwire -d emulator-5554 run`。模拟器无需配置。也可以通过环境变量 `POCKETWIRE_DEVICE` 或 `ANDROID_SERIAL` 选择设备。

| 退出码 | 含义 |
|---|---|
| `0` | 成功 |
| `1` | 其他错误 |
| `2` | 用法错误 |
| `3` | 连不上手机 |
| `4` | 找不到匹配的 APK 或可启动应用 |

## 工作原理

Android 的 adb 可以直接按 `IP:端口` 连接，不需要伪造 Bonjour 记录或做流量中转。PocketWire 负责处理那些原本需要手动完成的步骤：

1. `setup` 通过 USB 执行 `adb tcpip 5555`，然后从手机的 `ip addr` 读取 Tailscale 地址（`tun*` 上的 `100.64.0.0/10` 或 `fd7a:115c:a1e0::/48`）和局域网地址，保存到配置文件。
2. 需要访问已配置手机的命令会依次尝试 USB、手动配置的地址、Tailscale 和局域网。
   - 会先并发探测这些地址能否访问，再执行 `adb connect`。
   - 连接后会检查 `ro.serialno`，避免同一个 IP 被分配给其他设备时连错。
   - 如果电脑上装有 Tailscale，还会按节点名重新解析地址。
3. 手机后来安装了 Tailscale，或换了 Wi‑Fi 时，下一次通过任意方式连上手机，PocketWire 都会自动更新保存的地址。
4. 手机重启后，adb 网络调试会关闭。此时插一次 USB 并运行 `pocketwire up`，就会自动重新开启。
5. 通过网络安装时（`run`、`install`），APK 会按 1 MB 分块追加到手机的 `/data/local/tmp`，文件名取自内容的 SHA-256。断线后会自动重连，从手机上已有的字节继续传；这次没传完，下次运行也会接着传。传完先校验 SHA-256，再执行 `pm install`。
6. 每次安装成功后，PocketWire 会把这份 APK 缓存在用户缓存目录的 `pocketwire/apks/` 下。下次通过网络 `run` 时，如果手机上已装版本和缓存一致，就用类似 rsync 的滚动哈希找出变化的字节，只发送这些字节，再在手机上用已装的 `base.apk` 拼出新 APK。PocketWire 没有使用 adb 的 `--fastdeploy`，因为当前 platform-tools 37 会误判设备 API 版本，悄悄退回整包传输。
7. 安装期间，PocketWire 会检查手机的前台窗口。遇到系统安装器（如小米的“USB 安装提示”）时，按按钮文字精确匹配并点击“继续安装”。

配置和缓存位置（可以用 `POCKETWIRE_CONFIG` 指定其他配置文件）：

| | 配置文件 | 缓存 |
|---|---|---|
| macOS | `~/Library/Application Support/pocketwire/config.json` | `~/Library/Caches/pocketwire/` |
| Linux | `~/.config/pocketwire/config.json`（`$XDG_CONFIG_HOME`） | `~/.cache/pocketwire/`（`$XDG_CACHE_HOME`） |
| Windows | `%AppData%\pocketwire\config.json` | `%LocalAppData%\pocketwire\` |

## 已知限制

- **安全性**：网络调试开启后，手机会在所有网络接口上监听 5555 端口。连接时仍然需要这台电脑的 adb 密钥授权，但在公共 Wi‑Fi 上仍会增加风险。不用时运行 `pocketwire down --close` 关闭。
- **只能启用一个 VPN**：如果手机上正在使用其他 VPN 或代理应用，Tailscale 就无法同时启用，远程地址也会不可用。
- **中继连接** — Tailscale 经过 DERP 中继时，传输 APK 可能需要更长时间。`pocketwire status` 会显示当前是直连还是经过中继。
- **插拔 USB 会断开网络连接**：部分手机（例如小米 / HyperOS）插拔 USB 时会重启 adbd，网络连接会短暂断开。之后的命令会自动重连。
- **小米 / HyperOS**：每次 `adb install` 都可能在手机上弹出“USB 安装提示”，10 秒内不确认就会被拒绝。PocketWire 安装时会自动点“继续安装”，但手机必须解锁并亮屏。
- **网络状态**：手机长时间熄屏或被省电策略限制时，Tailscale 可能暂停。远程调试时建议保持亮屏，并把 Tailscale 加入电池优化白名单。

## 参与贡献

欢迎提交 Issue 和 PR，开发流程见 [CONTRIBUTING.md](CONTRIBUTING.md)。

## 安全

请勿在公开 Issue 中报告安全漏洞，报告方式见 [SECURITY.md](SECURITY.md)。

## 许可证

[MIT](LICENSE)
