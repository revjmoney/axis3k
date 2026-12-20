# AXiS/3K / JMSCNC SysOp Documentation

Welcome, SysOp. This wiki covers everything you need to install, configure, and run a l33t AXiS/3K BBS like it's 1992 all over again. AXiS/3K by Rev. J. Money is the board software behind AXiS/JMSCNC, built on ViSiON/3, the Go rewrite of ViSiON/2. The live board answers at `axis3k.hopto.org:2322`.

> **Current Version: v0.9.8** | [jmscnc.com](https://jmscnc.com)
>
> ⚠️ **Early Development:** AXiS/3K is under active development and not yet feature-complete. Expect rough edges and missing features. Use at your own risk.

---

## Quick Start

New to AXiS/3K? Start here:

1. **[Installation](getting-started/installation.md)** — download a pre-built release, or build from source
2. **[Docker Deployment](getting-started/docker.md)** — containerized setup 
3. **[Configuration Guide](configuration/configuration.md)** — configure your BBS
4. **[Security](configuration/security.md)** — harden your installation
5. **[AXiS/3K Features](axis3k/README.md)** — what this build adds on top of ViSiON/3
6. **[Doctor](configuration/configuration.md#doctor)** — run `vision3 doctor` to check the whole board before you open the doors

---

## Documentation Sections

| Section | What's Covered |
|---------|----------------|
| [AXiS/3K Features](axis3k/README.md) | Lineage, themes, the AXiS/3K SysOp menu, web page and web terminal, shop tools, RadNet and AXIS import |
| [Getting Started](getting-started/README.md) | Installation, Docker, initial setup |
| [Configuration](configuration/configuration.md) | config.json, system settings, security |
| [Menu System](menus/menu-system.md) | .MNU files, ACS strings, menu scripting |
| [Users](users/user-management.md) | Accounts, access levels, login flow |
| [Messages](messages/message-areas.md) | Message bases, private mail, Twit List, QWK, FTN echomail, V3Mail |
| [Files](files/file-areas.md) | File areas, transfers, ZipLab, bulk import, FTN file echoes (TIC) |
| [Doors](how-to-guides/doors.md) | Setting up DOS, native, Synchronet JS and VPL doors; [reference](doors/doors.md) |
| [Networking](networking/ssh.md) | SSH and Telnet servers, the web page on the telnet port, No-IP dynamic DNS, WFC sysop console |
| [V3Net](v3net/configuration.md) | Native inter-BBS networking, FelonyNet, key recovery |
| [Advanced](advanced/event-scheduler.md) | Scheduler, string editor and string hooks, encoding |
| [Reference](reference/architecture.md) | Architecture, technical reference, API, developer guide |

---

## About AXiS/3K

AXiS/3K by Rev. J. Money is the board software behind AXiS/JMSCNC: a fork of ViSiON/3, the Go rewrite of ViSiON/2. ViSiON/2 was written by Crimson Blade around 1991-1993; ViSiON/3 is the work of the ViSiON/3 contributors. The line runs FORUM → LSD → ViSiON → ViSiON/2 → ViSiON/3 → AXiS/3K. See [AXiS/3K by Rev. J. Money](axis3k/README.md#lineage).

- **Live Board**: `telnet axis3k.hopto.org 2322` or [http://axis3k.hopto.org:2322/](http://axis3k.hopto.org:2322/)
- **Main Site**: [jmscnc.com](https://jmscnc.com)
- **GitHub**: [revjmoney/axis3k](https://github.com/revjmoney/axis3k)
