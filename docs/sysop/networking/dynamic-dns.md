# Dynamic DNS (No-IP)

AXiS/3K has a built-in No-IP dynamic DNS updater. While the BBS runs it checks
the board's public IPv4 address and tells No-IP when it changes, so hostnames
such as `myboard.hopto.org` keep pointing at the board. No separate updater
program (DUC) is needed.

## Settings: `configs/ddns.json`

| Key | Default | Meaning |
|-----|---------|---------|
| `enabled` | `false` | Master switch. The shipped file is off. |
| `provider` | `"noip"` | The only supported provider. |
| `hostnames` | `[]` | Every No-IP hostname to keep updated, for example `["myboard.hopto.org", "oldname.hopto.org"]`. All are sent in one update. |
| `username` | `""` | No-IP DDNS Key username (recommended) or the account e-mail. |
| `password` | `""` | No-IP DDNS Key password or the account password. |
| `intervalMinutes` | `15` | Minutes between public IP checks, 5 to 1440. |
| `ipCheckUrl` | `"https://api.ipify.org"` | A web address that answers with the public IPv4 address. Two other services are tried if it fails. |
| `contact` | (blank) | Optional e-mail sent to No-IP in the update client's User-Agent. |

The file holds the No-IP password, so every tool that writes it (the SysOp
menu, `config` and the setup scripts) makes it owner-only (`chmod 600`).
`vision3 -doctor` warns when a file with credentials is readable by other
users, and lists any setting that keeps the updater from running.

## Where to set it up

- **Initial setup:** `./setup.sh` (or `setup.ps1`) asks
  "Configure No-IP Dynamic DNS (DDNS) now?" when run at a terminal. Scripted
  and CI runs skip the question.
- **In the BBS:** SysOp menu (`;X`) > Board Setup > **D** Dynamic DNS. It
  shows live status (public IP, last IP sent, last check and update, No-IP's
  last answer and any error) and offers **U** update now, **E** on/off,
  **H** hostnames, **C** username and password, **I** interval. Changes are
  saved and applied to the running updater at once, with no restart.
- **`config`:** top menu item **D** Dynamic DNS (No-IP). A save is picked up
  by the running BBS through the normal config reload.

## How updates are sent

- No-IP is only contacted when the public address or the hostname list
  changes, or when the SysOp forces an update.
- `good` and `nochg` are successes.
- `badauth`, `badagent`, `abuse`, `nohost` and `!donator` mean
  retrying would not help: automatic updates pause until the settings change
  or an update is forced.
- `911` (a No-IP server problem) waits 30 minutes before the next try.
- The password is never written to the log.
