# The AXiS/3K SysOp Menu

The `circuit`, `beach`, `inferno` and `scrapyard` themes replace the flat
ViSiON/3 Admin Menu with a SysOp menu laid out like a shop's job board: one
screen of departments, each opening its own sub-menu. The other themes,
including the default `axis3k` theme, keep the classic Admin Menu described
in [Admin Menu](users/admin-menu.md).

Like the Admin Menu, the SysOp menu is reached from the main menu with `%`,
`X` or `/SYSOP`, and every entry is gated by `S255` as shipped.

## SysOp Menu (`ADMIN`)

| Key | Opens | Menu |
|-----|-------|------|
| `U` | Users | `SYSOPUSERS` |
| `M` | Messages | `SYSOPMSG` |
| `F` | Files | `SYSOPFILES` |
| `N` | Nodes | `SYSOPNODES` |
| `C` | Setup | `SYSOPSETUP` |
| `D` | Diagnostics | `SYSOPDIAG` |
| `V` | Validate Users | `RUN:VALIDATEUSER` |
| `E` | Edit Users | `RUN:ADMINLISTUSERS` |
| `W` | Edit News | `RUN:EDITNEWS` |
| `T` | Voting | `RUN:VOTE` |
| `3` | V3Net | `GOTO:V3NETM` |
| `Q` | Back to the main menu | `GOTO:MAIN` |

## Users (`SYSOPUSERS`)

| Key | Command | What it does |
|-----|---------|--------------|
| `E` | `RUN:ADMINLISTUSERS` | Full user editor |
| `V` | `RUN:VALIDATEUSER` | Validate users |
| `X` | `RUN:UNVALIDATEUSER` | Remove validation from a user |
| `B` | `RUN:BANUSER` | Ban a user |
| `D` | `RUN:DELETEUSER` | Delete a user |
| `P` | `RUN:PURGEUSERS` | Purge deleted users past retention |
| `N` | `RUN:TOGGLEALLOWNEWUSERS` | Open or close new user registrations |
| `U` | `RUN:LISTNUV` | New User Voting queue |
| `H` | `RUN:INFOFORMHUNT` | Search InfoForms |
| `K` | `RUN:INFOFORMNUKE` | Delete an InfoForm entry |
| `Q` | `GOTO:ADMIN` | Back to the SysOp menu |

## Messages (`SYSOPMSG`)

| Key | Command | What it does |
|-----|---------|--------------|
| `W` | `RUN:EDITNEWS` | Edit news |
| `T` | `RUN:VOTE` | Voting topics |
| `3` | `GOTO:V3NETM` | V3Net menu |
| `M` | `RUN:MAILPOLL` | Poll every FTN and QWK network now |
| `X` | `RUN:SYSOPTOOL v3mail-fix` | Message base repair tool |
| `G` | `RUN:SYSOPTOOL axisimport-msgs` | Import messages from an AXIS ESP32 BBS ([details](axis3k/radnet-and-import.md)) |
| `R` | `RUN:SYSOPTOOL radnet` | RadNet exchange ([details](axis3k/radnet-and-import.md)) |
| `Q` | `GOTO:ADMIN` | Back to the SysOp menu |

## Files (`SYSOPFILES`)

| Key | Command | What it does |
|-----|---------|--------------|
| `I` | `RUN:SYSOPFILEIMPORT` | Batch import a folder into a file area, with ZipLab checks |
| `W` | `RUN:WANTLIST` | Want list |
| `Z` | `RUN:SYSOPZIPLAB` | ZipLab status and switches: ZipLab on or off, the virus scan step and scanning uploads ([ZipLab](files/ziplab.md)) |
| `Q` | `GOTO:ADMIN` | Back to the SysOp menu |

## Nodes (`SYSOPNODES`)

| Key | Command | What it does |
|-----|---------|--------------|
| `W` | `RUN:SYSOPNODES` | Every node with its caller, activity, time on and address |
| `S` | `RUN:SYSOPSNOOP` | Watch a node's screen live; `Ctrl-T` types into it, `Ctrl-C` breaks in to chat |
| `K` | `RUN:SYSOPKICK` | Disconnect a node |
| `P` | `RUN:SYSOPPAGES` | Callers waiting on a SysOp page |
| `A` | `RUN:SYSOPALERTS` | Recent board events and queued SysOp notices |
| `E` | `RUN:SYSOPEVENTS` | Scheduled events |
| `Q` | `GOTO:ADMIN` | Back to the SysOp menu |

## Setup (`SYSOPSETUP`)

The terminal editors run inside the caller's session, so the SysOp can do
board setup from any terminal without a shell on the server.

| Key | Command | What it does |
|-----|---------|--------------|
| `B` | `RUN:SYSOPEDITOR config` | Board configuration editor (`config`) |
| `U` | `RUN:SYSOPEDITOR ue` | User editor (`ue`) |
| `S` | `RUN:SYSOPEDITOR strings` | String editor (`strings`) |
| `M` | `RUN:SYSOPEDITOR menuedit` | Menu editor (`menuedit`) |
| `F` | `RUN:SYSOPEDITOR flagedit` | Named flag editor (`flagedit`) |
| `P` | `RUN:SYSOPCHPASS` | Change the SysOp terminal password |
| `Q` | `GOTO:ADMIN` | Back to the SysOp menu |

With the built-in No-IP updater, this menu also carries **D Dynamic DNS**
(`RUN:SYSOPDDNS`). See [Dynamic DNS (No-IP)](networking/dynamic-dns.md).

Each editor asks for the SysOp terminal password first. The default is
`coolsysop` until it is changed; change it with `P` here, or with
`helper sysop password` on the server.

## Diagnostics (`SYSOPDIAG`)

| Key | Command | What it does |
|-----|---------|--------------|
| `D` | `RUN:SYSOPDOCTOR` | Run the board doctor and show its report |
| `F` | `RUN:SYSOPDOCTORFIX` | Show what the doctor would repair, then repair it after a Y/N |
| `L` | `RUN:SYSOPLOGS` | Scroll the end of the board log, with an optional filter |
| `E` | `RUN:SYSOPEVENTS` | Scheduled events |
| `R` | `RUN:SYSOPRELOAD` | Reload the config files now |
| `N` | `RUN:SYSOPTOOL radnet` | RadNet exchange |
| `A` | `RUN:SYSOPTOOL axisimport-users` | Import users from an AXIS ESP32 BBS |
| `K` | `RUN:SYSOPTOOL sshkeys` | SSH key tool |
| `V` | `RUN:BBSLISTVERIFY` | Verify a BBS list entry |
| `X` | `RUN:BBSLISTDELETE` | Delete a BBS list entry |
| `Q` | `GOTO:ADMIN` | Back to the SysOp menu |

Every command is described in the
[Menu Commands Reference](reference/menu-commands.md#sysop-and-administration).
To change a key, copy the theme's `.CFG` into `menus.d/<theme>/cfg/` or use
`menuedit`; see
[Customising menus without losing your changes](menus/menu-system.md#customising-menus-without-losing-your-changes).
