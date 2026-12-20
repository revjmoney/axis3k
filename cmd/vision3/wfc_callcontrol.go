package main

import (
	"fmt"
	"log/slog"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/menu"
	"github.com/ViSiON-3/vision-3-bbs/internal/session"
)

// callControlStep is how much Alt-M and Alt-L change a caller's time.
const callControlStep = 5 * time.Minute

// callControlHook runs the ViSiON/2 per-call sysop controls from the WFC
// snoop screen.
func callControlHook(reg *session.SessionRegistry) func(string, int, time.Time, string) (string, error) {
	return func(sysop string, nodeID int, connectedAt time.Time, action string) (string, error) {
		if action == "avail" {
			on := menu.ToggleSysopAvailable()
			slog.Info("wfc-snoop: sysop availability toggled", "sysop", sysop, "available", on)
			if on {
				return "SysOp is available for chat", nil
			}
			return "SysOp is not available for chat", nil
		}
		_, tap, err := nodeTap(reg, nodeID, connectedAt)
		if err != nil {
			return "", err
		}
		var msg string
		switch action {
		case "moretime", "lesstime":
			d := callControlStep
			if action == "lesstime" {
				d = -d
			}
			c := tap.AdjustTime(d)
			msg = fmt.Sprintf("time adjusted by %+d min for this call", int(c.TimeAdjust/time.Minute))
		case "notime":
			c := tap.ToggleNoLimit()
			msg = "time limit restored for this call"
			if c.NoLimit {
				msg = "no time limit for this call"
			}
		case "tempsysop":
			c := tap.ToggleTempSysOp()
			msg = "temporary SysOp access off"
			if c.TempSysOp {
				msg = "temporary SysOp access on for this call"
			}
		case "hangup":
			if err := kickNode(reg, nodeID, connectedAt); err != nil {
				return "", err
			}
			msg = fmt.Sprintf("node %d disconnected", nodeID)
		default:
			return "", fmt.Errorf("unknown call control %q", action)
		}
		slog.Info("wfc-snoop: call control", "sysop", sysop, "node", nodeID, "action", action, "result", msg)
		return msg, nil
	}
}
