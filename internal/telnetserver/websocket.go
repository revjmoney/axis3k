package telnetserver

import (
	"bufio"
	"crypto/sha1" //nolint:gosec // RFC 6455 fixes SHA-1 for the handshake accept key
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
)

// WebTerminalPath is where the board's web terminal page opens its
// WebSocket. The socket carries the same bytes a telnet client would send
// and receive (telnet codes included), so a web caller goes through exactly
// the same telnet negotiation, session, login and limits as any other
// caller. Nothing else is reachable through it.
const WebTerminalPath = "/ws"

// wsFrameMax is the largest frame payload a web caller may send. A caller
// types keys; anything bigger is not a terminal and the connection is
// dropped rather than buffered.
const wsFrameMax = 64 << 10

const wsGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

// WebSocket opcodes (RFC 6455 section 5.2).
const (
	wsCont  = 0x0
	wsText  = 0x1
	wsBin   = 0x2
	wsClose = 0x8
	wsPing  = 0x9
	wsPong  = 0xA
)

var errWSProtocol = errors.New("websocket protocol error")

// isWebSocketUpgrade reports whether req asks to open a WebSocket.
func isWebSocketUpgrade(req *http.Request) bool {
	return req.Method == http.MethodGet &&
		headerHasToken(req.Header, "Connection", "upgrade") &&
		headerHasToken(req.Header, "Upgrade", "websocket") &&
		req.Header.Get("Sec-WebSocket-Key") != "" &&
		req.Header.Get("Sec-WebSocket-Version") == "13"
}

func headerHasToken(h http.Header, name, token string) bool {
	for _, v := range h.Values(name) {
		for _, t := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(t), token) {
				return true
			}
		}
	}
	return false
}

// sameOrigin reports whether a browser's Origin header names the host the
// request was sent to, so only the board's own page can open the terminal
// (another site's page can't make its visitors call in). A request with no
// Origin is not from a browser page and is allowed: it gets nothing a raw
// telnet connection wouldn't.
func sameOrigin(req *http.Request) bool {
	o := req.Header.Get("Origin")
	if o == "" {
		return true
	}
	u, err := url.Parse(o)
	if err != nil || u.Host == "" {
		return false
	}
	return strings.EqualFold(u.Host, req.Host)
}

func wsAcceptKey(key string) string {
	h := sha1.New() //nolint:gosec // see import
	h.Write([]byte(key + wsGUID))
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}

// upgradeWebSocket answers req's handshake on conn and returns the socket
// as a byte stream. br is the reader req was parsed from; bytes it already
// buffered past the request are the socket's first bytes.
func upgradeWebSocket(conn net.Conn, br *bufio.Reader, req *http.Request) (net.Conn, error) {
	resp := "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n" +
		"Sec-WebSocket-Accept: " + wsAcceptKey(req.Header.Get("Sec-WebSocket-Key")) + "\r\n\r\n"
	if _, err := conn.Write([]byte(resp)); err != nil {
		return nil, err
	}
	var pre []byte
	if n := br.Buffered(); n > 0 {
		pre, _ = br.Peek(n) // Peek of Buffered() bytes cannot fail
		pre = append([]byte(nil), pre...)
	}
	return &wsConn{Conn: conn, r: bufio.NewReader(&prefixConn{Conn: conn, pre: pre})}, nil
}

// wsConn is a server side WebSocket as a net.Conn: Read returns the payload
// of the client's data frames, Write sends one binary frame. Deadlines are
// the underlying connection's. Frame state is kept between reads, so a read
// deadline hit in the middle of a frame loses nothing.
type wsConn struct {
	net.Conn
	r       *bufio.Reader
	writeMu sync.Mutex

	hdr     []byte  // header bytes of the frame being read
	left    uint64  // payload bytes still to read in the current data frame
	mask    [4]byte // its masking key
	maskPos int
	closed  bool // the client sent a close frame
}

// Read returns data frame payload. Control frames are handled here.
func (c *wsConn) Read(p []byte) (int, error) {
	for {
		if c.closed {
			return 0, io.EOF
		}
		if c.left > 0 {
			if uint64(len(p)) > c.left {
				p = p[:c.left]
			}
			n, err := c.r.Read(p)
			for i := 0; i < n; i++ {
				p[i] ^= c.mask[c.maskPos&3]
				c.maskPos++
			}
			c.left -= uint64(n)
			if n > 0 {
				return n, nil
			}
			return 0, err
		}
		op, payloadLen, err := c.readHeader()
		if err != nil {
			return 0, err
		}
		switch op {
		case wsText, wsBin, wsCont:
			c.left = payloadLen
			c.maskPos = 0
		case wsClose, wsPing, wsPong:
			// Control payloads are at most 125 bytes (checked in readHeader).
			body := make([]byte, payloadLen)
			if _, err := io.ReadFull(c.r, body); err != nil {
				return 0, err
			}
			for i := range body {
				body[i] ^= c.mask[i&3]
			}
			switch op {
			case wsPing:
				if err := c.writeFrame(wsPong, body); err != nil {
					return 0, err
				}
			case wsClose:
				c.closed = true
				_ = c.writeFrame(wsClose, nil) // best-effort close reply
				return 0, io.EOF
			}
		default:
			return 0, errWSProtocol
		}
	}
}

// readHeader reads one frame header, keeping partial bytes across calls.
// Client frames must be masked; data frames are limited to wsFrameMax.
func (c *wsConn) readHeader() (op byte, payloadLen uint64, err error) {
	need := 2
	for {
		if len(c.hdr) >= 2 {
			if c.hdr[1]&0x80 == 0 {
				c.hdr = c.hdr[:0]
				return 0, 0, errWSProtocol // client frames must be masked
			}
			need = 2 + 4 // mask key
			switch c.hdr[1] & 0x7F {
			case 126:
				need += 2
			case 127:
				need += 8
			}
		}
		if len(c.hdr) >= need {
			break
		}
		b, rerr := c.r.ReadByte()
		if rerr != nil {
			return 0, 0, rerr
		}
		c.hdr = append(c.hdr, b)
	}
	h := c.hdr
	c.hdr = c.hdr[:0]
	if h[0]&0x70 != 0 || h[1]&0x80 == 0 {
		return 0, 0, errWSProtocol // reserved bits set, or an unmasked client frame
	}
	op = h[0] & 0x0F
	pos := 2
	switch l := h[1] & 0x7F; l {
	case 126:
		payloadLen = uint64(binary.BigEndian.Uint16(h[2:4]))
		pos = 4
	case 127:
		payloadLen = binary.BigEndian.Uint64(h[2:10])
		pos = 10
	default:
		payloadLen = uint64(l)
	}
	copy(c.mask[:], h[pos:pos+4])
	if op >= wsClose {
		if payloadLen > 125 || h[0]&0x80 == 0 {
			return 0, 0, errWSProtocol
		}
	} else if payloadLen > wsFrameMax {
		return 0, 0, fmt.Errorf("websocket frame of %d bytes is too large", payloadLen)
	}
	return op, payloadLen, nil
}

// Write sends p as one binary frame.
func (c *wsConn) Write(p []byte) (int, error) {
	if err := c.writeFrame(wsBin, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (c *wsConn) writeFrame(op byte, p []byte) error {
	hdr := make([]byte, 0, 10)
	hdr = append(hdr, 0x80|op)
	switch n := len(p); {
	case n < 126:
		hdr = append(hdr, byte(n))
	case n <= 0xFFFF:
		hdr = append(hdr, 126, byte(n>>8), byte(n))
	default:
		hdr = append(hdr, 127)
		hdr = binary.BigEndian.AppendUint64(hdr, uint64(n))
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	_, err := c.Conn.Write(append(hdr, p...))
	return err
}
