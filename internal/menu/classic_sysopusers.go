package menu

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// runMakeUser is ViSiON/2's %M: a SysOp adds an account from inside the
// BBS, giving its handle, password, level and note.
func runMakeUser(c *cmdCtx, _ string) (*user.User, string, error) {
	if !c.sysopOnly() {
		return c.currentUser, "", nil
	}
	if c.userManager == nil {
		return c.currentUser, "", nil
	}
	c.w("\r\n|15Add a user|07\r\n")
	handle, err := c.sysopAsk("\r\n|11Handle|07: ", 30)
	if err != nil {
		return sessionErr(c, err)
	}
	if handle == "" {
		return c.currentUser, "", nil
	}
	if _, exists := c.userManager.GetUser(handle); exists {
		c.w("\r\n|12That name already exists in the user database!|07\r\n")
		return c.currentUser, "", c.sysopPause()
	}
	c.w("\r\n|11Password|07: ")
	pw, err := readPasswordSecurely(c.s, c.terminal, c.outputMode)
	if err != nil {
		return sessionErr(c, err)
	}
	if pw == "" {
		return c.currentUser, "", nil
	}
	lvlStr, err := c.sysopAsk("\r\n|11Level|07: ", 4)
	if err != nil {
		return sessionErr(c, err)
	}
	if lvlStr == "" {
		return c.currentUser, "", nil
	}
	lvl, err := strconv.Atoi(lvlStr)
	if err != nil || lvl < 0 || lvl > 255 {
		c.w("\r\n|12Level must be 0-255.|07\r\n")
		return c.currentUser, "", c.sysopPause()
	}
	note, err := c.sysopAsk("\r\n|11User Note|07: ", 40)
	if err != nil {
		return sessionErr(c, err)
	}
	created, err := c.userManager.AddUserWith(pw, handle, "", "", func(u *user.User) {
		u.AccessLevel = lvl
		u.PrivateNote = note
		u.Validated = true
	})
	if err != nil {
		c.w("\r\n|12Could not add user: " + sysopSafe(err.Error()) + "|07\r\n")
		return c.currentUser, "", c.sysopPause()
	}
	slog.Info("sysop added user from the BBS", "node", c.nodeNumber, "sysop", c.currentUser.Handle, "handle", created.Handle, "level", lvl)
	c.w(fmt.Sprintf("\r\n|10User added as #%d.|07\r\n", created.ID))
	return c.currentUser, "", c.sysopPause()
}

// runSwitchUser is ViSiON/2's %X, Transfer to another user: the session
// carries on as another account. A SysOp needs no password for it; anyone
// else must give that account's password. Temporary SysOp access ends.
func runSwitchUser(c *cmdCtx, args string) (*user.User, string, error) {
	if c.currentUser == nil || c.userManager == nil {
		return c.currentUser, "", nil
	}
	if tap := tapOf(c.s); tap != nil && tap.Control().TempSysOp {
		tap.ToggleTempSysOp()
		c.w("\r\n|07Disabling temporary sysop powers...\r\n")
	}
	handle := strings.TrimSpace(args)
	var err error
	if handle == "" {
		handle, err = c.sysopAsk("\r\n|11Transfer to user name|07: ", 30)
		if err != nil {
			return sessionErr(c, err)
		}
	}
	if handle == "" {
		return c.currentUser, "", nil
	}
	target, ok := c.userManager.GetUser(handle)
	if !ok || target.DeletedUser {
		c.w("\r\n|12No such user.|07\r\n")
		return c.currentUser, "", c.sysopPause()
	}
	if target.ID == c.currentUser.ID {
		c.w("\r\n|12You can't transfer to yourself!|07\r\n")
		return c.currentUser, "", c.sysopPause()
	}
	if !c.e.isSysOpOrAbove(c.currentUser) || target.ID == 1 {
		c.w("\r\n|11Password|07: ")
		pw, perr := readPasswordSecurely(c.s, c.terminal, c.outputMode)
		if perr != nil {
			return sessionErr(c, perr)
		}
		if !c.userManager.VerifyPassword(target.Handle, pw) {
			slog.Warn("failed password on user switch", "node", c.nodeNumber, "from", c.currentUser.Handle, "to", target.Handle)
			c.w("\r\n|12That's not it!|07\r\n")
			return c.currentUser, "", c.sysopPause()
		}
	}
	// Save the account being left, so its session changes are not lost.
	if err := c.userManager.UpdateUser(c.currentUser); err != nil {
		slog.Warn("saving user before switch", "handle", c.currentUser.Handle, "error", err)
	}
	slog.Info("session switched user", "node", c.nodeNumber, "from", c.currentUser.Handle, "to", target.Handle)
	if sess := c.e.nodeSession(c.nodeNumber); sess != nil {
		sess.Mutex.Lock()
		sess.User = target
		sess.Mutex.Unlock()
	}
	SetStringHookUser(c.terminal, target)
	c.w("\r\n|10Now logged on as " + sysopSafe(target.Handle) + ".|07\r\n")
	return target, "", nil
}

func sessionErr(c *cmdCtx, err error) (*user.User, string, error) {
	if errors.Is(err, io.EOF) {
		return c.currentUser, "LOGOFF", io.EOF
	}
	return c.currentUser, "", err
}
