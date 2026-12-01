---
name: pocketwire
description: Run and debug Android apps with PocketWire over USB, on the same LAN, or remotely over Tailscale. Use when deploying a Gradle project or APK, managing the app process, reading device logs, or connecting a phone for Android Studio.
---

# Run an Android app with PocketWire

## Connect the phone

- **USB** — Enable USB debugging on the phone and authorize the computer. With one device connected, run `pocketwire run` directly from the project directory. You can skip `setup`.
- **Same LAN** — Connect the computer and phone to the same LAN. With USB connected, run `pocketwire setup` once to enable network debugging and save the LAN address. This works without Tailscale.
- **Remote** — Before leaving the phone, connect both devices to the same Tailscale tailnet and keep Tailscale active on the phone. Run `pocketwire setup` once over USB to save the phone’s Tailscale address.

After setup, unplug USB. CLI app commands connect automatically. For Android Studio, run `pocketwire up` and select the phone for Run or Debug. Use `pocketwire up --watch` for a long debugging session. After a phone reboot, reconnect USB and run `pocketwire up` to restore network debugging.

To see available devices, run `pocketwire devices`. Select one by configured name or adb serial with `-d`, `POCKETWIRE_DEVICE`, or `ANDROID_SERIAL`. For an emulator, use `pocketwire -d emulator-5554 run` without setup.

## Deploy and inspect logs

- From the Gradle project directory, use `pocketwire run` to detect the application module, build the debug variant, install it, and restart the app. Select `--module` when there are several application modules, `--variant` for a different build, or `--no-build` to reuse an existing APK.
- For an APK you already have, run `pocketwire install <apk>`, then `pocketwire launch <package>`. To restart or stop an installed app, use `pocketwire launch <package> --restart` or `pocketwire stop <package>`.
- For warnings and errors, use `pocketwire logs <package> --level W`. Use `--crash` for recent crash traces or `--follow` for live log output. `pocketwire run --json` returns the package name to pass to `logs`.

Network transfers resume after an interruption and can send only changed bytes when a matching base APK is available. On phones with a system install confirmation, such as Xiaomi / HyperOS, keep the phone unlocked with the screen on. PocketWire can confirm recognized installer prompts during installation.

## Interpret results

Use `--json` for structured results and check the exit code. `logs --follow` streams logcat text.

| Code | Meaning and action |
|---|---|
| `0` | Success. |
| `1` | Other error. Read the message and any `hint`. |
| `2` | Invalid usage. Check the command arguments. |
| `3` | Cannot reach the phone. Check `pocketwire status` or `pocketwire doctor` and follow the hint. If a transfer was interrupted, rerun the install after restoring the connection to resume it. |
| `4` | No matching APK or launchable app found. For `run`, check the module and variant and build the APK. For `launch`, check the installed package name and launcher activity. |
