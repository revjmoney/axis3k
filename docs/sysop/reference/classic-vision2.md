# Classic ViSiON/2 Features

AXiS/3K brings back a set of features from the original ViSiON/2 BBS. Each one is a menu command (see [Menu Commands](reference/menu-commands.md#classic-vision2-features-axis3k)), a login step, or a setting in `configs/classic.json`. Nothing here changes how the board behaves until a menu or `login.json` uses it, except the global slash commands and the ELIZA offer on an unanswered page.

## configs/classic.json

The file is optional. When it is missing every setting takes its default.

| Setting | Default | What it does |
| --- | --- | --- |
| `elizaFallback` | `true` | Offer a chat with ELIZA when `PAGESYSOP` (or Matrix Chat) finds no SysOp. The offer waits 30 seconds for Y or N. |
| `elizaName` | `the SysOp's assistant` | The name ELIZA chats under. |
| `topFiveLayout` | `1` | `TOPFIVE` layout: 1 single-line box, 2 double-line box, 3 plain columns, 4 the theme's `TOPFIVE.TOP`, `.MID` and `.BOT` templates. |
| `topFiveCount` | `5` | Rows on each Top Five board (1-20). |
| `dailyLogDays` | `14` | Days `DAILYLOG` shows with no argument. |
| `maxQwkPerArea` | `0` | Most messages per area in a QWK packet; `0` keeps the built-in 500. A caller's own `CFG_QWKMAX`, when lower, wins. |
| `transferLogKeep` | `1000` | Entries kept in the transfer log, `data/logs/transfers.jsonl`. |
| `filePoints` | off | The file-point economy, below. |

### filePoints

Everything here is off until `enabled` is `true`. Callers at or above `exemptLevel` are never charged or limited, and nobody pays for their own uploads.

| Setting | Default | What it does |
| --- | --- | --- |
| `enabled` | `false` | Turns the economy on. |
| `downloadCost` | `1` | Points each download costs. |
| `downloadCostPerMB` | `0` | Extra points per started megabyte. |
| `uploadReward` | `2` | Points each accepted upload earns. |
| `uploadRewardPerMB` | `0` | Extra points per whole megabyte uploaded. |
| `dailyKBLimit` | `0` | Most K a caller may download a day (board timezone); `0` for no limit. |
| `ratioEnforced` | `false` | Enforce the two ratios below. |
| `minUploadRatio` | `0` | Uploads as a percentage of downloads a caller must keep (`10` = one upload per ten downloads). |
| `minKBRatio` | `0` | Uploaded K as a percentage of downloaded K. |
| `ratioFreeDownloads` | `10` | Downloads a caller gets before the ratios apply. |
| `exemptLevel` | `250` | Access level at and above which none of this applies. |

A download the economy refuses is left out of the batch with the reason; the rest are sent. Points are taken only for files actually sent.

## Top Five (High/Low Statistics)

`RUN:TOPFIVE` offers ViSiON/2's High/Low Statistics menu; `RUN:TOPFIVE 1 13` shows boards 1 and 13 and returns, and `RUN:TOPFIVE ALL L2` shows all fourteen in layout 2. The boards are:

| # | Board | # | Board |
| --- | --- | --- | --- |
| 1 | Top Five Posters | 8 | Lowest Five Uploaders (K) |
| 2 | Top Five Post/Call Ratios | 9 | Top Five Downloaders |
| 3 | Five Lowest Posters | 10 | Top Five Downloaders (K) |
| 4 | Five Lowest Post/Call Ratios | 11 | Lowest Five Downloaders |
| 5 | Top Five Uploaders | 12 | Lowest Five Downloaders (K) |
| 6 | Top Five Uploaders (K) | 13 | Top Five Callers |
| 7 | Lowest Five Uploaders | 14 | Lowest Five Callers |

Deleted accounts never appear, and the "lowest" boards skip accounts that have never called. Layout 4 templates take `^TITLE`, `^UNIT` (top only), and `^RANK`, `^NAME`, `^VALUE`, `^UNIT` (each row).

## This Day in History

`RUN:THISDAY` shows events and famous birthdays for today in the board's timezone; `RUN:THISDAY 07/04` shows another day. As the `THISDAY` login step, add `"data": "NOPAUSE"` to go straight on. Starter data for every day of the year is built in. To use your own, put a month in `data/thisday/JAN.txt` (`FEB.txt` ...), one entry a line:

```text
# comment
04|E|1776|The Declaration of Independence was adopted.
04|B|1872|Calvin Coolidge, 30th U.S. President
```

The second field is `E` for an event or `B` for a birth; a negative year is BC. A month file replaces that whole month of the starter data.

## Daily log

`RUN:DAILYLOG` shows, for each day, calls, minutes online, new users, local posts, private mail, feedback, uploads, upload K, downloads and download K, with totals. The counts are kept in `data/dailylog.json` (400 days) as they happen, starting from the day this version is installed.

## ELIZA and SysOp availability

`RUN:ELIZA` starts a chat with ELIZA directly. `RUN:SYSOPAVAIL` (`ON`, `OFF` or toggle) is ViSiON/2's Alt-A: while the SysOp is unavailable a page is not rung at the console and the caller is offered ELIZA instead.

## Global slash commands

`/WHO`, `/SEND`, `/CLS`, `/VER` and `/OFF` (and their short forms `/W`, `/SE`, `/C`, `/O`) work at every menu prompt; a menu that binds the same keys keeps its own meaning.

## Matrix E-Mail and Matrix Chat

The pre-login matrix of every shipped theme has two hidden keys: `E` leaves the SysOp a short private letter (up to 20 lines, from "Name (matrix)", with the caller's address), and `P` pages the SysOp as a guest, with the ELIZA fallback. To show them, add `MATRIXMAIL` and `MATRIXCHAT` entries to the theme's `PDMATRIX.BAR`, or remove them from `PDMATRIX.CFG` to turn them off.

## Callers' own tools

- `RUN:SETLASTCALL`: set your own last-call date so new-scans start from it.
- `RUN:LISTUSERS ASK`: list users matching part of a handle or a level (`50` is level 50 and above, `=50` exactly 50).

## Mail

- `RUN:ZIPPYMAIL` is Zippy mail: private mail without the subject prompt, sent with the subject `-----`.
- `RUN:EMAILANNOUNCE` sets your mail announcement, up to five lines shown to anyone who starts a letter to you ("on vacation until Monday").
- After a private letter is saved, the sender is asked `Return Receipt?` (the `notifyEMail` string). On yes, a "Return receipt" letter comes back once the recipient has read past it in `READPRIVMAIL`. Pending requests are kept in `data/mail_receipts.json`.
- `RUN:CFG_QWKMAX` sets the caller's own QWK per-area cap.

## Files

- `RUN:FILEOPTIONS` lets an uploader (or a CoSysOp) make a file private to one caller (`privateFile` is what anyone else sees), give it a download password (asked with the `filePassword` string, stored hashed), and get a letter each time someone downloads it. Viewing and typing the file are held to the same rules. CoSysOps always pass.
- `RUN:EXTRACTFILES` lists a ZIP's members and sends the picked ones as `EXTRACT.ZIP`.
- `RUN:VIEWTRANSLOG` shows the transfer log. The daily log counts uploads and downloads from the same place.

## Random screens

`RUN:WELCOME` (or the `WELCOME` login step) shows a random `WELCOME.1`, `WELCOME.2` ... from the theme's ansi folder, numbered without gaps, else `WELCOME.ANS`, else nothing. `SHOWSTATS` likewise shows a random `MAINSTAT.n` when the theme has any, else `YOURSTAT.ANS`.

## Menu command chains

As in ViSiON/2, one menu command can run several actions in turn, separated by semicolons:

    {"KEYS": "M", "CMD": "RUN:CLEARSCREEN;RUN:CHANGEMSGCONF;GOTO:MSGMENU", "ACS": "*", "HIDDEN": false}

Each part is a normal action (`GOTO:`, `RUN:`, `DOOR:` or `LOGOFF`). The chain stops at the first `GOTO:` or `LOGOFF`, or when a part fails. A command is only read as a chain when every part is an action, so an argument that contains a semicolon is left alone. This is separate from a caller typing `M;N` at a prompt (see [Chaining Commands](menus/menu-system.md#chaining-commands)).

## Menu fields

| Field | What it does |
| --- | --- |
| `HELPMENU` | The help screen in the theme`s ansi folder (a name without an extension gets `.ANS`). Shown when the caller presses `?`, unless the menu binds `?` itself. |
| `FORCEHELPLEVEL` | Callers at or below this level see the help screen instead of the menu screen. 0 is off. |
| `MES_CONF`, `FILE_CONF` | Switch the caller to this conference (by ID, or by position) on entering the menu, if they may join it. 0 leaves it. |
| `HIDE` | Do not draw the menu screen; only the prompt shows. |
| `NOPAUSE` | No More prompts while this menu is showing. |

## Classic MCI codes

Prompts, strings and menu art also fill in these ViSiON/2 codes: `|P`, `|C`, `|X`, `|X`, `|P`, `|T`, `|C`, `|T`, `|U`, `|N`, `|N`, `|P`, `|D`, `|I`, `|A`, `|N`, `|T`, `|L`, `|L`, `|T`, `|S`, `|T`, `|O`, `|T`, `|D`, `|K`, `|R`, `|U`, `|D`, `|C`, `|X`. ViSiON/2 kept a phone number, a COM port and an expiry date that AXiS/3K does not, so `|UP`, `|AC`, `|PX`, `|SX` and `|CP` are blank or 0 and `|EX` is `Never`. Codes AXiS/3K already used, such as `|LC` (the last caller), keep their meaning.

## SysOp per-call controls

On the WFC snoop screen (`S` on a caller), these Alt keys act on that call, as ViSiON/2`s did:

| Key | Action |
| --- | --- |
| `Alt-A` | Toggle whether the SysOp is available for chat |
| `Alt-M` / `Alt-L` | Give the caller 5 more minutes / take 5 minutes away, for this call |
| `Alt-K` | Toggle no time limit for this call |
| `Alt-Y` | Toggle temporary SysOp access for this call (ViSiON/2 Alt-T, which the snoop uses for type-in). It is never saved to the account. |
| `Alt-Q` | Disconnect the caller (ViSiON/2 Alt-H, which the snoop uses for the status bar) |

The result shows in the status bar. Read-only consoles cannot use them.

