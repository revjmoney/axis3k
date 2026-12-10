package wfcui

import (
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ViSiON-3/vision-3-bbs/internal/admin"
)

// localRig runs a local-login screen against a fake board shell.
type localRig struct {
	cmd    *snoopCmd
	board  net.Conn // the board's end of the shell
	in     *io.PipeWriter
	out    *syncBuf
	done   chan error
	mu     sync.Mutex
	sizes  [][2]int
	closed bool
}

func (r *localRig) resized() [][2]int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([][2]int(nil), r.sizes...)
}

func newLocalRig(t *testing.T, w, h int, raw rawTerm, alerts alertFeed) *localRig {
	t.Helper()
	a, board := net.Pipe()
	t.Cleanup(func() { board.Close() })
	r := &localRig{board: board, out: &syncBuf{}, done: make(chan error, 1)}
	sh := &admin.ShellSession{
		Stdin:  a,
		Stdout: a,
		Resize: func(w, h int) error {
			r.mu.Lock()
			r.sizes = append(r.sizes, [2]int{w, h})
			r.mu.Unlock()
			return nil
		},
		Close: func() error {
			r.mu.Lock()
			r.closed = true
			r.mu.Unlock()
			return a.Close()
		},
	}
	inR, inW := io.Pipe()
	t.Cleanup(func() { inW.Close() })
	r.in = inW
	r.cmd = newLocalCmd(sh, "Rev", w, h, raw, alerts)
	r.cmd.SetStdin(inR)
	r.cmd.SetStdout(r.out)
	go func() { r.done <- r.cmd.Run() }()
	return r
}

func TestLocalPassesBytes(t *testing.T) {
	r := newLocalRig(t, 80, 25, fakeRaw{w: 80, h: 25}, nil)
	go func() { _, _ = r.board.Write([]byte("Welcome to AXiS")) }()
	r.out.waitFor(t, "Welcome to AXiS")
	if _, err := r.in.Write([]byte("y")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 1)
	_ = r.board.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := io.ReadFull(r.board, buf); err != nil || buf[0] != 'y' {
		t.Fatalf("board got %q, %v; want the typed key", buf, err)
	}
	r.out.waitFor(t, "LOCAL LOGIN")
}

func TestLocalStatusRowReserved(t *testing.T) {
	r := newLocalRig(t, 80, 25, fakeRaw{w: 80, h: 25}, nil)
	if got := r.cmd.st.Header.Height; got != 24 {
		t.Errorf("board screen height = %d, want 24 (one row for the status line)", got)
	}
	r.out.waitFor(t, "\x1b[25;1H")
}

func TestLocalResize(t *testing.T) {
	raw := &sizeRaw{w: 80, h: 25}
	r := newLocalRig(t, 80, 25, raw, nil)
	r.out.waitFor(t, "LOCAL LOGIN")
	raw.set(100, 40)
	r.cmd.onResize()
	sizes := r.resized()
	if len(sizes) == 0 || sizes[len(sizes)-1] != [2]int{100, 39} {
		t.Fatalf("board pty sizes = %v, want last 100x39", sizes)
	}
}

func TestLocalAlertShownAndBell(t *testing.T) {
	feed := func(stop <-chan struct{}, show func(string, bool)) {
		show("New user: Zed", true)
		<-stop
	}
	r := newLocalRig(t, 80, 25, fakeRaw{w: 80, h: 25}, feed)
	r.out.waitFor(t, "New user: Zed")
	r.out.waitFor(t, "\a")
}

func TestLocalAltXCloses(t *testing.T) {
	r := newLocalRig(t, 80, 25, fakeRaw{w: 80, h: 25}, nil)
	r.out.waitFor(t, "LOCAL LOGIN")
	if _, err := r.in.Write([]byte("\x1bx")); err != nil {
		t.Fatal(err)
	}
	select {
	case <-r.done:
	case <-time.After(2 * time.Second):
		t.Fatal("Alt-X did not end the local login")
	}
	r.mu.Lock()
	closed := r.closed
	r.mu.Unlock()
	if !closed {
		t.Error("shell not closed")
	}
}

func TestLocalEndsWhenBoardHangsUp(t *testing.T) {
	r := newLocalRig(t, 80, 25, fakeRaw{w: 80, h: 25}, nil)
	r.out.waitFor(t, "LOCAL LOGIN")
	_ = r.board.Close()
	select {
	case <-r.done:
	case <-time.After(2 * time.Second):
		t.Fatal("local login did not end after the board hung up")
	}
}

func TestLKeyNotAvailable(t *testing.T) {
	m, _ := newTestModel(newFakeClient(), Options{})
	m, _ = update(t, m, keyRune('l'))
	if !strings.Contains(m.status, "not available") {
		t.Errorf("status = %q", m.status)
	}
	m, _ = newTestModel(newFakeClient(), Options{ReadOnly: true, LocalLogin: func(w, h int) (*admin.ShellSession, error) { return nil, nil }})
	m, _ = update(t, m, keyRune('l'))
	if !strings.Contains(m.status, "Read-only") {
		t.Errorf("read-only status = %q", m.status)
	}
}

func TestLKeyOpensShell(t *testing.T) {
	var gotW, gotH int
	opts := Options{LocalLogin: func(w, h int) (*admin.ShellSession, error) {
		gotW, gotH = w, h
		return nil, io.EOF
	}}
	m, _ := newTestModel(newFakeClient(), opts)
	m, cmd := update(t, m, keyRune('l'))
	for _, msg := range collect(cmd) {
		m, _ = update(t, m, msg)
	}
	if gotW != 100 || gotH != 29 {
		t.Errorf("shell opened at %dx%d, want 100x29", gotW, gotH)
	}
	if !strings.Contains(m.status, "Local login failed") {
		t.Errorf("status = %q", m.status)
	}
	_ = tea.Quit
}

// sizeRaw is a terminal whose size the test can change.
type sizeRaw struct {
	mu   sync.Mutex
	w, h int
}

func (s *sizeRaw) MakeRaw() (func(), error) { return func() {}, nil }
func (s *sizeRaw) Size() (int, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w, s.h, nil
}
func (s *sizeRaw) set(w, h int) {
	s.mu.Lock()
	s.w, s.h = w, h
	s.mu.Unlock()
}

func TestLocalResizeMovesTracker(t *testing.T) {
	raw := &sizeRaw{w: 80, h: 25}
	r := newLocalRig(t, 80, 25, raw, nil)
	r.out.waitFor(t, "LOCAL LOGIN")
	raw.set(100, 40)
	r.cmd.onResize()
	r.cmd.mu.Lock()
	cur := r.cmd.track.cur
	r.cmd.mu.Unlock()
	if cur.w != 100 || cur.h != 39 || cur.bot != 39 {
		t.Errorf("tracker after resize: w %d h %d bot %d; want 100 39 39", cur.w, cur.h, cur.bot)
	}
	r.out.waitFor(t, "\x1b[40;1H")
}
