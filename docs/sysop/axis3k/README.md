# AXiS/3K by Rev. J. Money

AXiS/3K is Rev. J. Money's BBS software and the board behind
**AXiS/JMSCNC**. It is a fork of **ViSiON/3**, the Go rewrite of the classic
**ViSiON/2**, and it keeps the ViSiON way of doing things: `.MNU`, `.CFG` and
`.ANS` menus, ACS strings, ANSI art and the feel of a board from 1992. On top
of that it adds the parts that came out of the AXiS shop: serial and radio
modems, RadNet message exchange, a web page on the telnet port, AXiS/3K art
and themes, and a SysOp menu built around the terminal editors.

- **Live board:** `axis3k.hopto.org:2322` (telnet, and the web page and web
  terminal in a browser). The older name `axisunderground.hopto.org` still
  points at the same board.
- **Home:** [jmscnc.com](https://jmscnc.com)
- **Source and releases:** [github.com/revjmoney/axis3k](https://github.com/revjmoney/axis3k)

## Lineage

~~~text
FORUM -> LSD -> ViSiON -> ViSiON/2 -> ViSiON/3 -> AXiS/3K
~~~

- **ViSiON/2** was written by Crimson Blade around 1991-1993, growing out of
  the ViSiON code (itself descended from FORUM and LSD). Its user editor,
  `UE.EXE` v1.3 (Turbo Pascal, May 1993), lives on as the `ue` program, and
  the Rumors wall is a modernization of ViSiON/2's `RUMORS.PAS`.
- **ViSiON/3** is a ground-up rewrite of ViSiON/2 in Go by the ViSiON/3
  contributors, released under the MIT License. AXiS/3K keeps its engine, its
  file formats and its documentation, and the programs still carry the
  `vision3` name (`./vision3`, `./vision3 doctor`).
- **AXiS/3K** is Rev. J. Money's fork of ViSiON/3 (MIT License). It grew out
  of the AXIS BBS firmware for ESP32 boards and the LFD3K-SM radio modem, and
  now answers callers from the internet and over the air.

The CNC side of the house is at [jmscnc.com](https://jmscnc.com): CNC tools,
**RotatoCAM** (4-axis rotary CAM) and the rest of the JMSCNC shop. That shop
culture shows up on the board itself, in the
[Shop Calculator and Shop Directory](axis3k/shop-tools.md) and in the shop
questions a new caller can be asked at signup.

## What AXiS/3K adds

| Area | AXiS/3K feature | Where to read |
|------|-----------------|---------------|
| Themes | The `axis3k` theme ships as the default for a new install, plus `circuit`, `beach`, `inferno`, `scrapyard` and other AXiS art sets; callers can pick their own theme in User Konfig, and `theme.restricted` can limit who may pick one | [Themes](axis3k/themes.md) |
| SysOp menu | `circuit`, `beach`, `inferno` and `scrapyard` replace the flat Admin Menu with a SysOp menu and six sub-menus (Users, Messages, Files, Nodes, Setup, Diagnostics) | [The AXiS/3K SysOp Menu](axis3k/sysop-menu.md) |
| Web | A browser that opens the telnet port gets a status page (who's online, how to call in, visitor counter, weather tab) and a **LOG IN** tab that calls the board from the browser; `tlsCertFile` / `tlsKeyFile` add `https://` | [Web Page and Web Terminal](axis3k/web-page.md) |
| Dynamic DNS | Built-in No-IP updater (`configs/ddns.json`) | [Dynamic DNS (No-IP)](networking/dynamic-dns.md) |
| Modems | Serial modems and the LFD3K-SM LoRa radio modem answer callers like telnet | [Serial Modems](configuration/modems.md) |
| RadNet | `helper radnet` and the SysOp tool `SYSOPTOOL radnet` exchange posts with NecroTechs RadNet | [RadNet and AXIS Import](axis3k/radnet-and-import.md) |
| Import | `axisimport` brings users and messages over from an AXIS ESP32 BBS | [RadNet and AXIS Import](axis3k/radnet-and-import.md) |
| Rumors | `RANDOMRUMOR` at login and the `@RR@` code put a random rumor on screen | [Rumors](menus/rumors.md) |
| ZipLab | The AXiS/3K ad `ziplab/AXIS3K.BBS` is stamped into uploads, and `SYSOPZIPLAB` on the SysOp Files menu shows status and switches | [ZipLab](files/ziplab.md) |
| Login | A `WEATHER` login step and a weather tab on the web page | [Login Sequence](users/login-sequence.md) |
| Shop | `SHOPCALC`, `SHOPDIRECTORY`, `shopVouch` signup questions | [Shop Tools](axis3k/shop-tools.md) |
| Networking | V3Net and the FelonyNet central listing publish the board's address | [V3Net Central](v3net/central.md) |
| Setup | `setup.sh` (Linux and macOS), `setup.ps1` / `setup.bat` (Windows); `vision3 doctor` checks the board | [Installation](getting-started/installation.md), [Doctor](configuration/configuration.md#doctor) |
| Security | `staffLoginLocalOnly`, `alertWebhookURL`, TLS on the telnet port | [Configuration](configuration/configuration.md#configjson) |

## Addresses and ports

A new install listens on the ports in `templates/configs/config.json`:
**2222** for SSH (`sshPort`) and **2323** for telnet (`telnetPort`). The live
AXiS/JMSCNC board answers telnet and the web page on **2322**, so callers
reach it at `axis3k.hopto.org:2322` and a browser at
`http://axis3k.hopto.org:2322/`. Set your own ports under
**System Setup → Server Setup** in `./config`.

The board's public name is set with `publicHost` in `config.json`; the web
page shows it as the address to call. See
[Web Page and Web Terminal](axis3k/web-page.md).
