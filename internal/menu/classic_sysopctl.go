package menu

import (
	"time"

	"github.com/gliderlabs/ssh"

	"github.com/ViSiON-3/vision-3-bbs/internal/user"

	"github.com/ViSiON-3/vision-3-bbs/internal/snoop"
)

// callControl is the sysop's per-call adjustments for s (see
// snoop.CallControl), zero when the session has no tap.
func callControl(s ssh.Session) snoop.CallControl {
	if s == nil {
		return snoop.CallControl{}
	}
	if tap := tapOf(s); tap != nil {
		return tap.Control()
	}
	return snoop.CallControl{}
}

// applyCallControl folds the sysop's time changes into a deadline: none
// when the sysop lifted the limit, otherwise moved by the adjustment.
func applyCallControl(s ssh.Session, deadline time.Time) time.Time {
	if deadline.IsZero() {
		return deadline
	}
	c := callControl(s)
	if c.NoLimit {
		return time.Time{}
	}
	return deadline.Add(c.TimeAdjust)
}

// tempSysOpView returns u, or, when the sysop gave this call temporary
// SysOp access (Alt-Y on the WFC snoop), a copy of u at SysOp level. The
// stored record is never changed, so the access ends with the call and
// cannot be saved by accident.
func tempSysOpView(s ssh.Session, u *user.User) *user.User {
	if u == nil || s == nil || !callControl(s).TempSysOp {
		return u
	}
	lvl := int(acsSysOpLevel.Load())
	if lvl <= 0 || u.AccessLevel >= lvl {
		return u
	}
	c := *u
	c.AccessLevel = lvl
	return &c
}
