// Package webstatus renders the small public web page the board serves
// when a browser hits the telnet port: who is online and how to call in.
// It never shows caller addresses, invisible callers, or connections that
// have not logged in yet.
package webstatus

import (
	"bytes"
	"fmt"
	"html/template"
	"net"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/admin"
)

// Info says how callers reach the board.
type Info struct {
	Host       string // host name for the call-in links; empty if unknown
	TelnetPort int
	SSHPort    int // 0 when SSH is off
	// Logo is a raw .ANS logo to draw at the top; nil for none.
	Logo []byte
}

type caller struct {
	Handle   string
	Activity string
	On       string
}

type pageData struct {
	Name       string
	Logo       template.HTML
	Host       string
	TelnetPort int
	SSHPort    int
	Callers    []caller
	TotalUsers int
	CallsToday int
	Updated    string
}

var pageTmpl = template.Must(template.New("page").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta http-equiv="refresh" content="30">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Name}}</title>
<style>
body{background:#000;color:#aaa;font-family:"Courier New",Consolas,monospace;margin:0;padding:2em 1em}
main{max-width:46em;margin:0 auto}
h1{color:#5ff;font-size:2.2em;margin:0 0 .2em;letter-spacing:.08em}
h2{color:#f5f;font-size:1.1em;border-bottom:1px solid #555;padding-bottom:.2em;margin-top:2em}
a{color:#ff5}
code{color:#5f5}
table{border-collapse:collapse;width:100%}
th{color:#55f;text-align:left;padding:.3em .6em .3em 0}
td{padding:.3em .6em .3em 0;color:#fff}
td.act{color:#5ff}
.dim{color:#555}
pre.logo{font-family:Consolas,"Lucida Console","DejaVu Sans Mono",monospace;line-height:1;font-size:min(1.15vw,13px);margin:0 0 1em;overflow-x:auto;overflow-y:hidden;color:#aaa}
h1.sub{font-size:1.4em}
</style>
</head>
<body>
<main>
{{if .Logo}}<pre class="logo" aria-label="{{.Name}}">{{.Logo}}</pre>
<h1 class="sub">{{.Name}}</h1>{{else}}<h1>{{.Name}}</h1>{{end}}
<p class="dim">A bulletin board system. Call in with a terminal program.</p>

<h2>How to call</h2>
<p>Telnet: {{if .Host}}<a href="telnet://{{.Host}}:{{.TelnetPort}}">{{.Host}}</a> port <code>{{.TelnetPort}}</code>{{else}}this address, port <code>{{.TelnetPort}}</code>{{end}}</p>
{{if .SSHPort}}<p>SSH: {{if .Host}}<code>ssh -p {{.SSHPort}} {{.Host}}</code>{{else}}this address, port <code>{{.SSHPort}}</code>{{end}}</p>{{end}}
<p class="dim">SyncTERM, NetRunner or any ANSI terminal works best.</p>

<h2>Online now</h2>
{{if .Callers}}<table>
<tr><th>Caller</th><th>Doing</th><th>On for</th></tr>
{{range .Callers}}<tr><td>{{.Handle}}</td><td class="act">{{.Activity}}</td><td>{{.On}}</td></tr>
{{end}}</table>{{else}}<p>Nobody online right now. Be the first.</p>{{end}}

<h2>Board stats</h2>
<table>
{{if ge .TotalUsers 0}}<tr><th>Total users</th><td>{{.TotalUsers}}</td></tr>{{end}}
{{if ge .CallsToday 0}}<tr><th>Calls today</th><td>{{.CallsToday}}</td></tr>{{end}}
</table>
<p class="dim">Updated {{.Updated}}. This page refreshes every 30 seconds.</p>
</main>
</body>
</html>
`))

// Page renders the status page from a board snapshot.
func Page(s *admin.SystemSnapshot, info Info) ([]byte, error) {
	now := s.Time
	if now.IsZero() {
		now = time.Now()
	}
	d := pageData{
		Name:       s.SystemName,
		Host:       info.Host,
		TelnetPort: info.TelnetPort,
		SSHPort:    info.SSHPort,
		TotalUsers: s.Counters.TotalUsers,
		CallsToday: s.Counters.CallsToday,
		Updated:    now.Format("Jan 2 15:04 MST"),
	}
	if len(info.Logo) > 0 {
		// ANSIToHTML escapes all text and adds only its own spans.
		d.Logo = template.HTML(ANSIToHTML(info.Logo)) //nolint:gosec
	}
	if d.Name == "" {
		d.Name = "AXiS/3K"
	}
	for _, n := range s.Nodes {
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
		on := ""
		if !n.ConnectedAt.IsZero() {
			on = duration(now.Sub(n.ConnectedAt))
		}
		d.Callers = append(d.Callers, caller{Handle: n.Handle, Activity: act, On: on})
	}
	var buf bytes.Buffer
	if err := pageTmpl.Execute(&buf, d); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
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
