# Serial Modems (AXiS/3K)

AXiS/3K answers callers on serial modems as well as telnet and SSH. A modem
caller gets the same BBS as everyone else: login, menus, doors, file
transfers, the node list and sysop snoop.

Two kinds of modem work:

- **LFD3K-SM radio modem** (Heltec V3 or V4 running LFD3K-SM) plugged into
  the BBS machine over USB. A radio caller who dials it with `ATDT` is
  answered by the BBS like any other caller.
- **Hayes phone modem** (a real dial-up modem on a serial port or USB
  adapter).

Modems are off until you list one in `config.json` and turn it on.

## Setup

Add a `modems` list to `configs/config.json`:

```json
"modems": [
  {
    "enabled": true,
    "port": "/dev/ttyUSB0",
    "baud": 115200,
    "init": ["ATZ", "ATE0", "ATS0=1"],
    "answer": "auto",
    "noDTR": true
  }
]
```

| Field | Default | What it does |
|---|---|---|
| `enabled` | `false` | Turns the modem on. |
| `port` | (none) | The serial port: `/dev/ttyUSB0` on Linux, `COM11` on Windows. |
| `baud` | `115200` | Port speed between the BBS and the modem. |
| `init` | `["ATZ", "ATE0", "ATS0=1"]` (`ATS0=0` in `"ring"` mode) | Commands sent after the modem answers `AT` with `OK`, in order. The LFD3K-SM takes one command per line, so do not chain them (`ATE0V1Q0` is an ERROR there). |
| `answer` | `"auto"` | `"auto"`: the modem answers by itself (the default `init` sets `ATS0=1`). `"ring"`: the BBS sends `ATA` after `rings` rings (the default `init` sets `ATS0=0`). If you write your own `init`, include the matching `ATS0`. |
| `rings` | `1` | Rings before `ATA` in `"ring"` mode. |
| `plainBelowBps` | `7031` | Callers whose CONNECT speed is lower get plain text with no colour codes. A phone modem's bare `CONNECT` (300 bps, or a modem set to `ATX0`) counts as slow; add `ATX4` (or your modem's equivalent) to `init` to get the real speed. |
| `noDTR` | `false` | Holds DTR and RTS low. Set it for Heltec and other ESP32 USB modems: they reset when those lines change. Leave it off for phone modems, which need DTR high. |
| `useDCD` | `false` | Ends a call when the modem drops its DCD (carrier detect) line. Leave it off for USB modems that do not wire DCD. |

The BBS will start with only modems turned on (SSH and telnet both off).

On Linux the user running the BBS must be in the `dialout` group to open
`/dev/ttyUSB*` ports. Only one program can use a port: stop anything else
that holds it (a terminal program, another BBS) first.

## What the BBS does with the modem

1. Opens the port and hangs up any call left over from a crash or restart
   (`+++`, then `ATH`).
2. Sends `AT` until the modem answers `OK`. A Heltec board resets when its
   port opens and prints a boot banner first; that is skipped.
3. Sends the `init` commands, then waits for callers.
4. On `CONNECT` the caller gets a session. For the LFD3K-SM the CONNECT line
   names the radio link, for example `CONNECT LORA SF10 BW500 3906/ARQ/LZ`.
   The node list shows the caller as `modem/ttyUSB0 LORA SF10 3906bps`.
5. When the caller logs off, the BBS hangs up. First it waits for the
   goodbye screen to go out: the modem can still be holding several KB of
   it, and the LFD3K-SM throws away what it has not sent when it gets
   `ATH`. The BBS works out the wait from the CONNECT speed (on the slow
   side, so the screen is not cut), up to 45 seconds. Then a pause,
   `+++`, a pause, and `ATH` once the modem answers `OK`. When the caller
   hangs up first, even during that wait, the modem's `NO CARRIER` ends
   the session.

If the modem never answers `+++` with `OK`, the BBS tries three times
(waiting longer each time), then logs **modem stranded**. A stranded line
ignores what comes in, retries `+++` every minute, and frees itself when the
modem reports `NO CARRIER`.

If the modem is unplugged, the session ends and the BBS tries to open the
port again every 10 seconds.

Every caller on a modem line shares one address (`modem/ttyUSB0`), and a
line carries one call at a time. So the per-address connection limit, the
connection-rate ban and the failed-login lockout do not apply to modem
lines: they would only shut the line to everyone. The node limit, the
blocklist and `maxLoginTries` (wrong passwords allowed per call before the
BBS hangs up) still apply.

## Log lines

`modem line ready`, `modem ring`, `modem connect` (with the link),
`modem hangup` (who hung up), `modem stranded`, `modem unstranded`,
`modem line restarting` (the port failed or vanished).
