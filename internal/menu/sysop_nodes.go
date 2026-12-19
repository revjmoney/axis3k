package menu

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/admin"
	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/editor"
	"github.com/ViSiON-3/vision-3-bbs/internal/terminalio"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// sysopNodes returns the live nodes, sorted by node number.
func sysopNodes(con SysopConsole) []admin.NodeState {
	snap := con.Snapshot()
	if snap == nil {
		return nil
	}
	nodes := append([]admin.NodeState(nil), snap.Nodes...)
	sort.Slice(nodes, func(i, j int) bool { return nodes[i].NodeID < nodes[j].NodeID })
	return nodes
}

// nodeHandle is the handle shown for a node: the caller's, or what kind of
// connection it is before login.
func nodeHandle(n admin.NodeState) string {
	if n.Handle != "" {
		return n.Handle
	}
	return "(logging on)"
}

// nodeActivity is what the node is doing.
func nodeActivity(n admin.NodeState) string {
	if n.Activity != "" {
		return n.Activity
	}
	if n.CurrentMenu != "" {
		return "Menu: " + n.CurrentMenu
	}
	return string(n.Status)
}

// writeNodeTable lists nodes; me marks the caller's own node.
func (c *cmdCtx) writeNodeTable(nodes []admin.NodeState, now time.Time) {
	c.w("|08 Node  Handle               From                  Activity                 On For|07\r\n")
	if len(nodes) == 0 {
		c.w("|07   Nobody is on.\r\n")
		return
	}
	for _, n := range nodes {
		mark := " "
		if n.NodeID == c.nodeNumber {
			mark = "|14*|07"
		}
		addr := n.RemoteAddr
		if n.Local {
			addr = "local (WFC)"
		}
		if host, _, err := net.SplitHostPort(addr); err == nil {
			addr = host
		}
		c.w(fmt.Sprintf("%s|15%4d  |11%s |03%s |07%s |08%s|07\r\n", mark, n.NodeID,
			sysopSafe(fitText(nodeHandle(n), 20)), sysopSafe(fitText(addr, 21)),
			sysopSafe(fitText(nodeActivity(n), 24)), shortDuration(now.Sub(n.ConnectedAt))))
	}
}

// writeEventTable lists the scheduler's events.
func (c *cmdCtx) writeEventTable(events []admin.ScheduledEvent, max int) {
	c.w("|08 Event                    Schedule        Next Run        Last            Runs/Fail|07\r\n")
	if len(events) == 0 {
		c.w("|07   No scheduled events.\r\n")
		return
	}
	for i, ev := range events {
		if max > 0 && i >= max {
			c.w(fmt.Sprintf("|08   ... and %d more|07\r\n", len(events)-max))
			break
		}
		name := ev.Name
		if name == "" {
			name = ev.ID
		}
		sched := ev.Schedule
		if sched == "" && ev.RunAtStartup {
			sched = "at startup"
		}
		next := "-"
		switch {
		case ev.Running:
			next = "RUNNING"
		case ev.Waiting:
			next = "waiting slot"
		case !ev.Enabled:
			next = "disabled"
		case !ev.NextRun.IsZero():
			next = ev.NextRun.Format("01/02 03:04pm")
		}
		last := "-"
		if !ev.LastRun.IsZero() {
			last = ev.LastRun.Format("01/02 03:04pm")
		}
		status := "|07"
		switch ev.LastStatus {
		case "failure", "timeout":
			status = "|12"
		case "success":
			status = "|10"
		}
		c.w(fmt.Sprintf(" |11%s |03%s |07%s %s%s |08%d/%d|07\r\n",
			sysopSafe(fitText(name, 24)), sysopSafe(fitText(sched, 15)), fitText(next, 15),
			status, fitText(last, 15), ev.RunCount, ev.FailureCount))
	}
}

// runSysopNodes shows who is on each node and the scheduler (RUN:SYSOPNODES).
func runSysopNodes(c *cmdCtx, _ string) (*user.User, string, error) {
	if !c.sysopOnly() {
		return nil, "", nil
	}
	c.sysopHeader("Active Nodes")
	con := c.sysopConsole()
	if con == nil {
		return nil, "", c.sysopPause()
	}
	now := time.Now()
	nodes := sysopNodes(con)
	c.writeNodeTable(nodes, now)
	if snap := con.Snapshot(); snap != nil {
		c.w(fmt.Sprintf("\r\n|08 Nodes |15%d|08/|07%d   |08Users |15%d   |08Calls today |15%d   |08New users |15%d   |08Mail |15%d|07\r\n",
			snap.Counters.ActiveNodes, snap.MaxNodes, snap.Counters.TotalUsers, snap.Counters.CallsToday, snap.Counters.NewUsers, snap.Counters.MailWaiting))
		if len(snap.PendingReloads) > 0 {
			c.w("|14 Config reloads waiting for an idle board: |07" + sysopSafe(strings.Join(snap.PendingReloads, ", ")) + "\r\n")
		}
		c.w("\r\n")
		room := c.termHeight - 10 - len(nodes)
		if room < 3 {
			room = 3
		}
		c.writeEventTable(snap.ScheduledEvents, room)
	}
	return nil, "", c.sysopPause()
}

// runSysopEvents shows the event scheduler's status (RUN:SYSOPEVENTS).
func runSysopEvents(c *cmdCtx, _ string) (*user.User, string, error) {
	if !c.sysopOnly() {
		return nil, "", nil
	}
	c.sysopHeader("Scheduled Events")
	con := c.sysopConsole()
	if con == nil {
		return nil, "", c.sysopPause()
	}
	snap := con.Snapshot()
	if snap == nil {
		c.w("|07No scheduler status yet.\r\n")
		return nil, "", c.sysopPause()
	}
	c.writeEventTable(snap.ScheduledEvents, c.termHeight-5)
	for _, ev := range snap.ScheduledEvents {
		if ev.LastSkipReason != "" {
			c.w("|08 " + sysopSafe(ev.ID) + " last skipped: " + sysopSafe(ev.LastSkipReason) + "|07\r\n")
		}
	}
	return nil, "", c.sysopPause()
}

// pickNode lists the nodes and asks for one. self says whether the caller's
// own node may be picked. ok is false when nothing was picked.
func (c *cmdCtx) pickNode(con SysopConsole, title string, self bool) (admin.NodeState, bool, error) {
	c.sysopHeader(title)
	nodes := sysopNodes(con)
	c.writeNodeTable(nodes, time.Now())
	if len(nodes) == 0 {
		return admin.NodeState{}, false, c.sysopPause()
	}
	answer, err := c.sysopAsk("\r\n|15Node number |08(Enter to cancel)|15: |07", 4)
	if err != nil || answer == "" {
		return admin.NodeState{}, false, err
	}
	id, convErr := strconv.Atoi(answer)
	for _, n := range nodes {
		if convErr == nil && n.NodeID == id {
			if !self && n.NodeID == c.nodeNumber {
				c.w("|12That is your own node.|07\r\n")
				return admin.NodeState{}, false, c.sysopPause()
			}
			return n, true, nil
		}
	}
	c.w("|12No caller on node " + sysopSafe(answer) + ".|07\r\n")
	return admin.NodeState{}, false, c.sysopPause()
}

// runSysopKick disconnects a caller after confirmation (RUN:SYSOPKICK).
func runSysopKick(c *cmdCtx, _ string) (*user.User, string, error) {
	if !c.sysopOnly() {
		return nil, "", nil
	}
	con := c.sysopConsole()
	if con == nil {
		return nil, "", c.sysopPause()
	}
	n, ok, err := c.pickNode(con, "Disconnect a Node", false)
	if err != nil || !ok {
		return nil, "", err
	}
	yes, err := c.sysopYesNo(fmt.Sprintf("Disconnect node %d (%s)?", n.NodeID, sysopSafe(nodeHandle(n))), false)
	if err != nil || !yes {
		return nil, "", err
	}
	res, kerr := con.ExecuteAs(c.sysopName(), admin.AdminCommand{Command: admin.CommandKick, NodeID: n.NodeID, ConnectedAt: n.ConnectedAt})
	if kerr != nil {
		slog.Warn("sysop menu kick failed", "node", c.nodeNumber, "handle", c.currentUser.Handle, "target", n.NodeID, "error", kerr)
		c.w("\r\n|12" + sysopSafe(kerr.Error()) + "|07\r\n")
	} else {
		slog.Info("sysop menu kicked node", "node", c.nodeNumber, "handle", c.currentUser.Handle, "target", n.NodeID, "caller", n.Handle)
		msg := "disconnected"
		if res != nil && res.Message != "" {
			msg = res.Message
		}
		c.w("\r\n|10" + sysopSafe(msg) + "|07\r\n")
	}
	return nil, "", c.sysopPause()
}

// runSysopSnoop watches another node live (RUN:SYSOPSNOOP). Ctrl-T toggles
// type-in, Ctrl-C asks the caller to chat (or ends the chat), Ctrl-Q or Esc
// detaches.
func runSysopSnoop(c *cmdCtx, _ string) (*user.User, string, error) {
	if !c.sysopOnly() {
		return nil, "", nil
	}
	con := c.sysopConsole()
	if con == nil {
		return nil, "", c.sysopPause()
	}
	n, ok, err := c.pickNode(con, "Snoop a Node", false)
	if err != nil || !ok {
		return nil, "", err
	}
	return nil, "", c.snoopNode(con, n, false)
}

// snoopNode attaches to node n's live output. chat starts a chat request at
// once (answering a page).
func (c *cmdCtx) snoopNode(con SysopConsole, n admin.NodeState, chat bool) error {
	target := c.e.shared().SysopSnoop
	if target == nil {
		target = c.e.SysopSnoop
	}
	if target == nil {
		c.w("|12Snoop is not available on this board process.|07\r\n")
		return c.sysopPause()
	}
	sysop := c.sysopName()
	srvSide, cliSide := net.Pipe()
	audit := func(msg string, args ...any) {
		slog.Info("sysop menu snoop: "+msg, append(args, "byNode", c.nodeNumber)...)
	}
	go func() { _ = admin.ServeSnoop(srvSide, sysop, target, audit) }()
	stream, err := admin.ClientSnoop(cliSide, admin.SnoopRequest{NodeID: n.NodeID, ConnectedAt: n.ConnectedAt})
	if err != nil {
		c.w("\r\n|12Cannot snoop node " + strconv.Itoa(n.NodeID) + ": " + sysopSafe(err.Error()) + "|07\r\n")
		return c.sysopPause()
	}
	defer func() { _ = stream.Close() }()

	c.w(ansi.ClearScreen() + fmt.Sprintf("|08[|15Snoop node %d|08: |11%s|08]  |07^T|08 type-in  |07^C|08 chat  |07^Q|08/|07Esc|08 detach|07\r\n",
		n.NodeID, sysopSafe(stream.Header.Handle)))

	// The node's output arrives in its own charset; convert it for ours.
	srcCP437 := stream.Header.OutputMode == "cp437"
	var out io.Writer = terminalWriterFunc(func(p []byte) {
		_ = terminalio.WriteProcessedBytes(c.terminal, p, c.outputMode)
	})
	if !srcCP437 && c.outputMode == ansi.OutputModeCP437 {
		out = newTeaOutputWriter(c.terminal, c.outputMode)
	}
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		buf := make([]byte, 4096)
		for {
			k, rerr := stream.Read(buf)
			if k > 0 {
				_, _ = out.Write(buf[:k])
			}
			if rerr != nil {
				return
			}
		}
	}()

	ih := getSessionIH(c.s)
	defer c.suspendIdle(ih)()
	typeIn, chatting := false, false
	cmd := func(ct admin.CommandType, payload map[string]any) error {
		_, err := con.ExecuteAs(sysop, admin.AdminCommand{Command: ct, NodeID: n.NodeID, ConnectedAt: n.ConnectedAt, Payload: payload})
		return err
	}
	status := func(msg string) { c.w("\x1b[s\x1b[1;1H\x1b[K" + msg + "|07\x1b[u") }
	toggleChat := func() {
		if chatting {
			if err := cmd(admin.CommandChat, map[string]any{"start": false}); err != nil {
				status("|12chat: " + sysopSafe(err.Error()))
				return
			}
			chatting = false
			status("|08[|15Snoop|08] |07chat ended")
			return
		}
		if !typeIn {
			if err := cmd(admin.CommandTypeIn, map[string]any{"on": true}); err == nil {
				typeIn = true
			}
		}
		if err := cmd(admin.CommandChat, map[string]any{"start": true}); err != nil {
			status("|12chat: " + sysopSafe(err.Error()))
			return
		}
		chatting = true
		status("|08[|15Snoop|08] |10chat requested|08 - your keys go to the caller (^Q detaches)")
	}
	if chat {
		toggleChat()
	}
	var readErr error
	buf := make([]byte, 64)
loop:
	for {
		k, rerr := ih.ReadUntil(buf, ended)
		if rerr != nil {
			if !errors.Is(rerr, editor.ErrReadStopped) {
				readErr = rerr
			}
			break
		}
		key := buf[:k]
		switch {
		case k == 1 && key[0] == 0x11: // Ctrl-Q
			break loop
		case k == 1 && key[0] == 0x1B && !typeIn:
			break loop
		case k == 1 && key[0] == 0x14: // Ctrl-T
			on := !typeIn
			if err := cmd(admin.CommandTypeIn, map[string]any{"on": on}); err != nil {
				status("|12type-in: " + sysopSafe(err.Error()))
				continue
			}
			typeIn = on
			if on {
				status("|08[|15Snoop|08] |10type-in ON|08 - keys go to the caller, ^T again to stop")
			} else {
				status("|08[|15Snoop|08] |07type-in off")
			}
		case k == 1 && key[0] == 0x03: // Ctrl-C
			toggleChat()
		default:
			if typeIn {
				_, _ = stream.Write(key)
			}
		}
	}
	if chatting {
		_ = cmd(admin.CommandChat, map[string]any{"start": false})
	}
	if typeIn {
		_ = cmd(admin.CommandTypeIn, map[string]any{"on": false})
	}
	_ = stream.Close()
	<-ended
	if readErr != nil {
		return readErr
	}
	c.w("\x1b[0m" + ansi.ClearScreen() + fmt.Sprintf("|07Snoop of node %d ended.\r\n", n.NodeID))
	return c.sysopPause()
}

// recentEvents returns the admin server's recent event ring (oldest first)
// without waiting for new ones.
func recentEvents(con SysopConsole) []admin.Event {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch := con.Subscribe(ctx)
	var out []admin.Event
	for {
		select {
		case ev, ok := <-ch:
			if !ok {
				return out
			}
			out = append(out, ev)
		case <-time.After(50 * time.Millisecond):
			return out
		}
	}
}

// pendingPages works out from the event ring which nodes have a page
// waiting: a page not since cleared, from a node still on.
func pendingPages(events []admin.Event, nodes []admin.NodeState) []admin.Event {
	open := map[int]admin.Event{}
	for _, ev := range events {
		switch ev.Type {
		case admin.EventPage:
			open[ev.NodeID] = ev
		case admin.EventPageCleared, admin.EventCallerDisconnected:
			delete(open, ev.NodeID)
		}
	}
	on := map[int]bool{}
	for _, n := range nodes {
		on[n.NodeID] = true
	}
	var out []admin.Event
	for id, ev := range open {
		if on[id] {
			out = append(out, ev)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time.Before(out[j].Time) })
	return out
}

// runSysopPages lists callers waiting on a sysop page and answers one by
// opening chat with them (RUN:SYSOPPAGES).
func runSysopPages(c *cmdCtx, _ string) (*user.User, string, error) {
	if !c.sysopOnly() {
		return nil, "", nil
	}
	c.sysopHeader("SysOp Pages")
	con := c.sysopConsole()
	if con == nil {
		return nil, "", c.sysopPause()
	}
	nodes := sysopNodes(con)
	pages := pendingPages(recentEvents(con), nodes)
	if len(pages) == 0 {
		c.w("|07No callers are waiting on a page.\r\n")
		return nil, "", c.sysopPause()
	}
	c.w("|08 Node  Handle               Paged     Reason|07\r\n")
	for _, p := range pages {
		c.w(fmt.Sprintf(" |15%4d  |11%s |07%s |03%s|07\r\n", p.NodeID, sysopSafe(fitText(p.Handle, 20)),
			fitText(p.Time.Format("03:04pm"), 9), sysopSafe(fitText(p.Message, 40))))
	}
	answer, err := c.sysopAsk("\r\n|15Answer which node |08(Enter for none)|15: |07", 4)
	if err != nil || answer == "" {
		return nil, "", err
	}
	id, _ := strconv.Atoi(answer)
	for _, n := range nodes {
		if n.NodeID == id && n.NodeID != c.nodeNumber {
			return nil, "", c.snoopNode(con, n, true)
		}
	}
	c.w("|12No page from node " + sysopSafe(answer) + ".|07\r\n")
	return nil, "", c.sysopPause()
}

// alertLabel names an event kind for the alerts list, or "" for the routine
// node changes it leaves out.
func alertLabel(t admin.EventType) (label, color string) {
	switch t {
	case admin.EventUserNew:
		return "NEW USER", "|10"
	case admin.EventFileUpload:
		return "UPLOAD", "|11"
	case admin.EventFeedback:
		return "FEEDBACK", "|13"
	case admin.EventDoorStart:
		return "DOOR", "|03"
	case admin.EventDoorEnd:
		return "DOOR END", "|03"
	case admin.EventBoardError:
		return "ERROR", "|12"
	case admin.EventSchedFailed:
		return "EVENT FAIL", "|12"
	case admin.EventPage:
		return "PAGE", "|14"
	case admin.EventPageCleared:
		return "PAGE DONE", "|06"
	case admin.EventNodeKicked:
		return "KICKED", "|12"
	case admin.EventCallerLoggedIn:
		return "LOGIN", "|07"
	case admin.EventChatState:
		return "CHAT", "|05"
	}
	return "", ""
}

// runSysopAlerts shows the recent sysop alerts (new users, uploads, feedback,
// doors, errors, failed events, pages), then any queued login notices
// (RUN:SYSOPALERTS).
func runSysopAlerts(c *cmdCtx, args string) (*user.User, string, error) {
	if !c.sysopOnly() {
		return nil, "", nil
	}
	c.sysopHeader("Recent Alerts")
	if con := c.sysopConsole(); con != nil {
		var shown []admin.Event
		for _, ev := range recentEvents(con) {
			if l, _ := alertLabel(ev.Type); l != "" {
				shown = append(shown, ev)
			}
		}
		room := c.termHeight - 5
		if room < 5 {
			room = 5
		}
		if len(shown) > room {
			shown = shown[len(shown)-room:]
		}
		if len(shown) == 0 {
			c.w("|07No alerts since the board started.\r\n")
		}
		width := c.sysopWidth()
		for _, ev := range shown {
			label, color := alertLabel(ev.Type)
			who := ev.Handle
			if ev.NodeID > 0 {
				who = fmt.Sprintf("%d:%s", ev.NodeID, who)
			}
			line := fmt.Sprintf("|08%s %s%s |11%s |07%s", ev.Time.Format("01/02 03:04pm"), color, fitText(label, 10),
				sysopSafe(fitText(who, 16)), sysopSafe(ansi.TruncateRunes(strings.ReplaceAll(ev.Message, "\n", " "), width-45, "~")))
			c.w(line + "|07\r\n")
		}
	}
	if err := c.sysopPause(); err != nil {
		return nil, "", err
	}
	return runSysopNotices(c, args)
}
