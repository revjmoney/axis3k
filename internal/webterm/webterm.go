// Package webterm holds the browser side of the board's web terminal: the
// xterm.js terminal (MIT, see assets/XTERM-LICENSE.txt) and the small
// telnet client script that drives it. The board serves them from the
// telnet port next to the /login page; the terminal's WebSocket is handled
// by internal/telnetserver.
package webterm

import _ "embed"

var (
	//go:embed assets/xterm.js
	xtermJS []byte
	//go:embed assets/xterm.css
	xtermCSS []byte
	//go:embed assets/webterm.js
	clientJS []byte
	//go:embed assets/XTERM-LICENSE.txt
	xtermLicense []byte
)

// Asset is one file the login page loads.
type Asset struct {
	Path        string
	ContentType string
	Data        []byte
}

// Assets returns the files the /login page loads, by URL path.
func Assets() []Asset {
	return []Asset{
		{Path: "/xterm.js", ContentType: "text/javascript; charset=utf-8", Data: xtermJS},
		{Path: "/xterm.css", ContentType: "text/css; charset=utf-8", Data: xtermCSS},
		{Path: "/webterm.js", ContentType: "text/javascript; charset=utf-8", Data: clientJS},
		{Path: "/xterm-license.txt", ContentType: "text/plain; charset=utf-8", Data: xtermLicense},
	}
}
