package telnetserver

import (
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

// lateHTTPSession runs handleConnection for one client that sends send once
// its session has started (long after the telnet port stopped waiting for a
// web request), then returns what the session read before its first read
// error.
func lateHTTPSession(t *testing.T, send string) string {
	t.Helper()
	got := make(chan string, 1)
	started := make(chan struct{})
	s := &Server{config: Config{
		HTTPFiles: []HTTPFile{{Path: "/x", File: "/nonexistent"}},
		SessionHandler: func(a *TelnetSessionAdapter) {
			close(started)
			var b []byte
			buf := make([]byte, 64)
			for {
				n, err := a.Read(buf)
				b = append(b, buf[:n]...)
				if err != nil {
					break
				}
			}
			got <- string(b)
		},
	}}
	server, client := net.Pipe()
	go s.handleConnection(server)
	go func() { _, _ = io.Copy(io.Discard, client) }() // what the board sends
	defer func() { _ = client.Close() }()
	select {
	case <-started:
	case <-time.After(15 * time.Second):
		t.Fatal("session never started")
	}
	go func() {
		_, _ = client.Write([]byte(send))
		time.Sleep(200 * time.Millisecond)
		_ = client.Close() // the caller hangs up
	}()
	select {
	case s := <-got:
		return s
	case <-time.After(15 * time.Second):
		t.Fatal("session still reading")
		return ""
	}
}

// A browser's spare connection, opened with a page and used for the next
// request long after the telnet port stopped waiting for one, is hung up
// on: its request is not played to the board as keystrokes (seen live with
// the board's own page, which reloads every 30 seconds).
func TestLateWebRequestHangsUp(t *testing.T) {
	req := "GET /weather HTTP/1.1\r\nHost: board:2322\r\nUser-Agent: Mozilla/5.0\r\n\r\n"
	if got := lateHTTPSession(t, req); got != "" {
		t.Errorf("session read %q, want a hang-up with nothing read", got)
	}
}

// A caller typing is not taken for a web request.
func TestLateKeystrokesStillReachTheSession(t *testing.T) {
	if got := lateHTTPSession(t, "GET LOST\r"); got != "GET LOST\r" {
		t.Errorf("session read %q, want the keys", got)
	}
}

// A browser's spare connection that is used a few seconds after it opened
// (Chrome opens several with a page and retries on them) gets the page: the
// port waits long enough for it before starting telnet.
func TestWebRequestAFewSecondsLateIsServed(t *testing.T) {
	addr, _ := httpTestServer(t)
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	time.Sleep(2 * time.Second)
	_, _ = c.Write([]byte("GET /radnet/latest.jsonl HTTP/1.1\r\nHost: x\r\n\r\n"))
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	b, _ := io.ReadAll(c)
	if !strings.HasPrefix(string(b), "HTTP/1.1 200 OK\r\n") {
		t.Errorf("late GET = %q", b)
	}
}
