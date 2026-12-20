# RadNet and AXIS Import (AXiS/3K)

AXiS/3K grew out of the AXIS BBS firmware for ESP32 boards and the LFD3K-SM
radio modem. Two tools carry that history into the Go board: **RadNet**
exchange with the AXiS network of boards, and **axisimport**, which brings
users and messages over from an AXIS board.

## RadNet

`helper radnet` moves posts between this board's message areas and
NecroTechs RadNet as a `radnet-bridge` v1 bundle: JSON Lines that
`python -m radnet bridge export|import` reads and writes.

- Only message areas with `"radnet": true` in `message_areas.json` take
  part, in both directions.
- Export writes every post of each flagged area. A post's origin is
  `axis:<station>:<TAG>.<number>` and its board's `axis:<station>:<TAG>`,
  titled with the area's name. Posts that came from RadNet are not sent
  back.
- The SysOp carries the file between the board and the RadNet station, or
  exchange with `--server` downloads a RadNet station's published export (an
  `http(s)` URL) into the inbox first. Nothing is ever sent by the board.

Inside the BBS, the `circuit`, `beach`, `inferno` and `scrapyard` themes run
the same tool from **R** on the SysOp Messages menu and **N** on SysOp
Diagnostics (`RUN:SYSOPTOOL radnet`), after the SysOp terminal password. See
[The AXiS/3K SysOp Menu](axis3k/sysop-menu.md).

## Importing from an AXIS BBS

`axisimport` is included in the release bundles.

- `axisimport` copies the user list from an AXIS BBS `users.dat` into
  `data/users/users.json`. Every imported account except the SysOp's gets
  one test password, read from standard input so it never lands in the shell
  history or the process list. The SysOp's AXIS record does not become a new
  account: its call and transfer counts are merged into the existing SysOp
  account (`-sysop-id`), whose password is left alone.
- `axisimport msgs` copies the AXIS message bases.

Run it with the board stopped; the board rewrites `users.json` as it runs.

~~~bash
./axisimport -dat users.dat -data data/users -sysop-handle RevJMoney < pw.txt
~~~

From inside the BBS, **A** on SysOp Diagnostics runs the user import
(`RUN:SYSOPTOOL axisimport-users`) and **G** on the SysOp Messages menu runs
the message import (`RUN:SYSOPTOOL axisimport-msgs`).

## Serial and radio callers

The same lineage brings modem answering: a Hayes phone modem or an LFD3K-SM
LoRa radio modem on USB. See [Serial Modems](configuration/modems.md).
