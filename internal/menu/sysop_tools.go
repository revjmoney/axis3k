package menu

import (
	"log/slog"
	"strings"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/sysoptools"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// sysopToolKeys maps RUN:SYSOPTOOL names to the WFC Sysop Tools utility
// keys (sysoptools.Board.Utilities).
var sysopToolKeys = map[string]rune{
	"fileimport":       'I',
	"radnet":           'R',
	"axisimport-users": 'A',
	"axisimport-msgs":  'G',
	"v3mail-fix":       'X',
	"sshkeys":          'K',
}

// runSysopTool runs one of the WFC's board utilities in the caller's session
// (RUN:SYSOPTOOL <radnet|v3mail-fix|axisimport-users|axisimport-msgs|sshkeys>):
// the same form, dry run first where the tool has one, and live output.
func runSysopTool(c *cmdCtx, args string) (*user.User, string, error) {
	if !c.sysopOnly() {
		return nil, "", nil
	}
	name := strings.ToLower(strings.TrimSpace(args))
	key, ok := sysopToolKeys[name]
	if !ok {
		c.w("\r\n|12Unknown tool: " + sysopSafe(name) + "|07\r\n")
		uiPause(time.Second)
		return nil, "", nil
	}
	b, err := sysoptools.Open(c.boardRoot())
	if err != nil {
		c.w("\r\n|12Cannot open board folder: " + sysopSafe(err.Error()) + "|07\r\n")
		return nil, "", c.sysopPause()
	}
	var tool *sysoptools.NamedUtility
	for _, nu := range b.Utilities() {
		if nu.Key == key {
			nu := nu
			tool = &nu
			break
		}
	}
	if tool == nil {
		c.w("\r\n|12That tool is not available on this board.|07\r\n")
		return nil, "", c.sysopPause()
	}
	if name == "axisimport-users" {
		c.sysopHeader(tool.Label)
		c.w("|14Warning:|07 the AXIS users import rewrites |15data/users/users.json|07.\r\n" +
			"|07While the board is running, callers logging on can write that file too.\r\n" +
			"|07Back users.json up first, and import when nobody else is online\r\n" +
			"|07(better: with the board stopped, from the WFC or the command line).\r\n\r\n")
		goOn, err := c.sysopYesNo("Run the AXIS users import now?", false)
		if err != nil || !goOn {
			return nil, "", err
		}
	}
	slog.Info("sysop tool opened", "tool", name, "node", c.nodeNumber, "handle", c.currentUser.Handle)
	runErr := c.runBubbleTea(b.RunnerModel(tool.U))
	slog.Info("sysop tool closed", "tool", name, "node", c.nodeNumber, "handle", c.currentUser.Handle, "error", runErr)
	c.w("\x1b[0m\x1b[?25h" + ansi.ClearScreen())
	if isSessionEnd(runErr) {
		return nil, "", runErr
	}
	return nil, "", nil
}
