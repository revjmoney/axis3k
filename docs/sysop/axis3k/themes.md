# Themes (AXiS/3K)

A theme is a menu set: one directory under `menus/` that holds the artwork,
templates, menus and colours together. ViSiON/3 shipped one set, `v3`.
AXiS/3K ships that set plus its own art sets, each with AXiS/3K screens in
place of the ViSiON logos.

How themes are chosen, overlaid and coloured is covered in
[Theme Selection](configuration/configuration.md#theme-selection) and
[Callers' Own Themes](configuration/configuration.md#callers-own-themes).
This page lists what AXiS/3K ships and what is different about it.

## The default theme

`templates/configs/config.json`, which `setup.sh` and `setup.ps1` copy into
`configs/` on a new install, selects the `axis3k` theme:

~~~json
"theme": {
  "name": "axis3k"
}
~~~

If `theme` or `theme.name` is left out of `config.json`, the board falls back
to `v3`, the ViSiON/3 set. So an older `config.json` without a theme keeps
running `v3` until you pick another theme under **Theme → Theme Selection**
in `./config` (a theme change needs a restart).

## Shipped themes

Every directory under `menus/` is a theme:

| Theme | Notes |
|-------|-------|
| `axis3k` | The AXiS/3K default for new installs |
| `circuit` | AXiS/3K art, redesigned [SysOp menu](axis3k/sysop-menu.md) |
| `beach` | AXiS/3K art, redesigned SysOp menu |
| `inferno` | Fire art on every screen, redesigned SysOp menu |
| `scrapyard` | AXiS/3K art, redesigned SysOp menu |
| `matrix`, `arcade`, `cathedral`, `chrome`, `concrete`, `crt`, `greenscreen`, `haunted`, `mainframe`, `neon`, `onair`, `outpost`, `sea`, `sewer`, `skulls`, `slasher`, `vision-gate`, `wasteland` | Further AXiS/3K art sets with the classic Admin Menu |
| `v3` | The ViSiON/3 menu set |

`circuit`, `beach`, `inferno` and `scrapyard` are the four sets that carry
the redesigned AXiS/3K SysOp menu: the Admin Menu (`ADMIN`) opens six
sub-menus, **Users**, **Messages**, **Files**, **Nodes**, **Setup** and
**Diagnostics**. See [The AXiS/3K SysOp Menu](axis3k/sysop-menu.md).

The AXiS/3K art sets also differ from `v3` in smaller ways. For example,
their door menus list the classic DOS door games by key, `P` on the main
menu pages the SysOp (`PAGESYSOP`, with node-to-node `PAGE` moved to `/P`)
in `circuit`, `beach`, `inferno` and `scrapyard`, and the menu art can carry
board and caller fields such as `|BN`, `|SYSOPNAME`, `|NODE`, `|UH` and
`|CALLS`, which AXiS/3K fills in when it draws the screen.

## Callers choosing a theme

With more than one theme installed, a caller can pick their own under
**V Theme** in User Konfig (`K` on the stock main menu), unless
`theme.callerChoice` is `false`. AXiS/3K adds `theme.restricted`, which
limits who may choose a given theme:

~~~json
"theme": {
  "name": "axis3k",
  "restricted": { "inferno": "s50" }
}
~~~

- The value is a map of theme name to the [ACS](reference/acs.md) a caller
  must pass to choose it.
- A theme that is not listed, or listed with an empty ACS, is open to every
  caller who may choose themes.
- A caller who no longer passes a saved theme's ACS sees the board's theme;
  the saved choice is kept.
- The board's own theme is never restricted.

## Local changes

Your edits belong in `menus.d/<theme>/`, which is searched before
`menus/<theme>/` file by file, so an upgrade can replace the shipped art
without losing your changes. See
[Customising menus without losing your changes](menus/menu-system.md#customising-menus-without-losing-your-changes).
