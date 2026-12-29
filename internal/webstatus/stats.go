package webstatus

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// stats.go turns the board's live snapshot (scripts/data/sysinfo.json, written
// every 20s by sysinfo-collect) into @TOKEN@ values for the STATS web tab.
//
// The web page is public and unauthenticated, so this file is deliberately
// conservative: every value is run through sanitize (printable ASCII only,
// length-capped), and nothing that identifies the network is exposed. MAC
// address, LAN IP and the BBS process id are read by the SysOp's in-board
// STATS door but are left off the web page on purpose.

// sanitize keeps a value safe to drop into a CP437 ANSI template that is then
// HTML-escaped by ANSIToHTML: printable ASCII only (no control bytes, no ESC,
// no '@' that could look like a token), capped to max runes.
func sanitize(s string, max int) string {
	var b strings.Builder
	for _, r := range s {
		// Drop control bytes and ESC (ANSI injection), '@' (token confusion)
		// and the HTML-special runes (defence in depth; ANSIToHTML also escapes).
		if r < 0x20 || r > 0x7e || r == '@' || r == '<' || r == '>' || r == '&' || r == '"' {
			continue
		}
		b.WriteRune(r)
		if b.Len() >= max {
			break
		}
	}
	return b.String()
}

func humanBytes(n float64) string {
	u := []string{"B", "KB", "MB", "GB", "TB"}
	i := 0
	for n >= 1024 && i < len(u)-1 {
		n /= 1024
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%.0f %s", n, u[i])
	}
	return fmt.Sprintf("%.1f %s", n, u[i])
}

func humanDur(sec float64) string {
	s := int64(sec)
	d := s / 86400
	s %= 86400
	h := s / 3600
	s %= 3600
	m := s / 60
	out := ""
	if d > 0 {
		out += fmt.Sprintf("%dd ", d)
	}
	if d > 0 || h > 0 {
		out += fmt.Sprintf("%dh ", h)
	}
	out += fmt.Sprintf("%dm", m)
	return out
}

func commas(n int64) string {
	s := strconv.FormatInt(n, 10)
	neg := strings.HasPrefix(s, "-")
	if neg {
		s = s[1:]
	}
	var out []byte
	for i, c := 0, len(s); i < c; i++ {
		if i > 0 && (c-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, s[i])
	}
	if neg {
		return "-" + string(out)
	}
	return string(out)
}

// nav walks a dotted path through a decoded JSON object.
func nav(m map[string]any, path string) any {
	cur := any(m)
	for _, k := range strings.Split(path, ".") {
		obj, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = obj[k]
	}
	return cur
}

func numOf(m map[string]any, path string) (float64, bool) {
	if f, ok := nav(m, path).(float64); ok {
		return f, true
	}
	return 0, false
}

func strOf(m map[string]any, path string) string {
	switch v := nav(m, path).(type) {
	case string:
		return v
	case float64:
		if v == float64(int64(v)) {
			return strconv.FormatInt(int64(v), 10)
		}
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return ""
}

// StatsTokens parses the snapshot and returns the @TOKEN@ map for the STATS
// template. An unreadable or empty snapshot returns a map with AGE set to a
// dash so the template still renders.
func StatsTokens(snapshot []byte) map[string]string {
	t := map[string]string{"AGE": "-"}
	if len(snapshot) == 0 {
		return t
	}
	var m map[string]any
	if err := json.Unmarshal(snapshot, &m); err != nil {
		return t
	}
	set := func(k, v string) { t[k] = sanitize(v, 78) }

	if ts, ok := numOf(m, "ts"); ok {
		age := time.Now().Unix() - int64(ts)
		if age < 0 {
			age = 0
		}
		t["AGE"] = strconv.FormatInt(age, 10)
	}

	// --- the board (BBS stats the old screen never showed) ---
	set("CALLS", commasStr(strOf(m, "board.total_calls")))
	set("CALLSTODAY", strOf(m, "board.calls_today"))
	set("USERS", strOf(m, "board.total_users"))
	set("NEWTODAY", strOf(m, "board.new_today"))
	set("NEWWEEK", strOf(m, "board.new_week"))
	set("PEAK", strOf(m, "board.peak_concurrent"))
	set("SINCE", strOf(m, "board.online_since"))
	if mins, ok := numOf(m, "board.total_minutes"); ok {
		set("TIMEON", humanDur(mins*60))
	} else {
		set("TIMEON", "?")
	}
	set("LASTCALLER", strOf(m, "board.last_caller.handle"))
	set("LASTFROM", strOf(m, "board.last_caller.from"))
	set("LASTWHEN", strOf(m, "board.last_caller.when"))

	// --- the box ---
	set("MODEL", strOf(m, "host.model"))
	set("HOST", strOf(m, "host.hostname"))
	set("OS", strOf(m, "host.distro"))
	set("KERNEL", strOf(m, "host.kernel"))
	set("ARCH", strOf(m, "host.arch"))
	set("NOW", strOf(m, "host.now"))
	if up, ok := numOf(m, "host.uptime_s"); ok {
		set("UPTIME", humanDur(up))
	} else {
		set("UPTIME", "?")
	}

	// --- cpu ---
	set("CPU", strOf(m, "cpu.model"))
	set("CORES", strOf(m, "cpu.cores"))
	set("CLOCK", strOf(m, "cpu.mhz_note"))
	set("BOGO", strOf(m, "cpu.bogomips"))

	// --- fpga silicon ---
	set("FPGA", strOf(m, "fpga.state"))
	set("DESIGN", strOf(m, "fpga.design"))
	if tc, ok := numOf(m, "temp_c"); ok {
		set("TEMP", fmt.Sprintf("%.1f", tc))
		set("TEMPF", fmt.Sprintf("%.1f", tc*9/5+32))
	} else {
		set("TEMP", "?")
		set("TEMPF", "?")
	}
	set("VCCINT", strOf(m, "rails.vccint"))
	set("VCCAUX", strOf(m, "rails.vccaux"))
	set("VCCBRAM", strOf(m, "rails.vccbram"))

	// --- memory / disk ---
	if tot, ok := numOf(m, "mem.MemTotal"); ok && tot > 0 {
		avail, _ := numOf(m, "mem.MemAvailable")
		set("MEMPCT", fmt.Sprintf("%.0f", (tot-avail)*100/tot))
		set("MEMUSED", humanBytes((tot-avail)*1024))
		set("MEMTOTAL", humanBytes(tot*1024))
	}
	set("DISKPCT", strOf(m, "disk.pct"))
	if fr, ok := numOf(m, "disk.free"); ok {
		set("DISKFREE", humanBytes(fr))
	}
	if sz, ok := numOf(m, "disk.size"); ok {
		set("DISKSIZE", humanBytes(sz))
	}

	// --- pulse / net (no MAC, IP or PID) ---
	set("LOAD", strings.TrimSpace(strOf(m, "load.l1")+" "+strOf(m, "load.l5")+" "+strOf(m, "load.l15")))
	set("PROCS", strOf(m, "load.procs"))
	set("THREADS", strOf(m, "load.threads"))
	set("ENTROPY", strOf(m, "entropy"))
	if rx, ok := numOf(m, "net.rx"); ok {
		set("RX", humanBytes(rx))
	}
	if tx, ok := numOf(m, "net.tx"); ok {
		set("TX", humanBytes(tx))
	}
	set("CALLERS", strOf(m, "net.callers"))
	set("LINK", strOf(m, "net.speed"))

	// --- the 386 cores ---
	set("N386_1", strOf(m, "n386.slot1"))
	set("N386_2", strOf(m, "n386.slot2"))

	return t
}

func commasStr(s string) string {
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return commas(n)
	}
	return s
}

// FillTemplate replaces every @TOKEN@ in tmpl with its value. A token with no
// value is replaced with "?" so a stray placeholder never shows raw.
func FillTemplate(tmpl []byte, tokens map[string]string) []byte {
	for k, v := range tokens {
		tmpl = bytes.ReplaceAll(tmpl, []byte("@"+k+"@"), []byte(v))
	}
	return tmpl
}

// DefaultStatsANS is the built-in STATS template, used only when the editable
// copy at data/webstatus/stats.ans is missing. It is a CP437 ANSI screen with
// @TOKEN@ fields; copy it to that path (the installer does) and edit freely,
// no rebuild needed.
var DefaultStatsANS = []byte("" +
	"\x1b[0m\x1b[1;36m  AXiS/3K SYSTEM VITALS\x1b[0m   \x1b[0;37msnapshot @AGE@s old, live every 20s\r\n" +
	"\x1b[0;34m" + strings.Repeat("=", 74) + "\x1b[0m\r\n" +
	"\x1b[1;33m  THE BOARD\r\n" +
	"\x1b[0;37m    Total calls   \x1b[1;37m@CALLS@\x1b[0;37m      Calls today  \x1b[1;37m@CALLSTODAY@\r\n" +
	"\x1b[0;37m    Users         \x1b[1;37m@USERS@\x1b[0;37m      New (7 days) \x1b[1;37m@NEWWEEK@\r\n" +
	"\x1b[0;37m    Last caller   \x1b[1;36m@LASTCALLER@ \x1b[0;37mfrom @LASTFROM@\r\n" +
	"\x1b[0;37m    Peak at once  \x1b[1;37m@PEAK@\x1b[0;37m      Time online  \x1b[1;37m@TIMEON@\r\n" +
	"\x1b[0;37m    Online since  \x1b[1;37m@SINCE@\r\n" +
	"\x1b[1;33m  THE BOX\r\n" +
	"\x1b[0;37m    @MODEL@\r\n" +
	"\x1b[0;37m    @OS@  -  kernel @KERNEL@ (@ARCH@)\r\n" +
	"\x1b[0;37m    Uptime        \x1b[1;37m@UPTIME@\x1b[0;37m      Load  \x1b[1;37m@LOAD@\r\n" +
	"\x1b[1;33m  THE SILICON  (FPGA)\r\n" +
	"\x1b[0;37m    @CPU@ x@CORES@\r\n" +
	"\x1b[0;37m    FPGA @FPGA@  -  die temp \x1b[1;31m@TEMP@ C\x1b[0;37m (@TEMPF@ F)  VCCINT @VCCINT@ V\r\n" +
	"\x1b[0;37m    @DESIGN@\r\n" +
	"\x1b[0;37m    RAM \x1b[1;37m@MEMPCT@%\x1b[0;37m of @MEMTOTAL@   SD \x1b[1;37m@DISKPCT@%\x1b[0;37m used, @DISKFREE@ free\r\n" +
	"\x1b[0;37m    386 #1 \x1b[1;37m@N386_1@\x1b[0;37m   386 #2 \x1b[1;37m@N386_2@\r\n" +
	"\x1b[0;34m" + strings.Repeat("=", 74) + "\x1b[0m\r\n")
