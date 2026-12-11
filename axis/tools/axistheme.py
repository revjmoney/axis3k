#!/usr/bin/env python3
"""Build an AXiS/3K theme folder from an AXIS BBS look.

AXiS/3K by Rev. J. Money. Starts from a full copy of the stock v3 theme (so
every screen the BBS needs exists), then puts the AXIS look's art on the
screens AXIS has, and v3's own lightbars where the AXIS art leaves room for
them (Rev: "the vision lightbars are better"). Menu commands and prompts stay
v3's (Rev: "keep vision prompts").

usage: axistheme.py --v3 menus/v3 --bars <dir with AXIS .MNU files>
                    --src <look dir> [--src <fallback dir> ...] --out menus/<name>

Each --src is searched in order for each screen, so a full look can fall back
to the AXIS house art for screens it does not have. A source's THEME.CFG says
how its art is written (dialect axis, vision3 or renegade); everything is
turned into plain v3 pipe colours.
"""
import argparse
import json
import pathlib
import re
import shutil
import sys

# v3 screen -> AXIS names to look for, in order. FIRST_ONLY screens come only
# from the first --src (a look's extra prelogons are not mixed with another's).
SCREENS = {
    "PDMATRIX.ANS": ["MATRIX", "PDMATRIX"], "LOGIN.ANS": ["LOGIN"],
    "NEWUSER.ANS": ["NEWUSER"], "MAIN.ANS": ["MAIN"],
    "MSGMENU.ANS": ["MSGS", "MSGMENU"], "FILEM.ANS": ["FILES", "FILEM"],
    "DOORSM.ANS": ["DOORS", "DOORSM"], "EMAILM.ANS": ["EMAILM"],
    "BBSLISTM.ANS": ["BBSLISTM"], "RUMORM.ANS": ["RUMORM"],
    "FASTLOGN.ANS": ["FASTLOGN"], "GOODBYE.ANS": ["GOODBYE"],
    "PRELOGON.1": ["PRELOGON", "PRELOGON1"], "PRELOGON.ANS": ["PRELOGON", "PRELOGON1"],
    "PRELOGON1.ANS": ["PRELOGON", "PRELOGON1"],
    "PRELOGON.2": ["MILL", "PRELOGON2"], "PRELOGON.3": ["PRELOGON3"],
}
FIRST_ONLY = {"PRELOGON.2", "PRELOGON.3"}
# Drawn by paths that do not know the caller's node: the node is cut from
# their header instead of printing blank.
NO_NODE = {"GOODBYE.ANS", "FASTLOGN.ANS"}
# v3 menus whose lightbars move to the AXIS art's places.
BAR_MENUS = ["PDMATRIX", "FASTLOGN", "MAIN", "MSGMENU", "FILEM", "DOORSM",
             "EMAILM", "BBSLISTM", "RUMORM"]

BAR_HI, BAR_REG = 31, 7
# Menus whose v3 BAR file is kept as it is (text, colours, keys); only the
# positions move to the AXIS art's.
KEEP_V3_BARS = {"PDMATRIX", "FASTLOGN"}
# Commands an AXIS bar offers that the v3 menu has no key for.
EXTRA_COMMANDS = {
    "MAIN": [{"KEYS": "A", "CMD": "RUN:SHOWVERSION", "ACS": "*", "HIDDEN": False,
              "NODE_ACTIVITY": "Viewing Version Info"}],
    "MSGMENU": [{"KEYS": "E", "CMD": "GOTO:EMAILM", "ACS": "*", "HIDDEN": False,
                 "NODE_ACTIVITY": "Email Menu"}],
    # The AXIS DOS doors (configs/doors.json codes, run under dosemu2).
    "DOORSM": [
        {"KEYS": "L", "CMD": "DOOR:LORD", "ACS": "*", "HIDDEN": False,
         "NODE_ACTIVITY": "Playing LORD"},
        {"KEYS": "F", "CMD": "DOOR:LORDFAST", "ACS": "*", "HIDDEN": False,
         "NODE_ACTIVITY": "Playing LORD Fast"},
        {"KEYS": "C", "CMD": "DOOR:FOUR", "ACS": "*", "HIDDEN": False,
         "NODE_ACTIVITY": "Playing AXIS Four"},
        {"KEYS": "B", "CMD": "DOOR:BLACKJACK", "ACS": "*", "HIDDEN": False,
         "NODE_ACTIVITY": "Playing Black Jack"},
    ] + [
        # Classic doors from the Break Into Chat archive (axis/tools notes).
        {"KEYS": k, "CMD": "DOOR:" + code, "ACS": "*", "HIDDEN": False,
         "NODE_ACTIVITY": "Playing " + name}
        for k, code, name in (
            ("W", "GWAR", "Global War"), ("E", "FFIGHT", "Food Fight"),
            ("R", "USURPER", "Usurper"), ("P", "PIMPWARS", "Pimp Wars"),
            ("K", "YT", "Yankee Trader"), ("M", "BRE", "Barren Realms Elite"),
            ("Z", "TW2002", "TradeWars 2002"), ("S", "SRE", "Solar Realms Elite"),
            ("I", "OOII", "Operation Overkill II"), ("N", "TEOS", "Planets TEOS"),
            ("J", "PIT", "The Pit"), ("X", "EXIT", "Exitilus"))
    ],
}
# Menus whose AXIS bar list is replaced here: X, Y, key, text. The AXIS doors
# menu offered only LORD and its own ANSI viewer, which AXiS/3K lacks.
# Number keys pick bars by position, so door keys are letters only, and
# none may reuse a stock DOORSM key (H, O, V, Y, A, U, T, Q, G).
BAR_ROWS = {
    "DOORSM": [
        ("5", "10", "L", " (L) Red Dragon    "),
        ("5", "11", "F", " (F) LORD Fast     "),
        ("5", "12", "C", " (C) AXIS Four     "),
        ("5", "13", "B", " (B) Black Jack    "),
        ("5", "14", "W", " (W) Global War    "),
        ("5", "15", "E", " (E) Food Fight!   "),
        ("5", "16", "R", " (R) Usurper       "),
        ("5", "17", "P", " (P) Pimp Wars     "),
        ("5", "18", "K", " (K) Yankee Trader "),
        ("25", "10", "M", " (M) Barren Realms "),
        ("25", "11", "I", " (I) Overkill II   "),
        ("25", "12", "N", " (N) Planets TEOS  "),
        ("25", "13", "J", " (J) The Pit       "),
        ("25", "14", "X", " (X) Exitilus      "),
        ("25", "15", "Z", " (Z) TradeWars 2002"),
        ("25", "16", "A", " (A) Auto Message  "),
        ("25", "17", "S", " (S) Solar Realms  "),
        ("25", "18", "Q", " (Q) Main Menu     "),
    ],
}

# Stock credits and names left in v3 screens this look does not replace.
# Same length on purpose: the art places text by column.
SCRUB = [
    (b"AXiS/3K", b"AXiS/3K "), (b"ViSiON/2", b"AXiS/3K "),
    (b"Vision/3", b"AXiS/3K "), (b"Vision/2", b"AXiS/3K "),
    (b"Broken Bit Syndicate", b"    AXiS/JMSCNC     "),
]
# Names in v3's menu text files (not art, so lengths are free).
TEXT_SCRUB = [
    ("bar/MSGHDR.BAR", b"AXiS/3K Message Header", b"AXiS/3K Message Header"),
    ("bar/MSGHDR.BAR", b"Gray/White ViSiON/2 Header", b"Gray/White Classic Header"),
    ("bar/MSGHDR.BAR", b"ViSiON-X Grey/White Header", b"Classic X Grey/White Header"),
    ("bar/MSGHDR.BAR", b"ViSiON-X Header", b"Classic X Header"),
    ("mnu/V3NETM.MNU", b"|15AXiS/3K Network", b"|15V3Net Network"),
]

# AXIS fill codes. The board name, node and sysop become AXiS/3K art tokens
# (internal/menu/axis_tokens.go); the rest print blank in AXIS menu art too.
FILL = {b"%BN": b"|BN", b"%NN": b"|NODE", b"%ND": b"|NODE", b"%SN": b"|SYSOPNAME"}
BLANK = [b"%TL", b"%MA", b"%FA", b"%CF", b"%CM", b"%MP", b"%PE", b"%NL",
         b"%UN", b"%DT", b"%TM", b"%VN"]
VISION_SLOTS = [7, 15, 7, 15, 8, 11, 31]
RENEGADE_SLOTS = [7, 11, 14, 15, 9, 13, 12, 10, 8, 3]


def read_theme_cfg(d: pathlib.Path):
    cfg = {"dialect": "axis"}
    f = d / "THEME.CFG"
    if f.exists():
        for line in f.read_text("cp437").splitlines():
            line = line.split(";", 1)[0].strip()
            if "=" in line:
                k, v = line.split("=", 1)
                cfg[k.strip().lower()] = v.strip()
    return cfg


def attr_pipes(a: int) -> bytes:
    """A DOS attribute as v3 pipe colours: foreground then background."""
    return b"|%02d|B%d" % (a & 15, (a >> 4) & 7)


DOS_TO_ANSI = [0, 4, 2, 6, 1, 5, 3, 7]
PIPE_RE = re.compile(rb"\|\||\|XY(\d\d),(\d\d)|\|CL|\|DE|\|B(\d{1,2})(?!\d)|\|(\d\d)")


def pipes_to_ansi(data: bytes, literal_bars: bool) -> bytes:
    """Colour, cursor and clear codes as plain ANSI, so the art draws the same
    on every v3 path (the matrix and prelogon draw art without pipe codes).
    Word codes (|BN, |UH, |DATE ...) are left for the board to fill."""
    def sub(m):
        t = m.group(0)
        if t == b"||":
            return b"|" if literal_bars else t
        if m.group(1):
            return b"\x1b[%d;%dH" % (int(m.group(2)), int(m.group(1)))
        if t == b"|CL":
            return b"\x1b[0m\x1b[2J\x1b[H"
        if t == b"|DE":
            return b""
        if m.group(3) is not None:
            return b"\x1b[4%dm" % DOS_TO_ANSI[int(m.group(3)) & 7]
        n = int(m.group(4))
        if n > 15:
            return t
        return b"\x1b[%s3%dm" % (b"1;" if n > 7 else b"22;", DOS_TO_ANSI[n & 7])
    return PIPE_RE.sub(sub, data)


def convert_art(data: bytes, screen: str, cfg: dict) -> bytes:
    dialect = cfg.get("dialect", "axis")
    if dialect == "vision3":
        slots = [int(cfg.get(f"c{i}", VISION_SLOTS[i - 1])) for i in range(1, 8)]
        data = re.sub(rb"\|C([1-7])", lambda m: attr_pipes(slots[int(m.group(1)) - 1]), data)
    elif dialect == "renegade":
        slots = [int(cfg.get(f"r{i}", RENEGADE_SLOTS[i])) for i in range(10)]
        data = re.sub(rb"\^([0-9])", lambda m: attr_pipes(slots[int(m.group(1))]), data)

        def bg(m):
            n = int(m.group(1))
            return b"|B%d" % ((n - 16) if n <= 23 else (n - 24))
        data = re.sub(rb"\|(1[6-9]|2[0-9]|3[01])", bg, data)
        data = data.replace(b"|CS", b"|CL")
    data = pipes_to_ansi(data, literal_bars=dialect != "axis")
    if screen in NO_NODE:
        data = re.sub(rb"%BN.{0,80}?%N[ND]", b"%BN", data, flags=re.S)
    for old, new in FILL.items():
        data = data.replace(old, new)
    for old in BLANK:
        data = data.replace(old, b"")
    data = data.replace(b"|{P}", b"|P").replace(b"|{O}", b"|O")
    data = data.replace(b"AXIS MICRO BBS", b"AXiS/3K BBS   ")
    data = data.replace(b"A X I S   M I C R O   B B S", b"A X I S / 3 K   B B S      ")
    data = data.replace(b"Axis Micro BBS Firmware", b"AXiS/3K - Rev. J. Money")
    return data


def read_mnu_bars(path: pathlib.Path):
    bars = []
    for line in path.read_text("cp437").splitlines():
        if line.startswith("bar="):
            x, y, hi, reg, key, text = line[4:].split(",", 5)
            bars.append((x, y, hi, reg, key, text))
    return bars


def cfg_keys(path: pathlib.Path):
    """Every key the menu answers to ("V VOTE" answers to V and VOTE)."""
    if not path.exists():
        return set()
    keys = set()
    for c in json.loads(path.read_text("utf-8")):
        keys.update(c.get("KEYS", "").upper().split())
    return keys


def v3_bars(path: pathlib.Path):
    rows = []
    for line in path.read_text("cp437").splitlines():
        line = line.strip()
        if line and not line.startswith(";"):
            rows.append(line.split(",", 6))
    return rows


def find_screen(srcs, names, first_only):
    for i, d in enumerate(srcs):
        if first_only and i > 0:
            break
        for n in names:
            f = d / f"{n}.ANS"
            if f.exists():
                return f, read_theme_cfg(d)
    return None, None


def build_bars(v3, bars_dir, out, problems):
    for menu in BAR_MENUS:
        mnu = bars_dir / f"{menu}.MNU"
        if not mnu.exists():
            continue
        bars = read_mnu_bars(mnu)
        if menu in BAR_ROWS:
            bars = [(x, y, "", "", k, t) for x, y, k, t in BAR_ROWS[menu]]
        if not bars:
            continue
        cfg = out / "cfg" / f"{menu}.CFG"
        if menu in EXTRA_COMMANDS and cfg.exists():
            cmds = json.loads(cfg.read_text("utf-8"))
            have = {c.get("KEYS", "").upper() for c in cmds}
            cmds.extend(c for c in EXTRA_COMMANDS[menu] if c["KEYS"] not in have)
            cfg.write_text(json.dumps(cmds, indent=4) + "\n", "utf-8")
        keys = cfg_keys(cfg)
        lines = ["; AXiS/3K: v3 lightbars at the AXIS art's places. X,Y,Hi,Reg,Key,Unused,Text"]
        if menu in KEEP_V3_BARS:
            stock = v3_bars(v3 / "bar" / f"{menu}.BAR")
            if len(stock) != len(bars):
                problems.append(f"{menu}: {len(stock)} v3 bars, {len(bars)} AXIS places")
            for (x, y, *_), row in zip(bars, stock):
                lines.append(",".join([x, y] + row[2:]))
        else:
            for x, y, hi, reg, key, text in bars:
                if keys and key.upper() not in keys:
                    problems.append(f"{menu}: bar key {key} has no command (left out)")
                    continue
                lines.append(f"{x},{y},{BAR_HI},{BAR_REG},{key},UNUSED,{text}")
        (out / "bar" / f"{menu}.BAR").write_text("\n".join(lines) + "\n", "cp437")


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--v3", required=True)
    ap.add_argument("--bars", required=True)
    ap.add_argument("--src", required=True, action="append")
    ap.add_argument("--out", required=True)
    a = ap.parse_args()
    v3, bars_dir, out = pathlib.Path(a.v3), pathlib.Path(a.bars), pathlib.Path(a.out)
    srcs = [pathlib.Path(s) for s in a.src]
    if out.exists():
        shutil.rmtree(out)
    shutil.copytree(v3, out)
    problems = []

    for target, names in SCREENS.items():
        f, cfg = find_screen(srcs, names, target in FIRST_ONLY)
        if f is None:
            continue
        (out / "ansi" / target).write_bytes(convert_art(f.read_bytes(), target, cfg))

    build_bars(v3, bars_dir, out, problems)

    for rel, old, new in TEXT_SCRUB:
        f = out / rel
        f.write_bytes(f.read_bytes().replace(old, new))
    for f in sorted((out / "ansi").iterdir()):
        d = f.read_bytes()
        n = d
        for old, new in SCRUB:
            n = n.replace(old, new)
        if n != d:
            f.write_bytes(n)
    for f in sorted(out.rglob("*")):
        if f.is_file() and re.search(rb"(?i)vision/[23]|vision3|broken bit", f.read_bytes()):
            problems.append(f"still branded: {f.relative_to(out)}")
        if f.is_file() and f.parent.name == "ansi" and \
                re.search(rb"%[A-Z]{2}|\|\{|\^[0-9]", f.read_bytes()):
            problems.append(f"AXIS code left: {f.relative_to(out)}")

    for p in problems:
        print(p)
    print(f"built {out}")


if __name__ == "__main__":
    sys.exit(main())
