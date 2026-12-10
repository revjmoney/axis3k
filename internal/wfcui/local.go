package wfcui

import (
	"context"
	"io"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ViSiON-3/vision-3-bbs/internal/admin"
)

// alertFeed delivers sysop alerts to the local login's status line until
// stop closes. show sets the line; bell rings the terminal bell with it.
type alertFeed func(stop <-chan struct{}, show func(text string, bell bool))

// localOpenedMsg carries the shell the L key opened.
type localOpenedMsg struct {
	sh     *admin.ShellSession
	w, h   int
	handle string
	err    error
}

// localDoneMsg ends the local login.
type localDoneMsg struct{ err error }

// noControl is the snoop control of a local login: there is no caller to
// type into or chat with, so these do nothing.
type noControl struct{}

func (noControl) TypeIn(bool) error       { return nil }
func (noControl) Chat(bool, string) error { return nil }
func (noControl) ChatScreen(string) error { return nil }

// shellRWC is a shell session as the stream the snoop screen reads.
type shellRWC struct{ sh *admin.ShellSession }

func (s shellRWC) Read(p []byte) (int, error)  { return s.sh.Stdout.Read(p) }
func (s shellRWC) Write(p []byte) (int, error) { return s.sh.Stdin.Write(p) }
func (s shellRWC) Close() error                { return s.sh.Close() }

// newLocalCmd is the local login screen: the snoop screen in type mode on
// the console's own shell, with the bottom row kept for a status line that
// shows sysop alerts. The board gets a w x (h-1) screen.
func newLocalCmd(sh *admin.ShellSession, handle string, w, h int, raw rawTerm, alerts alertFeed) *snoopCmd {
	hdr := admin.SnoopHeader{OutputMode: "utf8", Width: w, Height: h - 1, Handle: handle}
	c := newSnoopCmd(admin.NewSnoopStream(hdr, shellRWC{sh}), noControl{}, 0, raw)
	c.mode = snoopType
	c.local = true
	c.alerts = alerts
	c.onSize = func(w, h int) {
		if sh.Resize != nil {
			_ = sh.Resize(w, h)
		}
	}
	return c
}

// startLocalLogin is L (after the password gate): open a shell as the sysop.
func (m Model) startLocalLogin() (tea.Model, tea.Cmd) {
	if m.readOnly() {
		m.setStatus("Read-only console: local login is disabled", true)
		return m, nil
	}
	if m.opts.LocalLogin == nil {
		m.setStatus("Local login is not available here", true)
		return m, nil
	}
	w, h := m.width, m.height
	if rw, rh, err := (stdRaw{}).Size(); err == nil && rw > 0 && rh > 0 {
		w, h = rw, rh
	}
	open := m.opts.LocalLogin
	m.setStatus("Logging on locally...", false)
	return m, func() tea.Msg {
		sh, err := open(w, h-1)
		return localOpenedMsg{sh: sh, w: w, h: h, err: err}
	}
}

// localOpened runs the local login screen once the shell is open.
func (m Model) localOpened(msg localOpenedMsg) (tea.Model, tea.Cmd) {
	if msg.err != nil || msg.sh == nil {
		err := msg.err
		if err == nil {
			err = io.ErrUnexpectedEOF
		}
		m.setStatus("Local login failed: "+errText(err), true)
		return m, nil
	}
	cmd := newLocalCmd(msg.sh, "", msg.w, msg.h, stdRaw{}, m.localAlerts())
	return m, tea.Exec(cmd, func(err error) tea.Msg { return localDoneMsg{err: err} })
}

// localAlerts feeds board alerts to the local login over a second admin
// link: the console's own link is paused while the login has the screen.
func (m Model) localAlerts() alertFeed {
	dial, now := m.opts.Dial, m.opts.now
	if dial == nil {
		return nil
	}
	return func(stop <-chan struct{}, show func(string, bool)) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go func() {
			<-stop
			cancel()
		}()
		c, err := dial(ctx)
		if err != nil {
			show("Alerts unavailable: "+errText(err), false)
			return
		}
		defer func() { _ = c.Close() }()
		ch, err := c.Subscribe(ctx)
		if err != nil {
			show("Alerts unavailable: "+errText(err), false)
			return
		}
		for {
			select {
			case <-stop:
				return
			case ev, ok := <-ch:
				if !ok {
					return
				}
				if text, bell, isAlert := alertFor(ev); isAlert && freshAlert(ev.Time, now()) {
					show(text, bell)
				}
			}
		}
	}
}
