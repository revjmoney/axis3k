package menu

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/editor"
	"github.com/ViSiON-3/vision-3-bbs/internal/terminalio"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// sysopCommandTimeout bounds a board program the SysOp menu runs for its
// output (doctor).
const sysopCommandTimeout = 3 * time.Minute

// sysopMaxOutput caps how much of a program's output is kept for viewing.
const sysopMaxOutput = 1 << 20

var sysopEscapeSeq = regexp.MustCompile("\x1b\\[[0-9;?]*[ -/]*[@-~]|\x1b\\][^\x07]*\x07|\x1b.")

// plainLines splits program or log output into display lines: escape
// sequences and carriage returns removed, tabs expanded.
func plainLines(out []byte) []string {
	text := sysopEscapeSeq.ReplaceAllString(string(out), "")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	text = strings.ReplaceAll(text, "\t", "    ")
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if len(lines) == 1 && lines[0] == "" {
		return nil
	}
	return lines
}

// lineColor picks a colour for a doctor or log line from its level words.
func lineColor(l string) string {
	u := strings.ToUpper(l)
	switch {
	case strings.Contains(u, "LEVEL=ERROR"), strings.Contains(u, "FAIL"), strings.Contains(u, "[X]"):
		return "\x1b[0;1;31m"
	case strings.Contains(u, "LEVEL=WARN"), strings.Contains(u, "WARN"):
		return "\x1b[0;1;33m"
	case strings.Contains(u, " OK"), strings.Contains(u, "PASS"), strings.Contains(u, "[OK]"):
		return "\x1b[0;32m"
	}
	return "\x1b[0;37m"
}

// sysopViewLines shows lines a screenful at a time: Up/Down, PgUp/PgDn,
// Home/End to move, Q or Esc to leave. atEnd starts at the last page.
func (c *cmdCtx) sysopViewLines(title string, lines []string, atEnd bool) error {
	h := c.termHeight
	if h <= 0 || h > 60 {
		h = 24
	}
	page := h - 3
	if page < 3 {
		page = 3
	}
	width := c.sysopWidth() - 1
	top := 0
	maxTop := len(lines) - page
	if maxTop < 0 {
		maxTop = 0
	}
	if atEnd {
		top = maxTop
	}
	ih := getSessionIH(c.s)
	for {
		c.sysopHeader(title)
		var b strings.Builder
		for i := top; i < top+page && i < len(lines); i++ {
			b.WriteString(lineColor(lines[i]))
			b.WriteString(ansi.TruncateRunes(lines[i], width, ""))
			b.WriteString("\x1b[0m\r\n")
		}
		if len(lines) == 0 {
			b.WriteString("\x1b[0;37m(nothing to show)\r\n")
		}
		_ = terminalio.WriteProcessedBytes(c.terminal, []byte(b.String()), c.outputMode)
		last := top + page
		if last > len(lines) {
			last = len(lines)
		}
		c.w(fmt.Sprintf("\x1b[%d;1H|08[|07%d-%d of %d|08]  |07Up/Dn PgUp/PgDn Home/End  |15Q|07 quit ", h, min(top+1, len(lines)), last, len(lines)))
		key, err := ih.ReadKey()
		if err != nil {
			return err
		}
		switch key {
		case 'q', 'Q', editor.KeyEsc, editor.KeyEnter:
			c.w("\x1b[0m" + ansi.ClearScreen())
			return nil
		case editor.KeyArrowUp, 'k', 'K':
			top--
		case editor.KeyArrowDown, 'j', 'J':
			top++
		case editor.KeyPageUp, 'b', 'B', '-':
			top -= page
		case editor.KeyPageDown, ' ', 'f', 'F', '+':
			top += page
		case editor.KeyHome, 'g':
			top = 0
		case editor.KeyEnd, 'G':
			top = maxTop
		}
		if top < 0 {
			top = 0
		}
		if top > maxTop {
			top = maxTop
		}
	}
}

// runBoardProgram runs one of the board's programs in the board folder and
// returns its combined output.
func (c *cmdCtx) runBoardProgram(name string, args ...string) ([]byte, int, error) {
	prog := c.boardProgram(name)
	if _, err := os.Stat(prog); err != nil {
		return nil, -1, fmt.Errorf("%s not found in the board folder", filepath.Base(prog))
	}
	ctx, cancel := context.WithTimeout(c.s.Context(), sysopCommandTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, prog, args...)
	cmd.Dir = c.boardRoot()
	cmd.Env = append(os.Environ(), "NO_COLOR=1")
	var out limitedBuffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	cmd.WaitDelay = 5 * time.Second
	err := cmd.Run()
	code := 0
	if cmd.ProcessState != nil {
		code = cmd.ProcessState.ExitCode()
	}
	if ctx.Err() != nil {
		return out.Bytes(), code, fmt.Errorf("stopped after %s", sysopCommandTimeout)
	}
	if _, isExit := err.(*exec.ExitError); isExit {
		err = nil // a non-zero exit is a report, not a failure to run
	}
	return out.Bytes(), code, err
}

// limitedBuffer keeps the first sysopMaxOutput bytes written to it.
type limitedBuffer struct{ bytes.Buffer }

func (l *limitedBuffer) Write(p []byte) (int, error) {
	if room := sysopMaxOutput - l.Len(); room > 0 {
		if len(p) > room {
			_, _ = l.Buffer.Write(p[:room])
		} else {
			_, _ = l.Buffer.Write(p)
		}
	}
	return len(p), nil
}

// runSysopDoctor runs "vision3 doctor" and shows its report (RUN:SYSOPDOCTOR).
func runSysopDoctor(c *cmdCtx, _ string) (*user.User, string, error) {
	if !c.sysopOnly() {
		return nil, "", nil
	}
	c.sysopHeader("Board Doctor")
	c.w("|07Running |15vision3 doctor|07 ...\r\n")
	out, code, err := c.runBoardProgram("vision3", "doctor")
	slog.Info("sysop menu ran doctor", "node", c.nodeNumber, "handle", c.currentUser.Handle, "exit", code, "error", err)
	lines := plainLines(out)
	if err != nil {
		lines = append(lines, "", "ERROR: "+err.Error())
	}
	lines = append(lines, "", fmt.Sprintf("doctor exit code %d", code))
	return nil, "", c.sysopViewLines("Board Doctor", lines, false)
}

// runSysopDoctorFix previews the doctor's safe repairs, then applies them on
// an explicit yes (RUN:SYSOPDOCTORFIX).
func runSysopDoctorFix(c *cmdCtx, _ string) (*user.User, string, error) {
	if !c.sysopOnly() {
		return nil, "", nil
	}
	c.sysopHeader("Board Doctor: Repairs")
	c.w("|07Previewing |15vision3 doctor --fix --dry-run|07 ...\r\n")
	out, code, err := c.runBoardProgram("vision3", "doctor", "--fix", "--dry-run")
	lines := plainLines(out)
	if err != nil {
		lines = append(lines, "", "ERROR: "+err.Error())
	}
	lines = append(lines, "", fmt.Sprintf("dry run exit code %d - nothing has been changed yet", code))
	if verr := c.sysopViewLines("Doctor Repairs (preview)", lines, false); verr != nil {
		return nil, "", verr
	}
	if err != nil {
		return nil, "", nil
	}
	c.sysopHeader("Board Doctor: Repairs")
	yes, yerr := c.sysopYesNo("Apply these safe repairs now?", false)
	if yerr != nil || !yes {
		return nil, "", yerr
	}
	c.w("\r\n|07Running |15vision3 doctor --fix|07 ...\r\n")
	out, code, err = c.runBoardProgram("vision3", "doctor", "--fix")
	slog.Info("sysop menu applied doctor repairs", "node", c.nodeNumber, "handle", c.currentUser.Handle, "exit", code, "error", err)
	lines = plainLines(out)
	if err != nil {
		lines = append(lines, "", "ERROR: "+err.Error())
	}
	lines = append(lines, "", fmt.Sprintf("doctor --fix exit code %d", code))
	return nil, "", c.sysopViewLines("Doctor Repairs (applied)", lines, true)
}

// sysopLogTail is how much of the end of the log file is read.
const sysopLogTail = 512 << 10

// readLogTail reads the last sysopLogTail bytes of path, dropping a partial
// first line.
func readLogTail(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }() // read-only
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	start := st.Size() - sysopLogTail
	if start < 0 {
		start = 0
	}
	if _, err := f.Seek(start, io.SeekStart); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	if start > 0 {
		if i := bytes.IndexByte(data, '\n'); i >= 0 {
			data = data[i+1:]
		}
	}
	return data, nil
}

// runSysopLogs shows the end of data/logs/vision3.log, optionally filtered
// (RUN:SYSOPLOGS).
func runSysopLogs(c *cmdCtx, _ string) (*user.User, string, error) {
	if !c.sysopOnly() {
		return nil, "", nil
	}
	dir := c.e.GetServerConfig().Logging.Dir
	if dir == "" {
		dir = filepath.Join("data", "logs")
	}
	path := filepath.Join(c.boardPath(dir), "vision3.log")
	c.sysopHeader("Board Log")
	c.w("|07Log: |15" + sysopSafe(path) + "|07\r\n")
	filter, err := c.sysopAsk("|07Show only lines containing |08(Enter = everything)|07: |15", 40)
	if err != nil {
		return nil, "", err
	}
	data, rerr := readLogTail(path)
	if rerr != nil {
		c.w("\r\n|12Cannot read the log: " + sysopSafe(rerr.Error()) + "|07\r\n")
		return nil, "", c.sysopPause()
	}
	lines := plainLines(data)
	if filter != "" {
		want := strings.ToLower(filter)
		kept := lines[:0]
		for _, l := range lines {
			if strings.Contains(strings.ToLower(l), want) {
				kept = append(kept, l)
			}
		}
		lines = kept
	}
	title := "Board Log"
	if filter != "" {
		title += " (" + filter + ")"
	}
	return nil, "", c.sysopViewLines(title, lines, true)
}

// touchFile creates path or bumps its modification time.
func touchFile(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	now := time.Now()
	return os.Chtimes(path, now, now)
}

// runSysopReload asks the running board to re-read its configuration
// (RUN:SYSOPRELOAD), and optionally to apply deferred structural changes
// at once.
func runSysopReload(c *cmdCtx, _ string) (*user.User, string, error) {
	if !c.sysopOnly() {
		return nil, "", nil
	}
	c.sysopHeader("Reload Configuration")
	if err := config.TouchReloadSentinel(c.e.RootConfigPath); err != nil {
		c.w("|12Could not signal a reload: " + sysopSafe(err.Error()) + "|07\r\n")
		return nil, "", c.sysopPause()
	}
	slog.Info("sysop menu requested config reload", "node", c.nodeNumber, "handle", c.currentUser.Handle)
	c.w("|10Reload requested.|07 The board re-reads its configuration within a few seconds.\r\n")
	if con := c.e.shared().SysopConsole; con != nil {
		if snap := con.Snapshot(); snap != nil && len(snap.PendingReloads) > 0 {
			c.w("|14Waiting for an idle board: |07" + sysopSafe(strings.Join(snap.PendingReloads, ", ")) + "\r\n")
		}
	}
	c.w("\r\n|08Structural changes (file areas and similar) normally wait until nobody is on.|07\r\n")
	force, err := c.sysopYesNo("Apply deferred structural changes right now?", false)
	if err != nil {
		return nil, "", err
	}
	if force {
		if err := touchFile(config.ReloadForceSentinelPath(c.e.RootConfigPath)); err != nil {
			c.w("|12Could not force the reload: " + sysopSafe(err.Error()) + "|07\r\n")
		} else {
			slog.Info("sysop menu forced deferred config reload", "node", c.nodeNumber, "handle", c.currentUser.Handle)
			c.w("|10Forced reload requested.|07\r\n")
		}
	}
	return nil, "", c.sysopPause()
}
