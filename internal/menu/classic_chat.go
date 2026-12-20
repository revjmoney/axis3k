package menu

// ELIZA, ViSiON/2's "fake chat", the SysOp availability switch and the
// pre-login Matrix E-Mail and Matrix Chat options.

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand"
	"strings"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/ViSiON-3/vision-3-bbs/internal/editor"
	"github.com/ViSiON-3/vision-3-bbs/internal/eliza"
	"github.com/ViSiON-3/vision-3-bbs/internal/message"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// sysopAway is the SysOp's availability for chat (ViSiON/2 Alt-A), shared by
// every node. While it is set, PAGESYSOP does not ring the console.
var sysopAway atomic.Bool

// SysopAvailable reports whether the SysOp is taking pages.
func SysopAvailable() bool { return !sysopAway.Load() }

// SetSysopAvailable sets whether the SysOp is taking pages.
func SetSysopAvailable(on bool) { sysopAway.Store(!on) }

// ToggleSysopAvailable flips the SysOp's availability and returns the new
// state.
func ToggleSysopAvailable() bool {
	for {
		away := sysopAway.Load()
		if sysopAway.CompareAndSwap(away, !away) {
			return away // was away, so now available
		}
	}
}

// runSysopAvailable shows or changes whether the SysOp takes pages: ON,
// OFF, or no argument to toggle.
func runSysopAvailable(c *cmdCtx, args string) (*user.User, string, error) {
	switch strings.ToUpper(strings.TrimSpace(args)) {
	case "ON", "YES":
		SetSysopAvailable(true)
	case "OFF", "NO":
		SetSysopAvailable(false)
	default:
		ToggleSysopAvailable()
	}
	state := "|10available|07"
	if !SysopAvailable() {
		state = "|12not available|07"
	}
	wv(c.terminal, "\r\n|07The SysOp is now "+state+" for chat.\r\n", c.outputMode)
	slog.Info("sysop availability changed", "node", c.nodeNumber, "available", SysopAvailable())
	return c.currentUser, "", nil
}

// elizaMaxLines ends a fake chat that runs on and on.
const elizaMaxLines = 200

// elizaChat runs one ELIZA conversation on the caller's session until they
// say goodbye, enter a blank line twice, or hang up.
func (e *MenuExecutor) elizaChat(c *cmdCtx, who string) error {
	name := e.classicConfig().ElizaName
	if who == "" {
		who = "You"
	}
	bot := eliza.New(time.Now().UnixNano())
	wv(c.terminal, "\r\n|08"+strings.Repeat("\xc4", 60)+"\r\n|15Chatting with "+callerText(name)+"|07. Type |15bye|07 to end.\r\n|08"+strings.Repeat("\xc4", 60)+"\r\n", c.outputMode)
	wv(c.terminal, "|11"+callerText(name)+"|08: |07"+bot.Greeting()+"\r\n", c.outputMode)
	blank := 0
	for i := 0; i < elizaMaxLines; i++ {
		wv(c.terminal, "|14"+callerText(who)+"|08: |15", c.outputMode)
		line, err := readLineFromSessionIH(c.s, c.terminal)
		if err != nil {
			return err
		}
		if strings.TrimSpace(line) == "" {
			blank++
			if blank >= 2 {
				break
			}
		} else {
			blank = 0
		}
		if eliza.IsQuit(line) {
			break
		}
		// A pause as if someone were typing back.
		uiPause(time.Duration(400+rand.Intn(900)) * time.Millisecond)
		wv(c.terminal, "|11"+callerText(name)+"|08: |07"+bot.Respond(line)+"\r\n", c.outputMode)
	}
	wv(c.terminal, "|11"+callerText(name)+"|08: |07"+bot.Goodbye()+"\r\n", c.outputMode)
	return nil
}

// runEliza starts a chat with ELIZA directly.
func runEliza(c *cmdCtx, _ string) (*user.User, string, error) {
	who := ""
	if c.currentUser != nil {
		who = c.currentUser.Handle
	}
	slog.Info("eliza chat started", "node", c.nodeNumber, "handle", who)
	if err := c.e.elizaChat(c, who); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, "LOGOFF", io.EOF
		}
		return c.currentUser, "", err
	}
	return c.currentUser, "", nil
}

// elizaOfferWait is how long the ELIZA offer waits for Y or N before
// taking it as N.
var elizaOfferWait = 30 * time.Second

// offerEliza asks a caller whose page went unanswered whether to chat with
// ELIZA instead, when classic.json's elizaFallback is on, and runs the chat
// on Y. It returns a disconnect so the page handler can end the call.
func (e *MenuExecutor) offerEliza(c *cmdCtx) error {
	cfg := e.classicConfig()
	if !cfg.ElizaFallback {
		return nil
	}
	wv(c.terminal, fmt.Sprintf("\r\n|07Would you like to chat with |15%s|07 instead? |08(|15Y|08/|15N|08) |15", callerText(cfg.ElizaName)), c.outputMode)
	key, err := getSessionIH(c.s).ReadKeyWithTimeout(elizaOfferWait)
	if err != nil && (errors.Is(err, editor.ErrTimeLimit) || !errors.Is(err, editor.ErrIdleTimeout)) {
		return err
	}
	if err != nil || unicode.ToUpper(rune(key)) != 'Y' {
		wv(c.terminal, "N\r\n", c.outputMode)
		return nil
	}
	wv(c.terminal, "Y\r\n", c.outputMode)
	who := ""
	if c.currentUser != nil {
		who = c.currentUser.Handle
	}
	return e.elizaChat(c, who)
}

// --- Pre-login Matrix extras -------------------------------------------------

// matrixAskName asks a caller who has not logged in for their name.
func (e *MenuExecutor) matrixAskName(c *cmdCtx) (string, error) {
	wv(c.terminal, "\r\n|07Your name or handle: |15", c.outputMode)
	name, err := readLineFromSessionIHMax(c.s, c.terminal, 30)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(callerText(name)), nil
}

// matrixFeedbackMaxLines caps a Matrix E-Mail.
const matrixFeedbackMaxLines = 20

// runMatrixMail is Matrix E-Mail: a caller who has not logged in leaves the
// SysOp a short private letter, as ViSiON/2's matrix allowed.
func runMatrixMail(c *cmdCtx, _ string) (*user.User, string, error) {
	e := c.e
	name, err := e.matrixAskName(c)
	if err != nil {
		return nil, "", err
	}
	if name == "" {
		return nil, "", nil
	}
	sysop, ok := newUserSysopRecipient(c.userManager, 0)
	area, areaOK := e.MessageMgr.GetAreaByTag("PRIVMAIL")
	if !ok || !areaOK {
		wv(c.terminal, "\r\n|12Feedback can't be left right now.|07\r\n", c.outputMode)
		return nil, "", nil
	}
	wv(c.terminal, fmt.Sprintf("\r\n|07Enter your message to |15%s|07, up to %d lines. A blank line ends it.\r\n", callerText(sysop.Handle), matrixFeedbackMaxLines), c.outputMode)
	var lines []string
	for len(lines) < matrixFeedbackMaxLines {
		wv(c.terminal, fmt.Sprintf("|08%2d: |07", len(lines)+1), c.outputMode)
		line, err := readLineFromSessionIHMax(c.s, c.terminal, 76)
		if err != nil {
			return nil, "", err
		}
		if strings.TrimSpace(line) == "" {
			break
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		wv(c.terminal, "\r\n|07Nothing sent.\r\n", c.outputMode)
		return nil, "", nil
	}
	from := name + " (matrix)"
	ip := ""
	if addr := c.s.RemoteAddr(); addr != nil {
		ip = addr.String()
	}
	body := strings.Join(lines, "\r") + "\r\r--- Left at the pre-login matrix from " + ip + "\r"
	if _, err := e.MessageMgr.Post(area.ID, from, sysop.Handle, "Matrix feedback", body, message.PostOptions{Private: true, RecipientID: sysop.ID}); err != nil {
		slog.Error("saving matrix feedback", "node", c.nodeNumber, "error", err)
		wv(c.terminal, "\r\n|12Your message could not be saved.|07\r\n", c.outputMode)
		return nil, "", nil
	}
	e.notifySysop(SysopFeedback, from, c.nodeNumber, feedbackAlert(sysop.Handle, "Matrix feedback"))
	wv(c.terminal, "\r\n|10Your message has been sent. Thanks!|07\r\n", c.outputMode)
	uiPause(time.Second)
	return nil, "", nil
}

// runMatrixChat is Matrix Chat: a caller who has not logged in pages the
// SysOp, falling back to ELIZA as a logged-in page does.
func runMatrixChat(c *cmdCtx, _ string) (*user.User, string, error) {
	name, err := c.e.matrixAskName(c)
	if err != nil {
		return nil, "", err
	}
	if name == "" {
		return nil, "", nil
	}
	guest := &user.User{Handle: name + " (guest)"}
	cc := *c
	cc.currentUser = guest
	_, next, err := runPageSysop(&cc, "")
	return nil, next, err
}
