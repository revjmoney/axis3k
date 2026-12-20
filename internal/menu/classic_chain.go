package menu

import (
	"strings"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
	"github.com/gliderlabs/ssh"
	"golang.org/x/term"
)

// ViSiON/2 let one menu command run several commands in turn, separated by
// semicolons ("^L;CM;^P;^$MESSAGE"). AXiS/3K does the same with its own
// actions: a CMD such as "RUN:CLEARSCREEN;RUN:SHOWSTATS;GOTO:MSGMENU" runs
// each part in order. The chain is split only when every part is an action
// (GOTO:, RUN:, DOOR:, DOORMENU or LOGOFF), so a single command whose
// argument happens to hold a semicolon keeps working as before.

// SplitActionChain returns the actions of a chained CMD, or nil when action
// is not a chain.
func SplitActionChain(action string) []string {
	if !strings.Contains(action, ";") {
		return nil
	}
	var parts []string
	for _, p := range strings.Split(action, ";") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if !isChainAction(p) {
			return nil
		}
		parts = append(parts, p)
	}
	if len(parts) < 2 {
		return nil
	}
	return parts
}

func isChainAction(p string) bool {
	u := strings.ToUpper(p)
	if u == "LOGOFF" || u == "DOORMENU" {
		return true
	}
	for _, pre := range []string{"GOTO:", "RUN:", "DOOR:", "DOORMENU:"} {
		if strings.HasPrefix(u, pre) && len(u) > len(pre) {
			return true
		}
	}
	return false
}

// executeActionChain runs action, which may be a semicolon chain. A GOTO or
// LOGOFF ends the chain, as ViSiON/2's ^$ left the command. A part that
// fails ends it too, and the failure is reported. When the command itself
// asks to go somewhere (a RUN: returning GOTO:), that request is kept and
// the rest of the chain is dropped.
func (e *MenuExecutor) executeActionChain(action string, s ssh.Session, terminal *term.Terminal, userManager *user.UserMgr, currentUser *user.User, nodeNumber int, sessionStartTime time.Time, outputMode ansi.OutputMode, termWidth int, termHeight int) (string, string, *user.User, bool) {
	parts := SplitActionChain(action)
	if parts == nil {
		return e.executeCommandAction(action, s, terminal, userManager, currentUser, nodeNumber, sessionStartTime, outputMode, termWidth, termHeight)
	}
	u := currentUser
	for _, p := range parts {
		at, next, res, failed := e.executeCommandAction(p, s, terminal, userManager, u, nodeNumber, sessionStartTime, outputMode, termWidth, termHeight)
		if res != nil {
			u = res
		}
		if failed || at == "GOTO" || at == "LOGOFF" {
			return at, next, u, failed
		}
	}
	return "CONTINUE", "", u, false
}
