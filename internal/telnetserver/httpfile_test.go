package telnetserver

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// httpTestServer starts a server publishing one file and returns its address
// and a channel that gets each telnet session's first bytes.
func httpTestServer(t *testing.T) (string, chan string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "latest.jsonl")
	if err := os.WriteFile(file, []byte("{\"format\":\"radnet-bridge\"}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	sessions := make(chan string, 4)
	s := &Server{config: Config{HTTPFiles: []HTTPFile{{Path: "/radnet/latest.jsonl", File: file, ContentType: "application/x-ndjson"}}}}
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer func() { _ = c.Close() }()
				isHTTP, pre := sniffHTTP(c)
				if isHTTP {
					serveHTTP(&prefixConn{Conn: c, pre: pre}, s.config.HTTPFiles, false)
					return
				}
				pc := &prefixConn{Conn: c, pre: pre}
				_ = pc.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
				b, _ := io.ReadAll(pc)
				sessions <- string(b)
			}(c)
		}
	}()
	t.Cleanup(func() { _ = l.Close() })
	return l.Addr().String(), sessions
}

func httpGet(t *testing.T, addr, req string) string {
	t.Helper()
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	_, _ = c.Write([]byte(req))
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	b, _ := io.ReadAll(bufio.NewReader(c))
	return string(b)
}

func TestTelnetPortServesFile(t *testing.T) {
	addr, _ := httpTestServer(t)
	got := httpGet(t, addr, "GET /radnet/latest.jsonl HTTP/1.1\r\nHost: x\r\n\r\n")
	if !strings.HasPrefix(got, "HTTP/1.1 200 OK\r\n") || !strings.HasSuffix(got, "\r\n\r\n{\"format\":\"radnet-bridge\"}\n") {
		t.Errorf("GET = %q", got)
	}
	got = httpGet(t, addr, "HEAD /radnet/latest.jsonl HTTP/1.1\r\nHost: x\r\n\r\n")
	if !strings.HasPrefix(got, "HTTP/1.1 200 OK\r\n") || !strings.HasSuffix(got, "\r\n\r\n") {
		t.Errorf("HEAD = %q", got)
	}
	for _, p := range []string{"/", "/radnet/", "/radnet/latest.jsonl/../../etc/passwd", "/configs/config.json"} {
		if got := httpGet(t, addr, "GET "+p+" HTTP/1.1\r\nHost: x\r\n\r\n"); !strings.HasPrefix(got, "HTTP/1.1 404 ") {
			t.Errorf("GET %s = %q", p, got)
		}
	}
}

func TestTelnetPortKeepsTelnetBytes(t *testing.T) {
	addr, sessions := httpTestServer(t)
	for _, first := range []string{"\xff\xfb\x1f\xff\xfd\x01", "Gx telnet", "hello"} {
		c, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = c.Write([]byte(first))
		if got := <-sessions; got != first {
			t.Errorf("telnet session got %q, want %q", got, first)
		}
		_ = c.Close()
	}
	// A client that says nothing waits only the sniff, then gets telnet.
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	time.Sleep(httpSniffWait + 100*time.Millisecond)
	_, _ = c.Write([]byte("late!"))
	if got := <-sessions; got != "late!" || time.Since(start) > httpSniffWait+2*time.Second {
		t.Errorf("quiet client got %q", got)
	}
	_ = c.Close()
}

func TestTelnetPortServesRenderedPage(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	page := HTTPFile{Path: "/", ContentType: "text/html; charset=utf-8",
		Render: func(r *http.Request) ([]byte, error) {
			// the page's visitor counter needs the caller's address
			if !strings.HasPrefix(r.RemoteAddr, "127.0.0.1:") {
				return []byte("<p>no caller address: " + r.RemoteAddr + "</p>"), nil
			}
			return []byte("<p>hi " + r.Host + "</p>"), nil
		}}
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer func() { _ = c.Close() }()
		if isHTTP, pre := sniffHTTP(c); isHTTP {
			serveHTTP(&prefixConn{Conn: c, pre: pre}, []HTTPFile{page}, false)
		}
	}()
	got := httpGet(t, l.Addr().String(), "GET / HTTP/1.1\r\nHost: board.example:2322\r\n\r\n")
	if !strings.HasPrefix(got, "HTTP/1.1 200 OK\r\n") || !strings.Contains(got, "Content-Type: text/html") || !strings.HasSuffix(got, "<p>hi board.example:2322</p>") {
		t.Errorf("rendered page = %q", got)
	}
}
