package menu

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/admin"
	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/snoop"
	"github.com/ViSiON-3/vision-3-bbs/internal/sysoptools"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
	"github.com/ViSiON-3/vision-3-bbs/internal/ziplab"
)

// fakeConsole is a SysopConsole with a fixed snapshot and event ring that
// records the commands it is asked to run.
type fakeConsole struct {
	snap   *admin.SystemSnapshot
	events []admin.Event
	fail   error

	mu   sync.Mutex
	cmds []admin.AdminCommand
}

func (f *fakeConsole) Snapshot() *admin.SystemSnapshot { return f.snap }

func (f *fakeConsole) Subscribe(ctx context.Context) <-chan admin.Event {
	ch := make(chan admin.Event, len(f.events))
	for _, ev := range f.events {
		ch <- ev
	}
	close(ch)
	return ch
}

func (f *fakeConsole) ExecuteAs(_ string, cmd admin.AdminCommand) (*admin.Result, error) {
	f.mu.Lock()
	f.cmds = append(f.cmds, cmd)
	f.mu.Unlock()
	if f.fail != nil {
		return nil, f.fail
	}
	return &admin.Result{Message: "done: " + string(cmd.Command)}, nil
}

func (f *fakeConsole) commands() []admin.AdminCommand {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]admin.AdminCommand(nil), f.cmds...)
}

// sysopCovEnv is a menuEnv with real session contexts, no UI pauses and a
// fresh terminal password gate.
func sysopCovEnv(t *testing.T) *menuEnv {
	t.Helper()
	env := newMenuEnv(t)
	env.sessionContext = true
	prevPause := uiPause
	uiPause = func(time.Duration) {}
	prevGate := sysopTermGate
	sysopTermGate = sysoptools.NewTerminalGate()
	t.Cleanup(func() {
		uiPause = prevPause
		sysopTermGate = prevGate
	})
	return env
}

func sampleConsole() *fakeConsole {
	now := time.Now()
	return &fakeConsole{
		snap: &admin.SystemSnapshot{
			MaxNodes: 4,
			Nodes: []admin.NodeState{
				{NodeID: 3, Handle: "amy", RemoteAddr: "10.0.0.3:5000", Activity: "Reading mail", ConnectedAt: now.Add(-2 * time.Hour)},
				{NodeID: 1, Handle: "Sysop", Local: true, CurrentMenu: "ADMIN", ConnectedAt: now.Add(-5 * time.Minute)},
				{NodeID: 2, RemoteAddr: "10.0.0.2:4000", Status: "connecting", ConnectedAt: now.Add(-30 * time.Second)},
			},
			PendingReloads: []string{"file_areas.json"},
			ScheduledEvents: []admin.ScheduledEvent{
				{ID: "nightly", Name: "Nightly|maint", Schedule: "0 3 * * *", Enabled: true, NextRun: now.Add(time.Hour), LastRun: now.Add(-time.Hour), LastStatus: "success", RunCount: 4},
				{ID: "boot", RunAtStartup: true, Enabled: true, LastStatus: "failure", FailureCount: 1, LastSkipReason: "busy"},
				{ID: "run", Running: true, Enabled: true},
				{ID: "wait", Waiting: true, Enabled: true, LastStatus: "timeout"},
				{ID: "off", Enabled: false},
				{ID: "plain", Enabled: true},
			},
		},
		events: []admin.Event{
			{Time: now, Type: admin.EventUserNew, NodeID: 3, Handle: "amy", Message: "new\nuser"},
			{Time: now, Type: admin.EventFileUpload, Handle: "amy", Message: "x.zip"},
			{Time: now, Type: admin.EventFeedback},
			{Time: now, Type: admin.EventDoorStart},
			{Time: now, Type: admin.EventDoorEnd},
			{Time: now, Type: admin.EventBoardError},
			{Time: now, Type: admin.EventSchedFailed},
			{Time: now, Type: admin.EventPageCleared, NodeID: 9},
			{Time: now, Type: admin.EventNodeKicked},
			{Time: now, Type: admin.EventCallerLoggedIn},
			{Time: now, Type: admin.EventChatState},
			{Time: now, Type: admin.EventPage, NodeID: 3, Handle: "amy", Message: "help me"},
			{Time: now, Type: admin.EventMenuChanged},
		},
	}
}

func TestSysopRunnablesRefuseNonSysop(t *testing.T) {
	env := sysopCovEnv(t)
	for _, name := range []string{
		"SYSOPEDITOR", "SYSOPCHPASS", "SYSOPTOOL", "SYSOPNODES", "SYSOPKICK",
		"SYSOPSNOOP", "SYSOPPAGES", "SYSOPALERTS", "SYSOPEVENTS", "SYSOPDOCTOR",
		"SYSOPDOCTORFIX", "SYSOPLOGS", "SYSOPRELOAD", "SYSOPFILEIMPORT", "SYSOPZIPLAB",
	} {
		r := env.runCmd(name, env.caller, "config", "")
		if !r.has("Access denied") {
			t.Errorf("%s let a caller in: %q", name, r.text())
		}
		if r := env.runCmd(name, nil, "", ""); strings.Contains(r.text(), "SysOp") {
			t.Errorf("%s drew a screen for nobody: %q", name, r.text())
		}
	}
}

func TestSysopNodesAndEvents(t *testing.T) {
	env := sysopCovEnv(t)
	r := env.runCmd("SYSOPNODES", env.sysop, "", "\r")
	if !r.has("not available") {
		t.Errorf("nodes without console: %q", r.text())
	}
	r = env.runCmd("SYSOPEVENTS", env.sysop, "", "\r")
	if !r.has("not available") {
		t.Errorf("events without console: %q", r.text())
	}

	con := sampleConsole()
	env.e.SysopConsole = con
	r = env.runCmd("SYSOPNODES", env.sysop, "", "\r")
	for _, want := range []string{"amy", "local (WFC)", "(logging on)", "Reading mail", "Menu: ADMIN", "file_areas.json", "RUNNING", "waiting slot", "disabled", "at startup"} {
		if !r.has(want) {
			t.Errorf("nodes screen missing %q", want)
		}
	}
	r = env.runCmd("SYSOPEVENTS", env.sysop, "", "\r")
	if !r.has("last skipped: busy") {
		t.Errorf("events screen: %q", r.text())
	}

	env.e.SysopConsole = &fakeConsole{snap: &admin.SystemSnapshot{}}
	r = env.runCmd("SYSOPNODES", env.sysop, "", "\r")
	if !r.has("Nobody is on.", "No scheduled events.") {
		t.Errorf("empty nodes screen: %q", r.text())
	}
	env.e.SysopConsole = &fakeConsole{}
	if r := env.runCmd("SYSOPEVENTS", env.sysop, "", "\r"); !r.has("No scheduler status yet") {
		t.Errorf("nil snapshot events: %q", r.text())
	}
	if r := env.runCmd("SYSOPNODES", env.sysop, "", "\r"); !r.has("Nobody is on.") {
		t.Errorf("nil snapshot nodes: %q", r.text())
	}
}

func TestSysopEventTableTruncates(t *testing.T) {
	env := sysopCovEnv(t)
	con := sampleConsole()
	env.e.SysopConsole = con
	fn := func(c *cmdCtx, _ string) (*user.User, string, error) {
		c.writeEventTable(con.snap.ScheduledEvents, 2)
		return nil, "", nil
	}
	r := env.run(fn, env.sysop, "", "")
	if !r.has("and 4 more") {
		t.Errorf("truncated table: %q", r.text())
	}
}

func TestSysopKick(t *testing.T) {
	env := sysopCovEnv(t)
	if r := env.runCmd("SYSOPKICK", env.sysop, "", "\r"); !r.has("not available") {
		t.Errorf("kick without console: %q", r.text())
	}
	con := sampleConsole()
	env.e.SysopConsole = con
	r := env.runCmd("SYSOPKICK", env.sysop, "", "3\rY\r")
	if !r.has("done: node.kick") {
		t.Errorf("kick: %q", r.text())
	}
	if cmds := con.commands(); len(cmds) != 1 || cmds[0].NodeID != 3 {
		t.Errorf("kick commands = %+v", cmds)
	}
	if r := env.runCmd("SYSOPKICK", env.sysop, "", "1\r\r"); !r.has("your own node") {
		t.Errorf("kick self: %q", r.text())
	}
	if r := env.runCmd("SYSOPKICK", env.sysop, "", "7\r\r"); !r.has("No caller on node 7") {
		t.Errorf("kick missing: %q", r.text())
	}
	if r := env.runCmd("SYSOPKICK", env.sysop, "", "\r"); r.has("Disconnect node") {
		t.Errorf("kick cancel asked anyway: %q", r.text())
	}
	env.runCmd("SYSOPKICK", env.sysop, "", "3\rN")
	if len(con.commands()) != 1 {
		t.Errorf("kick ran after no: %+v", con.commands())
	}
	con.fail = errors.New("node busy")
	if r = env.runCmd("SYSOPKICK", env.sysop, "", "3\rY\r"); !r.has("node busy") {
		t.Errorf("kick failure: %q", r.text())
	}
	env.e.SysopConsole = &fakeConsole{snap: &admin.SystemSnapshot{}}
	if r := env.runCmd("SYSOPKICK", env.sysop, "", "\r"); !r.has("Nobody is on.") {
		t.Errorf("kick nobody: %q", r.text())
	}
}

func TestSysopPagesAndAlerts(t *testing.T) {
	env := sysopCovEnv(t)
	if r := env.runCmd("SYSOPPAGES", env.sysop, "", "\r"); !r.has("not available") {
		t.Errorf("pages without console: %q", r.text())
	}
	con := sampleConsole()
	env.e.SysopConsole = con
	r := env.runCmd("SYSOPPAGES", env.sysop, "", "\r")
	if !r.has("help me", "Answer which node") {
		t.Errorf("pages: %q", r.text())
	}
	if r := env.runCmd("SYSOPPAGES", env.sysop, "", "8\r\r"); !r.has("No page from node 8") {
		t.Errorf("pages wrong node: %q", r.text())
	}
	// Answering opens a snoop, which this board process has no target for.
	if r := env.runCmd("SYSOPPAGES", env.sysop, "", "3\r\r"); !r.has("Snoop is not available") {
		t.Errorf("pages answer: %q", r.text())
	}
	env.e.SysopConsole = &fakeConsole{snap: &admin.SystemSnapshot{}}
	if r := env.runCmd("SYSOPPAGES", env.sysop, "", "\r"); !r.has("No callers are waiting") {
		t.Errorf("no pages: %q", r.text())
	}

	env.e.SysopConsole = con
	r = env.runCmd("SYSOPALERTS", env.sysop, "", "\r\r\r")
	for _, want := range []string{"NEW USER", "UPLOAD", "FEEDBACK", "DOOR END", "ERROR", "EVENT FAIL", "PAGE DONE", "KICKED", "LOGIN", "CHAT", "3:amy"} {
		if !r.has(want) {
			t.Errorf("alerts missing %q", want)
		}
	}
	env.e.SysopConsole = &fakeConsole{}
	if r := env.runCmd("SYSOPALERTS", env.sysop, "", "\r\r"); !r.has("No alerts since") {
		t.Errorf("no alerts: %q", r.text())
	}
	env.e.SysopConsole = nil
	if r := env.runCmd("SYSOPALERTS", env.sysop, "", "\r\r"); !r.has("not available") {
		t.Errorf("alerts without console: %q", r.text())
	}
}

// snoopRig gives the executor a snoop target backed by one tap.
func snoopRig(t *testing.T, env *menuEnv, mode string) *snoop.Tap {
	t.Helper()
	tap := snoop.NewTap()
	t.Cleanup(tap.Close)
	env.e.SysopSnoop = func(req admin.SnoopRequest) (*snoop.Tap, admin.SnoopHeader, error) {
		if req.NodeID != 3 {
			return nil, admin.SnoopHeader{}, errors.New("no such node")
		}
		return tap, admin.SnoopHeader{OutputMode: mode, Width: 80, Height: 24, Handle: "amy"}, nil
	}
	return tap
}

func TestSysopSnoop(t *testing.T) {
	env := sysopCovEnv(t)
	if r := env.runCmd("SYSOPSNOOP", env.sysop, "", "\r"); !r.has("not available") {
		t.Errorf("snoop without console: %q", r.text())
	}
	con := sampleConsole()
	env.e.SysopConsole = con
	if r := env.runCmd("SYSOPSNOOP", env.sysop, "", "\r"); r.has("Snoop node") {
		t.Errorf("snoop cancel: %q", r.text())
	}
	snoopRig(t, env, "utf8")
	// Type-in on, a key, type-in off, chat on and off, then detach.
	r := env.runCmd("SYSOPSNOOP", env.sysop, "", "3\r\x14x\x14\x03\x03\x11\r")
	if !r.has("Snoop node 3", "amy", "ended") {
		t.Errorf("snoop: %q", r.text())
	}
	var kinds []string
	for _, c := range con.commands() {
		kinds = append(kinds, string(c.Command))
	}
	if len(kinds) < 4 {
		t.Errorf("snoop commands = %v", kinds)
	}

	// A failing console reports each command's error and Esc detaches.
	con.fail = errors.New("refused")
	r = env.runCmd("SYSOPSNOOP", env.sysop, "", "3\r\x14\x03\x1b\r")
	if !r.has("refused") {
		t.Errorf("snoop errors: %q", r.text())
	}

	// Answering a page starts chat at once; a CP437 caller watching a UTF-8 node.
	con.fail = nil
	env.outputMode = ansi.OutputModeCP437
	snoopRig(t, env, "utf8")
	r = env.runCmd("SYSOPPAGES", env.sysop, "", "3\r\x11\r")
	if !r.has("chat requested") {
		t.Errorf("page answer: %q", r.text())
	}
}

func TestSysopSnoopUnknownNode(t *testing.T) {
	env := sysopCovEnv(t)
	con := sampleConsole()
	env.e.SysopConsole = con
	snoopRig(t, env, "cp437")
	r := env.runCmd("SYSOPSNOOP", env.sysop, "", "2\r\r")
	if !r.has("Cannot snoop node 2") {
		t.Errorf("snoop unknown: %q", r.text())
	}
}

func TestSysopLogs(t *testing.T) {
	env := sysopCovEnv(t)
	logDir := filepath.Join(env.root, "data", "logs")
	env.e.GetServerConfig()
	r := env.runCmd("SYSOPLOGS", env.sysop, "", "\r\r")
	if !r.has("Cannot read the log") {
		t.Errorf("no log: %q", r.text())
	}
	var b strings.Builder
	for i := 0; i < 40; i++ {
		b.WriteString("time=x level=INFO msg=line ok\n")
	}
	b.WriteString("time=x level=WARN msg=careful\n\x1b[31mtime=x level=ERROR msg=boom\x1b[0m\r\n\tPASS check\n")
	if err := os.WriteFile(filepath.Join(logDir, "vision3.log"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	r = env.runCmd("SYSOPLOGS", env.sysop, "", "\rkjb f g G - + \x1b[A\x1b[B\x1b[5~\x1b[6~\x1b[H\x1b[Fq")
	if !r.has("msg=boom", "of 43") {
		t.Errorf("log view: %q", r.text())
	}
	r = env.runCmd("SYSOPLOGS", env.sysop, "", "boom\rq")
	if !r.has("Board Log (boom)", "1-1 of 1") {
		t.Errorf("filtered log: %q", r.text())
	}
	r = env.runCmd("SYSOPLOGS", env.sysop, "", "nomatch\rq")
	if !r.has("nothing to show") {
		t.Errorf("empty filter: %q", r.text())
	}
}

func TestReadLogTailDropsPartialLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "big.log")
	line := strings.Repeat("x", 99) + "\n"
	data := strings.Repeat(line, (sysopLogTail/len(line))+50)
	if err := os.WriteFile(path, []byte("HEAD"+data), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := readLogTail(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) > sysopLogTail || !strings.HasPrefix(string(got), "xxx") || len(got)%len(line) != 0 {
		t.Errorf("tail len %d", len(got))
	}
	if _, err := readLogTail(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("missing log read")
	}
}

func TestSysopReload(t *testing.T) {
	env := sysopCovEnv(t)
	env.e.SysopConsole = sampleConsole()
	r := env.runCmd("SYSOPRELOAD", env.sysop, "", "Y\r")
	if !r.has("Reload requested", "file_areas.json", "Forced reload requested") {
		t.Errorf("reload: %q", r.text())
	}
	if _, err := os.Stat(config.ReloadForceSentinelPath(env.cfgDir())); err != nil {
		t.Errorf("force sentinel: %v", err)
	}
	r = env.runCmd("SYSOPRELOAD", env.sysop, "", "N\r")
	if r.has("Forced reload requested") {
		t.Errorf("reload no: %q", r.text())
	}
}

func TestTouchFileErrors(t *testing.T) {
	if err := touchFile(filepath.Join(t.TempDir(), "missing", "x")); err == nil {
		t.Error("touch in missing folder")
	}
	p := filepath.Join(t.TempDir(), "f")
	if err := touchFile(p); err != nil {
		t.Fatal(err)
	}
	if err := touchFile(p); err != nil {
		t.Fatal(err)
	}
}

// fakeBoardProgram writes a shell script named name into the board folder.
func fakeBoardProgram(t *testing.T, env *menuEnv, name, script string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell script board programs need a POSIX shell")
	}
	if err := os.WriteFile(filepath.Join(env.root, name), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestSysopDoctor(t *testing.T) {
	env := sysopCovEnv(t)
	r := env.runCmd("SYSOPDOCTOR", env.sysop, "", "q")
	if !r.has("vision3 not found", "exit code -1") {
		t.Errorf("doctor missing: %q", r.text())
	}
	if r := env.runCmd("SYSOPDOCTORFIX", env.sysop, "", "q"); !r.has("vision3 not found") {
		t.Errorf("doctor fix missing: %q", r.text())
	}
	fakeBoardProgram(t, env, "vision3", "echo \"[OK] config $*\"\necho '[X] FAIL one'\nexit 2\n")
	r = env.runCmd("SYSOPDOCTOR", env.sysop, "", "q")
	if !r.has("[OK] config doctor", "doctor exit code 2") {
		t.Errorf("doctor: %q", r.text())
	}
	r = env.runCmd("SYSOPDOCTORFIX", env.sysop, "", "qYq")
	if !r.has("--dry-run", "doctor --fix exit code 2") {
		t.Errorf("doctor fix: %q", r.text())
	}
	r = env.runCmd("SYSOPDOCTORFIX", env.sysop, "", "qN")
	if r.has("doctor --fix exit code") {
		t.Errorf("doctor fix no: %q", r.text())
	}
}

func TestLimitedBufferCaps(t *testing.T) {
	var l limitedBuffer
	big := make([]byte, sysopMaxOutput-10)
	if n, _ := l.Write(big); n != len(big) {
		t.Fatal(n)
	}
	if n, _ := l.Write(make([]byte, 50)); n != 50 {
		t.Fatal(n)
	}
	if n, _ := l.Write([]byte("more")); n != 4 || l.Len() != sysopMaxOutput {
		t.Errorf("len = %d", l.Len())
	}
}

func TestPlainLinesAndColors(t *testing.T) {
	if plainLines(nil) != nil {
		t.Error("empty output gave lines")
	}
	got := plainLines([]byte("a\r\nb\rc\td\x1b]0;t\x07\n"))
	if len(got) != 3 || got[2] != "c    d" {
		t.Errorf("plainLines = %q", got)
	}
	for in, want := range map[string]string{
		"level=ERROR x": "\x1b[0;1;31m", "warn": "\x1b[0;1;33m", "all ok": "\x1b[0;32m", "plain": "\x1b[0;37m",
	} {
		if got := lineColor(in); got != want {
			t.Errorf("lineColor(%q) = %q", in, got)
		}
	}
}

func TestSysopZipLab(t *testing.T) {
	env := sysopCovEnv(t)
	before, err := ziplab.LoadConfig(env.cfgDir())
	if err != nil {
		t.Fatal(err)
	}
	r := env.runCmd("SYSOPZIPLAB", env.sysop, "", "zvux\r")
	if !r.has("Virus scan", "Remove ads") {
		t.Errorf("ziplab screen: %q", r.text())
	}
	after, err := ziplab.LoadConfig(env.cfgDir())
	if err != nil {
		t.Fatal(err)
	}
	if after.Enabled == before.Enabled || after.RunOnUpload == before.RunOnUpload || after.Steps.VirusScan.Enabled == before.Steps.VirusScan.Enabled {
		t.Errorf("toggles not saved: before %+v after %+v", before.Enabled, after.Enabled)
	}
}

func TestSysopShortDurations(t *testing.T) {
	for d, want := range map[time.Duration]string{-time.Second: "0s", 3 * time.Minute: "3m", 2*time.Hour + 5*time.Minute: "2h05m"} {
		if got := shortDuration(d); got != want {
			t.Errorf("shortDuration(%v) = %q", d, got)
		}
	}
	if fitText("abc", 0) != "" || fitText("abc", 1) != "a" || fitText("ab", 4) != "ab  " {
		t.Error("fitText edge cases")
	}
	if plural(1, "a", "b") != "a" || plural(2, "a", "b") != "b" {
		t.Error("plural")
	}
}
