package modem

import (
	"context"
	"time"
)

// A BBS hang-up must not cut off the goodbye screen. The modem may still
// hold a lot of what the BBS wrote (the OS serial buffer, the modem's own
// buffers) when the session ends, and the LFD3K-SM throws away its unsent
// queue on ATH. Nothing reports how much is left, so the line estimates
// when the link will have sent every byte and waits for that before +++.

// DrainPort is a Port that can wait until the OS has handed every written
// byte to the modem (go.bug.st/serial ports can).
type DrainPort interface {
	Port
	Drain() error
}

// bytesPerSec is a deliberately low estimate of how fast the link carries
// the BBS's bytes to the caller: waiting a little long only delays the
// NO CARRIER, waiting too little cuts the screen.
func bytesPerSec(info ConnectInfo) float64 {
	bps := info.Bps
	if info.Kind == "lora" {
		if bps == 0 {
			bps = 1172 // the slowest LFD3K-SM tier
		}
		// 8 bits a byte, and about half the air rate is left after half
		// duplex turnarounds, ARQ acks and frame headers.
		return float64(bps) / 16
	}
	if bps == 0 {
		bps = 300 // a bare CONNECT
	}
	return float64(bps) / 10 // start, 8 data and stop bits
}

// noteSentLocked records n bytes handed to the port during a call. wmu is
// held.
func (l *Line) noteSentLocked(n int, info ConnectInfo) {
	if n <= 0 {
		return
	}
	now := time.Now()
	if l.airDone.Before(now) {
		l.airDone = now
	}
	l.airDone = l.airDone.Add(time.Duration(float64(n) / bytesPerSec(info) * float64(time.Second)))
}

// drainAir runs before a BBS hang-up: it flushes the OS serial buffer, then
// waits (at most DrainMax) until the link has likely sent everything. It
// reports whether the caller hung up while it waited.
func (l *Line) drainAir(ctx context.Context) (bool, error) {
	start := time.Now()
	if dp, ok := l.port.(DrainPort); ok {
		done := make(chan struct{})
		go func() { _ = dp.Drain(); close(done) }()
		select {
		case <-done:
		case <-time.After(l.cfg.DrainMax):
		case <-ctx.Done():
			return false, ctx.Err()
		}
	}
	l.wmu.Lock()
	until := l.airDone
	l.wmu.Unlock()
	wait := time.Until(until)
	if left := l.cfg.DrainMax - time.Since(start); wait > left {
		wait = left
	}
	if wait <= 0 {
		return false, nil
	}
	l.log.Debug("modem waiting for the link to send the last screen", "wait", wait.Round(time.Millisecond))
	i, err := l.waitFramed(ctx, wait, noCarrier)
	return i == 0, err
}
