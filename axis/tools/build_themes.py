#!/usr/bin/env python3
"""Rebuild every AXiS/3K theme under menus/ from an AXIS BBS checkout.

usage (from the axis3k repo root): build_themes.py <path to axis-bbs>

axis3k (the default) is the full AXIS look; the others are the AXIS looks
callers can pick in Konfig. Each full look falls back to the AXIS house art
(art/menus) for screens it does not have. The underground look is the same
art as axis, so it is not built twice.
"""
import pathlib
import subprocess
import sys
import tempfile
import zipfile

LOOKS = {
    # theme name: (staged look folder or None, pack zip or None)
    "axis3k": ("axis", None),
    "cathedral": ("cathedral", "axis-occult-cathedral-ansi-2026-11-07.zip"),
    "crt": ("crt", "axis-crt-hardcore-ansi-2026-11-07-v2.zip"),
    "haunted": ("haunted", "axis-haunted-crt-ansi-2026-11-07.zip"),
    "sea": ("sea", "axis-deep-sea-ansi-2026-11-07.zip"),
    "skulls": ("skulls", "axis-skulls-ansi-2026-11-07.zip"),
    "wasteland": ("wasteland", "axis-wasteland-ansi-2026-11-07.zip"),
    "vision-gate": (None, "axis-vision-gate-ansi-2026-11-20.zip"),
    "outpost": (None, "axis-outpost-rampart-ansi-2026-11-20.zip"),
}


def main():
    axis = pathlib.Path(sys.argv[1])
    here = pathlib.Path(__file__).parent
    house = axis / "art" / "menus"
    with tempfile.TemporaryDirectory() as tmp:
        for name, (staged, pack) in LOOKS.items():
            srcs = []
            if staged:
                srcs.append(axis / "local" / "sdstage" / "themes" / staged)
            if pack:
                d = pathlib.Path(tmp) / name
                with zipfile.ZipFile(axis / "art" / "packs" / pack) as z:
                    for n in z.namelist():
                        if n.startswith("axis/") and not n.endswith("/"):
                            d.mkdir(parents=True, exist_ok=True)
                            (d / n[5:]).write_bytes(z.read(n))
                srcs.append(d)
            srcs.append(house)
            cmd = [sys.executable, str(here / "axistheme.py"), "--v3", "menus/v3",
                   "--bars", str(house), "--out", f"menus/{name}"]
            for s in srcs:
                cmd += ["--src", str(s)]
            print(f"== {name}")
            subprocess.run(cmd, check=True)


if __name__ == "__main__":
    main()
