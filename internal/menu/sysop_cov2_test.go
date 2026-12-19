package menu

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"time"

	"golang.org/x/term"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/sysoptools"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

func TestSysopChangePassFlow(t *testing.T) {
	env := sysopCovEnv(t)
	if r := env.runCmd("SYSOPCHPASS", env.sysop, "", "coolsysop\rab\r\r"); !r.has("Too short") {
		t.Errorf("short: %q", r.text())
	}
	if r := env.runCmd("SYSOPCHPASS", env.sysop, "", "coolsysop\rnewpass1\rnewpass2\r\r"); !r.has("do not match") {
		t.Errorf("mismatch: %q", r.text())
	}
	if r := env.runCmd("SYSOPCHPASS", env.sysop, "", "coolsysop\r\x1b"); r.has("Confirm") {
		t.Errorf("esc on new: %q", r.text())
	}
	if r := env.runCmd("SYSOPCHPASS", env.sysop, "", "coolsysop\rnewpass1\r\x1b"); r.has("changed") {
		t.Errorf("esc on confirm: %q", r.text())
	}
	if r := env.runCmd("SYSOPCHPASS", env.sysop, "", "\x1b"); r.has("New password") {
		t.Errorf("esc on current: %q", r.text())
	}
	r := env.runCmd("SYSOPCHPASS", env.sysop, "", "coolsysop\rnewpass1\rnewpass1\r\r")
	if !r.has("Terminal password changed") {
		t.Errorf("change: %q", r.text())
	}
	if ok, err := sysoptools.CheckTerminalPassword(env.cfgDir(), "newpass1"); err != nil || !ok {
		t.Errorf("new password not in effect: %v %v", ok, err)
	}
	// Two wrong tries, then a right one.
	if r := env.runCmd("SYSOPCHPASS", env.sysop, "", "x\ry\rnewpass1\rab\r\r"); !r.has("2 tries left", "1 try left", "Too short") {
		t.Errorf("wrong then right: %q", r.text())
	}
}

func TestSysopTerminalLockout(t *testing.T) {
	env := sysopCovEnv(t)
	r := env.runCmd("SYSOPEDITOR", env.sysop, "config", "a\rb\rc\r")
	if !r.has("PASSWORD PROTECTED", "locked out") {
		t.Errorf("lockout: %q", r.text())
	}
	if r := env.runCmd("SYSOPEDITOR", env.sysop, "flagedit", "coolsysop\r"); !r.has("Too many wrong passwords") {
		t.Errorf("locked: %q", r.text())
	}
}

func TestSysopTerminalUnreadableConfig(t *testing.T) {
	env := sysopCovEnv(t)
	if err := os.WriteFile(filepath.Join(env.cfgDir(), "config.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := env.runCmd("SYSOPEDITOR", env.sysop, "config", "coolsysop\r"); !r.has("could not be read") {
		t.Errorf("bad config: %q", r.text())
	}
}

func TestSysopEditorUnknownAndCancel(t *testing.T) {
	env := sysopCovEnv(t)
	if r := env.runCmd("SYSOPEDITOR", env.sysop, "nope", ""); !r.has("Unknown editor: nope") {
		t.Errorf("unknown: %q", r.text())
	}
	if r := env.runCmd("SYSOPEDITOR", env.sysop, "config", "\x1b"); r.has("Cannot open") {
		t.Errorf("cancel: %q", r.text())
	}
}

func TestSysopEditorsOpenAndQuit(t *testing.T) {
	for _, name := range []string{"flagedit", "strings", "menuedit", "ue", "config"} {
		t.Run(name, func(t *testing.T) {
			env := sysopCovEnv(t)
			if name == "ue" {
				users := filepath.Join(env.root, "data", "users")
				if err := os.MkdirAll(users, 0o755); err != nil {
					t.Fatal(err)
				}
				b, err := os.ReadFile(filepath.Join(env.dataDir(), "users.json"))
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(users, "users.json"), b, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			fn := env.e.RunRegistry["SYSOPEDITOR"]
			out, err := runStaged(env, fn, env.sysop, name, "coolsysop\r", stagedStep{marker: "\x1b[?1049h", cancel: true}, stagedStep{marker: "SlAm eNtEr", end: true})
			if err != nil {
				t.Errorf("err = %v", err)
			}
			if !strings.Contains(out, "PASSWORD PROTECTED") {
				t.Errorf("no gate: %q", out)
			}
		})
	}
}

func TestSysopTools(t *testing.T) {
	env := sysopCovEnv(t)
	if r := env.runCmd("SYSOPTOOL", env.sysop, "zzz", ""); !r.has("Unknown tool: zzz") {
		t.Errorf("unknown: %q", r.text())
	}
	if r := env.runCmd("SYSOPTOOL", env.sysop, "axisimport-users", "N"); !r.has("rewrites") {
		t.Errorf("axis users: %q", r.text())
	}
	fn := env.e.RunRegistry["SYSOPTOOL"]
	for _, name := range []string{"sshkeys", "v3mail-fix"} {
		if _, err := runStaged(env, fn, env.sysop, name, "", stagedStep{marker: "\x1b[?1049h", cancel: true}, stagedStep{marker: "SlAm eNtEr", end: true}); err != nil {
			t.Errorf("%s err = %v", name, err)
		}
	}
}

type quitModel struct{ views int }

func (m *quitModel) Init() tea.Cmd {
	return tea.Batch(tea.SetWindowTitle("x"), func() tea.Msg { return nil })
}
func (m *quitModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if _, ok := msg.(tea.WindowSizeMsg); ok {
		return m, tea.Quit
	}
	return m, nil
}
func (m *quitModel) View() string { m.views++; return "\u256d\u2500\u256e quit \u2713\n" }

func TestRunBubbleTeaQuits(t *testing.T) {
	env := sysopCovEnv(t)
	env.outputMode = ansi.OutputModeCP437
	fn := func(c *cmdCtx, _ string) (*user.User, string, error) {
		c.termWidth, c.termHeight = 0, 0
		return nil, "", c.runBubbleTea(&quitModel{})
	}
	r := env.run(fn, env.sysop, "", "")
	if r.err != nil {
		t.Errorf("err = %v", r.err)
	}
}

func TestTeaSizedModelWrap(t *testing.T) {
	quit := false
	m := &teaSizedModel{inner: &quitModel{}, width: 80, height: 24, onQuit: func() { quit = true }}
	if m.wrap(nil) != nil {
		t.Error("nil cmd wrapped")
	}
	if _, ok := m.wrap(tea.Quit)().(tea.QuitMsg); !ok || !quit {
		t.Error("quit not passed through")
	}
	batch := m.wrap(tea.Batch(tea.Quit, tea.SetWindowTitle("t")))()
	if b, ok := batch.(tea.BatchMsg); !ok || len(b) != 2 {
		t.Errorf("batch = %#v", batch)
	}
	if m.wrap(tea.SetWindowTitle("t"))() != nil {
		t.Error("window title not dropped")
	}
	if m.View() == "" || m.Init() == nil {
		t.Error("view/init")
	}
	if _, cmd := m.Update(tea.WindowSizeMsg{Width: 1, Height: 1}); cmd == nil {
		t.Error("update lost cmd")
	}
}

func TestTeaCP437Conversion(t *testing.T) {
	cr := false
	for _, tc := range []struct{ in, out, tail string }{
		{"\x1b", "", "\x1b"},
		{"\x1b[", "", "\x1b["},
		{"\x1b]0;t\x07a", "\x1b]0;t\x07a", ""},
		{"\x1b]0;t\x1b\\", "\x1b]0;t\x1b\\", ""},
		{"\x1b]0;t", "", "\x1b]0;t"},
		{"\x1b(B", "\x1b(B", ""},
		{"\x1b(", "", "\x1b("},
		{"\x1b7", "\x1b7", ""},
		{"\xe2\x94", "", "\xe2\x94"},
	} {
		out, tail := convertTeaToCP437([]byte(tc.in), &cr)
		if string(out) != tc.out || string(tail) != tc.tail {
			t.Errorf("convert(%q) = %q, %q", tc.in, out, tail)
		}
	}
	long := "\x1b[" + strings.Repeat("1", 80)
	if end, ok := ansiEscapeEnd([]byte(long), 0); !ok || end > len(long) {
		t.Errorf("long CSI end %d %v", end, ok)
	}
	longOSC := "\x1b]" + strings.Repeat("x", 300)
	if _, ok := ansiEscapeEnd([]byte(longOSC), 0); !ok {
		t.Error("long OSC never ends")
	}
	for r, want := range map[rune]byte{
		'\u256d': 0xDA, '\u256e': 0xBF, '\u256f': 0xD9, '\u2570': 0xC0, '\u2014': 0xC4, '\u2503': 0xB3,
		'\u2018': '\'', '\u201c': '"', '\u2022': 0x07, '\u2026': '.', '\u2713': 0xFB, '\u2717': 'X', '\U0001F600': '?',
	} {
		if got := runeToCP437(r); got != want {
			t.Errorf("runeToCP437(%U) = %#x", r, got)
		}
	}
	var buf bytes.Buffer
	w := newTeaOutputWriter(&buf, ansi.OutputModeCP437)
	_, _ = w.Write([]byte("\x1b["))
	w.Flush()
	if buf.String() != "\x1b[" {
		t.Errorf("flush = %q", buf.String())
	}
	if _, err := newTeaOutputWriter(failWriter{}, ansi.OutputModeUTF8).Write([]byte("x")); err == nil {
		t.Error("utf8 write error lost")
	}
	if _, err := newTeaOutputWriter(failWriter{}, ansi.OutputModeCP437).Write([]byte("x")); err == nil {
		t.Error("cp437 write error lost")
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, os.ErrClosed }

func TestSysopFileImportFlow(t *testing.T) {
	env := sysopCovEnv(t)
	if r := env.runCmd("SYSOPFILEIMPORT", env.sysop, "", "\r"); !r.has("Batch File Import") {
		t.Errorf("cancel: %q", r.text())
	}
	if r := env.runCmd("SYSOPFILEIMPORT", env.sysop, "", "nope\r\r\r"); !r.has("Not a folder") {
		t.Errorf("not a folder: %q", r.text())
	}
	empty := filepath.Join(env.root, "empty")
	if err := os.MkdirAll(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	if r := env.runCmd("SYSOPFILEIMPORT", env.sysop, "", "empty\r\r\r"); !r.has("No importable files") {
		t.Errorf("empty: %q", r.text())
	}
	src := filepath.Join(env.root, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"one.txt", "two.txt"} {
		if err := os.WriteFile(filepath.Join(src, n), []byte("hello "+n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// Bad area, page keys, cancel at the area prompt.
	if r := env.runCmd("SYSOPFILEIMPORT", env.sysop, "", "src\rzz\r\rn\rp\r\r"); !r.has("No such area", "Target Area") {
		t.Errorf("area pick: %q", r.text())
	}
	// Options toggled and cancelled.
	if r := env.runCmd("SYSOPFILEIMPORT", env.sysop, "", "src\rgeneral\r12345x12q"); !r.has("MOVE", "SCAN EVERY FILE") {
		t.Errorf("options: %q", r.text())
	}
	fn := env.e.RunRegistry["SYSOPFILEIMPORT"]
	// Dry run, then the real import, scanner off.
	out, err := runStaged(env, fn, env.sysop, "", "src\r1\r4G",
		stagedStep{marker: "SlAm eNtEr", nth: 1, keys: "\r"},
		stagedStep{marker: "Dry Run Summary", keys: "q"},
		stagedStep{marker: "Proceed with real import", keys: "Y"},
		stagedStep{marker: "SlAm eNtEr", nth: 2, keys: "\r"},
		stagedStep{marker: "Import Summary", keys: "q", end: true})
	if err != nil || !strings.Contains(out, "Proceed with real import of 2 files") || !strings.Contains(out, "Imported:") && !strings.Contains(out, "mported") {
		t.Errorf("import: %v %q", err, tailText(out, 1500))
	}
	// A second pass finds them listed already.
	out, _ = runStaged(env, fn, env.sysop, "", "src\r1\r4G",
		stagedStep{marker: "SlAm eNtEr", nth: 1, keys: "\r"},
		stagedStep{marker: "Dry Run Summary", keys: "q"},
		stagedStep{marker: "Nothing would be imported", keys: "\r", end: true})
	if !strings.Contains(out, "Nothing would be imported") {
		t.Errorf("second pass: %q", tailText(out, 1500))
	}
	// No dry run, moving the files into the other area.
	out, _ = runStaged(env, fn, env.sysop, "", "src\ruploads\r145G",
		stagedStep{marker: "Import 2 files into UPLOADS now?", keys: "Y"},
		stagedStep{marker: "SlAm eNtEr", nth: 1, keys: "\r"},
		stagedStep{marker: "Import Summary", keys: "q", end: true})
	if !strings.Contains(out, "Import Summary") {
		t.Errorf("no dry run: %q", tailText(out, 1500))
	}
	// Declined.
	if r := env.runCmd("SYSOPFILEIMPORT", env.sysop, "", "empty\r\r\r"); !r.has("No importable") {
		t.Errorf("declined: %q", r.text())
	}
}

func TestSysopFileImportNoAreas(t *testing.T) {
	env := sysopCovEnv(t)
	if err := os.WriteFile(filepath.Join(env.cfgDir(), "file_areas.json"), []byte("[]"), 0o644); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(env.root, "src")
	_ = os.MkdirAll(src, 0o755)
	_ = os.WriteFile(filepath.Join(src, "a.txt"), []byte("a"), 0o644)
	if r := env.runCmd("SYSOPFILEIMPORT", env.sysop, "", "src\r\r"); !r.has("No file areas are configured") {
		t.Errorf("no areas: %q", r.text())
	}
}

// stagedStep sends keys once the output holds marker nth times; end closes
// the input after, cancel ends the session shortly after.
type stagedStep struct {
	marker string
	nth    int
	keys   string
	end    bool
	cancel bool
}

// stagedSession feeds input in stages keyed on output, so keys typed for a
// later prompt are not swallowed by a stop-key watcher running meanwhile.
type stagedSession struct {
	*testSession
	ch      chan []byte
	once    sync.Once
	pending []byte
	steps   []stagedStep
	fired   []bool
	cancel  context.CancelFunc
	mu      sync.Mutex
}

func (s *stagedSession) closeInput() { s.once.Do(func() { close(s.ch) }) }

func (s *stagedSession) Read(p []byte) (int, error) {
	if len(s.pending) == 0 {
		b, ok := <-s.ch
		if !ok {
			return 0, io.EOF
		}
		s.pending = b
	}
	n := copy(p, s.pending)
	s.pending = s.pending[n:]
	return n, nil
}

func (s *stagedSession) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n, err := s.testSession.Write(p)
	out := s.output()
	for i, st := range s.steps {
		nth := st.nth
		if nth == 0 {
			nth = 1
		}
		if s.fired[i] || strings.Count(out, st.marker) < nth {
			continue
		}
		s.fired[i] = true
		if st.keys != "" {
			s.ch <- []byte(st.keys)
		}
		if st.end {
			s.closeInput()
		}
		if st.cancel {
			cancel := s.cancel
			go func() {
				time.Sleep(300 * time.Millisecond)
				cancel()
			}()
		}
	}
	return n, err
}

func (s *stagedSession) text() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return testAnsiEscape.ReplaceAllString(s.output(), "")
}

// runStaged runs fn as u with first typed at once and the rest fed by steps.
func runStaged(env *menuEnv, fn RunnableFunc, u *user.User, args, first string, steps ...stagedStep) (string, error) {
	env.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	env.t.Cleanup(cancel)
	ts := newTestSession("")
	ts.ctx = &testCtx{Context: ctx}
	s := &stagedSession{testSession: ts, ch: make(chan []byte, 64), steps: steps, fired: make([]bool, len(steps)), cancel: cancel}
	if first != "" {
		s.ch <- []byte(first)
	}
	SetSessionOutputMode(s, env.outputMode)
	env.t.Cleanup(func() {
		s.closeInput()
		resetSessionIH(s)
		ClearSessionOutputMode(s)
	})
	c := &cmdCtx{
		e: env.e, s: s, terminal: term.NewTerminal(s, ""), userManager: env.um, currentUser: u,
		nodeNumber: 1, sessionStartTime: time.Now(), outputMode: env.outputMode, termWidth: 80, termHeight: 24,
	}
	done := make(chan error, 1)
	go func() {
		_, _, err := fn(c, args)
		done <- err
	}()
	select {
	case err := <-done:
		if errors.Is(err, io.EOF) || errors.Is(err, errInputAborted) {
			err = nil
		}
		return s.text(), err
	case <-time.After(handlerWait):
		env.t.Fatalf("handler still running %v", handlerWait)
		return "", nil
	}
}

func tailText(s string, n int) string {
	if len(s) > n {
		return s[len(s)-n:]
	}
	return s
}
