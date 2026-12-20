package menu

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/dailylog"
	"github.com/ViSiON-3/vision-3-bbs/internal/file"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// writeClassic writes env's classic.json.
func writeClassic(t *testing.T, env *menuEnv, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(env.cfgDir(), "classic.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// setFileRecord changes a record of env's file manager.
func setFileRecord(t *testing.T, env *menuEnv, id uuid.UUID, fn func(*file.FileRecord)) {
	t.Helper()
	if err := env.e.FileMgr.UpdateFileRecord(id, fn); err != nil {
		t.Fatal(err)
	}
}

func TestDownloadCostAndReward(t *testing.T) {
	cfg := config.FilePointsConfig{DownloadCost: 1, DownloadCostPerMB: 2, UploadReward: 3, UploadRewardPerMB: 1}
	if got := downloadCost(cfg, 0); got != 1 {
		t.Errorf("cost(0) = %d", got)
	}
	if got := downloadCost(cfg, bytesPerMB+1); got != 5 { // 1 + 2*2
		t.Errorf("cost(1MB+1) = %d", got)
	}
	if got := uploadReward(cfg, 2*bytesPerMB+5); got != 5 { // 3 + 1*2
		t.Errorf("reward = %d", got)
	}
	if got := downloadCost(config.FilePointsConfig{DownloadCost: -4}, 10); got != 0 {
		t.Errorf("negative cost = %d", got)
	}
	if !pointsExempt(cfg, nil) || pointsExempt(config.FilePointsConfig{}, &user.User{AccessLevel: 255}) {
		t.Error("exempt rules wrong")
	}
}

func TestEconomyRefusal(t *testing.T) {
	today := "2026-12-20"
	base := config.FilePointsConfig{Enabled: true, DownloadCost: 2, ExemptLevel: 250}
	u := &user.User{ID: 5, AccessLevel: 10, FilePoints: 3}

	var b dlBudget
	if why := economyRefusal(config.FilePointsConfig{DownloadCost: 99}, u, nil, 10, today, &b); why != "" {
		t.Errorf("disabled refused: %s", why)
	}
	b = dlBudget{}
	if why := economyRefusal(base, u, nil, 10, today, &b); why != "" || b.points != 2 {
		t.Fatalf("first: %q %+v", why, b)
	}
	if why := economyRefusal(base, u, nil, 10, today, &b); !strings.Contains(why, "costs 2 file points and you have 1") {
		t.Errorf("second: %q", why)
	}
	if why := economyRefusal(base, &user.User{AccessLevel: 255}, nil, 10, today, &dlBudget{}); why != "" {
		t.Errorf("exempt refused: %s", why)
	}
	own := &file.FileRecord{UploadedByID: 5}
	if why := economyRefusal(base, &user.User{ID: 5, AccessLevel: 10}, own, 10, today, &dlBudget{}); why != "" {
		t.Errorf("own file refused: %s", why)
	}

	kb := config.FilePointsConfig{Enabled: true, DailyKBLimit: 100}
	heavy := &user.User{ID: 6, AccessLevel: 10}
	heavy.AddDownloadedKB(time.Date(2026, 12, 20, 9, 0, 0, 0, time.Local), 90)
	if why := economyRefusal(kb, heavy, nil, 20*1024, today, &dlBudget{}); !strings.Contains(why, "daily limit of 100K (10K left") {
		t.Errorf("kb limit: %q", why)
	}
	if why := economyRefusal(kb, heavy, nil, 20*1024, "2026-12-21", &dlBudget{}); why != "" {
		t.Errorf("next day refused: %q", why)
	}

	ratio := config.FilePointsConfig{Enabled: true, RatioEnforced: true, MinUploadRatio: 50, RatioFreeDownloads: 2}
	leech := &user.User{ID: 7, AccessLevel: 10, NumDownloads: 1}
	if why := economyRefusal(ratio, leech, nil, 10, today, &dlBudget{}); why != "" {
		t.Errorf("free download refused: %q", why)
	}
	leech.NumDownloads = 4
	if why := economyRefusal(ratio, leech, nil, 10, today, &dlBudget{}); !strings.Contains(why, "ratio is under 50%") {
		t.Errorf("ratio: %q", why)
	}
	leech.NumUploads = 3
	if why := economyRefusal(ratio, leech, nil, 10, today, &dlBudget{}); why != "" {
		t.Errorf("good ratio refused: %q", why)
	}
	kbRatio := config.FilePointsConfig{Enabled: true, RatioEnforced: true, MinKBRatio: 10}
	if why := economyRefusal(kbRatio, &user.User{ID: 8, DownloadedBytes: 1000, UploadedBytes: 10}, nil, 10, today, &dlBudget{}); !strings.Contains(why, "K ratio") {
		t.Errorf("kb ratio: %q", why)
	}
}

func TestGateDownloadsPrivateAndPassword(t *testing.T) {
	env := newMenuEnv(t)
	pubID, pubPath := addReviewUpload(t, env, 1, "PUBLIC.ZIP", 10)
	privID, privPath := addReviewUpload(t, env, 1, "PRIVATE.ZIP", 10)
	pwID, pwPath := addReviewUpload(t, env, 1, "LOCKED.ZIP", 10)
	setFileRecord(t, env, privID, func(r *file.FileRecord) { r.SendTo = "Sysop"; r.UploadedByID = 1 })
	hash, err := file.HashFilePassword("opensesame")
	if err != nil {
		t.Fatal(err)
	}
	setFileRecord(t, env, pwID, func(r *file.FileRecord) { r.PasswordHash = hash; r.UploadedByID = 1 })
	paths := []string{pubPath, privPath, pwPath}
	ids := []uuid.UUID{pubID, privID, pwID}

	gate := func(u *user.User, input string) ([]string, int, runResult) {
		var kept []string
		var dropped int
		r := env.run(func(c *cmdCtx, _ string) (*user.User, string, error) {
			kept, _, dropped = c.e.gateDownloads(c.s, c.terminal, u, paths, ids, c.outputMode)
			return u, "", nil
		}, u, "", input)
		return kept, dropped, r
	}

	kept, dropped, r := gate(env.caller, "opensesame\r")
	if len(kept) != 2 || kept[0] != pubPath || kept[1] != pwPath || dropped != 1 {
		t.Errorf("caller with password kept %v dropped %d", kept, dropped)
	}
	if !r.has("That file is not for", "LOCKED.ZIP") {
		t.Errorf("output:\n%s", r.text())
	}
	kept, dropped, r = gate(env.caller, "guess\r")
	if len(kept) != 1 || dropped != 2 || !r.has("Wrong password") {
		t.Errorf("wrong password kept %v dropped %d\n%s", kept, dropped, r.text())
	}
	if kept, dropped, _ := gate(env.sysop, ""); len(kept) != 3 || dropped != 0 {
		t.Errorf("sysop kept %v dropped %d", kept, dropped)
	}
	// No IDs (a file with no record) is never gated.
	env.run(func(c *cmdCtx, _ string) (*user.User, string, error) {
		k, _, d := c.e.gateDownloads(c.s, c.terminal, env.caller, paths, nil, c.outputMode)
		if len(k) != 3 || d != 0 {
			t.Errorf("no ids kept %v dropped %d", k, d)
		}
		return nil, "", nil
	}, env.caller, "", "")

	// The viewers honour the same check.
	env.caller.CurrentFileAreaID = 1
	if r := env.runCmd("TYPE_TEXT_FILE", env.caller, "", "PRIVATE.ZIP\r"); !r.has("not for") {
		t.Errorf("TYPE of a private file:\n%s", r.text())
	}
}

func TestTransferSendClassicAccounting(t *testing.T) {
	env := newMenuEnv(t)
	writeClassic(t, env, `{"filePoints": {"enabled": true, "downloadCost": 3, "exemptLevel": 250}}`)
	id, path := addReviewUpload(t, env, 1, "GAME.ZIP", 2048)
	setFileRecord(t, env, id, func(r *file.FileRecord) {
		r.NotifyUploader = true
		r.UploadedBy = "Sysop"
		r.UploadedByID = 1
	})
	env.caller.FilePoints = 5

	send := func() (int, int) {
		var ok, failed int
		env.run(func(c *cmdCtx, _ string) (*user.User, string, error) {
			ok, failed = c.e.runTransferSend(c.s, c.terminal, statsTestProtocol(t, "success", false), []string{path}, []uuid.UUID{id}, c.outputMode, c.nodeNumber, c.currentUser)
			return nil, "", nil
		}, env.caller, "", "")
		return ok, failed
	}
	if ok, failed := send(); ok != 1 || failed != 0 {
		t.Fatalf("first send %d/%d", ok, failed)
	}
	if env.caller.FilePoints != 2 {
		t.Errorf("points after = %d, want 2", env.caller.FilePoints)
	}
	if kb := env.caller.DownloadedKBOn(dailylog.DateKey(env.e.boardNow())); kb != 2 {
		t.Errorf("K today = %d", kb)
	}
	if ok, failed := send(); ok != 0 || failed != 1 {
		t.Errorf("second send (too few points) %d/%d", ok, failed)
	}

	days, err := dailylog.Recent(env.dataDir(), 1)
	if err != nil || days[0].Downloads != 1 || days[0].DownloadKB != 2 {
		t.Errorf("daily log %+v %v", days, err)
	}
	log, err := dailylog.Transfers(env.dataDir())
	if err != nil || len(log) != 1 || log[0].Dir != "DL" || log[0].File != "GAME.ZIP" || log[0].Handle != "Caller" || log[0].Area != "GENERAL" {
		t.Errorf("transfer log %+v %v", log, err)
	}
	areaID, n := privMailCount(t, env)
	if n != 1 {
		t.Fatalf("%d receipts", n)
	}
	m, err := env.e.MessageMgr.GetMessage(areaID, 1)
	if err != nil || m.Subject != "Download receipt: GAME.ZIP" || m.To != "Sysop" || !strings.Contains(m.Body, "Caller downloaded your file GAME.ZIP") {
		t.Errorf("receipt %+v %v", m, err)
	}

	// The uploader fetching its own file gets no receipt and pays nothing.
	env.run(func(c *cmdCtx, _ string) (*user.User, string, error) {
		c.e.runTransferSend(c.s, c.terminal, statsTestProtocol(t, "success", true), []string{path}, []uuid.UUID{id}, c.outputMode, c.nodeNumber, env.sysop)
		return nil, "", nil
	}, env.sysop, "", "")
	if _, n := privMailCount(t, env); n != 1 {
		t.Errorf("own download sent a receipt")
	}
}

func TestAfterFileUploaded(t *testing.T) {
	env := newMenuEnv(t)
	rec := file.FileRecord{AreaID: 1, Filename: "NEW.ZIP", Size: 3 * bytesPerMB}
	env.e.afterFileUploaded(env.caller, rec, 1)
	if env.caller.FilePoints != 0 {
		t.Errorf("points with the economy off = %d", env.caller.FilePoints)
	}
	writeClassic(t, env, `{"filePoints": {"enabled": true, "uploadReward": 2, "uploadRewardPerMB": 1}}`)
	env.e.afterFileUploaded(env.caller, rec, 1)
	if env.caller.FilePoints != 5 {
		t.Errorf("points = %d, want 5", env.caller.FilePoints)
	}
	days, _ := dailylog.Recent(env.dataDir(), 1)
	if days[0].Uploads != 2 || days[0].UploadKB != 2*3*1024 {
		t.Errorf("daily log %+v", days[0])
	}
	log, _ := dailylog.Transfers(env.dataDir())
	if len(log) != 2 || log[0].Dir != "UL" {
		t.Errorf("transfer log %+v", log)
	}
}

func TestFileOptions(t *testing.T) {
	env := newMenuEnv(t)
	id, _ := addReviewUpload(t, env, 1, "MINE.ZIP", 10)
	setFileRecord(t, env, id, func(r *file.FileRecord) { r.UploadedByID = 2 })
	env.caller.CurrentFileAreaID = 1

	r := env.runCmd("FILEOPTIONS", env.caller, "", "MINE.ZIP\rSnobody\rSsysop\rPsecret\rNQ")
	if r.err != nil || !r.has("Options for MINE.ZIP", "No such user") {
		t.Fatalf("output:\n%s", r.text())
	}
	rec := reloadedFileRecord(t, env, id)
	if rec.SendTo != "Sysop" || !rec.PasswordMatches("secret") || !rec.HasPassword() || !rec.NotifyUploader {
		t.Errorf("record = %+v", rec)
	}

	r = env.runCmd("FILEOPTIONS", env.caller, "", "MINE.ZIP\rS\rP\rN\x1b")
	rec = reloadedFileRecord(t, env, id)
	if rec.SendTo != "" || rec.HasPassword() || rec.NotifyUploader {
		t.Errorf("cleared record = %+v\n%s", rec, r.text())
	}

	other := &user.User{ID: 9, Handle: "Other", AccessLevel: 10, CurrentFileAreaID: 1}
	if r := env.runCmd("FILEOPTIONS", other, "", "MINE.ZIP\r"); !r.has("Only the uploader") {
		t.Errorf("non-owner:\n%s", r.text())
	}
	sysop := env.sysop
	sysop.CurrentFileAreaID = 1
	if r := env.runCmd("FILEOPTIONS", sysop, "", "MINE.ZIP\rQ"); !r.has("Options for MINE.ZIP") {
		t.Errorf("sysop:\n%s", r.text())
	}
	if r := env.runCmd("FILEOPTIONS", env.caller, "", "MINE.ZIP\r"); r.next != "LOGOFF" {
		t.Errorf("EOF next = %q", r.next)
	}
	if r := env.runCmd("FILEOPTIONS", nil, "", ""); r.raw != "" {
		t.Errorf("logged out: %q", r.raw)
	}
}

func TestViewTransferLog(t *testing.T) {
	env := newMenuEnv(t)
	for _, tr := range []dailylog.Transfer{
		{Handle: "Caller", UserID: 2, Dir: "DL", File: "ONE.ZIP", Bytes: 2048},
		{Handle: "Sysop", UserID: 1, Dir: "UL", File: "TWO.ZIP", Bytes: 1},
		{Handle: "Caller", UserID: 2, Dir: "UL", File: "THREE.ZIP", Bytes: 1},
	} {
		if err := dailylog.AppendTransfer(env.dataDir(), tr, 0); err != nil {
			t.Fatal(err)
		}
	}
	r := env.runCmd("VIEWTRANSLOG", env.caller, "", "\r")
	if !r.has("Transfer Log", "ONE.ZIP", "THREE.ZIP") || r.has("TWO.ZIP") {
		t.Errorf("caller:\n%s", r.text())
	}
	if strings.Index(r.text(), "THREE.ZIP") > strings.Index(r.text(), "ONE.ZIP") {
		t.Error("not newest first")
	}
	r = env.runCmd("VIEWTRANSLOG", env.sysop, "sys", "\r")
	if !r.has("TWO.ZIP") || r.has("ONE.ZIP") {
		t.Errorf("sysop filtered:\n%s", r.text())
	}
	r = env.runCmd("VIEWTRANSLOG", env.sysop, "1", "\r")
	if !r.has("THREE.ZIP") || r.has("TWO.ZIP") {
		t.Errorf("sysop limit 1:\n%s", r.text())
	}
	other := &user.User{ID: 9, Handle: "Other", AccessLevel: 10}
	if r := env.runCmd("VIEWTRANSLOG", other, "", "\r"); !r.has("No transfers logged") {
		t.Errorf("other:\n%s", r.text())
	}
}

func TestTransferLogKeep(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 5; i++ {
		if err := dailylog.AppendTransfer(dir, dailylog.Transfer{Handle: "x", Dir: "DL", File: string(rune('A' + i))}, 3); err != nil {
			t.Fatal(err)
		}
	}
	log, err := dailylog.Transfers(dir)
	if err != nil || len(log) != 3 || log[0].File != "E" || log[2].File != "C" {
		t.Errorf("log %+v %v", log, err)
	}
	if log, err := dailylog.Transfers(t.TempDir()); err != nil || log != nil {
		t.Errorf("empty = %v %v", log, err)
	}
}

func TestParseMemberPicks(t *testing.T) {
	tests := map[string][]int{
		"*":         {0, 1, 2, 3},
		"all":       {0, 1, 2, 3},
		"1,3":       {0, 2},
		"4-2":       {1, 2, 3},
		"2-9, 1 x":  {0, 1, 2, 3},
		"":          {},
		"0,5,abc-1": {},
	}
	for in, want := range tests {
		got := parseMemberPicks(in, 4)
		if !equalInts(got, want) {
			t.Errorf("%q = %v, want %v", in, got, want)
		}
	}
}

// makeZip writes a zip of members (name -> content; a name ending in / is a
// directory) to path.
func makeZip(t *testing.T, path string, members [][2]string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, m := range members {
		w, err := zw.Create(m[0])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(m[1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func zipNames(t *testing.T, path string) []string {
	t.Helper()
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = zr.Close() }()
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	return names
}

func TestBuildExtractZip(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "SRC.ZIP")
	makeZip(t, src, [][2]string{{"readme.txt", "hi"}, {"docs/", ""}, {"../../evil.txt", "x"}, {"game/run.exe", "MZ"}})
	out, added, err := buildExtractZip(src, t.TempDir(), []int{0, 1, 2, 3, 7})
	if err != nil || added != 3 {
		t.Fatalf("added %d err %v", added, err)
	}
	if got := strings.Join(zipNames(t, out), ","); got != "readme.txt,evil.txt,game/run.exe" {
		t.Errorf("names = %s", got)
	}
	if _, _, err := buildExtractZip(filepath.Join(dir, "missing.zip"), dir, []int{0}); err == nil {
		t.Error("missing source should fail")
	}
}

func TestExtractFilesCommand(t *testing.T) {
	env := newMenuEnv(t)
	id, path := addReviewUpload(t, env, 1, "PACK.ZIP", 1)
	makeZip(t, path, [][2]string{{"a.txt", "aaa"}, {"b.txt", "bbb"}, {"c.txt", "ccc"}})
	dest := doorcovSendProtocol(t, env, "0")
	env.sysop.CurrentFileAreaID = 1

	r := env.runCmd("EXTRACTFILES", env.sysop, "", "PACK.ZIP\r1,3\r\r")
	if r.err != nil || !r.has("Members of PACK.ZIP", "a.txt", "c.txt", "Packed 2 member(s)") {
		t.Fatalf("output:\n%s", r.text())
	}
	if got := strings.Join(zipNames(t, filepath.Join(dest, "EXTRACT.ZIP")), ","); got != "a.txt,c.txt" {
		t.Errorf("EXTRACT.ZIP = %s", got)
	}
	if r := env.runCmd("EXTRACTFILES", env.sysop, "", "PACK.ZIP\r\r"); r.has("Packed") {
		t.Errorf("Enter extracted:\n%s", r.text())
	}

	// Below the area's download ACS.
	env.caller.CurrentFileAreaID = 1
	if r := env.runCmd("EXTRACTFILES", env.caller, "", "PACK.ZIP\r"); r.has("Members of") {
		t.Errorf("caller below download ACS:\n%s", r.text())
	}
	// Not a zip.
	if err := os.WriteFile(path, []byte("not a zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := env.runCmd("EXTRACTFILES", env.sysop, "", "PACK.ZIP\r"); !r.has("Only ZIP archives") {
		t.Errorf("non-zip:\n%s", r.text())
	}
	// Private to someone else.
	setFileRecord(t, env, id, func(r *file.FileRecord) { r.SendTo = "Sysop" })
	elevated := &user.User{ID: 4, Handle: "Elev", AccessLevel: 100, CurrentFileAreaID: 1}
	if r := env.runCmd("EXTRACTFILES", elevated, "", "PACK.ZIP\r"); !r.has("not for") {
		t.Errorf("private:\n%s", r.text())
	}
	if r := env.runCmd("EXTRACTFILES", nil, "", ""); r.raw != "" {
		t.Errorf("logged out: %q", r.raw)
	}
}
