---
name: pocketwire
description: Use the pocketwire CLI to operate a real Android phone, whether it is on USB or remote over Tailscale. Use it to build, install, and launch apps, read logs and crashes, take screenshots, inspect on-screen elements, and tap, type, or swipe. Use when the user asks to run, test, debug, or operate an Android app or Android phone.
---

# PocketWire: operate a real Android phone

Every `pocketwire` command connects to the phone automatically, trying USB, Tailscale, and LAN in that order. Do not call `adb connect` first, and do not specify an IP by hand.

## Basic workflow

1. Check that the phone is available: `pocketwire status`. Exit code 0 means it is ready.
2. Run the app from the project directory: `pocketwire run`. It finds the app module, then builds, installs, and restarts the app. If the project has several app modules, add `--module` as prompted; use `--variant` for the build variant. Remote installs send only the changed parts and resume automatically after a drop; through a relay this can take a few minutes, so be patient. Install confirmation prompts on Xiaomi and similar phones are tapped automatically, but the phone must be unlocked with the screen on.
3. Look at the screen: prefer `pocketwire ui`, which costs fewer tokens than a screenshot. Use `pocketwire screenshot` only when you need to judge visual appearance; it prints a PNG path, which you then open to view.
4. Act on the screen: `pocketwire tap "Sign in"`, then wait for the screen to change with `pocketwire wait "Home"`, then confirm with `pocketwire ui`.
5. Investigate problems: `pocketwire logs <package> --level W`. After the app crashes, use `pocketwire logs <package> --crash` to read the crash log.

## Commands

| Purpose | Command |
|---|---|
| Build, install, and launch | `pocketwire run [--module M] [--variant debug] [--no-build]` |
| Install, launch, stop, open a link | `install <apk>` / `launch <pkg> [--restart]` / `stop <pkg>` / `open <url>` |
| Logs | `logs [pkg] [--lines 200] [--level E] [--crash] [--clear]` |
| List on-screen elements | `ui`: each line is `Class "text" desc=… id=… @x,y flags` |
| Tap | `tap "text"`, `tap --id login`, `tap --desc Back`, `tap 540 1200`; add `--nth N` for multiple matches; add `--long` for a long press |
| Wait | `wait "text" [--timeout 10s]`; wait for an element to disappear with `wait "Loading" --gone` |
| Type | Tap the input field first, then run `type "hello" [--enter]`. If typing non-ASCII text fails with a hint to run `pocketwire keyboard`, run it once; it installs an input method on the phone |
| Keys | `key back` / `home` / `enter` / `delete` / `recent` / `wakeup` |
| Scroll | `scroll down` (see content below) / `up` / `left` / `right`; `swipe x1 y1 x2 y2 [--ms 300]` |
| Screenshot | `screenshot [--out a.png]` |
| Other | `shell <cmd>`: run a command on the phone; `adb <args>`: `-s` is added automatically |

Every command supports `--json` and prints a single JSON object, which includes `ok: true` on success. When several phones or emulators are available, choose the target with `-d <name or adb serial>`; the `POCKETWIRE_DEVICE` or `ANDROID_SERIAL` environment variables work too. Emulators need no `setup`; just use `-d emulator-5554`.

## Exit codes and what to do

- `0`: success.
- `2`: invalid arguments. Check `usage` in the output.
- `3`: cannot reach the phone. Follow the `hint` and tell the user what to do, for example unlock the phone, open Tailscale, or after a reboot plug in USB once and run `pocketwire up`. Do not retry repeatedly. Exception: if the `hint` explicitly says to run again (for example when a relayed install transfer was interrupted), you may retry once; it resumes where it stopped.
- `4`: element not found, or wait timed out. Run `pocketwire ui` to look at the screen first; if the element may be further down, run `scroll down`; if several elements match, use `--nth`.
- `1`: other errors. The message usually includes a `hint`, for example Xiaomi or HyperOS devices need **Install via USB** and **USB debugging (Security settings)** enabled in Developer options.

## Notes

- The screen may change after every tap or input. Run `ui` or `wait` again before reusing old `ui` coordinates.
- On screens with FLAG_SECURE, screenshots may be black and `ui` may not return content.
- The phone cannot be operated while locked. Run `key wakeup` first; if the phone has a passcode, the user has to unlock it.
- Uninstalling apps, clearing data, and changing system settings affect the user's phone. Ask the user before doing any of these.
