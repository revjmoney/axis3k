package menu

// Classic ViSiON/2 caller and social features brought to AXiS/3K: Top Five
// (TOPUSER.PAS), This Day in History (RUMORS.PAS), the daily log (AD), the
// slash commands' clear screen, setting your own last-call date (AL) and
// the randomized post-login WELCOME.n / MAINSTAT.n screens.

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/dailylog"
	"github.com/ViSiON-3/vision-3-bbs/internal/terminalio"
	"github.com/ViSiON-3/vision-3-bbs/internal/thisday"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

func init() {
	loginSequenceHandlers["THISDAY"] = runThisDay
	loginSequenceHandlers["WELCOME"] = runWelcomeScreen
	loginSequenceHandlers["TOPFIVE"] = runTopFive
	loginSequenceHandlers["DAILYLOG"] = runDailyLog
}

// registerClassicRunnables registers the classic ViSiON/2 commands.
func registerClassicRunnables(registry map[string]RunnableFunc) {
	registry["ZIPPYMAIL"] = runZippyMail
	registry["EMAILANNOUNCE"] = runEmailAnnounce
	registry["CFG_QWKMAX"] = runCfgQwkMax
	registry["FILEOPTIONS"] = runFileOptions
	registry["EXTRACTFILES"] = runExtractFiles
	registry["VIEWTRANSLOG"] = runViewTransferLog
	registry["TOPFIVE"] = runTopFive
	registry["THISDAY"] = runThisDay
	registry["DAILYLOG"] = runDailyLog
	registry["ELIZA"] = runEliza
	registry["SYSOPAVAIL"] = runSysopAvailable
	registry["CLEARSCREEN"] = runClearScreen
	registry["SETLASTCALL"] = runSetLastCall
	registry["WELCOME"] = runWelcomeScreen
	registry["MATRIXMAIL"] = runMatrixMail
	registry["MATRIXCHAT"] = runMatrixChat
	registry["MAKEUSER"] = runMakeUser
	registry["SWITCHUSER"] = runSwitchUser
}

// classicConfig is configs/classic.json, the defaults when it can't be read.
func (e *MenuExecutor) classicConfig() config.ClassicConfig {
	cfg, err := config.LoadClassicConfig(e.RootConfigPath)
	if err != nil {
		slog.Warn("classic.json unreadable, using defaults", "error", err)
	}
	return cfg
}

// boardNow is the current time in the board's timezone.
func (e *MenuExecutor) boardNow() time.Time {
	return config.NowIn(e.GetServerConfig().Timezone)
}

// --- Top Five --------------------------------------------------------------

// topBoard is one Top Five listing.
type topBoard struct {
	title string
	unit  string
	value func(u *user.User) int64
	low   bool // lowest first
}

func postCallRatio(u *user.User) int64 {
	if u.TimesCalled <= 0 {
		return 0
	}
	return int64(u.MessagesPosted) * 100 / int64(u.TimesCalled)
}

// topBoards are ViSiON/2's fourteen listings, numbered from 1 as there.
var topBoards = []topBoard{
	{"Top Five Posters", "Posts", func(u *user.User) int64 { return int64(u.MessagesPosted) }, false},
	{"Top Five Post/Call Ratios", "%", postCallRatio, false},
	{"Five Lowest Posters", "Posts", func(u *user.User) int64 { return int64(u.MessagesPosted) }, true},
	{"Five Lowest Post/Call Ratios", "%", postCallRatio, true},
	{"Top Five Uploaders", "ULs", func(u *user.User) int64 { return int64(u.NumUploads) }, false},
	{"Top Five Uploaders (K)", "K", func(u *user.User) int64 { return u.UploadedBytes / 1024 }, false},
	{"Lowest Five Uploaders", "ULs", func(u *user.User) int64 { return int64(u.NumUploads) }, true},
	{"Lowest Five Uploaders (K)", "K", func(u *user.User) int64 { return u.UploadedBytes / 1024 }, true},
	{"Top Five Downloaders", "DLs", func(u *user.User) int64 { return int64(u.NumDownloads) }, false},
	{"Top Five Downloaders (K)", "K", func(u *user.User) int64 { return u.DownloadedBytes / 1024 }, false},
	{"Lowest Five Downloaders", "DLs", func(u *user.User) int64 { return int64(u.NumDownloads) }, true},
	{"Lowest Five Downloaders (K)", "K", func(u *user.User) int64 { return u.DownloadedBytes / 1024 }, true},
	{"Top Five Callers", "Calls", func(u *user.User) int64 { return int64(u.TimesCalled) }, false},
	{"Lowest Five Callers", "Calls", func(u *user.User) int64 { return int64(u.TimesCalled) }, true},
}

// topMenuGroups are the menu choices 1-7, each two boards, as ViSiON/2's
// High/Low Statistics menu paired them.
var topMenuGroups = [][2]int{{1, 2}, {3, 4}, {5, 6}, {7, 8}, {9, 10}, {11, 12}, {13, 14}}

// topRow is one line of a listing.
type topRow struct {
	Rank   int
	Handle string
	Value  int64
}

// topFiveRows ranks users for board (1-based), returning at most n rows.
// Deleted accounts are left out, and the lowest boards skip callers who
// have never called, who would otherwise fill every "lowest" list.
func topFiveRows(users []*user.User, board, n int) []topRow {
	if board < 1 || board > len(topBoards) {
		return nil
	}
	b := topBoards[board-1]
	type entry struct {
		u *user.User
		v int64
	}
	var list []entry
	for _, u := range users {
		if u == nil || u.DeletedUser {
			continue
		}
		if b.low && u.TimesCalled == 0 {
			continue
		}
		list = append(list, entry{u, b.value(u)})
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].v != list[j].v {
			if b.low {
				return list[i].v < list[j].v
			}
			return list[i].v > list[j].v
		}
		return strings.ToLower(list[i].u.Handle) < strings.ToLower(list[j].u.Handle)
	})
	if len(list) > n {
		list = list[:n]
	}
	rows := make([]topRow, len(list))
	for i, en := range list {
		rows[i] = topRow{Rank: i + 1, Handle: en.u.Handle, Value: en.v}
	}
	return rows
}

// topFiveTemplates are TOPFIVE.TOP/.MID/.BOT, read for layout 4.
type topFiveTemplates struct{ top, mid, bot string }

// renderTopBoard draws one listing in layout 1 (single-line box), 2
// (double-line box), 3 (plain columns) or 4 (the TOPFIVE templates, with
// ^TITLE, ^UNIT, ^RANK, ^NAME and ^VALUE; layout 1 when they are missing).
func renderTopBoard(layout int, b topBoard, rows []topRow, tmpl *topFiveTemplates) string {
	var sb strings.Builder
	const nameW, valW = 28, 10
	if layout == 4 && tmpl != nil {
		sub := func(s string, r *topRow) string {
			pairs := []string{"^TITLE", b.title, "^UNIT", b.unit}
			if r != nil {
				pairs = append(pairs, "^RANK", strconv.Itoa(r.Rank), "^NAME", callerText(r.Handle), "^VALUE", strconv.FormatInt(r.Value, 10))
			}
			return strings.NewReplacer(pairs...).Replace(s)
		}
		sb.WriteString(sub(tmpl.top, nil))
		for i := range rows {
			sb.WriteString(sub(tmpl.mid, &rows[i]))
		}
		sb.WriteString(sub(tmpl.bot, nil))
		return sb.String()
	}
	if layout == 3 {
		sb.WriteString("\r\n|15" + b.title + "\r\n|08" + strings.Repeat("-", len(b.title)) + "\r\n")
		for _, r := range rows {
			fmt.Fprintf(&sb, "|07%2d. |11%-*s |15%*d |07%s\r\n", r.Rank, nameW, callerText(r.Handle), valW, r.Value, b.unit)
		}
		if len(rows) == 0 {
			sb.WriteString("|07(nobody yet)\r\n")
		}
		return sb.String()
	}
	tl, h, tr, v, bl, br := "\xda", "\xc4", "\xbf", "\xb3", "\xc0", "\xd9"
	if layout == 2 {
		tl, h, tr, v, bl, br = "\xc9", "\xcd", "\xbb", "\xba", "\xc8", "\xbc"
	}
	inner := 4 + nameW + 1 + valW + 1 + 6
	title := " " + b.title + " "
	if len(title) > inner {
		title = title[:inner]
	}
	left := (inner - len(title)) / 2
	sb.WriteString("\r\n|09" + tl + strings.Repeat(h, left) + "|15" + title + "|09" + strings.Repeat(h, inner-left-len(title)) + tr + "\r\n")
	for _, r := range rows {
		fmt.Fprintf(&sb, "|09%s|07 %2d. |11%-*s |15%*d |07%-6s|09%s\r\n", v, r.Rank, nameW, callerText(r.Handle), valW, r.Value, b.unit, v)
	}
	if len(rows) == 0 {
		fmt.Fprintf(&sb, "|09%s|07 %-*s|09%s\r\n", v, inner-1, "(nobody yet)", v)
	}
	sb.WriteString("|09" + bl + strings.Repeat(h, inner) + br + "|07\r\n")
	return sb.String()
}

// loadTopFiveTemplates reads TOPFIVE.TOP/.MID/.BOT from the menu set's
// templates, nil if any is missing.
func (e *MenuExecutor) loadTopFiveTemplates() *topFiveTemplates {
	var parts [3]string
	for i, name := range []string{"TOPFIVE.TOP", "TOPFIVE.MID", "TOPFIVE.BOT"} {
		b, err := readTemplateFile(e.templateFile(name))
		if err != nil {
			return nil
		}
		parts[i] = string(b)
	}
	return &topFiveTemplates{parts[0], parts[1], parts[2]}
}

// parseTopFiveArgs reads TOPFIVE's arguments: board numbers (1-14), ALL,
// and Ln for a layout.
func parseTopFiveArgs(args string, layout int) (boards []int, outLayout int) {
	outLayout = layout
	for _, f := range strings.Fields(strings.ToUpper(args)) {
		switch {
		case f == "ALL":
			boards = boards[:0]
			for i := 1; i <= len(topBoards); i++ {
				boards = append(boards, i)
			}
		case len(f) == 2 && f[0] == 'L' && f[1] >= '1' && f[1] <= '4':
			outLayout = int(f[1] - '0')
		default:
			if n, err := strconv.Atoi(f); err == nil && n >= 1 && n <= len(topBoards) {
				boards = append(boards, n)
			}
		}
	}
	return boards, outLayout
}

// runTopFive shows ViSiON/2's Top Five listings. With board numbers (or
// ALL) as arguments it shows those and returns; otherwise it offers the
// High/Low Statistics menu. "L1".."L4" picks the layout.
func runTopFive(c *cmdCtx, args string) (*user.User, string, error) {
	e := c.e
	if c.userManager == nil {
		return c.currentUser, "", nil
	}
	cfg := e.classicConfig()
	boards, layout := parseTopFiveArgs(args, cfg.TopFiveLayout)
	var tmpl *topFiveTemplates
	if layout == 4 {
		if tmpl = e.loadTopFiveTemplates(); tmpl == nil {
			layout = 1
		}
	}
	show := func(nums ...int) {
		users := c.userManager.GetAllUsers()
		for _, n := range nums {
			wv(c.terminal, renderTopBoard(layout, topBoards[n-1], topFiveRows(users, n, cfg.TopFiveCount), tmpl), c.outputMode)
		}
	}
	if len(boards) > 0 {
		show(boards...)
		e.holdScreen(c.s, c.terminal, c.outputMode, c.termWidth, c.termHeight)
		return c.currentUser, "", nil
	}
	ih := getSessionIH(c.s)
	for {
		wv(c.terminal, "\r\n|15High/Low Statistics\r\n|08"+strings.Repeat("\xc4", 30)+"\r\n"+
			"|08[|151|08] |07Top Posters/PCR\r\n|08[|152|08] |07Lowest Posters/PCR\r\n"+
			"|08[|153|08] |07Top Uploaders/K\r\n|08[|154|08] |07Lowest Uploaders/K\r\n"+
			"|08[|155|08] |07Top Downloaders/K\r\n|08[|156|08] |07Lowest Downloaders/K\r\n"+
			"|08[|157|08] |07Top Callers/Lowest Callers\r\n\r\n"+
			"|08[|15#|08] |07Any |08[|15A|08]|07ll |08[|15Q|08]|07uit: |15", c.outputMode)
		key, err := ih.ReadKey()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, "LOGOFF", io.EOF
			}
			return c.currentUser, "", err
		}
		k := unicode.ToUpper(rune(key))
		wv(c.terminal, string(k)+"\r\n", c.outputMode)
		switch {
		case k == 'Q' || key == '\r' || key == 27:
			return c.currentUser, "", nil
		case k == 'A':
			for _, g := range topMenuGroups {
				show(g[0], g[1])
			}
		case k >= '1' && k <= '7':
			g := topMenuGroups[k-'1']
			show(g[0], g[1])
		default:
			continue
		}
		e.holdScreen(c.s, c.terminal, c.outputMode, c.termWidth, c.termHeight)
	}
}

// --- This Day in History ---------------------------------------------------

// renderThisDay is the This Day in History screen for day.
func renderThisDay(day time.Time, events, births []thisday.Entry) string {
	var sb strings.Builder
	sb.WriteString("\r\n|15This Day in History |08\xc4 |11" + day.Format("January 2") + "\r\n|08" + strings.Repeat("\xc4", 50) + "\r\n")
	if len(events) == 0 && len(births) == 0 {
		sb.WriteString("|07Nothing on record for today.\r\n")
		return sb.String()
	}
	if len(events) > 0 {
		sb.WriteString("|14Events\r\n")
		for _, en := range events {
			fmt.Fprintf(&sb, "|03%7s |07%s\r\n", thisday.YearString(en.Year), callerText(en.Text))
		}
	}
	if len(births) > 0 {
		sb.WriteString("|14Born today\r\n")
		for _, en := range births {
			fmt.Fprintf(&sb, "|03%7s |07%s\r\n", thisday.YearString(en.Year), callerText(en.Text))
		}
	}
	return sb.String()
}

// runThisDay shows famous birthdays and events for today (or for MM/DD
// given as the argument). As a login step it shows and moves on; from a
// menu it pauses. The sysop can replace a month's entries with
// data/thisday/<MON>.txt.
func runThisDay(c *cmdCtx, args string) (*user.User, string, error) {
	e := c.e
	day := e.boardNow()
	fields := strings.Fields(strings.ToUpper(args))
	pause := true
	for _, f := range fields {
		switch {
		case f == "NOPAUSE":
			pause = false
		case strings.Count(f, "/") == 1:
			if t, err := time.Parse("1/2", f); err == nil {
				day = time.Date(day.Year(), t.Month(), t.Day(), 12, 0, 0, 0, day.Location())
			}
		}
	}
	events, births := thisday.For(e.dataDir(), day)
	wv(c.terminal, renderThisDay(day, events, births), c.outputMode)
	if pause {
		e.holdScreen(c.s, c.terminal, c.outputMode, c.termWidth, c.termHeight)
	}
	return c.currentUser, "", nil
}

// --- Daily log -------------------------------------------------------------

// renderDailyLog is the daily log table for days, newest first, with totals.
func renderDailyLog(days []dailylog.Day) string {
	var sb strings.Builder
	sb.WriteString("\r\n|15Daily Log\r\n")
	sb.WriteString("|03Date      Calls  Mins  New Posts  Mail  FB   ULs   UL-K   DLs   DL-K\r\n|08" + strings.Repeat("\xc4", 72) + "\r\n")
	row := func(label string, d dailylog.Day, color string) {
		fmt.Fprintf(&sb, "%s%-9s %5d %5d %4d %5d %5d %3d %5d %6d %5d %6d\r\n", color, label,
			d.Calls, d.Minutes, d.NewUsers, d.Posts, d.Mail, d.Feedback, d.Uploads, d.UploadKB, d.Downloads, d.DownloadKB)
	}
	for _, d := range days {
		label := d.Date
		if t, err := time.Parse("2006-01-02", d.Date); err == nil {
			label = t.Format("01/02/06")
		}
		row(label, d, "|07")
	}
	sb.WriteString("|08" + strings.Repeat("\xc4", 72) + "\r\n")
	row("Totals", dailylog.Totals(days), "|15")
	return sb.String()
}

// runDailyLog shows the per-day activity log (ViSiON/2 AD) for the last N
// days, N from the argument or classic.json's dailyLogDays.
func runDailyLog(c *cmdCtx, args string) (*user.User, string, error) {
	e := c.e
	n := e.classicConfig().DailyLogDays
	if v, err := strconv.Atoi(strings.TrimSpace(args)); err == nil && v > 0 && v <= 366 {
		n = v
	}
	days, err := dailylog.Recent(e.dataDir(), n)
	if err != nil {
		slog.Warn("reading daily log", "error", err)
		wv(c.terminal, "\r\n|12The daily log can't be read right now.|07\r\n", c.outputMode)
		return c.currentUser, "", nil
	}
	wv(c.terminal, renderDailyLog(days), c.outputMode)
	e.holdScreen(c.s, c.terminal, c.outputMode, c.termWidth, c.termHeight)
	return c.currentUser, "", nil
}

// --- Small commands --------------------------------------------------------

// runClearScreen clears the caller's screen (/CLS).
func runClearScreen(c *cmdCtx, _ string) (*user.User, string, error) {
	terminalio.WriteProcessedBytes(c.terminal, []byte(ansi.ClearScreen()), c.outputMode)
	return c.currentUser, "", nil
}

// runSetLastCall lets callers set their own last-call date (ViSiON/2 AL),
// so the newscans treat everything since then as new. The date comes from
// the argument or a prompt: MM/DD/YY, or T for today.
func runSetLastCall(c *cmdCtx, args string) (*user.User, string, error) {
	e := c.e
	u := c.currentUser
	if u == nil {
		return nil, "", nil
	}
	cur := "Never"
	if !u.PreviousLogin.IsZero() {
		cur = boardTime(u.PreviousLogin).Format("01/02/06")
	}
	input := strings.TrimSpace(args)
	if input == "" {
		wv(c.terminal, "\r\n|07Your last call: |15"+cur+"\r\n|07New last-call date |08(|15MM/DD/YY|08, |15T|08=today, Enter=keep)|07: |15", c.outputMode)
		line, err := readScanLine(getSessionIH(c.s), c.terminal, c.outputMode, 10)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, "LOGOFF", io.EOF
			}
			if errors.Is(err, errInputAborted) {
				return u, "", nil
			}
			return u, "", err
		}
		input = strings.TrimSpace(line)
	}
	if input == "" {
		return u, "", nil
	}
	var when time.Time
	if strings.EqualFold(input, "T") {
		now := e.boardNow()
		when = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	} else {
		t, ok := parseScanDate(input)
		if !ok {
			wv(c.terminal, "\r\n|12Invalid date.|07\r\n", c.outputMode)
			return u, "", nil
		}
		when = t
	}
	if when.After(time.Now()) {
		wv(c.terminal, "\r\n|12That date is in the future.|07\r\n", c.outputMode)
		return u, "", nil
	}
	prev := u.PreviousLogin
	u.PreviousLogin = when
	if err := c.userManager.UpdateUser(u); err != nil {
		u.PreviousLogin = prev
		slog.Error("saving last-call date", "node", c.nodeNumber, "handle", u.Handle, "error", err)
		wv(c.terminal, "\r\n|12Could not save the date.|07\r\n", c.outputMode)
		return u, "", nil
	}
	wv(c.terminal, "\r\n|10Last call set to "+boardTime(when).Format("01/02/06")+".|07\r\n", c.outputMode)
	return u, "", nil
}

// --- Randomized screens ----------------------------------------------------

// numberedScreens lists base.1, base.2 ... up to the first gap in the menu
// set's ansi folder, as PRELOGON.n is found.
func (e *MenuExecutor) numberedScreens(base string) []string {
	var out []string
	for i := 1; i <= 20; i++ {
		path, _, ok, err := e.Menus().Locate("ansi", fmt.Sprintf("%s.%d", base, i))
		if err != nil || !ok {
			break
		}
		out = append(out, path)
	}
	return out
}

// pickScreen returns a random base.n screen, or the fallback's path when
// there is none ("" when that is missing too).
func (e *MenuExecutor) pickScreen(base, fallback string) string {
	if list := e.numberedScreens(base); len(list) > 0 {
		return list[rand.Intn(len(list))]
	}
	if fallback == "" {
		return ""
	}
	path, _, ok, err := e.Menus().Locate("ansi", fallback)
	if err != nil || !ok {
		return ""
	}
	return path
}

// runWelcomeScreen shows a random WELCOME.n screen after login, or
// WELCOME.ANS, and nothing when the theme has neither (ViSiON/2 showed
// WELCOME.n the same way).
func runWelcomeScreen(c *cmdCtx, _ string) (*user.User, string, error) {
	e := c.e
	path := e.pickScreen("WELCOME", "WELCOME.ANS")
	if path == "" {
		return c.currentUser, "", nil
	}
	data, err := ansi.GetAnsiFileContent(path)
	if err != nil {
		slog.Warn("reading welcome screen", "path", path, "error", err)
		return c.currentUser, "", nil
	}
	data = e.axisArtTokens(data, c.nodeNumber, c.currentUser)
	terminalio.WriteProcessedBytes(c.terminal, []byte(ansi.ClearScreen()), c.outputMode)
	_ = writeArt(c.terminal, data, c.outputMode, c.termWidth)
	return c.currentUser, "", nil
}
