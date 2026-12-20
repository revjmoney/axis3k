# AXiS/3K Installation Guide

> **Current Version: v0.9.8** · [jmscnc.com](https://jmscnc.com)
>
> ⚠️ **Early Development:** AXiS/3K is under active development and not yet feature-complete. Expect rough edges and missing features. Use at your own risk. Check the [releases page](https://github.com/revjmoney/axis3k/releases) and the [README](https://github.com/revjmoney/axis3k) for the current status of features.

---

## Installation

AXiS/3K is a single directory: the programs, your settings in `configs/`,
your callers and messages in `data/`, and the menu set in `menus/`. Installing
is extracting that directory, running a setup script once, putting your
board's name on it, and starting it. Ten minutes from download to the first
caller, and nothing is installed anywhere else on the system.

**Always start with a release archive.** Pre-built bundles include all binaries (`vision3`, `v3mail`, `helper`, `strings`, `ue`, `config`, `menuedit`, `wfc`, `axisimport`, plus `bin/binkd` and `bin/sexyz`) and all runtime assets (configs, menus, data skeleton, Synchronet JS door libraries). No Go toolchain or build tools required.

If you want to run from source instead, clone the repo and use `dev-setup.sh` — see [Keeping Binaries Updated](how-to-guides/keeping-binaries-updated.md).

---

## Step 1: Download a Release Archive

Download the archive for your platform from the [AXiS/3K releases page](https://github.com/revjmoney/axis3k/releases/latest):

| Platform | Architecture           | Archive                               |
| -------- | ---------------------- | ------------------------------------- |
| Linux    | x86_64 (amd64)         | `axis3k-linux-amd64-v*.tar.gz`        |
| Linux    | ARM64 (Raspberry Pi 4/5, 64-bit) | `axis3k-linux-arm64-v*.tar.gz` |
| Windows  | x86_64                 | `axis3k-windows-amd64-v*.zip`         |
| macOS    | Apple Silicon (M1 and later) | `axis3k-darwin-arm64-v*.tar.gz` |
| macOS    | Intel                  | `axis3k-darwin-amd64-v*.tar.gz`       |

The macOS binaries are ad-hoc signed but not notarized; the setup script clears the quarantine flag so Gatekeeper lets them run. Each release also has a `SHA256SUMS` file to check your download.

`bin/` in every bundle already holds `sexyz` (ZMODEM transfers) and `binkd` (FTN mail); the Windows bundle also has `zip.exe` and `unzip.exe`. See [THIRD_PARTY_NOTICES.md](https://github.com/revjmoney/axis3k/blob/main/THIRD_PARTY_NOTICES.md).

## Step 2: Extract

Pick an install location and extract the archive there.

**Linux / macOS:**

```bash
mkdir -p /opt/axis3k
tar -xzf axis3k-linux-amd64-v*.tar.gz -C /opt/axis3k --strip-components=1
cd /opt/axis3k
```

**Windows (PowerShell):**

```powershell
Expand-Archive axis3k-windows-amd64-v*.zip -DestinationPath C:\
Rename-Item C:\axis3k-windows-amd64-v* C:\axis3k
cd C:\axis3k
```

## Step 3: Run the Setup Script

The setup script generates your SSH host key and creates any missing runtime directories.

**Linux / macOS:**

```bash
./setup.sh
```

**Windows (PowerShell):**

```powershell
.\setup.ps1
```

## Step 4: Configure Your BBS

Run the interactive config editor and set at minimum your BBS name, sysop name, location, and server settings:

```bash
./config          # Linux/macOS
.\config.exe      # Windows
```

Navigate to **System Setup** (key 1), then:
- **BBS Registration** (item 1) — board name, sysop name, location, timezone
- **Server Setup** (item 2) — SSH/Telnet ports and enabled flags

Press **Q** to quit and save when done.

See the [Configuration Guide](configuration/configuration.md) for all available settings.

## Step 5: Start the BBS

First, let the BBS check its own setup. From the install directory:

```bash
./vision3 doctor          # Linux/macOS
.\vision3.exe doctor      # Windows
```

It reads every config file and the menu set without starting anything and
prints a report; on a fresh install expect `CHECK WARNINGS` with the default
sysop password listed and nothing else serious. Anything marked `FAIL` (a
missing directory or host key, a config file that does not parse) is worth
fixing before the first caller arrives, and each finding says how. See
[Doctor](configuration/configuration.md#doctor).

Then start the board.

**Linux / macOS:**

```bash
./vision3
```

**Windows:**

```powershell
.\vision3.exe
```

The server listens on port 2222 (SSH) and 2323 (Telnet) by default. The telnet port also serves the [web page and web terminal](axis3k/web-page.md). The live AXiS/JMSCNC board uses port 2322 for telnet and the web page (`axis3k.hopto.org:2322`).

To start the BBS automatically at boot on Linux, see
[Running as a systemd Service](how-to-guides/systemd-service.md).

## Step 6: Connect and Verify

```bash
ssh sysop@localhost -p 2222
# Default password: password
```

**Important:** Change the default password immediately after first login.

---

## Troubleshooting

### Port Already in Use

Change the SSH port in `./config` → System Setup → Server Setup (item 2), then restart the server.

### Permission Denied

```bash
chmod +x vision3
```

### SSH Key Issues

If you encounter SSH key errors, ensure the key exists at `configs/ssh_host_rsa_key`. Re-run `setup.sh` to regenerate it.

---

## Running from Source

If you want to run the latest unreleased code, clone the repo and use `dev-setup.sh`:

```bash
git clone https://github.com/revjmoney/axis3k.git ~/git/vision3
cd ~/git/vision3
./dev-setup.sh /opt/vision3 --symlink
```

This builds all binaries, creates a full BBS directory at the target path, and symlinks the binaries back to the repo. Rebuilding (`./build.sh`) automatically updates the BBS. See [Keeping Binaries Updated](how-to-guides/keeping-binaries-updated.md) for details.

---

## Next Steps

- Review the [Configuration Guide](configuration/configuration.md) to customize your BBS
- Set up [Message Areas](messages/message-areas.md) and [File Areas](files/file-areas.md)
- Configure [Door Programs](doors/doors.md) if desired
- Review [File Transfer Protocols](files/file-transfer.md) (sexyz ZModem 8k)
- Refer to [User Management](users/user-management.md) for managing users
- Set up the [WFC Sysop Console](how-to-guides/wfc-console.md) to monitor live callers remotely over SSH
- When a new version lands, follow [Upgrading](getting-started/upgrading.md) — config settings added since your version are not merged into your files automatically

---

## Technical Reference

What the bundle puts on disk and what the main binary accepts on its command line.

### Directory Structure After Installation

```text
vision3/
├── vision3              # Main BBS server binary
├── v3mail               # JAM message base / FTN mail processor
├── helper               # FTN setup utility
├── strings              # TUI string configuration editor
├── ue                   # TUI user editor
├── config               # TUI configuration editor
├── menuedit             # TUI menu editor
├── wfc                  # Sysop WFC console (connects over SSH)
├── setup.sh             # One-time setup script
├── bin/
│   ├── binkd            # FTN mailer
│   ├── sexyz            # ZModem file transfer binary
│   └── sexyz.ini        # sexyz configuration
├── configs/             # Configuration files
│   ├── config.json
│   ├── doors.json
│   ├── file_areas.json
│   ├── strings.json     # Your changed strings, once ./strings saves one
│   ├── badusers.txt     # Handles refused at signup
│   ├── blocklist.txt, allowlist.txt  # IP lists
│   └── ssh_host_rsa_key # SSH host key (generated by setup.sh)
├── data/                # Runtime data (created automatically)
│   ├── users/           # User database and call history
│   ├── msgbases/        # JAM message bases
│   ├── ftn/             # FidoNet/echomail data
│   └── logs/            # Application logs (vision3.log)
├── doors/
│   ├── drive_c/         # DOS door C: drive (populate with your DOS door programs)
│   └── sbbs/            # Synchronet JS door runtime
│       ├── exec/load/   # JS utility libraries (recordfile.js, sbbsdefs.js, etc.)
│       ├── exec/dorkit/ # DORKit terminal I/O framework
│       └── xtrn/        # Door games (lord/, lord2/ included)
└── menus/v3/            # Menu system files
```

---

### Command Line Options

```bash
./vision3                      # start the BBS
./vision3 --output-mode=<mode> # force an encoding for every session
./vision3 doctor               # check the board and exit (also: --doctor)
./vision3 doctor --json        # the same report as JSON
./vision3 doctor --fix         # also create missing data/ directories, trim strings.json and an overlay theme.json (--dry-run to preview)
```

| Flag | Meaning |
|------|---------|
| `--output-mode` | `auto` (default: detect per session), `utf8` or `cp437` for every caller. See [Encoding](advanced/encoding.md) |
| `doctor`, `--doctor` | Read-only health check of the board in the current directory; exit `0` clean, `1` warnings, `2` failures. See [Doctor](configuration/configuration.md#doctor) |
| `--json` | With `doctor`: JSON output |
| `--fix` | With `doctor`: create missing standard data directories, trim `strings.json` to the strings you changed, and remove the keys of an overlay `theme.json` that only repeat the shipped theme (each file backed up to `data/backups/` first) |
| `--dry-run` | With `--fix`: preview only |
