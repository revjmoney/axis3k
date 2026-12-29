// Package webstatus renders the small public web page the board serves
// when a browser hits the telnet port: who is online and how to call in,
// drawn as an 80 column ANSI screen. It never shows caller addresses,
// invisible callers, or connections that have not logged in yet.
package webstatus

import (
	"bytes"
	"fmt"
	"html"
	"html/template"
	"net"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ViSiON-3/vision-3-bbs/internal/admin"
)

// Info says how callers reach the board.
type Info struct {
	Host       string // host name for the call-in links; empty if unknown
	TelnetPort int
	SSHPort    int // 0 when SSH is off
	// Logo is a raw .ANS logo to draw at the top; nil for none.
	Logo []byte
	// Visitors is the web page's visitor count; 0 hides the counter.
	Visitors int
	// WeatherTab names the weather tab (/weather); empty for none.
	WeatherTab string
	// LoginTab adds the LOG IN tab (/login, the web terminal).
	LoginTab bool
	// StatsTab adds the STATS tab (/stats, the board + machine vitals).
	StatsTab bool
}

// Which page a tab row is drawn on.
const (
	tabStatus = iota
	tabWeather
	tabLogin
	tabStats
)

// DOS color indexes (SGR order, as dosColors).
const (
	cBlue     = 4
	cCyan     = 6
	cGray     = 7
	cDark     = 8
	cLGreen   = 10
	cYellow   = 11
	cLBlue    = 12
	cLMagenta = 13
	cLCyan    = 14
	cWhite    = 15
)

const (
	scrW = 80 // screen width
	boxW = 66 // box width, centered
)

// seg is a run of text in one color, optionally a link.
type seg struct {
	text   string
	fg, bg int
	href   string
}

func s(text string, fg int) seg { return seg{text: text, fg: fg} }

type screen struct{ b bytes.Buffer }

func segsWidth(ss []seg) int {
	n := 0
	for _, x := range ss {
		n += utf8.RuneCountInString(x.text)
	}
	return n
}

// write adds segments; every piece of text goes through html.EscapeString.
func (sc *screen) write(ss ...seg) {
	for _, x := range ss {
		if x.text == "" {
			continue
		}
		style := "color:" + dosColors[x.fg]
		if x.bg != 0 {
			style += ";background:" + dosColors[x.bg]
		}
		t := html.EscapeString(x.text)
		if x.href != "" {
			sc.b.WriteString(`<a href="` + html.EscapeString(x.href) + `" style="` + style + `">` + t + `</a>`)
		} else {
			sc.b.WriteString(`<span style="` + style + `">` + t + `</span>`)
		}
	}
}

// line writes one screen row with its segments centered in scrW.
func (sc *screen) line(ss ...seg) {
	if pad := (scrW - segsWidth(ss)) / 2; pad > 0 {
		sc.b.WriteString(strings.Repeat(" ", pad))
	}
	sc.write(ss...)
	sc.b.WriteByte('\n')
}

// bar writes a full width status bar.
func (sc *screen) bar(text string, fg, bg int) {
	if w := utf8.RuneCountInString(text); w < scrW {
		l := (scrW - w) / 2
		text = strings.Repeat(" ", l) + text + strings.Repeat(" ", scrW-w-l)
	}
	sc.write(seg{text: text, fg: fg, bg: bg})
	sc.b.WriteByte('\n')
}

// box writes a double line box with a title and centered rows.
func (sc *screen) box(title string, rows ...[]seg) {
	frame, edge := cLCyan, cCyan
	tw := utf8.RuneCountInString(title) + 4
	left := (boxW - 2 - tw) / 2
	right := boxW - 2 - tw - left
	sc.line(s("╔"+strings.Repeat("═", left)+"[ ", frame), s(title, cYellow),
		s(" ]", frame), s(strings.Repeat("═", right)+"╗", edge))
	inner := boxW - 4
	for _, r := range rows {
		w := segsWidth(r)
		l := max(0, (inner-w)/2)
		rr := max(0, inner-w-l)
		out := []seg{s("║ "+strings.Repeat(" ", l), frame)}
		out = append(out, r...)
		out = append(out, s(strings.Repeat(" ", rr)+" ║", edge))
		sc.line(out...)
	}
	sc.line(s("╚"+strings.Repeat("═", boxW-2)+"╝", edge))
}

// hasTabs reports whether the board's pages have a tab row.
func (info Info) hasTabs() bool { return info.WeatherTab != "" || info.LoginTab || info.StatsTab }

// tabs writes the page tabs, the current one lit; nothing when the board
// has neither a weather nor a login tab.
func (sc *screen) tabs(info Info, current int) {
	if !info.hasTabs() {
		return
	}
	tab := func(label, href string, on bool) seg {
		if on {
			return seg{text: "[ " + label + " ]", fg: cYellow, bg: cBlue, href: href}
		}
		return seg{text: "[ " + label + " ]", fg: cLCyan, href: href}
	}
	row := []seg{tab("BBS STATUS", "/", current == tabStatus)}
	if info.WeatherTab != "" {
		row = append(row, s("   ", cGray), tab(info.WeatherTab, "/weather", current == tabWeather))
	}
	if info.LoginTab {
		row = append(row, s("   ", cGray), tab("LOG IN", "/login", current == tabLogin))
	}
	if info.StatsTab {
		row = append(row, s("   ", cGray), tab("STATS", "/stats", current == tabStats))
	}
	sc.line()
	sc.line(row...)
	sc.line()
}

func clip(t string, n int) string {
	if utf8.RuneCountInString(t) <= n {
		return t
	}
	return string([]rune(t)[:n-1]) + "…"
}

var pageTmpl = template.Must(template.New("page").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta http-equiv="refresh" content="30">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Name}}</title>
<style>
html,body{background:#000;margin:0}
body{display:flex;justify-content:center;padding:1.5em 0}
pre{font-family:"Perfect DOS VGA 437","Lucida Console",Consolas,"DejaVu Sans Mono",monospace;
font-size:min(2.1vw,16px);line-height:1.05;color:#aaa;margin:0;white-space:pre}
.scr{width:80ch;position:relative}
.scr::after{content:"";position:absolute;inset:0;pointer-events:none;
background:repeating-linear-gradient(to bottom,rgba(0,0,0,0) 0,rgba(0,0,0,0) 2px,rgba(0,0,0,.18) 3px)}
a{text-decoration:none}a:hover{text-decoration:underline}
</style>
</head>
<body>
<pre class="scr" aria-label="{{.Name}}">{{if .Logo}}<span class="logo">{{.Logo}}</span>
{{end}}{{.Screen}}</pre>
</body>
</html>
`))

type pageData struct {
	Name   string
	Logo   template.HTML
	Screen template.HTML
}

// Page renders the status page from a board snapshot.
func Page(snap *admin.SystemSnapshot, info Info) ([]byte, error) {
	now := snap.Time
	if now.IsZero() {
		now = time.Now()
	}
	name := snap.SystemName
	if name == "" {
		name = "AXiS/3K"
	}
	d := pageData{Name: name}
	if len(info.Logo) > 0 {
		// ANSIToHTML escapes all text and adds only its own spans.
		d.Logo = template.HTML(ANSIToHTML(info.Logo)) //nolint:gosec
	}

	var sc screen
	sc.bar(fmt.Sprintf("%s ── web status ── %s", name, now.Format("Mon Jan 2 15:04 MST")), cWhite, cBlue)
	sc.tabs(info, tabStatus)
	if !info.hasTabs() {
		sc.line()
	}
	sc.line(s("»» ", cDark), s(name, cLCyan), s(" ««", cDark))
	sc.line(s("a bulletin board system ── call in with a terminal program", cDark))
	sc.line()

	var call [][]seg
	if info.Host != "" {
		url := fmt.Sprintf("telnet://%s:%d", info.Host, info.TelnetPort)
		call = append(call, []seg{s("Telnet ", cLBlue), {text: info.Host, fg: cYellow, href: url},
			s(fmt.Sprintf(" port %d", info.TelnetPort), cLGreen)})
	} else {
		call = append(call, []seg{s("Telnet ", cLBlue), s(fmt.Sprintf("this address, port %d", info.TelnetPort), cLGreen)})
	}
	if info.SSHPort != 0 {
		where := fmt.Sprintf("this address, port %d", info.SSHPort)
		if info.Host != "" {
			where = fmt.Sprintf("ssh -p %d %s", info.SSHPort, info.Host)
		}
		call = append(call, []seg{s("SSH ", cLBlue), s(where, cLGreen)})
	}
	call = append(call, []seg{s("SyncTERM, NetRunner or any ANSI terminal works best", cDark)})
	sc.box("How to call", call...)
	sc.line()

	var online [][]seg
	for _, n := range snap.Nodes {
		if n.Invisible || n.Handle == "" || n.Status == admin.StatusLogin {
			continue
		}
		act := n.Activity
		if act == "" {
			act = n.CurrentMenu
		}
		if act == "" {
			act = "Online"
		}
		row := []seg{s(clip(n.Handle, 20), cWhite), s(" ── ", cDark), s(clip(act, 28), cLCyan)}
		if !n.ConnectedAt.IsZero() {
			row = append(row, s(" ── ", cDark), s(duration(now.Sub(n.ConnectedAt)), cYellow))
		}
		online = append(online, row)
	}
	if len(online) == 0 {
		online = [][]seg{{s("Nobody online right now. Be the first.", cGray)}}
	}
	sc.box("Online now", online...)
	sc.line()

	var stats []seg
	add := func(label string, v int) {
		if v < 0 {
			return
		}
		if len(stats) > 0 {
			stats = append(stats, s("   ", cGray))
		}
		stats = append(stats, s(label+" ", cLMagenta), s(fmt.Sprint(v), cWhite))
	}
	add("Total users", snap.Counters.TotalUsers)
	add("Calls today", snap.Counters.CallsToday)
	if len(stats) > 0 {
		sc.box("Board stats", stats)
		sc.line()
	}

	if info.Visitors > 0 {
		row := []seg{s("Visitors ", cLMagenta)}
		for i, ch := range fmt.Sprintf("%06d", info.Visitors) {
			if i > 0 {
				row = append(row, s(" ", cGray))
			}
			row = append(row, seg{text: string(ch), fg: cWhite, bg: cBlue})
		}
		sc.line(row...)
		sc.line()
	}

	sc.line(s("this page refreshes every 30 seconds", cDark))
	sc.bar(fmt.Sprintf("AXiS/3K ── telnet %s ── ANSI", hostOr(info)), cBlue, cCyan)
	d.Screen = template.HTML(sc.b.String()) //nolint:gosec // every piece went through html.EscapeString

	var buf bytes.Buffer
	if err := pageTmpl.Execute(&buf, d); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// WeatherPage renders the weather tab: the board's login weather screen
// (raw ANSI, the picture with the readings over it) between the tabs and
// the bottom bar. A nil screen says the report is not available.
func WeatherPage(name string, screenANS []byte, info Info) ([]byte, error) {
	if name == "" {
		name = "AXiS/3K"
	}
	d := pageData{Name: name}
	var sc screen
	sc.bar(fmt.Sprintf("%s ── %s ── %s", name, strings.ToLower(info.WeatherTab), time.Now().Format("Mon Jan 2 15:04 MST")), cWhite, cBlue)
	sc.tabs(info, tabWeather)
	if len(screenANS) > 0 {
		// ANSIToHTML escapes all text and adds only its own spans.
		sc.b.Write(ANSIToHTML(screenANS))
		sc.b.WriteByte('\n')
	} else {
		sc.line()
		sc.line(s("the weather report is not available right now", cDark))
		sc.line()
	}
	sc.line()
	sc.bar(fmt.Sprintf("AXiS/3K ── telnet %s ── ANSI", hostOr(info)), cBlue, cCyan)
	d.Screen = template.HTML(sc.b.String()) //nolint:gosec // escaped as above
	var buf bytes.Buffer
	if err := pageTmpl.Execute(&buf, d); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func hostOr(info Info) string {
	if info.Host == "" {
		return fmt.Sprintf("port %d", info.TelnetPort)
	}
	return fmt.Sprintf("%s:%d", info.Host, info.TelnetPort)
}

func duration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	m := int(d / time.Minute)
	if m >= 60 {
		return fmt.Sprintf("%dh%dm", m/60, m%60)
	}
	return fmt.Sprintf("%dm", m)
}

// HostFromHeader returns the host name from an HTTP Host header, without
// the port, or "" if it is not a plain host name or IPv4 address.
func HostFromHeader(h string) string {
	host := h
	if hp, _, err := net.SplitHostPort(h); err == nil {
		host = hp
	}
	if host == "" || len(host) > 253 {
		return ""
	}
	for _, c := range host {
		ok := c == '.' || c == '-' || (c >= '0' && c <= '9') || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		if !ok {
			return ""
		}
	}
	return host
}

// StatsPage renders the STATS tab: the board + machine vitals, drawn from an
// ANSI template (statsANS, a CP437 .ANS) whose @TOKEN@ fields the caller has
// already filled from the live snapshot. A nil template shows a notice. All
// text passes through ANSIToHTML, which escapes it, so a token value is safe
// even if it holds markup (for example a caller handle).
func StatsPage(name string, statsANS []byte, info Info) ([]byte, error) {
	if name == "" {
		name = "AXiS/3K"
	}
	d := pageData{Name: name}
	var sc screen
	sc.bar(fmt.Sprintf("%s \u2500\u2500 system vitals \u2500\u2500 %s", name, time.Now().Format("Mon Jan 2 15:04 MST")), cWhite, cBlue)
	sc.tabs(info, tabStats)
	if len(statsANS) > 0 {
		// ANSIToHTML escapes all text and adds only its own spans.
		sc.b.Write(ANSIToHTML(statsANS))
		sc.b.WriteByte('\n')
	} else {
		sc.line()
		sc.line(s("the system vitals are not available right now", cDark))
		sc.line()
	}
	sc.line()
	sc.bar(fmt.Sprintf("AXiS/3K \u2500\u2500 telnet %s \u2500\u2500 ANSI", hostOr(info)), cBlue, cCyan)
	d.Screen = template.HTML(sc.b.String()) //nolint:gosec // escaped by ANSIToHTML / write
	var buf bytes.Buffer
	if err := pageTmpl.Execute(&buf, d); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
