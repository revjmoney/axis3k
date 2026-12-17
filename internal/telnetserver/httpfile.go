package telnetserver

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"
)

// HTTPFile is a file a web client can download from the telnet port, so a
// board can publish something (the RadNet export) at the address it already
// has, with no other port. Only GET and HEAD of these exact paths are
// answered; anything else a web client asks for is 404.
type HTTPFile struct {
	Path        string // URL path, e.g. /radnet/axis-latest.jsonl
	File        string // file on disk, read fresh for each request
	ContentType string
	// Render, when set, builds the reply for each request instead of
	// reading File (a live page such as the board's status page).
	Render func(r *http.Request) ([]byte, error)
}

const (
	// httpSniffWait is how long a new connection that sends nothing is
	// watched for a web request before telnet negotiation starts. A client
	// that sends telnet codes or keys goes on at once; only a silent one
	// waits. It is long because Chrome opens spare connections with a page
	// and uses them seconds later (1 to 5 s seen); one that got the telnet
	// greeting first could not be used for the page or the web terminal.
	httpSniffWait   = 6 * time.Second
	httpRequestWait = 10 * time.Second
	httpHeaderMax   = 16 << 10
	httpFileMax     = 16 << 20
)

var httpMethods = []string{"GET ", "HEAD "}

// sniffHTTP reads what the client sends in its first httpSniffWait, as long
// as it could still be the start of a GET or HEAD request. It reports whether
// it is one and returns every byte it read, which the caller must replay.
func sniffHTTP(conn net.Conn) (bool, []byte) {
	_ = conn.SetReadDeadline(time.Now().Add(httpSniffWait)) // best-effort sniff deadline
	defer func() { _ = conn.SetReadDeadline(time.Time{}) }()
	var got []byte
	buf := make([]byte, 8)
	for {
		match, full := false, false
		for _, m := range httpMethods {
			n := min(len(got), len(m))
			if string(got[:n]) == m[:n] {
				match = true
				full = full || len(got) >= len(m)
			}
		}
		if !match || full {
			return full, got
		}
		n, err := conn.Read(buf)
		got = append(got, buf[:n]...)
		if err != nil {
			return false, got
		}
	}
}

// lateHTTPConn hangs up on a connection whose first bytes are a web request
// that came after sniffHTTP stopped waiting. A browser opens a spare
// connection with a page and sends its next request on it much later (the
// board's own page reloads every 30 seconds); by then it is a telnet
// session, and the request used to reach the board as a burst of keys.
// Telnet commands and typing pass through untouched.
type lateHTTPConn struct {
	net.Conn
	checked bool
	hungUp  bool
}

func (c *lateHTTPConn) Read(p []byte) (int, error) {
	if c.hungUp {
		return 0, io.EOF
	}
	n, err := c.Conn.Read(p)
	if !c.checked && n > 0 {
		c.checked = true
		if isLateHTTPRequest(p[:n]) {
			c.hungUp = true
			slog.Info("telnet port: web request on an idle connection, hanging up", "remote", c.RemoteAddr().String())
			return 0, io.EOF
		}
	}
	return n, err
}

// isLateHTTPRequest reports whether b starts with a GET or HEAD request
// line, which no one types as their first keys.
func isLateHTTPRequest(b []byte) bool {
	for _, m := range httpMethods {
		if bytes.HasPrefix(b, []byte(m+"/")) {
			return true
		}
	}
	return false
}

// prefixConn is a connection whose first reads return bytes already taken
// from it.
type prefixConn struct {
	net.Conn
	pre []byte
}

func (c *prefixConn) Read(p []byte) (int, error) {
	if len(c.pre) > 0 {
		n := copy(p, c.pre)
		c.pre = c.pre[n:]
		return n, nil
	}
	return c.Conn.Read(p)
}

// serveHTTP answers one web request on conn from files, then returns. When
// webTerminal is on and the request opens a WebSocket at WebTerminalPath
// from the board's own page, it returns the socket instead, for the caller
// to run as a telnet connection; otherwise it returns nil.
func serveHTTP(conn net.Conn, files []HTTPFile, webTerminal bool) net.Conn {
	remote := conn.RemoteAddr().String()
	_ = conn.SetDeadline(time.Now().Add(httpRequestWait)) // best-effort request deadline
	br := bufio.NewReader(io.LimitReader(conn, httpHeaderMax))
	req, err := http.ReadRequest(br)
	if err != nil {
		slog.Info("telnet port: bad web request", "remote", remote, "error", err)
		return nil
	}
	req.RemoteAddr = remote // http.ReadRequest leaves it empty; the page's visitor counter needs it
	if webTerminal && req.URL.Path == WebTerminalPath && isWebSocketUpgrade(req) {
		if !sameOrigin(req) {
			slog.Warn("telnet port: web terminal refused, foreign page", "remote", remote, "origin", req.Header.Get("Origin"))
			_, _ = conn.Write([]byte("HTTP/1.1 403 Forbidden\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")) // best-effort reply
			return nil
		}
		_ = conn.SetDeadline(time.Time{}) // the session sets its own
		ws, err := upgradeWebSocket(conn, br, req)
		if err != nil {
			slog.Info("telnet port: web terminal handshake failed", "remote", remote, "error", err)
			return nil
		}
		slog.Info("telnet port: web terminal connection", "remote", remote)
		return ws
	}
	status, body, ctype := http.StatusNotFound, []byte("not found\n"), "text/plain; charset=utf-8"
	for _, f := range files {
		if req.URL.Path != f.Path {
			continue
		}
		var data []byte
		if f.Render != nil {
			data, err = f.Render(req)
		} else {
			data, err = readFileMax(f.File, httpFileMax)
		}
		if err == nil {
			status, body, ctype = http.StatusOK, data, f.ContentType
		} else {
			slog.Warn("telnet port: web page failed", "path", f.Path, "error", err)
		}
		break
	}
	slog.Info("telnet port: web download", "remote", remote, "method", req.Method, "path", req.URL.Path, "status", status, "bytes", len(body))
	head := fmt.Sprintf("HTTP/1.1 %d %s\r\nContent-Type: %s\r\nContent-Length: %d\r\nCache-Control: no-cache\r\nConnection: close\r\n\r\n",
		status, http.StatusText(status), ctype, len(body))
	if req.Method == http.MethodHead {
		body = nil
	}
	_, _ = conn.Write(append([]byte(head), body...)) // best-effort reply
	return nil
}

func readFileMax(path string, max int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > max {
		return nil, fmt.Errorf("%s is too large", path)
	}
	return data, nil
}
