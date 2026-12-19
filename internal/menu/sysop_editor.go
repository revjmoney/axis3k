package menu

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/editor"
	"github.com/ViSiON-3/vision-3-bbs/internal/sysoptools"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
	"github.com/ViSiON-3/vision-3-bbs/internal/winch"
)

// sysopEditorSpec names an in-process Bubble Tea board editor.
type sysopEditorSpec struct {
	title string
	open  func(*sysoptools.Board) (tea.Model, error)
}

var sysopEditors = map[string]sysopEditorSpec{
	"config":   {title: "Board Configuration (config)", open: (*sysoptools.Board).ConfigEditor},
	"ue":       {title: "User Editor (ue)", open: (*sysoptools.Board).UserEditor},
	"strings":  {title: "String Editor (strings)", open: (*sysoptools.Board).StringEditor},
	"menuedit": {title: "Menu Editor (menuedit)", open: (*sysoptools.Board).MenuEditor},
	"flagedit": {title: "Named Flags Editor (flagedit)", open: (*sysoptools.Board).FlagEditor},
}

// runSysopEditor opens one of the board's Bubble Tea editors inside the
// caller's session (RUN:SYSOPEDITOR <config|ue|strings|menuedit|flagedit>).
// It is gated by S255 and the ask-every-time SysOp terminal password.
func runSysopEditor(c *cmdCtx, args string) (*user.User, string, error) {
	if !c.sysopOnly() {
		return nil, "", nil
	}
	name := strings.ToLower(strings.TrimSpace(args))
	spec, ok := sysopEditors[name]
	if !ok {
		c.w("\r\n|12Unknown editor: " + sysopSafe(name) + "|07\r\n")
		uiPause(time.Second)
		return nil, "", nil
	}
	unlocked, err := c.sysopTerminalUnlock("Open " + spec.title)
	if err != nil || !unlocked {
		return nil, "", err
	}
	b, err := sysoptools.Open(c.boardRoot())
	if err != nil {
		c.w("\r\n|12Cannot open board folder: " + sysopSafe(err.Error()) + "|07\r\n")
		return nil, "", c.sysopPause()
	}
	// StringEditor and MenuEditor call ansi.SetColorSlotDefaults for the
	// board's own theme; put the executor's slot defaults back afterward.
	defer c.e.shared().applyColorSlotDefaults()

	model, err := spec.open(b)
	if err != nil {
		slog.Error("sysop editor failed to open", "editor", name, "node", c.nodeNumber, "error", err)
		c.w("\r\n|12Cannot open " + spec.title + ": " + sysopSafe(err.Error()) + "|07\r\n")
		return nil, "", c.sysopPause()
	}
	slog.Info("sysop editor opened", "editor", name, "node", c.nodeNumber, "handle", c.currentUser.Handle)
	runErr := c.runBubbleTea(model)
	slog.Info("sysop editor closed", "editor", name, "node", c.nodeNumber, "handle", c.currentUser.Handle, "error", runErr)
	// Restore normal cursor and colours, then clear so the menu redraws clean.
	c.w("\x1b[0m\x1b[?25h" + ansi.ClearScreen())
	if isSessionEnd(runErr) {
		return nil, "", runErr
	}
	if runErr != nil && !errors.Is(runErr, tea.ErrProgramKilled) {
		c.w("|12Editor exited with an error: " + sysopSafe(runErr.Error()) + "|07\r\n")
		return nil, "", c.sysopPause()
	}
	return nil, "", nil
}

// suspendIdle lifts the session idle timeout and time limit while a sysop
// works in a full-screen tool, and returns the function that restores them.
func (c *cmdCtx) suspendIdle(ih *editor.InputHandler) func() {
	restoreDeadline := ih.SuspendSessionDeadline()
	d, ok := sessionIdleTimeouts.Load(c.s)
	if ok {
		ih.SetSessionIdleTimeout(0)
	}
	return func() {
		if ok {
			ih.SetSessionIdleTimeout(d.(time.Duration))
		}
		restoreDeadline()
	}
}

// isSessionEnd reports whether err means the caller is gone (or timed out),
// which the menu loop turns into a logoff.
func isSessionEnd(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, editor.ErrIdleTimeout) || errors.Is(err, context.Canceled)
}

// runBubbleTea runs model on the caller's session, reading through the
// session's single InputHandler (so returning to the menu never leaves two
// readers racing on s) and translating UTF-8 output to CP437 when the
// caller's terminal is in CP437 mode.
func (c *cmdCtx) runBubbleTea(model tea.Model) error {
	ih := getSessionIH(c.s)
	in := newTeaIHReader(ih)
	defer in.Stop()
	// A sysop at work in an editor is not idle and has no time limit.
	defer c.suspendIdle(ih)()
	// The editors style with lipgloss, whose default renderer looks at the
	// server's own stdout (a log pipe, so no colour). Draw for an ANSI
	// BBS terminal: the 16 DOS colours the editors are designed in.
	lipgloss.SetColorProfile(termenv.ANSI)
	lipgloss.SetHasDarkBackground(true)

	out := newTeaOutputWriter(c.terminal, c.outputMode)
	w, h := c.termWidth, c.termHeight
	if w <= 0 {
		w = 80
	}
	if h <= 0 {
		h = 24
	}
	ctx, cancel := context.WithCancel(c.s.Context())
	defer cancel()

	p := tea.NewProgram(
		&teaSizedModel{inner: model, width: w, height: h, onQuit: in.Stop},
		tea.WithContext(ctx),
		tea.WithInput(in),
		tea.WithOutput(out),
		tea.WithAltScreen(),
		tea.WithoutSignalHandler(),
		tea.WithoutBracketedPaste(),
	)

	// Forward live window resizes to the editor while it runs.
	winCh, stopWin := winch.Subscribe(c.s)
	done := make(chan struct{})
	if winCh != nil {
		go func() {
			defer stopWin()
			for {
				select {
				case <-done:
					return
				case win, ok := <-winCh:
					if !ok {
						return
					}
					if win.Width > 0 && win.Height > 0 {
						p.Send(tea.WindowSizeMsg{Width: win.Width, Height: win.Height})
					}
				}
			}
		}()
	} else if stopWin != nil {
		defer stopWin()
	}

	_, err := p.Run()
	close(done)
	in.Stop()
	out.Flush()
	if inErr := in.Err(); inErr != nil {
		return inErr
	}
	if c.s.Context().Err() != nil {
		return io.EOF // the caller hung up mid-edit
	}
	return err
}

// teaSizedModel sends the session's initial terminal size into inner's Init
// so Bubble Tea models that wait for WindowSizeMsg draw at once without a
// local TTY to query.
//
// It also watches inner's commands for tea.Quit and calls onQuit as the quit
// is issued, so the session input is released before Bubble Tea's input
// reader would otherwise wait out its cancel timeout (and so no keypress
// typed after the editor closes is taken by it).
type teaSizedModel struct {
	inner  tea.Model
	width  int
	height int
	onQuit func()
}

func (m *teaSizedModel) Init() tea.Cmd {
	w, h := m.width, m.height
	return tea.Batch(m.wrap(m.inner.Init()), func() tea.Msg {
		return tea.WindowSizeMsg{Width: w, Height: h}
	})
}

func (m *teaSizedModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	inner, cmd := m.inner.Update(msg)
	m.inner = inner
	return m, m.wrap(cmd)
}

// wrap runs cmd and notes a quit inside it, batches included. A window
// title change is dropped: a BBS terminal has no title bar to set.
func (m *teaSizedModel) wrap(cmd tea.Cmd) tea.Cmd {
	if cmd == nil {
		return nil
	}
	return func() tea.Msg {
		msg := cmd()
		switch v := msg.(type) {
		case tea.QuitMsg:
			if m.onQuit != nil {
				m.onQuit()
			}
			return msg
		case tea.BatchMsg:
			out := make(tea.BatchMsg, 0, len(v))
			for _, c := range v {
				if wc := m.wrap(c); wc != nil {
					out = append(out, wc)
				}
			}
			return out
		}
		if fmt.Sprintf("%T", msg) == "tea.setWindowTitleMsg" {
			return nil
		}
		return msg
	}
}

func (m *teaSizedModel) View() string { return m.inner.View() }

// teaIHReader adapts a session's InputHandler to io.Reader for Bubble Tea.
// Stop closes stopCh, which interrupts ih.ReadUntil without taking bytes
// that belong to the menu after the editor exits.
type teaIHReader struct {
	ih   *editor.InputHandler
	stop chan struct{}
	once sync.Once
	mu   sync.Mutex
	err  error
}

func newTeaIHReader(ih *editor.InputHandler) *teaIHReader {
	return &teaIHReader{ih: ih, stop: make(chan struct{})}
}

func (r *teaIHReader) Stop() { r.once.Do(func() { close(r.stop) }) }

func (r *teaIHReader) Err() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.err
}

func (r *teaIHReader) Read(p []byte) (int, error) {
	n, err := r.ih.ReadUntil(p, r.stop)
	if errors.Is(err, editor.ErrReadStopped) {
		return 0, io.EOF
	}
	if err != nil {
		r.mu.Lock()
		if r.err == nil {
			r.err = err
		}
		r.mu.Unlock()
	}
	return n, err
}

// teaOutputWriter turns Bubble Tea's UTF-8 output into CP437 bytes when mode
// is OutputModeCP437, leaving ANSI escape sequences untouched and buffering
// any escape sequence or multi-byte UTF-8 rune split across two Write calls.
// It also expands bare LF to CRLF, because SSH/telnet sessions run raw.
type teaOutputWriter struct {
	w      io.Writer
	cp437  bool
	tail   []byte
	lastCR bool
}

func newTeaOutputWriter(w io.Writer, mode ansi.OutputMode) *teaOutputWriter {
	return &teaOutputWriter{w: w, cp437: mode == ansi.OutputModeCP437}
}

func (o *teaOutputWriter) Write(p []byte) (int, error) {
	if !o.cp437 {
		out := o.expandCRLF(p)
		_, err := o.w.Write(out)
		if err != nil {
			return 0, err
		}
		return len(p), nil
	}
	buf := p
	if len(o.tail) > 0 {
		buf = append(o.tail, p...)
		o.tail = nil
	}
	out, tail := convertTeaToCP437(buf, &o.lastCR)
	if len(tail) > 0 {
		o.tail = append([]byte(nil), tail...)
	}
	if len(out) > 0 {
		if _, err := o.w.Write(out); err != nil {
			return 0, err
		}
	}
	return len(p), nil
}

// Flush writes any incomplete tail left when the editor ends.
func (o *teaOutputWriter) Flush() {
	if len(o.tail) > 0 {
		_, _ = o.w.Write(o.tail)
		o.tail = nil
	}
}

func (o *teaOutputWriter) expandCRLF(p []byte) []byte {
	out := make([]byte, 0, len(p))
	for _, b := range p {
		if b == '\n' && !o.lastCR {
			out = append(out, '\r')
		}
		out = append(out, b)
		o.lastCR = b == '\r'
	}
	return out
}

// convertTeaToCP437 converts Bubble Tea's UTF-8 + ANSI stream to CP437 bytes,
// keeping ANSI escape sequences intact, turning bare LF into CRLF, and
// returning any unfinished escape sequence or UTF-8 rune as tail.
func convertTeaToCP437(buf []byte, lastCR *bool) (out, tail []byte) {
	out = make([]byte, 0, len(buf))
	i := 0
	for i < len(buf) {
		b := buf[i]
		if b == 0x1B {
			end, complete := ansiEscapeEnd(buf, i)
			if !complete {
				return out, buf[i:]
			}
			out = append(out, buf[i:end]...)
			*lastCR = false
			i = end
			continue
		}
		if b < 0x80 {
			if b == '\n' && !*lastCR {
				out = append(out, '\r')
			}
			out = append(out, b)
			*lastCR = b == '\r'
			i++
			continue
		}
		if !utf8.FullRune(buf[i:]) && len(buf)-i < utf8.UTFMax {
			return out, buf[i:]
		}
		r, size := utf8.DecodeRune(buf[i:])
		out = append(out, runeToCP437(r))
		*lastCR = false
		i += size
	}
	return out, nil
}

// ansiEscapeEnd finds the end of the ANSI escape sequence starting at
// buf[start] == 0x1B. complete is false when the sequence is cut off at the
// end of buf and needs more bytes.
func ansiEscapeEnd(buf []byte, start int) (end int, complete bool) {
	if start+1 >= len(buf) {
		return start, false
	}
	switch buf[start+1] {
	case '[': // CSI: ESC [ params final(0x40..0x7E)
		for i := start + 2; i < len(buf); i++ {
			if buf[i] >= 0x40 && buf[i] <= 0x7E {
				return i + 1, true
			}
			if i-start > 64 {
				return i + 1, true
			}
		}
		return start, false
	case ']': // OSC: ESC ] ... BEL or ST (ESC \)
		for i := start + 2; i < len(buf); i++ {
			if buf[i] == 0x07 {
				return i + 1, true
			}
			if buf[i] == 0x1B && i+1 < len(buf) && buf[i+1] == '\\' {
				return i + 2, true
			}
			if i-start > 256 {
				return i + 1, true
			}
		}
		return start, false
	case '(', ')':
		if start+2 >= len(buf) {
			return start, false
		}
		return start + 3, true
	default:
		return start + 2, true
	}
}

// runeToCP437 maps a non-ASCII Unicode rune to its CP437 byte, falling back
// to ASCII approximations for common UI glyphs that CP437 lacks (rounded box
// corners, ellipses, dashes) rather than '?'.
func runeToCP437(r rune) byte {
	if b, ok := ansi.UnicodeToCP437[r]; ok {
		return b
	}
	switch r {
	case '\u256d': // ╭
		return 0xDA // ┌
	case '\u256e': // ╮
		return 0xBF // ┐
	case '\u256f': // ╯
		return 0xD9 // ┘
	case '\u2570': // ╰
		return 0xC0 // └
	case '\u2013', '\u2014', '\u2501': // – — ━
		return 0xC4 // ─
	case '\u2503': // ┃
		return 0xB3 // │
	case '\u2018', '\u2019':
		return '\''
	case '\u201c', '\u201d':
		return '"'
	case '\u2022': // •
		return 0x07
	case '\u2026': // …
		return '.'
	case '\u2713', '\u2714': // ✓ ✔
		return 0xFB // √
	case '\u2717', '\u2718': // ✗ ✘
		return 'X'
	default:
		return '?'
	}
}
