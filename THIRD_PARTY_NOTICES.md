# Third-Party Software Notices

AXiS/3K BBS bundles external utilities licensed under their own terms. All bundled software is licensed under **GNU GPL v2.0** unless otherwise noted.

**Last Updated:** December 9, 2026

---

## Bundled Utilities


### 1. Binkd

**Component:** Binkd mailer daemon  
**Version:** 1.1a-111 | **License:** GPL-2.0  
**Repository:** <https://github.com/pgul/binkd>

FidoNet mailer daemon for TCP/IP networks.

```text
Copyright (C) Pavel Gulchouck and Binkd contributors

This program is free software; you can redistribute it and/or modify it under
the terms of the GNU General Public License v2.0. See the full license at:
https://github.com/pgul/binkd/blob/master/COPYING
```

---

### 2. SEXYZ

**Component:** X/Y/Z-modem file transfer protocols  
**Version:** Current from Synchronet | **License:** GPL-2.0  
**Repository:** <https://gitlab.synchro.net/main/sbbs>

Industry-standard modem protocol utilities for reliable file transfers.

```text
Copyright (C) Rob Swindell and Synchronet contributors

This program is free software; you can redistribute it and/or modify it under
the terms of the GNU General Public License v2.0. See the full license at:
https://gitlab.synchro.net/main/sbbs/-/blob/master/LICENSE
```

---

### 3. Info-ZIP Zip and UnZip (Windows bundle only)

**Component:** `zip.exe`, `unzip.exe` | **License:** Info-ZIP License (BSD-style)  
**Website:** <https://infozip.sourceforge.net/>

Archive tools the file areas use on Windows, where the system has none.

```text
Copyright (c) 1990-2009 Info-ZIP. All rights reserved.

See the full Info-ZIP license at:
https://infozip.sourceforge.net/license.html
```

---

## Built into the board

### xterm.js 6.0.0

- **Used for:** the web page's LOG IN tab (the browser terminal), served by the board from the telnet port
- **License:** MIT, full text in `internal/webterm/assets/XTERM-LICENSE.txt` (also served at `/xterm-license.txt`)
- **Source:** npm `@xterm/xterm` 6.0.0 (https://github.com/xtermjs/xterm.js), `lib/xterm.js` and `css/xterm.css` unchanged except the source map comment removed

### This Day in History starter data

- **Used for:** the `THISDAY` command's built-in events and birthdays, `internal/thisday/data/*.txt`
- **License:** CC BY-SA 4.0 (https://creativecommons.org/licenses/by-sa/4.0/)
- **Source:** Wikipedia's "On this day" selections (https://en.wikipedia.org/wiki/Wikipedia:Selected_anniversaries), trimmed to a few lines a day and transliterated to ASCII. A board's own `data/thisday/<MON>.txt` replaces a month.

## Where the bundled binaries come from

AXiS/3K release bundles ship `bin/sexyz` and `bin/binkd` (plus `zip.exe` and
`unzip.exe` on Windows) unchanged from the ViSiON/3 v0.9.8 release bundles
(<https://github.com/ViSiON-3/vision-3-bbs/releases/tag/v0.9.8>). Source code:
binkd <https://github.com/pgul/binkd>, SEXYZ <https://gitlab.synchro.net/main/sbbs>.
`scripts/build-binkd.sh` builds binkd from source.

---

## GPL Compliance

### Distribution Methods

- **Pre-built binaries** for convenience
- **Build scripts** to compile from source
- **Source links** to original repositories

### Requirements for Redistributors

If you redistribute AXiS/3K BBS with bundled GPL software:

1. Include this THIRD_PARTY_NOTICES.md file
2. Ensure source code access via original repositories
3. Preserve all license files and copyright notices
4. Document any modifications made

### Our Modifications

- **Build system only:** Modified Makefiles for cross-compilation
- **Configuration files:** Example configs with AXiS/3K-specific paths
- **No source changes:** Original utility code is unmodified

---

## Support & Information

### Check Versions

```bash
./binkd -?           # Binkd
./sexyz -?           # SEXYZ
```

---

**Disclaimer:** Bundled third-party software is provided by their respective authors. AXiS/3K includes these tools for convenience but does not warranty or support them beyond basic integration.

*This document is part of the AXiS/3K BBS project and is updated as dependencies change.*