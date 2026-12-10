package modem

import (
	"bytes"
	"testing"
	"time"
)

func TestSGRStripper(t *testing.T) {
	var out bytes.Buffer
	s := NewSGRStripper(&out)
	in := []string{"\x1b[1;31mHi\x1b[0m", "\x1b[2J\x1b[1;1H", "\x1b[1;", "31mX"}
	for _, p := range in {
		if n, err := s.Write([]byte(p)); n != len(p) || err != nil {
			t.Fatalf("write %q: n=%d err=%v", p, n, err)
		}
	}
	if got, want := out.String(), "Hi\x1b[2J\x1b[1;1HX"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestSessionAdapter(t *testing.T) {
	f := newFakeModem()
	l := NewLine(testConfig(), nil)
	l.port = f
	f.dataMode = true
	info, _ := ParseConnect("CONNECT LORA SF10 BW500 3906/ARQ/LZ")
	c := newCall(l, info)
	a := NewSessionAdapter("ttyUSB0", c)

	pty, win, ok := a.Pty()
	if !ok || pty.Term != "ansi" || pty.Window.Width != 80 || pty.Window.Height != 24 {
		t.Fatalf("pty %+v ok=%v", pty, ok)
	}
	if w := <-win; w.Width != 80 {
		t.Fatalf("window %+v", w)
	}
	if got := a.RemoteAddr().String(); got != "modem/ttyUSB0 LORA SF10 3906bps" {
		t.Fatalf("addr %q", got)
	}
	if !c.Plain {
		t.Fatal("3906 bps should be plain")
	}
	_, _ = a.Write([]byte("\x1b[31mA"))
	_, _ = a.RawWrite([]byte("\x1b[31mB"))
	if got := f.received(); got != "A\x1b[31mB" {
		t.Fatalf("modem got %q", got)
	}

	c.deliver([]byte("k"))
	buf := make([]byte, 4)
	if n, err := a.Read(buf); n != 1 || err != nil || buf[0] != 'k' {
		t.Fatalf("read n=%d err=%v", n, err)
	}
	// A Read already blocked must wake when an interrupt is set and closed.
	got := make(chan error, 1)
	go func() { _, err := a.Read(buf); got <- err }()
	time.Sleep(20 * time.Millisecond)
	intr := make(chan struct{})
	a.SetReadInterrupt(intr)
	close(intr)
	select {
	case err := <-got:
		if err == nil {
			t.Fatal("interrupted read returned no error")
		}
	case <-time.After(time.Second):
		t.Fatal("blocked read did not wake on SetReadInterrupt")
	}

	c.finish() // carrier gone
	select {
	case <-a.Context().Done():
	case <-time.After(time.Second):
		t.Fatal("context not done after the call ended")
	}
}
