package modem

import (
	"errors"
	"io"
	"sync"
	"sync/atomic"
)

// errWoken is returned by readWake when its wake channel fires first.
var errWoken = errors.New("modem read woken")

// Call is one connected modem caller. Read and Write carry the caller's
// bytes; Close hangs up. Read must not be called from two goroutines.
type Call struct {
	Info  ConnectInfo
	Plain bool // slower than PlainBelowBps: send plain text, no colour

	line *Line
	data chan []byte

	pending []byte

	done     chan struct{} // closed when the call has ended
	doneOnce sync.Once
	endErr   error

	hangupReq chan struct{}
	hreqOnce  sync.Once

	finished   chan struct{} // closed when the line is done with this call
	finishOnce sync.Once

	dropped atomic.Int64
}

// plainFor decides colour by link speed. A phone modem's bare CONNECT
// means 300 bps under Hayes result codes (or a modem set to ATX0 that
// never says its speed), so it gets plain text too.
func plainFor(info ConnectInfo, below int) bool {
	if info.Bps == 0 {
		return info.Kind == "phone" && below > 300
	}
	return info.Bps < below
}

func newCall(l *Line, info ConnectInfo) *Call {
	return &Call{
		Info:      info,
		Plain:     plainFor(info, l.cfg.PlainBelowBps),
		line:      l,
		data:      make(chan []byte, 256),
		done:      make(chan struct{}),
		hangupReq: make(chan struct{}),
		finished:  make(chan struct{}),
	}
}

// deliver queues caller bytes for Read. A session that stops reading for a
// long time loses keystrokes rather than stalling the modem.
func (c *Call) deliver(b []byte) {
	select {
	case c.data <- b:
	default:
		if c.dropped.Add(int64(len(b))) == int64(len(b)) {
			c.line.log.Warn("modem caller input dropped: session not reading")
		}
	}
}

func (c *Call) end(err error) {
	c.doneOnce.Do(func() {
		c.endErr = err
		close(c.done)
	})
}

func (c *Call) finish() {
	c.end(nil)
	c.finishOnce.Do(func() { close(c.finished) })
}

// Done is closed when the call has ended (carrier lost, hung up, port gone).
func (c *Call) Done() <-chan struct{} { return c.done }

// Read returns caller bytes, or io.EOF once the call has ended.
func (c *Call) Read(p []byte) (int, error) {
	return c.readWake(p, nil, nil, nil)
}

// readWake is Read that also returns errWoken when wake fires (the snoop
// tap uses it to hand the sysop's keys to a blocked Read) and io.EOF when
// interrupt fires (doors stop their input goroutine with it). changed also
// returns errWoken: the session swapped its interrupt channel.
func (c *Call) readWake(p []byte, wake, changed, interrupt <-chan struct{}) (int, error) {
	if len(c.pending) > 0 {
		n := copy(p, c.pending)
		c.pending = c.pending[n:]
		return n, nil
	}
	var b []byte
	select {
	case b = <-c.data:
	case <-c.done:
		select {
		case b = <-c.data:
		default:
			if c.endErr != nil {
				return 0, c.endErr
			}
			return 0, io.EOF
		}
	case <-wake:
		return 0, errWoken
	case <-changed:
		return 0, errWoken
	case <-interrupt:
		return 0, io.EOF
	}
	n := copy(p, b)
	c.pending = b[n:]
	return n, nil
}

// Write sends bytes to the caller.
func (c *Call) Write(p []byte) (int, error) {
	select {
	case <-c.done:
		return 0, errHungUp
	default:
	}
	c.line.wmu.Lock()
	defer c.line.wmu.Unlock()
	select {
	case <-c.done:
		return 0, errHungUp
	default:
	}
	n, err := c.line.port.Write(p)
	c.line.noteSentLocked(n, c.Info)
	return n, err
}

// Close hangs up (if the call is still up) and waits until the line has
// finished with it: idle again, stranded, or its port gone.
func (c *Call) Close() error {
	c.hreqOnce.Do(func() { close(c.hangupReq) })
	<-c.finished
	return nil
}
