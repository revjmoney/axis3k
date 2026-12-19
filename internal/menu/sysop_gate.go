package menu

import (
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/sysoptools"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// sysopTermGate counts wrong SysOp terminal passwords per node; three in a
// row lock that node out of the password-protected tools for a minute.
var sysopTermGate = sysoptools.NewTerminalGate()

// sysopGateKey is the lockout key for this session's node.
func (c *cmdCtx) sysopGateKey() string { return fmt.Sprintf("node:%d", c.nodeNumber) }

// sysopTerminalUnlock asks for the SysOp terminal password, every time it is
// called, before purpose (an editor, a password change) goes ahead. It
// returns false, with the reason shown, for a wrong password, a lockout or
// Esc; the caller then goes back to its menu. It never logs the caller off:
// err is set only when the connection itself failed. Every try is logged.
func (c *cmdCtx) sysopTerminalUnlock(purpose string) (bool, error) {
	key := c.sysopGateKey()
	handle := c.currentUser.Handle
	if locked, left := sysopTermGate.Locked(key); locked {
		slog.Warn("sysop terminal password: refused while locked out", "node", c.nodeNumber, "handle", handle, "purpose", purpose, "remaining", left.Round(time.Second))
		c.w(fmt.Sprintf("\r\n|12Too many wrong passwords on this node. Try again in %d seconds.|07\r\n", int(left.Round(time.Second).Seconds())))
		uiPause(2 * time.Second)
		return false, nil
	}
	c.w("\r\n|08[|12PASSWORD PROTECTED|08] |07" + purpose + "\r\n")
	for {
		c.w("|15SysOp terminal password|08: |07")
		pw, err := readPasswordSecurely(c.s, c.terminal, c.outputMode)
		if errors.Is(err, errInputAborted) {
			slog.Info("sysop terminal password: cancelled", "node", c.nodeNumber, "handle", handle, "purpose", purpose)
			return false, nil
		}
		if err != nil {
			return false, err
		}
		ok, cerr := sysoptools.CheckTerminalPassword(c.e.RootConfigPath, pw)
		if cerr != nil {
			slog.Error("sysop terminal password: cannot read config.json", "node", c.nodeNumber, "handle", handle, "error", cerr)
			c.w("|12The board configuration could not be read; nothing was opened.|07\r\n")
			uiPause(2 * time.Second)
			return false, nil
		}
		if ok {
			sysopTermGate.Record(key, true)
			slog.Info("sysop terminal password: accepted", "node", c.nodeNumber, "handle", handle, "purpose", purpose)
			return true, nil
		}
		lockedNow := sysopTermGate.Record(key, false)
		if lockedNow {
			slog.Warn("sysop terminal password: wrong, node locked out", "node", c.nodeNumber, "handle", handle, "purpose", purpose, "lockout", sysoptools.TerminalLockout)
			c.w("|12Wrong password. This node is locked out of the protected tools for 1 minute.|07\r\n")
			uiPause(2 * time.Second)
			return false, nil
		}
		left := sysopTermGate.TriesLeft(key)
		slog.Warn("sysop terminal password: wrong", "node", c.nodeNumber, "handle", handle, "purpose", purpose, "triesLeft", left)
		c.w(fmt.Sprintf("|12Wrong password.|07 |08(%d %s left)|07\r\n", left, plural(left, "try", "tries")))
	}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// runSysopChangePass changes the SysOp terminal password after asking for
// the current one (RUN:SYSOPCHPASS).
func runSysopChangePass(c *cmdCtx, _ string) (*user.User, string, error) {
	if !c.sysopOnly() {
		return nil, "", nil
	}
	c.sysopHeader("Change Terminal Password")
	c.w("|07The terminal password guards the board editors in Board Setup.\r\n" +
		"|08It is asked for every time an editor opens. Esc cancels.|07\r\n")
	ok, err := c.sysopTerminalUnlock("Change the SysOp terminal password")
	if err != nil || !ok {
		return nil, "", err
	}
	c.w("\r\n|15New password|08: |07")
	a, err := readPasswordSecurely(c.s, c.terminal, c.outputMode)
	if errors.Is(err, errInputAborted) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	if len(a) < sysoptools.MinTerminalPasswordLen {
		c.w(fmt.Sprintf("|12Too short: at least %d characters. Nothing changed.|07\r\n", sysoptools.MinTerminalPasswordLen))
		return nil, "", c.sysopPause()
	}
	c.w("|15Confirm new password|08: |07")
	b, err := readPasswordSecurely(c.s, c.terminal, c.outputMode)
	if errors.Is(err, errInputAborted) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	if a != b {
		c.w("|12The two entries do not match. Nothing changed.|07\r\n")
		return nil, "", c.sysopPause()
	}
	if err := sysoptools.SetTerminalPassword(c.e.RootConfigPath, a); err != nil {
		slog.Error("sysop terminal password: change failed", "node", c.nodeNumber, "handle", c.currentUser.Handle, "error", err)
		c.w("|12The new password could not be saved: " + sysopSafe(err.Error()) + "|07\r\n")
		return nil, "", c.sysopPause()
	}
	slog.Info("sysop terminal password: changed", "node", c.nodeNumber, "handle", c.currentUser.Handle)
	c.w("\r\n|10Terminal password changed.|07 It is in effect now on every node.\r\n")
	return nil, "", c.sysopPause()
}
