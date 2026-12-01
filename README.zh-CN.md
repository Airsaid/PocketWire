# PocketWire

[English](README.md) | 中文

[![CI](https://github.com/Airsaid/PocketWire/actions/workflows/ci.yml/badge.svg)](https://github.com/Airsaid/PocketWire/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/Airsaid/PocketWire)](https://github.com/Airsaid/PocketWire/releases)
[![Go](https://img.shields.io/github/go-mod/go-version/Airsaid/PocketWire)](go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

在任何地方使用你的 Android 手机：手机可以通过 USB 连接，也可以在外面、通过 Tailscale 远程连接。PocketWire 面向人使用，也面向 AI 智能体使用。灵感来自 iOS 工具 [RoamRun](https://github.com/mh-mobile/RoamRun)。

- **首次配置一次**：插上 USB，运行 `pocketwire setup`。
- **之后只需要一条命令**：运行 `pocketwire up`，Android Studio 就能看到手机，可以直接 Run 或 Debug。其他命令也会自动连接，无需先执行 `up`。
- **适合 AI 使用**：`pocketwire ui` 会列出屏幕元素和点击坐标；`tap "登录"`、`wait "首页"`、`logs --crash` 都可以直接调用。所有命令都支持 `--json`，并提供稳定的退出码和修复提示。`pocketwire init` 会把用法安装为智能体的 skill。

## 安装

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
- **[Tailscale](https://tailscale.com)**：远程使用时需要。电脑和手机都要安装，并登录同一个 tailnet；手机在应用商店中安装。
- **scrcpy**：可选，只有 `pocketwire mirror` 会用到。

| | macOS | Linux | Windows |
|---|---|---|---|
| adb | `brew install --cask android-platform-tools` | `sudo apt install adb`（或发行版对应的包） | `winget install Google.PlatformTools` |
| Tailscale | `brew install --cask tailscale` | `curl -fsSL https://tailscale.com/install.sh \| sh` | `winget install Tailscale.Tailscale` |
| scrcpy | `brew install scrcpy` | `sudo apt install scrcpy` | `winget install Genymobile.scrcpy` |

已在 macOS 上使用小米 15（HyperOS，Android 16）验证。Linux 和 Windows 提供预编译版本，但还没有实测，欢迎反馈。

## 首次配置

1. 在手机上打开 **开发者选项 › USB 调试**。小米 / HyperOS 还需要打开 **USB 安装** 和 **USB 调试（安全设置）**。
2. 打开手机上的 Tailscale，并保持它是**当前启用的 VPN**。Android 同一时间只能启用一个 VPN。
3. 用 USB 连接电脑，在手机上选择允许调试，并勾选“始终允许”。
4. 运行：

```sh
pocketwire setup          # 自动识别手机、开启网络调试、记录 Tailscale 和局域网地址
pocketwire init           # 可选：给 Codex、Claude Code 等智能体安装 pocketwire skill
```

完成后可以拔掉 USB。

## 日常使用

```sh
pocketwire up             # 连上手机；Android Studio 里可以直接 Run / Debug
pocketwire up --watch     # 长时间调试时使用，断线后会自动重连
pocketwire run            # 在工程目录中构建、安装并启动应用
pocketwire status         # 查看手机在哪里，以及当前通过什么方式连接
pocketwire doctor         # 逐项检查环境，并给出修复方法
```

让 AI 操作手机时，可以直接说“用 PocketWire 运行这个工程，登录后看看首页有没有报错”。智能体会按照 skill 依次执行这些命令：

```sh
pocketwire run
pocketwire ui
pocketwire tap "登录"
pocketwire wait "首页"
pocketwire logs com.example.app --level W
```

## 命令

| 类别 | 命令 |
|---|---|
| 连接 | `setup` `up [--watch]` `down [--close]` `status` `devices` `default <name>` `remove <name>` `doctor` |
| 应用 | `run [--module M] [--variant debug] [--no-build]`（自动识别应用模块） `install <apk>` `launch <pkg>` `stop <pkg>` `open <url>` |
| 日志 | `logs [pkg] [--lines 200] [--level E] [--crash] [--follow] [--clear]` |
| 屏幕 | `screenshot` `ui [--all]` `tap` `wait` `type [--enter]` `keyboard` `key` `swipe` `scroll` `mirror` |
| 其他 | `shell <cmd>` `adb <args>`（已自动选择手机） `guide` `init` |

全局参数：

- `--json`：输出 JSON。
- `-d <name|serial>`：有多台手机时指定目标设备，可以用配置名，也可以用 adb serial（例如模拟器 `emulator-5554`，模拟器无需 `setup`）。也可以设置环境变量 `POCKETWIRE_DEVICE` 或 `ANDROID_SERIAL`。

输入中文：`input text` 只支持 ASCII。运行一次 `pocketwire keyboard`，会为手机安装 [ADBKeyBoard](https://github.com/senzhk/ADBKeyBoard)。安装包固定版本，并按 SHA-256 校验。之后 `type` 输入任何文本时，都会临时切换到 ADBKeyBoard，输完再切回原来的输入法。

退出码：

- `0`：成功。
- `1`：错误。
- `2`：用法错误。
- `3`：连不上手机。
- `4`：没有找到元素，或等待超时。

## 工作原理

Android 的 adb 可以直接按 `IP:端口` 连接，所以不需要像 RoamRun 那样伪造 Bonjour 记录或做流量中转。PocketWire 负责处理那些原本需要手动完成的步骤：

1. `setup` 通过 USB 执行 `adb tcpip 5555`，然后从手机的 `ip addr` 读取 Tailscale 地址（`tun*` 上的 `100.64.0.0/10` 或 `fd7a:115c:a1e0::/48`）和局域网地址，保存到配置文件。
2. 每个命令都会先确认手机连接状态。优先顺序是：USB > 手动地址 > Tailscale > 局域网。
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

- **手机重启后需要再插一次 USB**：`adb tcpip` 的状态会在重启后丢失。没有 root 权限时，无法让它在重启后保持开启。
- **安全性**：网络调试开启后，手机会在所有网络接口上监听 5555 端口。连接时仍然需要这台电脑的 adb 密钥授权，但在公共 Wi‑Fi 上仍会增加风险。不用时运行 `pocketwire down --close` 关闭。
- **只能启用一个 VPN**：如果手机上正在使用其他 VPN 或代理应用，Tailscale 就无法同时启用，远程地址也会不可用。
- **中继连接较慢**：如果两端都在严格的 NAT 后面（比如手机走蜂窝网络，电脑在家用宽带后面），Tailscale 无法直连，流量会经过 DERP 中继。这时 `ui`、`tap` 等小命令每次要几秒，截图也会明显变慢。在中国大陆，官方中继的连接还经常被重置。`pocketwire status` 会显示当前是否经过中继。想改善的话，可以让两端都有 IPv6 以便直连，或者自建 DERP 中继。
- **中文输入**：`input text` 只支持 ASCII。输入中文前先运行一次 `pocketwire keyboard`，它会安装开源的 [ADBKeyBoard](https://github.com/senzhk/ADBKeyBoard)。
- **插拔 USB 会断开网络连接**：部分手机（例如小米 / HyperOS）插拔 USB 时会重启 adbd，网络连接会短暂断开。之后的命令会自动重连。
- **小米 / HyperOS**：每次 `adb install` 都可能在手机上弹出“USB 安装提示”，10 秒内不确认就会被拒绝。PocketWire 安装时会自动点“继续安装”，但手机必须解锁并亮屏。
- **锁屏和安全页面**：手机锁屏时无法操作；带有 FLAG_SECURE 的页面截图可能是黑屏。
- **网络状态**：手机长时间熄屏或被省电策略限制时，Tailscale 可能暂停。远程调试时建议保持亮屏，并把 Tailscale 加入电池优化白名单。

## 参与贡献

欢迎提交 Issue 和 PR，开发流程见 [CONTRIBUTING.md](CONTRIBUTING.md)。

## 安全

请勿在公开 Issue 中报告安全漏洞，报告方式见 [SECURITY.md](SECURITY.md)。

## 许可证

[MIT](LICENSE)
