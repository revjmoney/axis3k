package menu

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/dailylog"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

func topUsers() []*user.User {
	return []*user.User{
		{ID: 1, Handle: "Alpha", MessagesPosted: 50, TimesCalled: 10, NumUploads: 3, UploadedBytes: 4096, NumDownloads: 9, DownloadedBytes: 9 * 1024},
		{ID: 2, Handle: "Bravo", MessagesPosted: 10, TimesCalled: 20, NumUploads: 8, UploadedBytes: 1024, NumDownloads: 1, DownloadedBytes: 2048},
		{ID: 3, Handle: "Charlie", MessagesPosted: 99, TimesCalled: 3, DeletedUser: true},
		{ID: 4, Handle: "Delta", MessagesPosted: 0, TimesCalled: 0},
		{ID: 5, Handle: "Echo", MessagesPosted: 30, TimesCalled: 5, NumUploads: 1},
		nil,
	}
}

func handles(rows []topRow) string {
	var s []string
	for _, r := range rows {
		s = append(s, r.Handle)
	}
	return strings.Join(s, ",")
}

func TestTopFiveRows(t *testing.T) {
	users := topUsers()
	tests := []struct {
		board int
		n     int
		want  string
	}{
		{1, 5, "Alpha,Echo,Bravo,Delta"}, // top posters, deleted Charlie left out
		{1, 2, "Alpha,Echo"},             // capped at n
		{2, 5, "Echo,Alpha,Bravo,Delta"}, // post/call: 600%, 500%, 50%, 0
		{3, 5, "Bravo,Echo,Alpha"},       // lowest posters skip Delta (never called)
		{5, 1, "Bravo"},
		{6, 1, "Alpha"},
		{9, 1, "Alpha"},
		{10, 1, "Alpha"},
		{13, 1, "Bravo"},
		{14, 1, "Echo"},
	}
	for _, tc := range tests {
		got := handles(topFiveRows(users, tc.board, tc.n))
		if got != tc.want {
			t.Errorf("board %d n %d = %q, want %q", tc.board, tc.n, got, tc.want)
		}
	}
	if rows := topFiveRows(users, 0, 5); rows != nil {
		t.Errorf("board 0 = %v", rows)
	}
	if rows := topFiveRows(users, 15, 5); rows != nil {
		t.Errorf("board 15 = %v", rows)
	}
	rows := topFiveRows(users, 1, 5)
	for i, r := range rows {
		if r.Rank != i+1 {
			t.Errorf("row %d rank %d", i, r.Rank)
		}
	}
	if rows[0].Value != 50 {
		t.Errorf("Alpha value %d", rows[0].Value)
	}
	if len(topBoards) != 14 {
		t.Fatalf("%d boards, want 14", len(topBoards))
	}
}

func TestPostCallRatio(t *testing.T) {
	if v := postCallRatio(&user.User{MessagesPosted: 3, TimesCalled: 0}); v != 0 {
		t.Errorf("no calls = %d", v)
	}
	if v := postCallRatio(&user.User{MessagesPosted: 1, TimesCalled: 4}); v != 25 {
		t.Errorf("1/4 = %d", v)
	}
}

func TestRenderTopBoardLayouts(t *testing.T) {
	rows := topFiveRows(topUsers(), 1, 5)
	b := topBoards[0]
	for layout := 1; layout <= 4; layout++ {
		out := renderTopBoard(layout, b, rows, nil)
		if !strings.Contains(out, b.title) || !strings.Contains(out, "Alpha") || !strings.Contains(out, "50") {
			t.Errorf("layout %d missing title or rows:\n%s", layout, out)
		}
	}
	if renderTopBoard(4, b, rows, nil) != renderTopBoard(1, b, rows, nil) {
		t.Error("layout 4 without templates should fall back to layout 1")
	}
	if renderTopBoard(1, b, rows, nil) == renderTopBoard(2, b, rows, nil) {
		t.Error("layouts 1 and 2 should differ")
	}
	tmpl := &topFiveTemplates{top: "[^TITLE/^UNIT]", mid: "<^RANK ^NAME ^VALUE>", bot: "{end}"}
	out := renderTopBoard(4, b, rows[:1], tmpl)
	if !strings.Contains(out, "[Top Five Posters/Posts]") || !strings.Contains(out, "<1 Alpha 50>") || !strings.Contains(out, "{end}") {
		t.Errorf("template layout = %q", out)
	}
	if out := renderTopBoard(3, b, nil, nil); !strings.Contains(out, b.title) {
		t.Errorf("empty board = %q", out)
	}
}

func TestParseTopFiveArgs(t *testing.T) {
	tests := []struct {
		args       string
		wantBoards []int
		wantLayout int
	}{
		{"", nil, 1},
		{"1 3", []int{1, 3}, 1},
		{"L3 2", []int{2}, 3},
		{"all", []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14}, 1},
		{"0 15 x L9", nil, 1},
		{"l2", nil, 2},
	}
	for _, tc := range tests {
		boards, layout := parseTopFiveArgs(tc.args, 1)
		if layout != tc.wantLayout || !equalInts(boards, tc.wantBoards) {
			t.Errorf("parse %q = %v L%d, want %v L%d", tc.args, boards, layout, tc.wantBoards, tc.wantLayout)
		}
	}
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestTopFiveCommand(t *testing.T) {
	env := newMenuEnv(t)
	env.seedUsers(&user.User{ID: 3, Handle: "Zephyr", AccessLevel: 10, MessagesPosted: 77, TimesCalled: 7})

	r := env.runCmd("TOPFIVE", env.caller, "1 L3", "")
	if r.err != nil || !r.has("Top Five Posters", "Zephyr", "77") {
		t.Fatalf("TOPFIVE 1: err %v\n%s", r.err, r.text())
	}
	if r.has("High/Low Statistics") {
		t.Error("board list should not offer the menu")
	}

	r = env.runCmd("TOPFIVE", env.caller, "", "7Q")
	if !r.has("High/Low Statistics", "Top Five Callers", "Lowest Five Callers") {
		t.Fatalf("menu choice 7:\n%s", r.text())
	}
	if r.has("Top Five Posters") {
		t.Error("choice 7 showed board 1")
	}

	r = env.runCmd("TOPFIVE", env.caller, "", "A\r")
	for _, b := range topBoards {
		if !r.has(b.title) {
			t.Errorf("A missing %q", b.title)
		}
	}

	// Disconnect at the menu ends the call.
	r = env.runCmd("TOPFIVE", env.caller, "", "")
	if r.next != "LOGOFF" {
		t.Errorf("EOF next = %q", r.next)
	}

	// Template layout from the theme.
	set := chatcovMatrixSet(t, env)
	chatcovWriteFile(t, filepath.Join(set, "templates", "TOPFIVE.TOP"), "=^TITLE=\r\n")
	chatcovWriteFile(t, filepath.Join(set, "templates", "TOPFIVE.MID"), "#^RANK ^NAME ^VALUE ^UNIT\r\n")
	chatcovWriteFile(t, filepath.Join(set, "templates", "TOPFIVE.BOT"), "=end=\r\n")
	r = env.runCmd("TOPFIVE", env.caller, "13 L4", "")
	if !r.has("=Top Five Callers=", "#1 Zephyr 7 Calls", "=end=") {
		t.Errorf("template layout:\n%s", r.text())
	}

	// The listings are public, as the last callers are.
	if r := env.runCmd("TOPFIVE", nil, "1", ""); !r.has("Zephyr") {
		t.Errorf("logged out:\n%s", r.text())
	}
}

func TestThisDayCommand(t *testing.T) {
	env := newMenuEnv(t)
	r := env.runCmd("THISDAY", env.caller, "01/15 NOPAUSE", "")
	if r.err != nil || !r.has("January 15") {
		t.Fatalf("THISDAY 01/15: %v\n%s", r.err, r.text())
	}
	if !r.has("Events") || !r.has("Born") {
		t.Errorf("starter data missing events or births:\n%s", r.text())
	}

	dir := filepath.Join(env.dataDir(), "thisday")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "JAN.txt"), []byte("# mine\n15|E|1999|The board went online\n15|B|1970|The SysOp\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	r = env.runCmd("THISDAY", env.caller, "1/15 nopause", "")
	if !r.has("The board went online", "1999", "The SysOp", "1970") {
		t.Fatalf("sysop file:\n%s", r.text())
	}
	r = env.runCmd("THISDAY", env.caller, "01/16 NOPAUSE", "")
	if !r.has("Nothing on record") {
		t.Errorf("empty day:\n%s", r.text())
	}
	// Bad dates fall back to today rather than failing.
	if r := env.runCmd("THISDAY", env.caller, "13/45 NOPAUSE", ""); r.err != nil {
		t.Errorf("bad date err %v", r.err)
	}
	// The login step is registered too.
	if _, ok := loginSequenceHandlers["THISDAY"]; !ok {
		t.Error("THISDAY login step missing")
	}
}

func TestDailyLogCommand(t *testing.T) {
	env := newMenuEnv(t)
	prev := dailylog.Now
	day := time.Date(2026, 12, 20, 12, 0, 0, 0, time.Local)
	dailylog.Now = func() time.Time { return day }
	t.Cleanup(func() { dailylog.Now = prev })

	dailylog.Add(env.dataDir(), dailylog.Calls, 4)
	dailylog.Add(env.dataDir(), dailylog.Feedback, 2)
	r := env.runCmd("DAILYLOG", env.sysop, "3", "")
	if r.err != nil || !r.has("Daily Log", "12/20/26", "12/19/26", "12/18/26", "Totals") {
		t.Fatalf("DAILYLOG 3:\n%s", r.text())
	}
	if r.has("12/17/26") {
		t.Error("showed more than 3 days")
	}
	r = env.runCmd("DAILYLOG", env.sysop, "", "")
	if !r.has("12/07/26") || r.has("12/06/26") {
		t.Errorf("default 14 days:\n%s", r.text())
	}
	out := renderDailyLog([]dailylog.Day{{Date: "2026-12-20", Calls: 4, Feedback: 2}})
	if !strings.Contains(out, "    4 ") {
		t.Errorf("render = %q", out)
	}
}

func TestClearScreenCommand(t *testing.T) {
	env := newMenuEnv(t)
	r := env.runCmd("CLEARSCREEN", env.caller, "", "")
	if !strings.Contains(r.raw, "\x1b[2J") {
		t.Errorf("no clear: %q", r.raw)
	}
}

func TestSetLastCall(t *testing.T) {
	env := newMenuEnv(t)
	r := env.runCmd("SETLASTCALL", env.caller, "", "01/02/24\r")
	if r.err != nil || !r.has("Last call set to 01/02/24") {
		t.Fatalf("set:\n%s", r.text())
	}
	got := env.mustDiskUser(2).PreviousLogin
	if got.Year() != 2024 || got.Month() != 1 || got.Day() != 2 {
		t.Errorf("saved %v", got)
	}

	r = env.runCmd("SETLASTCALL", env.caller, "T", "")
	if !r.has("Last call set to") {
		t.Fatalf("today:\n%s", r.text())
	}
	if d := env.mustDiskUser(2).PreviousLogin; time.Since(d) > 48*time.Hour {
		t.Errorf("T saved %v", d)
	}

	before := env.mustDiskUser(2).PreviousLogin
	future := time.Now().AddDate(2, 0, 0).Format("01/02/06")
	for _, in := range []string{"99/99/99", future} {
		r = env.runCmd("SETLASTCALL", env.caller, in, "")
		if !r.has("Invalid date") && !r.has("in the future") {
			t.Errorf("%q accepted:\n%s", in, r.text())
		}
	}
	r = env.runCmd("SETLASTCALL", env.caller, "", "\r")
	if !env.mustDiskUser(2).PreviousLogin.Equal(before) {
		t.Error("Enter changed the date")
	}
	if r := env.runCmd("SETLASTCALL", nil, "T", ""); r.raw != "" {
		t.Errorf("logged out output %q", r.raw)
	}
	if r := env.runCmd("SETLASTCALL", env.caller, "", ""); r.next != "LOGOFF" {
		t.Errorf("EOF next %q", r.next)
	}
}

func TestWelcomeScreens(t *testing.T) {
	env := newMenuEnv(t)
	set := chatcovMatrixSet(t, env)

	// No welcome screens: nothing at all.
	r := env.runCmd("WELCOME", env.caller, "", "")
	if r.raw != "" || r.user != env.caller {
		t.Fatalf("no screens wrote %q", r.raw)
	}

	chatcovWriteFile(t, filepath.Join(set, "ansi", "WELCOME.ANS"), "plain welcome")
	if r := env.runCmd("WELCOME", env.caller, "", ""); !r.has("plain welcome") {
		t.Errorf("fallback:\n%s", r.text())
	}

	chatcovWriteFile(t, filepath.Join(set, "ansi", "WELCOME.1"), "welcome one")
	chatcovWriteFile(t, filepath.Join(set, "ansi", "WELCOME.2"), "welcome two")
	chatcovWriteFile(t, filepath.Join(set, "ansi", "WELCOME.4"), "after a gap")
	if got := env.e.numberedScreens("WELCOME"); len(got) != 2 {
		t.Fatalf("numbered = %v", got)
	}
	seen := map[string]bool{}
	for i := 0; i < 60 && len(seen) < 2; i++ {
		r := env.runCmd("WELCOME", env.caller, "", "")
		for _, w := range []string{"welcome one", "welcome two", "plain welcome", "after a gap"} {
			if r.has(w) {
				seen[w] = true
			}
		}
	}
	if !seen["welcome one"] || !seen["welcome two"] || seen["plain welcome"] || seen["after a gap"] {
		t.Errorf("seen %v", seen)
	}
	if p := env.e.pickScreen("NOPE", ""); p != "" {
		t.Errorf("pickScreen with no fallback = %q", p)
	}
	if p := env.e.pickScreen("NOPE", "MISSING.ANS"); p != "" {
		t.Errorf("pickScreen missing fallback = %q", p)
	}
}

func TestMainStatRandomScreen(t *testing.T) {
	env := newMenuEnv(t)
	set := chatcovMatrixSet(t, env)
	chatcovWriteFile(t, filepath.Join(set, "ansi", "MAINSTAT.1"), "Main stats for |UH")
	r := env.runCmd("SHOWSTATS", env.caller, "", "\r")
	if !r.has("Main stats for Caller") {
		t.Errorf("MAINSTAT.1 not shown:\n%s", r.text())
	}
}

func TestSlashCommands(t *testing.T) {
	allow := func(string, string) bool { return true }
	tests := map[string]string{
		"/WHO": "RUN:WHOISONLINE", "/w": "RUN:WHOISONLINE",
		"/SEND": "RUN:PAGE", "/se": "RUN:PAGE",
		"/CLS": "RUN:CLEARSCREEN", "/c": "RUN:CLEARSCREEN",
		"/VER": "RUN:SHOWVERSION",
		"/OFF": "RUN:IMMEDIATELOGOFF", "/o": "RUN:IMMEDIATELOGOFF",
		"/G": "RUN:IMMEDIATELOGOFF",
	}
	for in, want := range tests {
		got, _, ok := matchCommand(nil, in, allow)
		if !ok || got != want {
			t.Errorf("%q = %q %v, want %q", in, got, ok, want)
		}
	}
	if _, _, ok := matchCommand(nil, "/X", allow); ok {
		t.Error("/X matched")
	}
	// A menu that binds the key keeps it.
	cmds := []CommandRecord{{Keys: "/W", Command: "GOTO:WALL", ACS: "*"}}
	if got, _, _ := matchCommand(cmds, "/W", allow); got != "GOTO:WALL" {
		t.Errorf("menu /W = %q", got)
	}
	for _, action := range slashCommands {
		name := strings.TrimPrefix(action, "RUN:")
		if _, ok := (&MenuExecutor{RunRegistry: newTestRegistry()}).RunRegistry[name]; !ok {
			t.Errorf("slash target %s not registered", name)
		}
	}
}

func newTestRegistry() map[string]RunnableFunc {
	r := map[string]RunnableFunc{}
	registerAppRunnables(r)
	return r
}

func TestListUsersFilter(t *testing.T) {
	users := []*user.User{
		{ID: 1, Handle: "Zephyr", AccessLevel: 255},
		{ID: 2, Handle: "zebra", AccessLevel: 10},
		{ID: 3, Handle: "Quasar", AccessLevel: 50},
		nil,
	}
	tests := map[string]string{
		"":    "Zephyr,zebra,Quasar",
		"ze":  "Zephyr,zebra",
		"SAR": "Quasar",
		"50":  "Zephyr,Quasar",
		"=50": "Quasar",
		"=11": "",
		"xyz": "",
	}
	for f, want := range tests {
		var got []string
		for _, u := range filterUserList(users, f) {
			if u != nil {
				got = append(got, u.Handle)
			}
		}
		if strings.Join(got, ",") != want {
			t.Errorf("filter %q = %v, want %s", f, got, want)
		}
	}

	env := newMenuEnv(t)
	env.seedUsers(&user.User{ID: 3, Handle: "Zephyr", AccessLevel: 20, Validated: true},
		&user.User{ID: 4, Handle: "Quasar", AccessLevel: 30, Validated: true})
	r := env.runCmd("LISTUSERS", env.caller, "zep", "\r")
	if !r.has("Zephyr") || r.has("Quasar") {
		t.Errorf("LISTUSERS zep:\n%s", r.text())
	}
	r = env.runCmd("LISTUSERS", env.caller, "ASK", "=30\r\r")
	if !r.has("Quasar") || r.has("Zephyr") {
		t.Errorf("LISTUSERS ASK =30:\n%s", r.text())
	}
	r = env.runCmd("LISTUSERS", env.caller, "", "\r")
	if !r.has("Quasar", "Zephyr") {
		t.Errorf("LISTUSERS all:\n%s", r.text())
	}
	if r := env.runCmd("LISTUSERS", env.caller, "ASK", ""); r.next != "LOGOFF" {
		t.Errorf("ASK EOF next %q", r.next)
	}
}
