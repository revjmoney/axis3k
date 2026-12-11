package telnetserver

import (
	"bufio"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestWSAcceptKeyRFCExample(t *testing.T) {
	// RFC 6455 section 1.3.
	if got := wsAcceptKey("dGhlIHNhbXBsZSBub25jZQ=="); got != "s3pPLMBiTxaQ9kYGzzhZRbK+xOo=" {
		t.Fatalf("accept key %q", got)
	}
}

// wsPair runs serveHTTP with the web terminal on for one connection and
// returns the client side plus a channel with what serveHTTP returned.
func wsPair(t *testing.T, request string) (net.Conn, *bufio.Reader, chan net.Conn) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	got := make(chan net.Conn, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			got <- nil
			return
		}
		isHTTP, pre := sniffHTTP(c)
		if !isHTTP {
			got <- nil
			return
		}
		got <- serveHTTP(&prefixConn{Conn: c, pre: pre}, nil, true)
	}()
	c, err := net.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.Write([]byte(request)); err != nil {
		t.Fatal(err)
	}
	return c, bufio.NewReader(c), got
}

func upgradeReq(origin string) string {
	r := "GET /ws HTTP/1.1\r\nHost: bbs.example:2322\r\nConnection: Upgrade\r\nUpgrade: websocket\r\n" +
		"Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Version: 13\r\n"
	if origin != "" {
		r += "Origin: " + origin + "\r\n"
	}
	return r + "\r\n"
}

// clientFrame builds a masked client frame.
func clientFrame(op byte, payload []byte, masked bool) []byte {
	f := []byte{0x80 | op}
	mbit := byte(0)
	if masked {
		mbit = 0x80
	}
	switch n := len(payload); {
	case n < 126:
		f = append(f, mbit|byte(n))
	case n <= 0xFFFF:
		f = append(f, mbit|126, byte(n>>8), byte(n))
	default:
		f = append(f, mbit|127)
		f = binary.BigEndian.AppendUint64(f, uint64(n))
	}
	if !masked {
		return append(f, payload...)
	}
	key := [4]byte{0x37, 0xfa, 0x21, 0x3d}
	f = append(f, key[:]...)
	for i, b := range payload {
		f = append(f, b^key[i&3])
	}
	return f
}

func readServerFrame(t *testing.T, br *bufio.Reader) (byte, []byte) {
	t.Helper()
	h := make([]byte, 2)
	if _, err := io.ReadFull(br, h); err != nil {
		t.Fatal(err)
	}
	if h[1]&0x80 != 0 {
		t.Fatal("server frame is masked")
	}
	n := int(h[1] & 0x7F)
	if n == 126 {
		ext := make([]byte, 2)
		_, _ = io.ReadFull(br, ext)
		n = int(binary.BigEndian.Uint16(ext))
	}
	p := make([]byte, n)
	if _, err := io.ReadFull(br, p); err != nil {
		t.Fatal(err)
	}
	return h[0] & 0x0F, p
}

func TestWebTerminalCarriesBytesBothWays(t *testing.T) {
	c, br, got := wsPair(t, upgradeReq("http://bbs.example:2322"))
	resp, err := http.ReadResponse(br, nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusSwitchingProtocols || resp.Header.Get("Sec-WebSocket-Accept") != "s3pPLMBiTxaQ9kYGzzhZRbK+xOo=" {
		t.Fatalf("handshake: %d %v", resp.StatusCode, resp.Header)
	}
	ws := <-got
	if ws == nil {
		t.Fatal("serveHTTP did not return the socket")
	}
	defer func() { _ = ws.Close() }()

	// Board to browser: one binary frame.
	if _, err := ws.Write([]byte{IAC, WILL, OptEcho, 'h', 'i'}); err != nil {
		t.Fatal(err)
	}
	if op, p := readServerFrame(t, br); op != wsBin || string(p) != string([]byte{IAC, WILL, OptEcho, 'h', 'i'}) {
		t.Fatalf("frame op %d payload %q", op, p)
	}

	// Browser to board: a ping in between data frames is answered and
	// skipped; data comes through unmasked, split frames joined.
	_, _ = c.Write(clientFrame(wsBin, []byte("ab"), true))
	_, _ = c.Write(clientFrame(wsPing, []byte("p"), true))
	_, _ = c.Write(clientFrame(wsText, []byte("c\r"), true))
	buf := make([]byte, 16)
	var data []byte
	for len(data) < 4 {
		_ = ws.SetReadDeadline(time.Now().Add(2 * time.Second))
		n, err := ws.Read(buf)
		if err != nil {
			t.Fatalf("read: %v (have %q)", err, data)
		}
		data = append(data, buf[:n]...)
	}
	if string(data) != "abc\r" {
		t.Fatalf("data %q", data)
	}
	if op, p := readServerFrame(t, br); op != wsPong || string(p) != "p" {
		t.Fatalf("pong op %d payload %q", op, p)
	}

	// A close frame ends the stream.
	_, _ = c.Write(clientFrame(wsClose, nil, true))
	if _, err := ws.Read(buf); err != io.EOF {
		t.Fatalf("after close: %v", err)
	}
}

func TestWebTerminalRefusesForeignPage(t *testing.T) {
	_, br, got := wsPair(t, upgradeReq("https://evil.example"))
	resp, err := http.ReadResponse(br, nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status %d", resp.StatusCode)
	}
	if ws := <-got; ws != nil {
		t.Fatal("foreign page got a socket")
	}
}

func TestWebTerminalOffServesNoSocket(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	got := make(chan net.Conn, 1)
	go func() {
		c, _ := l.Accept()
		_, pre := sniffHTTP(c)
		got <- serveHTTP(&prefixConn{Conn: c, pre: pre}, nil, false)
		_ = c.Close()
	}()
	c, _ := net.Dial("tcp", l.Addr().String())
	defer func() { _ = c.Close() }()
	_, _ = c.Write([]byte(upgradeReq("")))
	resp, err := http.ReadResponse(bufio.NewReader(c), nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status %d", resp.StatusCode)
	}
	if ws := <-got; ws != nil {
		t.Fatal("socket with the web terminal off")
	}
}

func TestWebTerminalDropsBadFrames(t *testing.T) {
	for name, frame := range map[string][]byte{
		"unmasked":  clientFrame(wsBin, []byte("x"), false),
		"too large": clientFrame(wsBin, make([]byte, wsFrameMax+1), true),
		"bad op":    clientFrame(0x3, []byte("x"), true),
	} {
		t.Run(name, func(t *testing.T) {
			c, br, got := wsPair(t, upgradeReq(""))
			if _, err := http.ReadResponse(br, nil); err != nil {
				t.Fatal(err)
			}
			ws := <-got
			if ws == nil {
				t.Fatal("no socket")
			}
			defer func() { _ = ws.Close() }()
			go func() { _, _ = c.Write(frame) }()
			_ = ws.SetReadDeadline(time.Now().Add(2 * time.Second))
			n, err := ws.Read(make([]byte, 8))
			if err == nil || n != 0 || strings.Contains(err.Error(), "timeout") {
				t.Fatalf("read n=%d err=%v, want a protocol error", n, err)
			}
		})
	}
}
