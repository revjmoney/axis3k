package modem

import (
	"context"
	"io"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeModem plays a Hayes modem in memory.
type fakeModem struct {
	mu           sync.Mutex
	out          chan []byte
	pending      []byte
	closed       chan struct{}
	closeOnce    sync.Once
	dataMode     bool
	cmd          []byte
	writes       []string // every host write, in order
	dataRecv     []byte   // host bytes received in data mode
	ignoreAT     int      // first N "AT" get no answer
	answerEscape bool     // answer +++ in data mode with OK
	connectLine  string   // sent after ATA
	callerSpoof  string   // with answerEscape off: what a hostile caller sends back to +++
}

func newFakeModem() *fakeModem {
	return &fakeModem{out: make(chan []byte, 256), closed: make(chan struct{}), answerEscape: true, connectLine: "CONNECT 2400"}
}

func (f *fakeModem) Read(p []byte) (int, error) {
	if len(f.pending) == 0 {
		select {
		case b := <-f.out:
			f.pending = b
		case <-f.closed:
			return 0, io.EOF
		}
	}
	n := copy(p, f.pending)
	f.pending = f.pending[n:]
	return n, nil
}

func (f *fakeModem) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	select {
	case <-f.closed:
		return 0, io.ErrClosedPipe
	default:
	}
	f.writes = append(f.writes, string(p))
	if f.dataMode {
		if string(p) == "+++" {
			if f.answerEscape {
				f.dataMode = false
				f.emitLocked("\r\nOK\r\n")
			} else if f.callerSpoof != "" {
				f.emitLocked(f.callerSpoof)
			}
			return len(p), nil
		}
		f.dataRecv = append(f.dataRecv, p...)
		return len(p), nil
	}
	for _, c := range p {
		if c != '\r' {
			f.cmd = append(f.cmd, c)
			continue
		}
		line := string(f.cmd)
		f.cmd = f.cmd[:0]
		switch {
		case line == "AT":
			if f.ignoreAT > 0 {
				f.ignoreAT--
			} else {
				f.emitLocked("\r\nOK\r\n")
			}
		case line == "ATA":
			f.emitLocked("\r\n" + f.connectLine + "\r\n")
			f.dataMode = true
		case strings.HasPrefix(line, "AT"):
			f.emitLocked("\r\nOK\r\n")
		}
	}
	return len(p), nil
}

func (f *fakeModem) Close() error {
	f.closeOnce.Do(func() { close(f.closed) })
	return nil
}

func (f *fakeModem) emitLocked(s string) { f.out <- []byte(s) }
func (f *fakeModem) emit(s string)       { f.mu.Lock(); f.emitLocked(s); f.mu.Unlock() }
func (f *fakeModem) ring()               { f.emit("\r\nRING\r\n") }
func (f *fakeModem) connect(line string) {
	f.mu.Lock()
	f.dataMode = true
	f.emitLocked("\r\n" + line + "\r\n")
	f.mu.Unlock()
}
func (f *fakeModem) dropCarrier() {
	f.mu.Lock()
	f.dataMode = false
	f.emitLocked("\r\nNO CARRIER\r\n")
	f.mu.Unlock()
}
func (f *fakeModem) allWrites() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return strings.Join(f.writes, "|")
}
func (f *fakeModem) received() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return string(f.dataRecv)
}

func testConfig() LineConfig {
	return LineConfig{
		Name: "ttyTEST", Guard: 20 * time.Millisecond, StrandRetry: 150 * time.Millisecond,
		ReopenDelay: 50 * time.Millisecond, ATTimeout: 60 * time.Millisecond,
	}
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// One fake per open; opens counts them.
type fakeOpener struct {
	mu    sync.Mutex
	fakes []*fakeModem
	setup func(*fakeModem)
}

func (o *fakeOpener) open() (Port, error) {
	f := newFakeModem()
	if o.setup != nil {
		o.setup(f)
	}
	o.mu.Lock()
	o.fakes = append(o.fakes, f)
	o.mu.Unlock()
	return f, nil
}

func (o *fakeOpener) last() *fakeModem {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.fakes[len(o.fakes)-1]
}

func (o *fakeOpener) count() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return len(o.fakes)
}

// Reset, init past boot noise, ring answer, data both ways, caller text
// ignored, carrier loss back to idle.
func TestLineAnswersRingAndCarriesCall(t *testing.T) {
	o := &fakeOpener{setup: func(f *fakeModem) {
		f.ignoreAT = 2
		f.out <- []byte("ESP-ROM:esp32s3\r\nboot...\r\n")
	}}
	cfg := testConfig()
	cfg.Answer, cfg.Rings = "ring", 2
	l := NewLine(cfg, o.open)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := make(chan *Call, 1)
	go l.Run(ctx, func(c *Call) { calls <- c; <-c.Done() })

	waitFor(t, "idle", func() bool { return l.State() == StateIdle })
	f := o.last()
	w := f.allWrites()
	if !strings.HasPrefix(w, "+++|\rATH\r|AT\r|AT\r|AT\r|ATZ\r|ATE0\r") {
		t.Fatalf("reset/init order wrong: %q", w)
	}
	f.ring()
	time.Sleep(50 * time.Millisecond)
	if strings.Contains(f.allWrites(), "ATA") {
		t.Fatal("ATA sent after one ring, want two")
	}
	f.ring()
	c := <-calls
	if c.Info.Bps != 2400 || !c.Plain {
		t.Fatalf("call info %+v plain=%v", c.Info, c.Plain)
	}
	const callerText = "hi\xff\x00RING\r\nCONNECT 9600\r\n+++ATH\r\n"
	f.emit(callerText)
	got := make([]byte, 0, 64)
	buf := make([]byte, 64)
	for len(got) < len(callerText) {
		n, err := c.Read(buf)
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		got = append(got, buf[:n]...)
	}
	if string(got) != callerText || l.State() != StateConnected {
		t.Fatalf("caller data %q state %v", got, l.State())
	}
	if _, err := c.Write([]byte("Welcome\xff")); err != nil || f.received() != "Welcome\xff" {
		t.Fatalf("write err %v received %q", err, f.received())
	}
	f.dropCarrier()
	<-c.Done()
	if _, err := c.Read(buf); err != io.EOF {
		t.Fatalf("read after carrier loss: %v", err)
	}
	waitFor(t, "idle after carrier loss", func() bool { return l.State() == StateIdle })
	if strings.Count(f.allWrites(), "+++") != 1 {
		t.Fatalf("hang-up sent after carrier loss: %q", f.allWrites())
	}
}

// Auto answer on a LoRa CONNECT, then the BBS hangs up cleanly.
func TestLineAutoAnswerAndBBSHangup(t *testing.T) {
	o := &fakeOpener{}
	l := NewLine(testConfig(), o.open)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := make(chan *Call, 1)
	go l.Run(ctx, func(c *Call) { calls <- c })
	waitFor(t, "idle", func() bool { return l.State() == StateIdle })
	f := o.last()
	f.ring()
	f.connect("CONNECT LORA SF5 BW500 62500/ARQ/LZ")
	c := <-calls
	if c.Info.Tier != "SF5" || c.Plain || strings.Contains(f.allWrites(), "ATA") {
		t.Fatalf("auto answer: %+v plain=%v writes %q", c.Info, c.Plain, f.allWrites())
	}
	_ = c.Close() // onCall already returned; Close waits for the hang-up
	if l.State() != StateIdle {
		t.Fatalf("state after hang-up %v", l.State())
	}
	if !strings.HasSuffix(f.allWrites(), "+++|ATH\r|AT\r") {
		t.Fatalf("hang-up writes %q", f.allWrites())
	}
}

// Caller bytes that arrive in the same read as CONNECT reach the session.
func TestLineKeepsBytesAfterConnect(t *testing.T) {
	o := &fakeOpener{}
	l := NewLine(testConfig(), o.open)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := make(chan *Call, 1)
	go l.Run(ctx, func(c *Call) { calls <- c; <-c.Done() })
	waitFor(t, "idle", func() bool { return l.State() == StateIdle })
	o.last().connect("CONNECT LORA SF5 BW500 62500/ARQ/LZ\r\nkx")
	c := <-calls
	buf := make([]byte, 16)
	n, err := c.Read(buf)
	if err != nil || string(buf[:n]) != "kx\r\n" {
		t.Fatalf("first read %q err %v", buf[:n], err)
	}
	if !plainFor(ConnectInfo{Kind: "phone"}, 7031) || plainFor(ConnectInfo{Kind: "lora"}, 7031) {
		t.Fatal("bare CONNECT: a phone modem should get plain text, an unknown radio speed colour")
	}
}

// A BBS hang-up waits for the link to send the last screen; a caller who
// hangs up during that wait ends the call with no +++.
func TestLineWaitsForLastScreen(t *testing.T) {
	for _, callerDrops := range []bool{false, true} {
		o := &fakeOpener{}
		l := NewLine(testConfig(), o.open)
		ctx, cancel := context.WithCancel(context.Background())
		calls := make(chan *Call, 1)
		go l.Run(ctx, func(c *Call) { calls <- c; <-c.Done() })
		waitFor(t, "idle", func() bool { return l.State() == StateIdle })
		f := o.last()
		f.connect("CONNECT 300") // 30 bytes a second
		c := <-calls
		start := time.Now()
		if _, err := c.Write([]byte("Goodbye!\r\nBye.\r\n")); err != nil { // 16 bytes: about 530 ms
			t.Fatal(err)
		}
		closed := make(chan struct{})
		go func() { _ = c.Close(); close(closed) }()
		time.Sleep(200 * time.Millisecond)
		if strings.Count(f.allWrites(), "+++") > 1 { // the first is the reset at open
			t.Fatalf("+++ sent %v after the last screen, before the link could send it", time.Since(start))
		}
		if callerDrops {
			f.dropCarrier()
		}
		<-closed
		if callerDrops {
			if strings.Count(f.allWrites(), "+++") > 1 {
				t.Fatalf("+++ sent after the caller hung up: %q", f.allWrites())
			}
		} else if el := time.Since(start); el < 500*time.Millisecond || !strings.HasSuffix(f.allWrites(), "+++|ATH\r|AT\r") {
			t.Fatalf("hang-up after %v, writes %q", el, f.allWrites())
		}
		if l.State() != StateIdle {
			t.Fatalf("state %v", l.State())
		}
		cancel()
	}
	if got := bytesPerSec(ConnectInfo{Kind: "lora", Bps: 3906}); got < 240 || got > 250 {
		t.Fatalf("SF10 estimate %v bytes/s", got)
	}
}

// No OK to +++: three tries, no ATH, stranded until NO CARRIER.
func TestLineStrandsThenFrees(t *testing.T) {
	o := &fakeOpener{setup: func(f *fakeModem) { f.answerEscape = false }}
	l := NewLine(testConfig(), o.open)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := make(chan *Call, 1)
	go l.Run(ctx, func(c *Call) { calls <- c })
	waitFor(t, "idle", func() bool { return l.State() == StateIdle })
	f := o.last()
	f.connect("CONNECT 2400")
	c := <-calls
	_ = c.Close()
	if l.State() != StateStranded {
		t.Fatalf("state %v, want stranded", l.State())
	}
	before := strings.Count(f.allWrites(), "+++")
	if before != 4 || strings.Count(f.allWrites(), "ATH") != 1 { // 1 reset + 3 tries; only the reset ATH
		t.Fatalf("writes %q", f.allWrites())
	}
	waitFor(t, "strand retry", func() bool { return strings.Count(f.allWrites(), "+++") > before })
	f.dropCarrier()
	waitFor(t, "idle after strand", func() bool { return l.State() == StateIdle })
}

// The USB modem vanishes mid-call: the session ends and the port reopens.
func TestLinePortVanishesReopens(t *testing.T) {
	o := &fakeOpener{}
	l := NewLine(testConfig(), o.open)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := make(chan *Call, 1)
	go l.Run(ctx, func(c *Call) { calls <- c; <-c.Done() })
	waitFor(t, "idle", func() bool { return l.State() == StateIdle })
	o.last().connect("CONNECT 2400")
	c := <-calls
	_ = o.last().Close()
	if _, err := c.Read(make([]byte, 8)); err == nil {
		t.Fatal("read succeeded on a vanished port")
	}
	waitFor(t, "reopen", func() bool { return o.count() == 2 && l.State() == StateIdle })
}

// Shutdown mid-call returns within 5 s even when the modem never answers.
func TestLineShutdownHangsUp(t *testing.T) {
	o := &fakeOpener{setup: func(f *fakeModem) { f.answerEscape = false }}
	l := NewLine(testConfig(), o.open)
	ctx, cancel := context.WithCancel(context.Background())
	calls := make(chan *Call, 1)
	ran := make(chan struct{})
	go func() { l.Run(ctx, func(c *Call) { calls <- c; <-c.Done() }); close(ran) }()
	waitFor(t, "idle", func() bool { return l.State() == StateIdle })
	o.last().connect("CONNECT 2400")
	<-calls
	start := time.Now()
	cancel()
	select {
	case <-ran:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return within 5 s")
	}
	if time.Since(start) > 5*time.Second || !strings.HasSuffix(o.last().allWrites(), "+++") {
		t.Fatalf("shutdown writes %q", o.last().allWrites())
	}
}

// A caller who answers our +++ with a fake OK must not free the line:
// unframed text is ignored, and a framed fake fails the AT check.
func TestLineFakeOKKeepsLineBusy(t *testing.T) {
	for _, spoof := range []string{"\rOK\r", "\r\nOK\r\n"} {
		o := &fakeOpener{setup: func(f *fakeModem) { f.answerEscape = false; f.callerSpoof = spoof }}
		l := NewLine(testConfig(), o.open)
		ctx, cancel := context.WithCancel(context.Background())
		calls := make(chan *Call, 1)
		go l.Run(ctx, func(c *Call) { calls <- c })
		waitFor(t, "idle", func() bool { return l.State() == StateIdle })
		o.last().connect("CONNECT 2400")
		c := <-calls
		_ = c.Close()
		if l.State() != StateStranded {
			t.Fatalf("spoof %q: state %v, want stranded", spoof, l.State())
		}
		cancel()
	}
}

// A caller who types a framed NO CARRIER does not leave the line idle with
// the call still up: the AT check fails and the BBS hangs up for real.
func TestLineCallerTypedNoCarrier(t *testing.T) {
	o := &fakeOpener{}
	l := NewLine(testConfig(), o.open)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := make(chan *Call, 1)
	go l.Run(ctx, func(c *Call) { calls <- c; <-c.Done() })
	waitFor(t, "idle", func() bool { return l.State() == StateIdle })
	f := o.last()
	f.connect("CONNECT 2400")
	c := <-calls
	f.emit("\r\nNO CARRIER\r\n") // typed by the caller: the fake stays in data mode
	<-c.Done()
	waitFor(t, "real hang-up", func() bool { return strings.HasSuffix(f.allWrites(), "+++|ATH\r|AT\r") })
	waitFor(t, "idle", func() bool { return l.State() == StateIdle })
}
