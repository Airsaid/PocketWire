# Security Policy

## Reporting a vulnerability

Please do not open a public issue for security vulnerabilities. Report them privately through [GitHub Security Advisories](https://github.com/Airsaid/PocketWire/security/advisories/new). Include steps to reproduce, the affected version (`pocketwire version`), and the impact you observed.

You can expect an initial response within a few days. Fixes are released as a new version, and the advisory is published after the fix is available.

## Supported versions

Only the latest release receives security fixes.

## Network debugging exposure

PocketWire relies on adb network debugging. After `pocketwire setup` or `pocketwire up`, the phone listens for adb on TCP port 5555 on **all** network interfaces, not only on Tailscale:

- Connections still require an adb key that has been authorized on the phone, but any network the phone joins can reach the port.
- Avoid leaving network debugging on while connected to public or untrusted Wi‑Fi.
- Run `pocketwire down --close` to turn network debugging off when you are done. It is also turned off when the phone reboots.
- Revoke USB debugging authorizations in Developer options if a computer with an authorized key is lost or compromised.
