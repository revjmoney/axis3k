package menu

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/admin"
	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/terminalio"
)

// SysopConsole is the part of the WFC admin server the in-BBS SysOp menu
// uses: the live snapshot (nodes, scheduled events), the event ring (pages,
// alerts) and node commands (kick, type-in, chat). *admin.Server is one.
type SysopConsole interface {
	Snapshot() *admin.SystemSnapshot
	Subscribe(ctx context.Context) <-chan admin.Event
	ExecuteAs(sysop string, cmd admin.AdminCommand) (*admin.Result, error)
}

// w writes pipe-coded text to the caller.
func (c *cmdCtx) w(pipe string) {
	_ = terminalio.WriteProcessedBytes(c.terminal, ansi.ReplacePipeCodes([]byte(pipe)), c.outputMode)
}

// sysopOnly reports whether the caller is a full SysOp, and tells anyone
// else they are not.
func (c *cmdCtx) sysopOnly() bool {
	if c.currentUser == nil {
		return false
	}
	acs := fmt.Sprintf("S%d", c.e.GetServerConfig().SysOpLevel)
	if checkACS(acs, c.currentUser, c.s, c.terminal, c.sessionStartTime) {
		return true
	}
	c.w("\r\n|12Access denied.|07\r\n")
	uiPause(time.Second)
	return false
}

// sysopWidth is the caller's screen width, at most 80.
func (c *cmdCtx) sysopWidth() int {
	w := c.termWidth
	if w <= 0 || w > 80 {
		w = 80
	}
	return w
}

// sysopHeader clears the screen and draws an AXiS/3K SysOp title bar.
func (c *cmdCtx) sysopHeader(title string) {
	w := c.sysopWidth()
	left := "|09\u2500\u2500|08[ |15AXiS|11/|153K |03SysOp |08\u00bb |11" + title + " |08]"
	used := len([]rune("──[ AXiS/3K SysOp » " + title + " ]"))
	fill := w - 1 - used
	if fill < 0 {
		fill = 0
	}
	c.w(ansi.ClearScreen() + left + "|09" + strings.Repeat("\u2500", fill) + "|07\r\n")
}

// sysopPause shows the board's pause prompt.
func (c *cmdCtx) sysopPause() error {
	prompt := c.e.Strings().PauseString
	if prompt == "" {
		prompt = "\r\n|07Press |15[ENTER]|07 to continue... "
	}
	return c.e.writeCenteredPausePrompt(c.s, c.terminal, prompt, c.outputMode, c.termWidth, c.termHeight)
}

// sysopAsk shows prompt and reads a line of at most max characters.
func (c *cmdCtx) sysopAsk(prompt string, max int) (string, error) {
	c.w(prompt)
	line, err := readLineFromSessionIHMax(c.s, c.terminal, max)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

// sysopYesNo asks a yes/no question with the board's lightbar prompt.
func (c *cmdCtx) sysopYesNo(question string, defYes bool) (bool, error) {
	return c.e.PromptYesNoString(c.s, c.terminal, question, c.outputMode, c.nodeNumber, c.termWidth, c.termHeight, defYes)
}

// sysopName is the identity this SysOp uses for node commands and snoop:
// unique per node, so the WFC console and a SysOp on another node are
// never mistaken for this one.
func (c *cmdCtx) sysopName() string {
	return fmt.Sprintf("%s@node%d", c.currentUser.Handle, c.nodeNumber)
}

// boardRoot is the board folder (the one holding configs/), absolute.
func (c *cmdCtx) boardRoot() string {
	abs, err := filepath.Abs(c.e.RootConfigPath)
	if err != nil {
		abs = c.e.RootConfigPath
	}
	return filepath.Dir(abs)
}

// boardPath resolves a board-relative path (as config.json gives them).
func (c *cmdCtx) boardPath(p string) string {
	if p == "" || filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(c.boardRoot(), p)
}

// boardDataDir is the board's data folder, absolute.
func (c *cmdCtx) boardDataDir() string {
	d := c.e.GetServerConfig().DataDir
	if d == "" {
		d = "data"
	}
	return c.boardPath(d)
}

// boardProgram is the path of one of the board's own programs (vision3,
// helper, v3mail ...) in the board folder.
func (c *cmdCtx) boardProgram(name string) string {
	p := filepath.Join(c.boardRoot(), name)
	if _, err := os.Stat(p); err != nil {
		if _, err := os.Stat(p + ".exe"); err == nil {
			return p + ".exe"
		}
	}
	return p
}

// sysopConsole is the board's live console, or nil with a note to the
// caller when there is none.
func (c *cmdCtx) sysopConsole() SysopConsole {
	if con := c.e.shared().SysopConsole; con != nil {
		return con
	}
	if con := c.e.SysopConsole; con != nil {
		return con
	}
	c.w("|12Live node control is not available on this board process.|07\r\n")
	return nil
}

// fitText cuts s to n columns, padding it with spaces to exactly n.
func fitText(s string, n int) string {
	if n <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) > n {
		if n > 1 {
			return string(r[:n-1]) + "~"
		}
		return string(r[:n])
	}
	return s + strings.Repeat(" ", n-len(r))
}

// shortDuration shows d as "2h05m", "14m" or "40s".
func shortDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	switch {
	case d >= time.Hour:
		return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
	case d >= time.Minute:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	default:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
}

// sysopSafe keeps text shown as data from being read as pipe colour codes.
func sysopSafe(s string) string {
	return strings.ReplaceAll(s, "|", "\u2502")
}
