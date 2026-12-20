package snoop

import "time"

// SysOp call controls, the ViSiON/2 per-call Alt keys: time added or taken
// away (Alt-M, Alt-L), no time limit (Alt-K) and temporary SysOp access
// (Alt-T). They live on the node's Tap, which both the WFC snoop and the
// caller's session can reach, and go when the call does.

// CallControl is the sysop's adjustments to one call.
type CallControl struct {
	TimeAdjust time.Duration // added to the caller's time (negative takes it away)
	NoLimit    bool          // Alt-K: the caller has no time limit for this call
	TempSysOp  bool          // temporary SysOp access for this call
}

// Control returns the call's current sysop adjustments.
func (t *Tap) Control() CallControl {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.ctl
}

// AdjustTime adds d to the caller's time for this call.
func (t *Tap) AdjustTime(d time.Duration) CallControl {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.ctl.TimeAdjust += d
	return t.ctl
}

// ToggleNoLimit flips whether the caller has no time limit for this call.
func (t *Tap) ToggleNoLimit() CallControl {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.ctl.NoLimit = !t.ctl.NoLimit
	return t.ctl
}

// ToggleTempSysOp flips temporary SysOp access for this call.
func (t *Tap) ToggleTempSysOp() CallControl {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.ctl.TempSysOp = !t.ctl.TempSysOp
	return t.ctl
}
