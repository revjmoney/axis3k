# AXiS/3K BBS by Rev. J. Money

![AXiS/3K:JMSCNC](docs/axis3k-logo.png)

**[jmscnc.com](https://jmscnc.com)** · [Download](https://github.com/revjmoney/axis3k/releases/latest) · [SysOp documentation](docs/sysop/README.md)

## Overview

AXiS/3K is the BBS that runs **AXiS/JMSCNC**. It answers callers over SSH, telnet, and a serial modem, including LoRa radio calls through the LFD3K-SM, and it trades messages with other boards over RadNet.

AXiS/3K is a fork of the ViSiON/3 BBS (a Go rewrite of the classic ViSiON/2). It keeps the classic BBS feel and adds the AXiS parts:

- **Modem and radio answering:** a serial modem answers calls like a telnet caller, with hang-up handling and plain text for slow links.
- **RadNet:** message exchange with the AXiS network of boards.
- **WFC sysop console:** watch callers, snoop and chat, plus built-in editors (board settings, users, strings, menus, named flags), import and upkeep utilities, a local sysop login, and live alerts for new users, uploads, feedback, doors and errors.
- **Themes:** the matrix theme and others, with AXiS/3K art.
- **Doors:** native and DOS door games through dosemu2.

| Pre-login | Main menu |
|---|---|
| ![AXiS/3K pre-login screen](docs/images/prelogin.png) | ![AXiS/3K main menu](docs/images/main-menu.png) |

## Features

AXiS/3K is under active development; back up your board before upgrading.

| Feature                       | Status    | Notes                                                                                                               |
| ----------------------------- | --------- | ------------------------------------------------------------------------------------------------------------------- |
| **Networking**                |           |                                                                                                                     |
| SSH Server                    | ✅ Working | Pure-Go (gliderlabs/ssh), PTY support, SyncTerm compatible, legacy algorithms, auto-login                           |
| Telnet Server                 | ✅ Working | Full IAC negotiation, TERM_TYPE detection                                                                           |
| **Users**                     |           |                                                                                                                     |
| Signup & Authentication       | ✅ Working | bcrypt hashed passwords, JSON persistence                                                                           |
| User Listings & Stats         | ✅ Working | Last callers, user listing, call history, stats display                                                             |
| NUV (New User Verification)   | ✅ Working | Voting-based approval system for new user accounts                                                                  |
| Info Forms                    | ✅ Working | Up to 5 configurable forms; required form enforcement on login; user fill/view; SysOp browse and management         |
| TUI User Editor (`ue`)        | ✅ Working | Full-screen terminal user management                                                                                |
| WFC Sysop Console (`wfc`)     | ✅ Working | Remote console over SSH: live nodes/callers and event feed, kick, watch a node's screen, type for a caller, split-screen chat on sysop-designed chat screens, answer pages; read-only accounts supported; gated by a hot-reloadable WFC Access toggle ([guide](docs/sysop/how-to-guides/wfc-console.md)) |
| **Menus**                     |           |                                                                                                                     |
| Menu System                   | ✅ Working | `.MNU`, `.CFG`, `.ANS` files, ACS evaluation, password protection, `menus.d/` overlay for upgrade-safe customizations |
| TUI Menu Editor (`menuedit`)  | ✅ Working | Full-screen menu configuration editor                                                                               |
| **Messaging**                 |           |                                                                                                                     |
| Message Areas                 | ✅ Working | JAM format, echomail/netmail, conferences, lightbar reader, threading, quoting, vi-style editor, newscan, last read |
| Private Mail                  | ✅ Working | User-to-user messaging, send/read/list                                                                              |
| Message List View (scan)      | ✅ Working | Title/subject scan view                                                                                             |
| QWK Offline Mail              | ✅ Working | QWK/REP packet download/upload, stable conference map, reply threading, HEADERS.DAT extended headers, REP upload dedup, configurable BBS ID |
| QWK Packet API                | 🧪 Experimental | REST API for offline mail clients (off by default — companion app not yet released) — see the [QWK API docs](docs/sysop/messages/qwk-api.md) |
| **Files**                     |           |                                                                                                                     |
| File Areas                    | ✅ Working | List/select areas, list files, search, file info, newscan, configurable columns, extended listing                   |
| File Transfers                | ✅ Working | ZMODEM upload/download via `sexyz`, batch download with per-area ACS validation                                     |
| File Management               | ✅ Working | SysOp file delete, move, edit descriptions, review queue for uploads, lightbar sysop bar (`*` toggle)               |
| **Doors & Scripting**         |           |                                                                                                                     |
| Door/External Programs        | ✅ Working | Dropfile generation, PTY passthrough, RLogin and Telnet doors                                                       |
| SyncJS Doors                  | ✅ Working | Synchronet-compatible JavaScript door engine                                                                        |
| V3 Scripting Engine           | ✅ Working | goja-based JavaScript runtime for native V3 script doors                                                            |
| **Networking/FTN**            |           |                                                                                                                     |
| FTN Echomail/Netmail          | ✅ Working | JAM-backed, tosser, import/export, dupe checking, nodelist fetch (ZIP/LHA)                                          |
| Integrated Binkd Mailer       | ✅ Working | Bundled `bin/binkd` supervised as a child process (auto-restart on crash, clean shutdown); one-toggle echomail — inbound tosses automatically, outbound exports on a timer. See [FTN Echomail](docs/sysop/messages/ftn-echomail.md). |
| FTN Setup Wizard              | ✅ Working | Guided setup in `./config`: pick network, download echo list, auto-create areas + `binkd.conf`                     |
| QWK Networking (QWKnet)       | ✅ Working | Node on QWK-based networks such as DOVE-Net: FTP poll of the hub, REP/QWK packing and tossing with HEADERS.DAT and Synchronet kludges, dupe and loop protection, setup wizard in `./config`. See [QWK Networking](docs/sysop/messages/qwk-networking.md). |
| V3Net Networking              | 🧪 Experimental | Native inter-BBS message networking via REST+SSE (hub/leaf, signed area lists) — see the [V3Net docs](docs/sysop/v3net/message-areas.md)                                 |
| **Community Features**        |           |                                                                                                                     |
| Voting System                 | ✅ Working | Voting booths, mandatory topics, SysOp management                                                                   |
| News System                   | ✅ Working | SysOp-managed news items, auto-display on login                                                                     |
| Chat & SysOp Paging           | ✅ Working | Inter-node chat, SysOp page                                                                                         |
| One-liner System              | ✅ Working |                                                                                                                     |
| Sponsor Menus                 | ✅ Working | Area management for SysOps and area sponsors                                                                        |
| **Admin & Tools**             |           |                                                                                                                     |
| Event Scheduler               | ✅ Working | Cron-style, automated maintenance, FTN polling                                                                      |
| Admin Functions               | ✅ Working | User validation, banning, deletion, purge                                                                           |
| TUI String Editor (`strings`) | ✅ Working | Full-screen BBS string customizations                                                                               |
| Config Hot Reload             | ✅ Working | Live reload via fsnotify, no restart required                                                                       |
| Invisible SysOp Login         | ✅ Working | SysOp/CoSysOp login without appearing in caller log                                                                 |
| SysOp Config TUI (`config`)   | ✅ Working | Full-screen TUI configuration editor (`cmd/config`)                                                                 |
| **Quality**                   |           |                                                                                                                     |
| Automated Testing             | 🚧 Ongoing | Unit and integration tests across most packages; coverage still growing                                            |
| SysOp Documentation           | 🚧 Ongoing | [SysOp guide](docs/sysop/README.md) covers setup, configuration, messaging, files, doors, scripting, V3Net |

## Technology Stack

*   **Language:** Go 1.27+
*   **SSH Server:** `github.com/gliderlabs/ssh` — pure-Go SSH server with legacy algorithm support (SyncTerm, NetRunner compatible)
*   **TUI Framework:** Charmbracelet BubbleTea (`github.com/charmbracelet/bubbletea`) — full-screen terminal editors and admin tools (patched copies of `bubbletea` and `charmbracelet/x/term` live in `third_party/`)
*   **JavaScript Engine:** `github.com/dop251/goja` — embedded JS runtime for V3 scripting and SyncJS door support
*   **Event Scheduling:** `github.com/robfig/cron/v3` — cron-style event scheduler
*   **Config Monitoring:** `github.com/fsnotify/fsnotify` — live configuration hot reload
*   **PTY Support:** `github.com/creack/pty` — PTY handling for door programs
*   **Terminal Handling:** `golang.org/x/term`
*   **Password Hashing:** `golang.org/x/crypto/bcrypt`
*   **Message Base:** JAM binary format (echomail/netmail compatible)
*   **Data Format:** JSON (for users and configuration)
*   **Embedded Database:** `modernc.org/sqlite` — pure-Go SQLite for the local chat backend and QWK/V3Net dupe tracking

## Platform Support

Pre-built [releases](https://github.com/revjmoney/axis3k/releases) are published for Linux, Windows and macOS. Linux x86_64 is the primary platform.

| Platform | Architecture | Status      | Notes                              |
| -------- | ------------ | ----------- | ---------------------------------- |
| Linux    | x86_64       | ✅ Released | Primary platform                   |
| Linux    | ARM64        | ✅ Released | Raspberry Pi 4/5 (64-bit)          |
| Windows  | x86_64       | ✅ Released |                                    |
| macOS    | Apple Silicon | ✅ Released | Ad-hoc signed, not notarized       |
| macOS    | Intel        | ✅ Released | Not signed (Intel Macs do not need it), not notarized |

The Mac builds are not notarized by Apple. `./setup.sh` clears the download quarantine flag so they run; or run `xattr -dr com.apple.quarantine .` in the extracted folder yourself.

> **Note:** AXiS/3K is pure Go. The standard Go toolchain is all that's required to build for any supported platform.

## Project Structure

```text
axis3k/
├── setup.sh / .ps1 / .bat  # One-time setup: SSH host key, configs, dirs, build binaries
├── build.sh / .ps1 / .bat  # Build all AXiS/3K binaries
├── dev-setup.sh            # Install a BBS instance into a separate directory (standalone or dev)
├── Dockerfile              # Container image build
├── docker-compose.yml      # Container orchestration
├── docker-entrypoint.sh    # Container startup script
├── cmd/
│   ├── ansitest/           # ANSI color test utility
│   ├── axisdoor/           # Windows DOS door runner
│   ├── axisimport/         # Import users and messages from the AXIS ESP32 BBS
│   ├── config/             # TUI system configuration editor
│   ├── helper/             # FTN setup utility (import echomail areas)
│   ├── ini2ftnreg/         # Convert Synchronet init-fidonet.ini to the FTN wizard's JSON registry
│   ├── menuedit/           # TUI menu editor
│   ├── strings/            # TUI string configuration editor
│   ├── ue/                 # TUI user editor
│   ├── v3mail/             # JAM message base and FTN mail processor
│   ├── v3net-bootstrap/    # Create and publish an initial NAL for a V3Net network
│   ├── v3net-handover/     # Sign and publish a V3Net coordinator key handover
│   ├── vision3/            # Main BBS server application
│   └── wfc/                # Sysop console: callers, snoop, chat, editors, tools, alerts
├── configs/                # Active configuration files (not tracked in git)
│   ├── allowlist.txt       # IP allowlist for connection filtering
│   ├── archivers.json      # Archive handler configurations
│   ├── blocklist.txt       # IP blocklist for connection filtering
│   ├── config.json         # Main BBS configuration
│   ├── conferences.json    # Message/file conference definitions
│   ├── doors.json          # Door/external program configurations
│   ├── events.json         # Event scheduler (cron-style tasks)
│   ├── file_areas.json     # File area definitions
│   ├── ftn.json            # FidoNet/FTN network configuration
│   ├── login.json          # Login sequence flow definition
│   ├── message_areas.json  # Message area definitions
│   ├── protocols.json      # File transfer protocol configuration
│   ├── qwknet.json         # QWK networking (QWKnet) configuration
│   ├── strings.json        # BBS string customizations
│   ├── v3net.json          # V3Net networking configuration
│   └── ssh_host_rsa_key    # SSH host key
├── templates/              # Configuration templates (tracked in git)
│   ├── configs/            # Template configuration files (also binkd.conf, sexyz.ini, dosemurc)
│   ├── infoforms/          # Info form templates
│   └── registry.json       # V3Net network registry (seed list)
├── data/                   # Runtime data
│   ├── users/              # User database and call history
│   ├── msgbases/           # JAM format message bases
│   │   ├── general/        # General discussion area
│   │   └── sysop/          # Sysop area
│   ├── files/              # File areas
│   ├── ftn/                # FidoNet/FTN data (packets, tosses, etc.)
│   └── logs/               # Application logs
├── internal/               # Internal packages
│   ├── admin/              # WFC admin contract (shared types for the sysop console)
│   ├── ansi/               # ANSI/pipe code processing
│   ├── archiver/           # Archive format handling (ZIP, etc.)
│   ├── atomicfile/         # Atomic file replacement
│   ├── chat/               # Inter-node chat and sysop paging
│   ├── config/             # Configuration loading
│   ├── configeditor/       # TUI configuration editor (BubbleTea)
│   ├── configmerge/        # Safe saves of JSON configs shared by several programs
│   ├── conference/         # Conference management
│   ├── editor/             # Full-screen ANSI message editor
│   ├── file/               # File area management
│   ├── filelock/           # Advisory cross-process file locks
│   ├── formatspec/         # Parses fmt directives in BBS strings
│   ├── ftn/                # FidoNet/echomail support
│   ├── jam/                # JAM message base format
│   ├── jsutil/             # Helpers for goja JavaScript bindings
│   ├── lha/                # LHA (LZH) archive reader
│   ├── logging/            # Logging setup and helpers
│   ├── mailer/             # Supervises the bundled binkd mailer
│   ├── menu/               # Menu system & lightbar UI
│   ├── menueditor/         # TUI menu editor (BubbleTea)
│   ├── menuset/            # Menu set file resolution with menus.d overlay
│   ├── message/            # Message base management
│   ├── qwk/                # QWK offline mail packet format
│   ├── qwkapi/             # QWK packet transport REST API (experimental)
│   ├── qwknet/             # QWK networking (QWKnet node)
│   ├── qwkservice/         # QWK packet export/import service
│   ├── rlogin/             # RLogin client (RLogin doors)
│   ├── scheduler/          # Cron-style event scheduler
│   ├── scripting/          # V3 scripting engine (goja-based JavaScript runtime)
│   ├── session/            # Session management
│   ├── snoop/              # Session taps for WFC watch/type-in
│   ├── sshserver/          # pure-Go SSH server (gliderlabs/ssh wrapper)
│   ├── stringeditor/       # TUI string configuration editor
│   ├── stringformat/       # Validates customized strings against their defaults
│   ├── stringhook/         # strings.json values that hand off to scripts
│   ├── syncjs/             # Synchronet-compatible JavaScript door engine
│   ├── telnetclient/       # Telnet client (Telnet doors)
│   ├── telnetserver/       # Telnet server
│   ├── terminalio/         # Terminal I/O handling
│   ├── timeleft/           # Caller time-remaining calculation
│   ├── tosser/             # FTN echomail tosser (import/export)
│   ├── transfer/           # File transfer protocols
│   ├── tuiart/             # Shared look of the sysop TUI tools
│   ├── types/              # Shared types
│   ├── uitext/             # Shared UI text/formatting helpers
│   ├── user/               # User management
│   ├── usereditor/         # TUI user editor
│   ├── util/               # Utility functions
│   ├── v3net/              # V3Net inter-BBS networking service (experimental)
│   ├── version/            # Version information
│   ├── wfcui/              # WFC (Waiting For Call) sysop console TUI (BubbleTea)
│   └── ziplab/             # ZIP archive processing and viewer
├── menus/                  # Themes: axis3k, matrix, cathedral, crt, haunted, outpost, sea, skulls, wasteland, vision-gate, v3
├── menus/v3/               # One theme's layout (every theme has the same parts)
│   ├── theme.json          # Menu set theme (colors)
│   ├── ansi/               # ANSI art files
│   ├── bar/                # Lightbar menu definitions
│   ├── cfg/                # Menu configuration files
│   ├── mnu/                # Menu definition files
│   └── templates/          # Display templates
│       └── message_headers/ # Customizable message header styles (unlimited, 16 included)
├── menus.d/                # Your menu overrides, read before menus/ (git-ignored)
├── bin/                    # sexyz, binkd (in release bundles; not tracked in git)
├── scripts/                # Utility scripts and example V3/SyncJS scripts
│   └── examples/           # Example JavaScript scripts for V3 scripting and SyncJS
├── third_party/            # Modified third-party packages (tracked in git)
├── ziplab/                 # ZipLab support data files
└── docs/                   # Website and SysOp documentation
    └── sysop/              # Sysop documentation (published)
```

## Setup & Installation

### Option 1: Download a Release (easiest)

Download the bundle for your computer from the [AXiS/3K releases page](https://github.com/revjmoney/axis3k/releases/latest):

| Computer | Bundle |
| -------- | ------ |
| Linux PC or server (x86_64) | `axis3k-linux-amd64-v*.tar.gz` |
| Raspberry Pi 4/5, other ARM64 Linux | `axis3k-linux-arm64-v*.tar.gz` |
| Windows PC | `axis3k-windows-amd64-v*.zip` |
| Mac with Apple Silicon (M1 and later) | `axis3k-darwin-arm64-v*.tar.gz` |
| Intel Mac | `axis3k-darwin-amd64-v*.tar.gz` |

Each bundle has every AXiS/3K program, the menus and themes, config templates, and `bin/` with `sexyz` (ZMODEM file transfers) and `binkd` (FTN mail); the Windows bundle also has `zip.exe` and `unzip.exe`. See [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) for those tools' licenses.

**Linux / macOS:**

```bash
tar -xzf axis3k-linux-amd64-v*.tar.gz     # use your bundle's name
cd axis3k-linux-amd64-v*
./setup.sh
./config                                   # set board name, sysop, ports
./vision3
```

**Windows (PowerShell):**

```powershell
Expand-Archive axis3k-windows-amd64-v*.zip -DestinationPath .
cd axis3k-windows-amd64-v*
.\setup.ps1
.\config.exe
.\vision3.exe
```

### Option 2: Docker

```bash
git clone https://github.com/revjmoney/axis3k.git
cd axis3k
docker-compose up -d
```

See [Docker Deployment Guide](docs/sysop/getting-started/docker.md) for detailed instructions.

### Option 3: Build from Source

**Go 1.27+** is the only build requirement.

1. **Clone and set up:**
    ```bash
    git clone https://github.com/revjmoney/axis3k.git
    cd axis3k
    ./setup.sh          # Linux
    .\setup.ps1         # Windows (PowerShell)
    ```

    `setup.sh` will generate SSH host keys, copy template configs to `configs/`, create the required directory structure, and build all binaries (`vision3`, `helper`, `v3mail`, `strings`, `ue`, `config`, `menuedit`, `wfc`).

    **Installing to a separate directory:** `setup.sh` installs the BBS **in-place** inside the repo checkout. To install into a **separate directory** instead (recommended for a real deployment, and required for running multiple instances), use `dev-setup.sh`:

    ```bash
    ./dev-setup.sh ~/my-bbs              # build binaries + a full config/data tree into ~/my-bbs
    ./dev-setup.sh ~/my-bbs --symlink    # symlink binaries to the repo (instance always runs your latest build)
    ```

    This builds and installs **all** binaries (`vision3`, `helper`, `v3mail`, `strings`, `ue`, `config`, `menuedit`, `wfc`) into the target directory, creates the full `configs/`, `data/`, `menus/`, and `doors/` tree, generates an SSH host key, and seeds a default sysop account — leaving the repo checkout clean. Re-running it never overwrites existing config or data. Start the instance with `cd ~/my-bbs && ./vision3`.

2. **Configure your BBS:**
    ```bash
    nano configs/config.json
    ```

3. **Run the server:**
    ```bash
    ./vision3           # Linux
    .\vision3.exe       # Windows
    ```

The server listens on port 2222 (SSH) and 2323 (Telnet) by default.

## Default Login

Setup creates a sysop account:
- **Username:** sysop
- **Password:** password

**Change this password after your first login** (`./vision3 doctor` warns until you do).

## Connecting

```bash
ssh sysop@localhost -p 2222       # SSH
telnet localhost 2323             # telnet
```

### SyncTerm and Retro Terminal Support

AXiS/3K fully supports **SyncTerm**, **NetRunner**, and other classic BBS terminal emulators:
- Automatic CP437 encoding for authentic ANSI graphics
- Compatible with modern SSH algorithms

Download SyncTerm: https://syncterm.bbsdev.net/

## Command Line Options

```bash
./vision3 --output-mode=auto
./vision3 --doctor
./vision3 doctor --json
./vision3 --doctor --fix --dry-run
```

- `--output-mode`: Terminal output mode (`auto` / `utf8` / `cp437`)
  - `auto`: Automatically detect based on terminal type (default)
  - `utf8`: Force UTF-8 output
  - `cp437`: Force CP437 output for authentic DOS/BBS experience
- `--doctor` / `doctor`: Check the current board's configuration and exit without starting listeners
- `--json` (with doctor): Write the diagnostic report as JSON
- `--fix` (with doctor): Create missing standard data directories
- `--dry-run` (with `--fix`): Preview those directory creations without changing files

Doctor exits with status `0` when checks pass, `1` when there are warnings, and `2` when a check fails. It is read-only by default; `--fix` only creates missing standard data directories, and `--dry-run` previews those changes.

The report also checks FTN/BinkD configuration agreement, QWKnet and V3Net setup, message/file area routing and paths, menu command targets, door programs, InfoForms, signup settings, default sysop credentials, bad-name lists, and secret-file permissions. Writable-path checks use the account running `vision3`; on Windows they are a permission-bit hint because Windows ACLs are not evaluated.

## Configuration

All configuration files live in `configs/` and are generated from templates in `templates/configs/` during setup. See the [SysOp Documentation](docs/sysop/README.md) for full configuration reference.

## Contributing

Bug reports and pull requests are welcome on [GitHub](https://github.com/revjmoney/axis3k/issues). See [CONTRIBUTING.md](CONTRIBUTING.md) for the code conventions CI checks.

**Cutting a release (maintainers):** on a Linux box with Go, `scripts/release.sh <version>` cross-compiles every target and writes the bundles and `SHA256SUMS` to `dist/`. It takes `sexyz`, `binkd` and the Windows zip tools from `$AXIS3K_THIRDPARTY` (one folder per target, e.g. `linux-amd64/`).

## Credits

**AXiS/3K by Rev. J. Money** ([jmscnc.com](https://jmscnc.com), [rotatocam.com](https://rotatocam.com)).

AXiS/3K is built on ViSiON/3 by the ViSiON/3 contributors, used under the MIT License (see [LICENSE](LICENSE)). ViSiON/3 is itself a tribute to the original ViSiON/2 BBS (Pascal version): [vision-2-bbs](https://github.com/stlalpha/vision-2-bbs).
