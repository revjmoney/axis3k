package menu

import (
	"fmt"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/dailylog"
)

// Sysop alert kinds (AXiS/3K). The strings match the WFC admin event types
// in internal/admin, which this package does not import.
const (
	SysopUserNew   = "user.new"
	SysopUpload    = "file.upload"
	SysopFeedback  = "msg.feedback"
	SysopDoorStart = "door.start"
	SysopDoorEnd   = "door.end"
)

// notifySysop sends a sysop alert to the WFC consoles through Pager. It does
// nothing when there is no console side or it takes no alerts.
func (e *MenuExecutor) notifySysop(kind, handle string, node int, msg string) {
	if e == nil {
		return
	}
	if kind == SysopFeedback {
		dailylog.Add(e.dataDir(), dailylog.Feedback, 1)
	}
	p, ok := e.Pager.(interface {
		NotifySysop(kind string, node int, handle, msg string)
	})
	if !ok {
		return
	}
	p.NotifySysop(kind, node, handle, msg)
}

// uploadAlert is the upload alert text: file, size and area tag.
func uploadAlert(name string, size int64, area string) string {
	return fmt.Sprintf("%s (%s) to %s", name, alertSize(size), area)
}

// feedbackAlert is the text for private mail to the sysop.
func feedbackAlert(sysop, subject string) string {
	return fmt.Sprintf("mail to %s: %s", sysop, subject)
}

// doorEndAlert is the text for a door that exited.
func doorEndAlert(door string, ran time.Duration, exit int) string {
	return fmt.Sprintf("%s after %d min, exit %d", door, int(ran.Round(time.Minute)/time.Minute), exit)
}

// alertSize is a byte count for an alert line: 512 B, 2.0 KB, 3.4 MB.
func alertSize(n int64) string {
	const k = 1024
	switch {
	case n < k:
		return fmt.Sprintf("%d B", n)
	case n < k*k:
		return fmt.Sprintf("%.1f KB", float64(n)/k)
	case n < k*k*k:
		return fmt.Sprintf("%.1f MB", float64(n)/(k*k))
	}
	return fmt.Sprintf("%.1f GB", float64(n)/(k*k*k))
}

// alertDoor sends the WFC's door start alert and returns the call that
// sends the end alert. Script and viewer doors (NoAlert) send neither.
func (ctx *DoorCtx) alertDoor() func() {
	if ctx.NoAlert || ctx.Executor == nil {
		return func() {}
	}
	handle := ""
	if ctx.CurrentUser != nil {
		handle = ctx.CurrentUser.Handle
	}
	ctx.Executor.notifySysop(SysopDoorStart, handle, ctx.NodeNumber, ctx.DoorName)
	started := time.Now()
	return func() {
		ctx.Executor.notifySysop(SysopDoorEnd, handle, ctx.NodeNumber, doorEndAlert(ctx.DoorName, time.Since(started), ctx.ExitCode))
	}
}
