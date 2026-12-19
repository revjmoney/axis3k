package modem

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// LineConfig says how one modem is driven. Zero values take the defaults.
type LineConfig struct {
	Name          string        // "ttyUSB0" (shown as modem/ttyUSB0)
	Init          []string      // default {"ATZ", "ATE0"}
	Answer        string        // "auto" (the modem answers, ATS0=1) or "ring" (we send ATA)
	Rings         int           // rings before ATA in "ring" mode, default 1
	PlainBelowBps int           // callers slower than this get plain text, default 7031
	Guard         time.Duration // escape guard time, default 1s
	StrandRetry   time.Duration // how often a stranded line retries +++, default 60s
	ReopenDelay   time.Duration // wait before reopening a failed port, default 10s
	ATTries       int           // AT tries before giving up on the port, default 10
	ATTimeout     time.Duration // wait for OK after each command, default 1s
	DrainMax      time.Duration // longest wait for the last screen to go out before a BBS hang-up, default 45s
	Logger        *slog.Logger  // default slog.Default()
}

func (c *LineConfig) fill() {
	if c.Init == nil {
		c.Init = []string{"ATZ", "ATE0"}
	}
	if c.Answer == "" {
		c.Answer = "auto"
	}
	if c.Rings <= 0 {
		c.Rings = 1
	}
	if c.PlainBelowBps == 0 {
		c.PlainBelowBps = 7031
	}
	if c.Guard <= 0 {
		c.Guard = time.Second
	}
	if c.StrandRetry <= 0 {
		c.StrandRetry = 60 * time.Second
	}
	if c.ReopenDelay <= 0 {
		c.ReopenDelay = 10 * time.Second
	}
	if c.ATTries <= 0 {
		c.ATTries = 10
	}
	if c.ATTimeout <= 0 {
		c.ATTimeout = time.Second
	}
	if c.DrainMax <= 0 {
		c.DrainMax = 45 * time.Second
	}
	if c.Logger == nil {
		c.Logger = slog.Default()
	}
}

// State is where a Line is.
type State int32

// Line states, as State.String names them.
const (
	StateOpening State = iota
	StateInit
	StateIdle
	StateConnected
	StateHangingUp
	StateStranded
)

func (s State) String() string {
	switch s {
	case StateOpening:
		return "opening"
	case StateInit:
		return "init"
	case StateIdle:
		return "idle"
	case StateConnected:
		return "connected"
	case StateHangingUp:
		return "hanging up"
	case StateStranded:
		return "stranded"
	}
	return fmt.Sprintf("state(%d)", int32(s))
}

var (
	errPortGone = errors.New("modem port closed or failed")
	errTimeout  = errors.New("modem did not answer")
	errNoAT     = errors.New("modem never answered AT with OK")
	errHungUp   = errors.New("modem call has ended")
)

// noCarrier is the framed result a modem sends when the far end drops.
var noCarrier = []byte("\r\nNO CARRIER\r\n")

// Line drives one modem: reset, init, answer, carry the call, hang up.
// One goroutine (Run) owns the modem; the session only reads and writes
// caller data through the Call.
type Line struct {
	cfg   LineConfig
	open  Opener
	log   *slog.Logger
	state atomic.Int32

	wmu     sync.Mutex // serialises writes to the port
	port    Port
	airDone time.Time // when the link will likely have sent the call's output (wmu)

	rx    chan []byte
	buf   []byte   // partial command-mode line
	lines []string // command-mode result lines not yet consumed
	rest  []byte   // caller bytes that came in the same read as CONNECT
}

// NewLine makes a Line. Nothing is opened until Run.
func NewLine(cfg LineConfig, open Opener) *Line {
	cfg.fill()
	l := &Line{cfg: cfg, open: open, log: cfg.Logger.With("modem", "modem/"+cfg.Name)}
	return l
}

// State is the line's current state.
func (l *Line) State() State { return State(l.state.Load()) }

func (l *Line) setState(s State) { l.state.Store(int32(s)) }

// Name is the line's name, as given in the config.
func (l *Line) Name() string { return l.cfg.Name }

// Run drives the modem until ctx is done. Each connected call is handed to
// onCall in its own goroutine; when onCall returns, the call is hung up.
// A port that fails to open, fails to answer AT, or vanishes is reopened
// after ReopenDelay. On ctx done any caller is hung up (one quick try) and
// the port is closed.
func (l *Line) Run(ctx context.Context, onCall func(*Call)) {
	for ctx.Err() == nil {
		l.setState(StateOpening)
		p, err := l.open()
		if err != nil {
			l.log.Warn("modem port open failed", "error", err)
			_ = sleepCtx(ctx, l.cfg.ReopenDelay)
			continue
		}
		err = l.serve(ctx, p, onCall)
		_ = p.Close() // best effort: the port may already be gone
		if ctx.Err() != nil {
			l.log.Info("modem line stopped")
			return
		}
		l.log.Warn("modem line restarting", "error", err)
		_ = sleepCtx(ctx, l.cfg.ReopenDelay)
	}
}

func (l *Line) serve(ctx context.Context, p Port, onCall func(*Call)) error {
	l.wmu.Lock()
	l.port = p
	l.wmu.Unlock()
	l.rx = make(chan []byte, 64)
	l.buf, l.lines, l.rest = nil, nil, nil
	stop := make(chan struct{})
	defer close(stop)
	go readLoop(p, l.rx, stop)

	l.setState(StateInit)
	if err := l.reset(ctx); err != nil {
		return err
	}
	if err := l.initModem(ctx); err != nil {
		return err
	}
	l.log.Info("modem line ready", "answer", l.cfg.Answer)
	for {
		l.setState(StateIdle)
		info, err := l.waitConnect(ctx)
		if err != nil {
			return err
		}
		l.wmu.Lock()
		l.airDone = time.Time{} // before the session can write
		l.wmu.Unlock()
		call := newCall(l, info)
		l.log.Info("modem connect", "link", info.Summary(), "plain", call.Plain, "raw", info.Raw)
		go func() {
			onCall(call)
			_ = call.Close()
		}()
		if err := l.runCall(ctx, call); err != nil {
			return err
		}
	}
}

// readLoop copies port bytes to out until the port fails or stop closes.
func readLoop(p Port, out chan<- []byte, stop <-chan struct{}) {
	defer close(out)
	buf := make([]byte, 1024)
	for {
		n, err := p.Read(buf)
		if n > 0 {
			b := make([]byte, n)
			copy(b, buf[:n])
			select {
			case out <- b:
			case <-stop:
				return
			}
		}
		if err != nil {
			return
		}
	}
}

func (l *Line) write(s string) error {
	return l.writeBytes([]byte(s))
}

func (l *Line) writeBytes(b []byte) error {
	l.wmu.Lock()
	defer l.wmu.Unlock()
	_, err := l.port.Write(b)
	return err
}

// --- command mode ---

func (l *Line) feedCmd(b []byte) {
	for i, c := range b {
		if c == '\r' || c == '\n' {
			s := strings.TrimSpace(string(l.buf))
			l.buf = l.buf[:0]
			if s == "" {
				continue
			}
			l.lines = append(l.lines, s)
			if _, ok := ParseConnect(s); ok {
				// Data mode starts here: what follows is the caller's,
				// less the LF that ends the CONNECT line.
				r := b[i+1:]
				if c == '\r' && len(r) > 0 && r[0] == '\n' {
					r = r[1:]
				}
				l.rest = append([]byte(nil), r...)
				return
			}
			continue
		}
		if len(l.buf) < 256 {
			l.buf = append(l.buf, c)
		}
	}
}

func (l *Line) clearCmd() {
	l.buf, l.lines = l.buf[:0], nil
	for {
		select {
		case b, ok := <-l.rx:
			if !ok {
				return
			}
			_ = b
		default:
			return
		}
	}
}

// nextLine returns the next command-mode result line.
func (l *Line) nextLine(ctx context.Context, d time.Duration) (string, error) {
	t := time.NewTimer(d)
	defer t.Stop()
	for {
		if len(l.lines) > 0 {
			s := l.lines[0]
			l.lines = l.lines[1:]
			return s, nil
		}
		select {
		case b, ok := <-l.rx:
			if !ok {
				return "", errPortGone
			}
			l.feedCmd(b)
		case <-t.C:
			return "", errTimeout
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
}

// waitResult waits up to d for one of wants, ignoring other lines (echo,
// boot noise). It returns "" on timeout.
func (l *Line) waitResult(ctx context.Context, d time.Duration, wants ...string) (string, error) {
	deadline := time.Now().Add(d)
	for {
		left := time.Until(deadline)
		if left <= 0 {
			return "", nil
		}
		s, err := l.nextLine(ctx, left)
		if errors.Is(err, errTimeout) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		for _, w := range wants {
			if s == w {
				return s, nil
			}
		}
	}
}

// reset drops any call left over from a crash or restart: guard, +++,
// guard, ATH. Whatever the modem answers is ignored.
func (l *Line) reset(ctx context.Context) error {
	if err := sleepCtx(ctx, l.cfg.Guard); err != nil {
		return err
	}
	if err := l.write("+++"); err != nil {
		return err
	}
	if err := sleepCtx(ctx, l.cfg.Guard); err != nil {
		return err
	}
	if err := l.write("\rATH\r"); err != nil {
		return err
	}
	if _, err := l.waitResult(ctx, 2*l.cfg.ATTimeout, "OK", "NO CARRIER"); err != nil {
		return err
	}
	l.clearCmd()
	return nil
}

// initModem waits for the modem to answer AT (a Heltec resets when its port
// opens and prints a boot banner first), then sends the init strings.
func (l *Line) initModem(ctx context.Context) error {
	ok := false
	for i := 0; i < l.cfg.ATTries && !ok; i++ {
		if err := l.write("AT\r"); err != nil {
			return err
		}
		got, err := l.waitResult(ctx, l.cfg.ATTimeout, "OK")
		if err != nil {
			return err
		}
		ok = got == "OK"
	}
	if !ok {
		return errNoAT
	}
	for _, cmd := range l.cfg.Init {
		if err := l.write(cmd + "\r"); err != nil {
			return err
		}
		got, err := l.waitResult(ctx, 2*l.cfg.ATTimeout, "OK", "ERROR")
		if err != nil {
			return err
		}
		if got != "OK" {
			l.log.Warn("modem init command not accepted", "cmd", cmd, "result", got)
		}
	}
	return nil
}

// waitConnect waits in command mode for a call: RING (sending ATA in ring
// mode) then CONNECT.
func (l *Line) waitConnect(ctx context.Context) (ConnectInfo, error) {
	rings := 0
	for {
		s, err := l.nextLine(ctx, 8*time.Second)
		if errors.Is(err, errTimeout) {
			rings = 0
			continue
		}
		if err != nil {
			return ConnectInfo{}, err
		}
		if info, ok := ParseConnect(s); ok {
			return info, nil
		}
		switch s {
		case "RING":
			rings++
			l.log.Info("modem ring", "count", rings)
			if l.cfg.Answer == "ring" && rings == l.cfg.Rings {
				if err := l.write("ATA\r"); err != nil {
					return ConnectInfo{}, err
				}
			}
		case "NO CARRIER", "NO ANSWER", "BUSY", "NO DIALTONE", "ERROR":
			rings = 0
		}
	}
}

// --- connected ---

// runCall carries one call until it ends. It returns nil when the line is
// idle again, or an error when the port is gone or ctx is done.
func (l *Line) runCall(ctx context.Context, call *Call) error {
	l.setState(StateConnected)
	defer call.finish()
	l.buf, l.lines = l.buf[:0], nil
	if len(l.rest) > 0 {
		call.deliver(l.rest)
		l.rest = nil
	}

	var tail []byte
	var dcd <-chan time.Time
	cp, hasDCD := l.port.(CarrierPort)
	if hasDCD {
		t := time.NewTicker(250 * time.Millisecond)
		defer t.Stop()
		dcd = t.C
	}
	for {
		select {
		case b, ok := <-l.rx:
			if !ok {
				call.end(errPortGone)
				return errPortGone
			}
			at, found := noCarrierAt(&tail, b)
			if found {
				// Bytes before the result are the caller's; the result is not.
				if at > 0 {
					call.deliver(b[:at])
				}
			} else {
				call.deliver(b)
			}
			if found {
				l.log.Info("modem hangup", "by", "caller", "link", call.Info.Summary())
				return l.settle(ctx, call)
			}
		case <-dcd:
			if up, err := cp.Carrier(); err == nil && !up {
				l.log.Info("modem hangup", "by", "carrier lost (DCD)")
				return l.settle(ctx, call)
			}
		case <-call.hangupReq:
			return l.hangup(ctx, call, false)
		case <-ctx.Done():
			_ = l.hangup(context.Background(), call, true)
			return ctx.Err()
		}
	}
}

// noCarrierAt keeps the last bytes seen and reports whether a framed
// NO CARRIER has arrived, and where in b it starts (0 or less when it
// started in an earlier chunk). Earlier chunks were already delivered:
// holding back a lone CR LF until more bytes came would delay a caller's
// Enter key.
func noCarrierAt(tail *[]byte, b []byte) (int, bool) {
	prev := len(*tail)
	joined := append(append([]byte(nil), *tail...), b...)
	i := bytes.Index(joined, noCarrier)
	keep := len(noCarrier) - 1
	if len(joined) > keep {
		joined = joined[len(joined)-keep:]
	}
	*tail = joined
	if i < 0 {
		return 0, false
	}
	return i - prev, true
}

func hasNoCarrier(tail *[]byte, b []byte) bool {
	_, found := noCarrierAt(tail, b)
	return found
}

// hangup ends a call from our side: guard, +++, guard, wait for OK, then
// ATH. Up to 3 tries with the guard doubled each time; with no OK the line
// is stranded. On shutdown it makes one quick try and never strands.
func (l *Line) hangup(ctx context.Context, call *Call, shutdown bool) error {
	l.setState(StateHangingUp)
	call.end(nil)
	if !shutdown {
		gone, err := l.drainAir(ctx)
		if err != nil {
			return err
		}
		if gone {
			l.log.Info("modem hangup", "by", "caller", "link", call.Info.Summary())
			return l.settle(ctx, call)
		}
	}
	tries, guard := 3, l.cfg.Guard
	if shutdown {
		tries = 1
		if guard > 1500*time.Millisecond {
			guard = 1500 * time.Millisecond
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
	}
	for i := 0; i < tries; i++ {
		res, err := l.escape(ctx, guard<<i)
		if err != nil {
			return err
		}
		if res == "" {
			continue
		}
		done, err := l.hangUpAndConfirm(ctx, res)
		if err != nil {
			return err
		}
		if done {
			l.log.Info("modem hangup", "by", "bbs", "link", call.Info.Summary())
			return nil
		}
	}
	if shutdown {
		l.log.Warn("modem did not hang up before shutdown")
		return nil
	}
	return l.strand(ctx, call)
}

// escape sends +++ between guard times and waits for the modem's answer.
// It returns "OK", "NO CARRIER", or "" when the modem said nothing.
func (l *Line) escape(ctx context.Context, guard time.Duration) (string, error) {
	if err := sleepCtx(ctx, guard); err != nil {
		return "", err
	}
	l.clearCmd() // what the caller sent before the +++ is not an answer
	if err := l.write("+++"); err != nil {
		return "", err
	}
	i, err := l.waitFramed(ctx, guard+l.cfg.ATTimeout, framedOK, noCarrier)
	switch i {
	case 0:
		return "OK", err
	case 1:
		return "NO CARRIER", err
	}
	return "", err
}

// framedOK is the modem's OK result with verbose codes (V1). Only framed
// results count, so a caller typing "OK" on a line does not pass.
var framedOK = []byte("\r\nOK\r\n")

// hangUpAndConfirm runs once +++ was answered: ATH (unless the modem said
// NO CARRIER), then a check that the modem answers AT in command mode. If a
// caller faked the OK, our ATH and AT reach them as data and no real OK
// comes back, so the line is not marked idle.
func (l *Line) hangUpAndConfirm(ctx context.Context, res string) (bool, error) {
	if res == "OK" {
		if err := l.write("ATH\r"); err != nil {
			return false, err
		}
		if _, err := l.waitFramed(ctx, 3*l.cfg.ATTimeout, framedOK, noCarrier); err != nil {
			return false, err
		}
	}
	return l.confirmCommandMode(ctx)
}

// confirmCommandMode sends AT and wants a framed OK back (two tries).
func (l *Line) confirmCommandMode(ctx context.Context) (bool, error) {
	for i := 0; i < 2; i++ {
		l.clearCmd()
		if err := l.write("AT\r"); err != nil {
			return false, err
		}
		got, err := l.waitFramed(ctx, l.cfg.ATTimeout, framedOK)
		if err != nil {
			return false, err
		}
		if got == 0 {
			l.clearCmd()
			return true, nil
		}
	}
	return false, nil
}

// settle runs after the far end dropped (NO CARRIER or DCD). If the modem
// is not really back in command mode (a caller typed NO CARRIER), it hangs
// the call up properly instead of going idle with it still up.
func (l *Line) settle(ctx context.Context, call *Call) error {
	call.end(nil)
	ok, err := l.confirmCommandMode(ctx)
	if err != nil {
		return err
	}
	if ok {
		return nil
	}
	l.log.Warn("modem still in a call after NO CARRIER; hanging up")
	return l.hangup(ctx, call, false)
}

// waitFramed reads raw modem bytes for up to d and returns the index of the
// first pattern seen, or -1 on timeout.
func (l *Line) waitFramed(ctx context.Context, d time.Duration, pats ...[]byte) (int, error) {
	t := time.NewTimer(d)
	defer t.Stop()
	var seen []byte
	for {
		select {
		case b, ok := <-l.rx:
			if !ok {
				return -1, errPortGone
			}
			seen = append(seen, b...)
			for i, p := range pats {
				if bytes.Contains(seen, p) {
					return i, nil
				}
			}
			if len(seen) > 4096 {
				seen = seen[len(seen)-64:]
			}
		case <-t.C:
			return -1, nil
		case <-ctx.Done():
			return -1, ctx.Err()
		}
	}
}

// strand holds a line whose modem would not leave data mode. Caller bytes
// are dropped, +++ is retried every StrandRetry, and a framed NO CARRIER
// frees the line.
func (l *Line) strand(ctx context.Context, call *Call) error {
	l.setState(StateStranded)
	call.finish() // Close returns now; the line stays busy
	l.log.Warn("modem stranded: no OK to +++, line busy until the modem drops the call")
	t := time.NewTicker(l.cfg.StrandRetry)
	defer t.Stop()
	var tail []byte
	for {
		select {
		case b, ok := <-l.rx:
			if !ok {
				return errPortGone
			}
			if hasNoCarrier(&tail, b) {
				ok, err := l.confirmCommandMode(ctx)
				if err != nil {
					return err
				}
				if ok {
					l.log.Info("modem unstranded", "by", "NO CARRIER")
					return nil
				}
				tail = tail[:0]
			}
		case <-t.C:
			res, err := l.escape(ctx, l.cfg.Guard)
			if err != nil {
				return err
			}
			if res != "" {
				ok, err := l.hangUpAndConfirm(ctx, res)
				if err != nil {
					return err
				}
				if ok {
					l.log.Info("modem unstranded", "by", res)
					return nil
				}
			}
			tail = tail[:0]
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
