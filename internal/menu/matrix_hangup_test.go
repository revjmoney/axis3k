package menu

import (
	"strings"
	"sync/atomic"
	"syscall"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/user"
	"golang.org/x/term"
)

// hangupSession is a test session whose caller has hung up by the time
// their keys are read: every write from then on fails as a dropped socket's
// does.
type hangupSession struct {
	*testSession
	hungUp  atomic.Bool
	attempt atomic.Int32 // writes tried after the hang-up
}

func (h *hangupSession) Read(p []byte) (int, error) {
	h.hungUp.Store(true)
	return h.testSession.Read(p)
}

func (h *hangupSession) Write(p []byte) (int, error) {
	if h.hungUp.Load() {
		h.attempt.Add(1)
		return 0, syscall.EPIPE
	}
	return h.testSession.Write(p)
}

// A caller who hung up with keys still queued (a browser's request sent to
// the telnet port, say) ends the matrix at the first failed write. Answering
// each queued key with "Unknown command!" and a pause kept the node, and the
// caller's per-address slot, for minutes.
func TestMatrixEndsWhenCallerHasHungUp(t *testing.T) {
	env := newMenuEnv(t)
	var hs *hangupSession
	r := env.run(func(c *cmdCtx, _ string) (*user.User, string, error) {
		hs = &hangupSession{testSession: c.s.(*testSession)}
		t.Cleanup(func() { resetSessionIH(hs) })
		action, u, err := c.e.RunMatrixScreen(hs, term.NewTerminal(hs, ""), c.userManager, c.nodeNumber, c.outputMode, c.termWidth, c.termHeight)
		return u, action, err
	}, nil, "", strings.Repeat("Z", 40))
	if r.next != "DISCONNECT" {
		t.Errorf("matrix = %q, want DISCONNECT", r.next)
	}
	if n := hs.attempt.Load(); n > 2 {
		t.Errorf("%d writes tried after the caller hung up, want 2 at most", n)
	}
}
