package webstatus

import (
	"bytes"
	"fmt"
	"html/template"
	"time"
)

// loginTmpl is the LOG IN tab: the web terminal. Its scripts are served by
// the board itself (/xterm.js, /webterm.js) and the policy below lets the
// page load nothing else and connect only back to the board.
var loginTmpl = template.Must(template.New("login").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; connect-src 'self'; img-src 'self' data:; base-uri 'none'; form-action 'none'">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Name}} ── log in</title>
<link rel="stylesheet" href="/xterm.css">
<style>
html,body{background:#000;margin:0}
body{display:flex;flex-direction:column;align-items:center;padding:1.5em 0}
pre{font-family:"Perfect DOS VGA 437","Lucida Console",Consolas,"DejaVu Sans Mono",monospace;
font-size:min(2.1vw,16px);line-height:1.05;color:#aaa;margin:0;white-space:pre}
a{text-decoration:none}a:hover{text-decoration:underline}
#term{margin:.6em 0;padding:4px;border:1px solid #0000aa;background:#000}
.foot{font-family:"Lucida Console",Consolas,monospace;color:#555;font-size:13px;margin-top:.4em}
#status{color:#55ffff}
#again{font:inherit;color:#ffff55;background:#0000aa;border:0;padding:2px 10px;margin-left:1em;cursor:pointer}
</style>
</head>
<body>
<pre aria-label="{{.Name}}">{{.Screen}}</pre>
<div id="term"></div>
<div class="foot"><span id="status">loading...</span><button id="again" type="button" hidden>call again</button></div>
<div class="foot">or call with telnet: {{.Call}} &nbsp;·&nbsp; <a href="/xterm-license.txt" style="color:#555">xterm.js license</a></div>
<script src="/xterm.js"></script>
<script src="/webterm.js"></script>
</body>
</html>
`))

// LoginPage renders the LOG IN tab: the tab row above the web terminal.
func LoginPage(name string, info Info) ([]byte, error) {
	if name == "" {
		name = "AXiS/3K"
	}
	var sc screen
	sc.bar(fmt.Sprintf("%s ── log in ── %s", name, time.Now().Format("Mon Jan 2 15:04 MST")), cWhite, cBlue)
	sc.tabs(info, tabLogin)
	var buf bytes.Buffer
	err := loginTmpl.Execute(&buf, struct {
		Name   string
		Screen template.HTML
		Call   string
	}{
		Name:   name,
		Screen: template.HTML(sc.b.String()), //nolint:gosec // every piece went through html.EscapeString
		Call:   hostOr(info),
	})
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
