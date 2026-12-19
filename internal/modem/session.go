package modem

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/snoop"
	"github.com/gliderlabs/ssh"
)

// Addr names a modem line as a caller's address. String has no colon, so
// the node list shows it whole: "modem/ttyUSB0 LORA SF10 3906bps".
type Addr struct {
	Line string
	Info ConnectInfo
}

// Network returns "modem".
func (a *Addr) Network() string { return "modem" }
func (a *Addr) String() string  { return a.Key() + " " + a.Info.Summary() }

// Key is the stable name of the line ("modem/ttyUSB0"): connection limits
// and login lockouts use it, so a line is one address whatever the link.
func (a *Addr) Key() string { return "modem/" + a.Line }

var sessionCounter atomic.Int32

// sessionContext is the ssh.Context for a modem caller.
type sessionContext struct {
	context.Context
	cancel    context.CancelFunc
	sessionID string
	remote    net.Addr
	mu        sync.Mutex
	values    map[interface{}]interface{}
}

func (c *sessionContext) Value(key interface{}) interface{} {
	c.mu.Lock()
	v, ok := c.values[key]
	c.mu.Unlock()
	if ok {
		return v
	}
	return c.Context.Value(key)
}
func (c *sessionContext) Lock()                         { c.mu.Lock() }
func (c *sessionContext) Unlock()                       { c.mu.Unlock() }
func (c *sessionContext) User() string                  { return "" } // manual login, like telnet
func (c *sessionContext) SessionID() string             { return c.sessionID }
func (c *sessionContext) ClientVersion() string         { return "modem" }
func (c *sessionContext) ServerVersion() string         { return "axis3k-modem" }
func (c *sessionContext) RemoteAddr() net.Addr          { return c.remote }
func (c *sessionContext) LocalAddr() net.Addr           { return c.remote }
func (c *sessionContext) Permissions() *ssh.Permissions { return nil }
func (c *sessionContext) SetValue(key, value interface{}) {
	c.mu.Lock()
	c.values[key] = value
	c.mu.Unlock()
}

// SessionAdapter makes a modem call an ssh.Session, the way
// telnetserver.TelnetSessionAdapter does for telnet, so the BBS runs it
// like any other caller.
type SessionAdapter struct {
	call  *Call
	addr  *Addr
	ctx   *sessionContext
	winCh chan ssh.Window
	out   io.Writer // the call, or a colour stripper in front of it

	transferActive atomic.Bool
	tap            atomic.Pointer[snoop.Tap]
	tapPending     []byte

	intrMu    sync.Mutex
	interrupt <-chan struct{} // closing it makes Read return io.EOF
	changed   chan struct{}   // closed and replaced on each SetReadInterrupt
}

// NewSessionAdapter wraps a connected call on the named line.
func NewSessionAdapter(lineName string, call *Call) *SessionAdapter {
	ctx, cancel := context.WithCancel(context.Background())
	addr := &Addr{Line: lineName, Info: call.Info}
	a := &SessionAdapter{
		call: call,
		addr: addr,
		ctx: &sessionContext{
			Context:   ctx,
			cancel:    cancel,
			sessionID: fmt.Sprintf("modem-%d-%d", time.Now().UnixNano(), sessionCounter.Add(1)),
			remote:    addr,
			values:    make(map[interface{}]interface{}),
		},
		winCh:   make(chan ssh.Window, 1),
		out:     call,
		changed: make(chan struct{}),
	}
	if call.Plain {
		a.out = NewSGRStripper(call)
	}
	a.winCh <- ssh.Window{Width: 80, Height: 24}
	go func() {
		<-call.Done()
		cancel()
	}()
	return a
}

// Read returns caller bytes. Sysop keys from the snoop tap come first; a
// Read blocked on the modem is woken when the sysop types.
func (a *SessionAdapter) Read(p []byte) (int, error) {
	if len(a.tapPending) > 0 {
		n := copy(p, a.tapPending)
		a.tapPending = a.tapPending[n:]
		return n, nil
	}
	for {
		a.intrMu.Lock()
		intr, changed := a.interrupt, a.changed
		a.intrMu.Unlock()
		t := a.tap.Load()
		var ready <-chan struct{}
		if t != nil {
			select {
			case b := <-t.Input():
				n := copy(p, b)
				a.tapPending = b[n:]
				return n, nil
			default:
			}
			ready = t.InputReady()
		}
		n, err := a.call.readWake(p, ready, changed, intr)
		if errors.Is(err, errWoken) {
			continue
		}
		return n, err
	}
}

// Write sends to the caller (colour stripped for slow callers) and copies
// it to the snoop tap.
func (a *SessionAdapter) Write(p []byte) (int, error) {
	n, err := a.out.Write(p)
	if t := a.tap.Load(); t != nil && n > 0 {
		if a.IsTransferActive() {
			t.TransferStarted()
		} else {
			t.Output(p[:n])
		}
	}
	return n, err
}

// RawWrite is the binary path for file transfers: never filtered.
func (a *SessionAdapter) RawWrite(p []byte) (int, error) { return a.call.Write(p) }

// Close ends the session and hangs up the modem.
func (a *SessionAdapter) Close() error {
	a.ctx.cancel()
	return a.call.Close()
}

// SetTap attaches the node's snoop tap.
func (a *SessionAdapter) SetTap(t *snoop.Tap) { a.tap.Store(t) }

// Tap returns the attached snoop tap, if any.
func (a *SessionAdapter) Tap() *snoop.Tap { return a.tap.Load() }

// SetReadInterrupt makes a blocked Read return io.EOF when ch closes.
// A Read already blocked picks up the new channel at once, like telnet.
func (a *SessionAdapter) SetReadInterrupt(ch <-chan struct{}) {
	a.intrMu.Lock()
	a.interrupt = ch
	close(a.changed)
	a.changed = make(chan struct{})
	a.intrMu.Unlock()
}

// SetTransferActive marks a binary transfer in progress.
func (a *SessionAdapter) SetTransferActive(active bool) {
	a.transferActive.Store(active)
	if t := a.tap.Load(); t != nil {
		t.SetTransfer(active)
	}
}

// IsTransferActive reports whether a binary transfer is in progress.
func (a *SessionAdapter) IsTransferActive() bool { return a.transferActive.Load() }

// Info is what the modem said when the call connected.
func (a *SessionAdapter) Info() ConnectInfo { return a.call.Info }

// CloseWrite does nothing: a modem call has no half-close.
func (a *SessionAdapter) CloseWrite() error { return nil }

// SendRequest always fails: a modem call has no SSH requests.
func (a *SessionAdapter) SendRequest(string, bool, []byte) (bool, error) {
	return false, errors.New("SendRequest not supported on a modem")
}

// Stderr returns the session itself; a modem has one data stream.
func (a *SessionAdapter) Stderr() io.ReadWriter { return a }

// User returns an empty string: the caller logs in on the BBS.
func (a *SessionAdapter) User() string { return "" }

// RemoteAddr returns the line's address.
func (a *SessionAdapter) RemoteAddr() net.Addr { return a.addr }

// LocalAddr returns the line's address.
func (a *SessionAdapter) LocalAddr() net.Addr { return a.addr }

// Environ returns no variables.
func (a *SessionAdapter) Environ() []string { return []string{} }

// Command returns no command.
func (a *SessionAdapter) Command() []string { return []string{} }

// RawCommand returns an empty string.
func (a *SessionAdapter) RawCommand() string { return "" }

// Subsystem returns an empty string.
func (a *SessionAdapter) Subsystem() string { return "" }

// PublicKey returns nil: a modem caller has no SSH key.
func (a *SessionAdapter) PublicKey() ssh.PublicKey { return nil }

// Context returns the session context.
func (a *SessionAdapter) Context() ssh.Context { return a.ctx }

// SessionID returns the ID of this call.
func (a *SessionAdapter) SessionID() string { return a.ctx.sessionID }

// Permissions returns empty permissions.
func (a *SessionAdapter) Permissions() ssh.Permissions { return ssh.Permissions{} }

// Exit closes the session.
func (a *SessionAdapter) Exit(int) error { return a.Close() }

// Signals does nothing: a modem call has no SSH signals.
func (a *SessionAdapter) Signals(chan<- ssh.Signal) {}

// Break does nothing.
func (a *SessionAdapter) Break(chan<- bool) {}

// Pty reports a default 80x24 ANSI terminal.
func (a *SessionAdapter) Pty() (ssh.Pty, <-chan ssh.Window, bool) {
	return ssh.Pty{Term: "ansi", Window: ssh.Window{Width: 80, Height: 24}}, a.winCh, true
}

var _ ssh.Session = (*SessionAdapter)(nil)
