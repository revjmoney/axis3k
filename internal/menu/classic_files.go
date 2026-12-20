package menu

// ViSiON/2 file features: private and passworded files, download receipts
// for uploaders, the transfer log, archive extraction into EXTRACT.ZIP and
// the optional file-point economy (point costs, upload rewards, a daily K
// limit and upload/download ratios), which is off unless classic.json
// turns it on.

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/dailylog"
	"github.com/ViSiON-3/vision-3-bbs/internal/file"
	"github.com/ViSiON-3/vision-3-bbs/internal/message"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
	"github.com/gliderlabs/ssh"
	"github.com/google/uuid"
	"golang.org/x/term"
)

const bytesPerMB = 1024 * 1024

// isCoSysop reports whether u is at or above the co-sysop level.
func (e *MenuExecutor) isCoSysop(u *user.User) bool {
	lvl := e.GetServerConfig().CoSysOpLevel
	if lvl <= 0 {
		lvl = 250
	}
	return u != nil && u.AccessLevel >= lvl
}

// fileAccess applies a record's SendTo and password to u, asking for the
// password when one is set. Co-sysops and the uploader always pass. A false
// result has already told the caller why.
func (e *MenuExecutor) fileAccess(s ssh.Session, terminal *term.Terminal, u *user.User, rec *file.FileRecord, mode ansi.OutputMode) (bool, error) {
	if rec == nil || e.isCoSysop(u) {
		return true, nil
	}
	id, handle := 0, ""
	if u != nil {
		id, handle = u.ID, u.Handle
	}
	if !rec.SendToAllows(id, handle) {
		msg := e.Strings().PrivateFile
		if msg == "" {
			msg = "|09That file is not for you!"
		}
		wv(terminal, "\r\n"+msg+"|07\r\n", mode)
		return false, nil
	}
	if !rec.HasPassword() || rec.UploadedByAccount(id) {
		return true, nil
	}
	prompt := e.Strings().FilePassword
	if prompt == "" {
		prompt = "|09Enter File Password|CR|08:"
	}
	wv(terminal, "\r\n|07"+callerText(rec.Filename)+"\r\n"+prompt+" |15", mode)
	pw, err := readPasswordSecurely(s, terminal, mode)
	if err != nil {
		return false, err
	}
	if !rec.PasswordMatches(pw) {
		slog.Info("wrong file password", "handle", handle, "file", rec.Filename)
		wv(terminal, "\r\n|12Wrong password.|07\r\n", mode)
		return false, nil
	}
	return true, nil
}

// --- File points, daily K limit and ratios ------------------------------------

// pointsExempt reports whether u is outside the file-point economy.
func pointsExempt(cfg config.FilePointsConfig, u *user.User) bool {
	return u == nil || (cfg.ExemptLevel > 0 && u.AccessLevel >= cfg.ExemptLevel)
}

// downloadCost is what a download of size bytes costs in file points.
func downloadCost(cfg config.FilePointsConfig, size int64) int {
	cost := cfg.DownloadCost
	if cfg.DownloadCostPerMB > 0 && size > 0 {
		cost += cfg.DownloadCostPerMB * int((size+bytesPerMB-1)/bytesPerMB)
	}
	return max(cost, 0)
}

// uploadReward is what an upload of size bytes earns in file points.
func uploadReward(cfg config.FilePointsConfig, size int64) int {
	reward := cfg.UploadReward
	if cfg.UploadRewardPerMB > 0 && size > 0 {
		reward += cfg.UploadRewardPerMB * int(size/bytesPerMB)
	}
	return max(reward, 0)
}

// dlBudget is what a batch has used so far against u's limits.
type dlBudget struct {
	points    int
	kb        int64
	downloads int
	bytes     int64
}

// economyRefusal returns why u may not also download rec (size bytes) on
// top of b, or "" when the download fits, and charges b when it does.
func economyRefusal(cfg config.FilePointsConfig, u *user.User, rec *file.FileRecord, size int64, today string, b *dlBudget) string {
	if !cfg.Enabled || pointsExempt(cfg, u) || (rec != nil && rec.UploadedByAccount(u.ID)) {
		return ""
	}
	kb := (size + 1023) / 1024
	if cfg.DailyKBLimit > 0 && u.DownloadedKBOn(today)+b.kb+kb > int64(cfg.DailyKBLimit) {
		return fmt.Sprintf("that would pass your daily limit of %dK (%dK left today)", cfg.DailyKBLimit, max(int64(cfg.DailyKBLimit)-u.DownloadedKBOn(today)-b.kb, 0))
	}
	if cfg.RatioEnforced && u.NumDownloads+b.downloads >= cfg.RatioFreeDownloads {
		downloads := u.NumDownloads + b.downloads + 1
		if cfg.MinUploadRatio > 0 && u.NumUploads*100 < cfg.MinUploadRatio*downloads {
			return fmt.Sprintf("your upload/download ratio is under %d%%; upload something first", cfg.MinUploadRatio)
		}
		dlBytes := u.DownloadedBytes + b.bytes + size
		if cfg.MinKBRatio > 0 && u.UploadedBytes*100 < int64(cfg.MinKBRatio)*dlBytes {
			return fmt.Sprintf("your upload/download K ratio is under %d%%; upload something first", cfg.MinKBRatio)
		}
	}
	if cost := downloadCost(cfg, size); cost > 0 && u.FilePoints < b.points+cost {
		return fmt.Sprintf("it costs %d file points and you have %d", cost, u.FilePoints-b.points)
	}
	b.points += downloadCost(cfg, size)
	b.kb += kb
	b.downloads++
	b.bytes += size
	return ""
}

// gateDownloads drops from paths (and the matching fileIDs) every file
// account may not have: another caller's private file, a passworded file
// whose password it does not know, or one the file-point economy refuses.
// It returns what is left and how many were dropped.
func (e *MenuExecutor) gateDownloads(s ssh.Session, terminal *term.Terminal, account *user.User, paths []string, fileIDs []uuid.UUID, mode ansi.OutputMode) ([]string, []uuid.UUID, int) {
	if account == nil || len(fileIDs) == 0 {
		return paths, fileIDs, 0
	}
	cfg := e.classicConfig().FilePoints
	today := dailylog.DateKey(e.boardNow())
	var budget dlBudget
	keptPaths := make([]string, 0, len(paths))
	keptIDs := make([]uuid.UUID, 0, len(fileIDs))
	dropped := 0
	for i, p := range paths {
		var id uuid.UUID
		if i < len(fileIDs) {
			id = fileIDs[i]
		}
		var rec *file.FileRecord
		if id != uuid.Nil {
			if r, err := e.FileMgr.GetFileRecordByID(id); err == nil {
				rec = r
			}
		}
		if rec != nil {
			ok, err := e.fileAccess(s, terminal, account, rec, mode)
			if err != nil && isSessionFatal(err) {
				return nil, nil, len(paths)
			}
			if !ok {
				dropped++
				continue
			}
			size := rec.Size
			if info, err := os.Stat(p); err == nil {
				size = info.Size()
			}
			if why := economyRefusal(cfg, account, rec, size, today, &budget); why != "" {
				wv(terminal, "\r\n|12"+callerText(rec.Filename)+" not sent: "+why+".|07\r\n", mode)
				dropped++
				continue
			}
		}
		keptPaths = append(keptPaths, p)
		keptIDs = append(keptIDs, id)
	}
	return keptPaths, keptIDs, dropped
}

// --- After a transfer ----------------------------------------------------------

// transferLog adds one entry to the transfer log.
func (e *MenuExecutor) transferLog(u *user.User, node int, dir, name string, areaID int, size int64) {
	t := dailylog.Transfer{Node: node, Dir: dir, File: name, Bytes: size}
	if u != nil {
		t.Handle, t.UserID = u.Handle, u.ID
	}
	if area, ok := e.FileMgr.GetAreaByID(areaID); ok && area != nil {
		t.Area = area.Tag
	}
	if err := dailylog.AppendTransfer(e.dataDir(), t, e.classicConfig().TransferLogKeep); err != nil {
		slog.Warn("writing transfer log", "error", err)
	}
}

// afterFileDownloaded counts one finished download of path (fileID may be
// uuid.Nil for a file with no record): the daily log, the transfer log, the
// caller's K today and file points, and the uploader's receipt. The caller
// saves account.
func (e *MenuExecutor) afterFileDownloaded(account *user.User, fileID uuid.UUID, path string, node int) {
	var size int64
	if info, err := os.Stat(path); err == nil {
		size = info.Size()
	}
	var rec *file.FileRecord
	if fileID != uuid.Nil {
		if r, err := e.FileMgr.GetFileRecordByID(fileID); err == nil {
			rec = r
		}
	}
	dailylog.Update(e.dataDir(), func(d *dailylog.Day) {
		d.Downloads++
		d.DownloadKB += (size + 1023) / 1024
	})
	areaID := 0
	if rec != nil {
		areaID = rec.AreaID
	}
	e.transferLog(account, node, "DL", filepath.Base(path), areaID, size)
	if account == nil || rec == nil {
		return
	}
	account.AddDownloadedKB(e.boardNow(), (size+1023)/1024)
	cfg := e.classicConfig().FilePoints
	if cfg.Enabled && !pointsExempt(cfg, account) && !rec.UploadedByAccount(account.ID) {
		account.FilePoints = max(account.FilePoints-downloadCost(cfg, size), 0)
	}
	if rec.NotifyUploader && rec.UploadedByID > 0 && rec.UploadedByID != account.ID {
		e.sendDownloadReceipt(account, rec)
	}
}

// sendDownloadReceipt mails rec's uploader that account downloaded it
// (ViSiON/2's "notify you when it is leeched").
func (e *MenuExecutor) sendDownloadReceipt(account *user.User, rec *file.FileRecord) {
	area, ok := e.MessageMgr.GetAreaByTag("PRIVMAIL")
	if !ok {
		return
	}
	body := fmt.Sprintf("%s downloaded your file %s on %s.\r", account.Handle, rec.Filename, e.boardNow().Format("01/02/06 at 3:04 pm"))
	if _, err := e.MessageMgr.Post(area.ID, account.Handle, rec.UploadedBy, "Download receipt: "+rec.Filename, body,
		message.PostOptions{Private: true, RecipientID: rec.UploadedByID}); err != nil {
		slog.Warn("sending download receipt", "file", rec.Filename, "error", err)
	}
}

// afterFileUploaded counts one accepted upload: the daily log, the transfer
// log and, when the file-point economy is on, the upload reward. The caller
// saves u.
func (e *MenuExecutor) afterFileUploaded(u *user.User, rec file.FileRecord, node int) {
	dailylog.Update(e.dataDir(), func(d *dailylog.Day) {
		d.Uploads++
		d.UploadKB += (rec.Size + 1023) / 1024
	})
	e.transferLog(u, node, "UL", rec.Filename, rec.AreaID, rec.Size)
	cfg := e.classicConfig().FilePoints
	if cfg.Enabled && u != nil {
		u.FilePoints += uploadReward(cfg, rec.Size)
	}
}

// --- FILEOPTIONS ---------------------------------------------------------------

// runFileOptions lets a file's uploader (or a co-sysop) make it private to
// one caller, give it a download password, and ask for download receipts.
func runFileOptions(c *cmdCtx, _ string) (*user.User, string, error) {
	e := c.e
	u := c.currentUser
	if u == nil {
		return nil, "", nil
	}
	rec, _, retUser, action, err := promptAndResolveFile(e, c.s, c.terminal, u, c.nodeNumber, "change", c.outputMode)
	if rec == nil {
		return retUser, action, err
	}
	if !rec.UploadedByAccount(u.ID) && !e.isCoSysop(u) {
		wv(c.terminal, "\r\n|12Only the uploader or a SysOp can change that file.|07\r\n", c.outputMode)
		return u, "", nil
	}
	for {
		sendTo := rec.SendTo
		if sendTo == "" {
			sendTo = "everyone"
		}
		pw := "none"
		if rec.HasPassword() {
			pw = "set"
		}
		notify := "No"
		if rec.NotifyUploader {
			notify = "Yes"
		}
		wv(c.terminal, fmt.Sprintf("\r\n|15Options for %s\r\n|08[|15S|08] |07Send to       : |11%s\r\n|08[|15P|08] |07Password      : |11%s\r\n|08[|15N|08] |07Download mail : |11%s\r\n|08[|15Q|08] |07Quit\r\n|07Choice: |15",
			callerText(rec.Filename), callerText(sendTo), pw, notify), c.outputMode)
		key, err := getSessionIH(c.s).ReadKey()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, "LOGOFF", io.EOF
			}
			return u, "", err
		}
		k := strings.ToUpper(string(rune(key)))
		wv(c.terminal, k+"\r\n", c.outputMode)
		var update func(*file.FileRecord)
		switch k {
		case "S":
			wv(c.terminal, "|07Send to |08(|15handle|08, Enter for everyone)|07: |15", c.outputMode)
			line, err := readLineFromSessionIHMax(c.s, c.terminal, 30)
			if err != nil {
				return u, "", nil
			}
			to := strings.TrimSpace(line)
			if to != "" {
				target, ok := c.userManager.GetUser(to)
				if !ok || target == nil || target.DeletedUser {
					wv(c.terminal, "|12No such user.|07\r\n", c.outputMode)
					continue
				}
				to = target.Handle
			}
			update = func(r *file.FileRecord) { r.SendTo = to }
		case "P":
			wv(c.terminal, "|07New password |08(|15Enter for none|08)|07: |15", c.outputMode)
			line, err := readPasswordSecurely(c.s, c.terminal, c.outputMode)
			if err != nil {
				return u, "", nil
			}
			hash, herr := file.HashFilePassword(line)
			if herr != nil {
				wv(c.terminal, "\r\n|12That password can't be used.|07\r\n", c.outputMode)
				continue
			}
			update = func(r *file.FileRecord) { r.PasswordHash = hash }
		case "N":
			want := !rec.NotifyUploader
			update = func(r *file.FileRecord) { r.NotifyUploader = want }
		case "Q", "\r", "\n", "\x1b":
			return u, "", nil
		default:
			continue
		}
		if err := e.FileMgr.UpdateFileRecord(rec.ID, update); err != nil {
			slog.Error("saving file options", "file", rec.Filename, "error", err)
			wv(c.terminal, "\r\n|12Could not save that.|07\r\n", c.outputMode)
			return u, "", nil
		}
		if r, err := e.FileMgr.GetFileRecordByID(rec.ID); err == nil {
			rec = r
		}
		slog.Info("file options changed", "node", c.nodeNumber, "handle", u.Handle, "file", rec.Filename, "option", k)
	}
}

// --- VIEWTRANSLOG --------------------------------------------------------------

// runViewTransferLog shows the newest transfers: everyone's to a co-sysop,
// the caller's own to anyone else. The argument is the number of entries
// (default 40), optionally followed by a handle to filter on.
func runViewTransferLog(c *cmdCtx, args string) (*user.User, string, error) {
	e := c.e
	u := c.currentUser
	if u == nil {
		return nil, "", nil
	}
	limit := 40
	filter := ""
	for _, f := range strings.Fields(args) {
		if n, err := strconv.Atoi(f); err == nil && n > 0 {
			limit = min(n, 1000)
		} else {
			filter = f
		}
	}
	staff := e.isCoSysop(u)
	all, err := dailylog.Transfers(e.dataDir())
	if err != nil {
		slog.Warn("reading transfer log", "error", err)
	}
	var sb strings.Builder
	sb.WriteString("\r\n|15Transfer Log\r\n|03Date     Time   Dir Who                  File                 Size   Area\r\n|08" + strings.Repeat("\xc4", 76) + "\r\n")
	shown := 0
	for _, t := range all {
		if shown >= limit {
			break
		}
		if !staff && t.UserID != u.ID {
			continue
		}
		if filter != "" && !strings.Contains(strings.ToLower(t.Handle), strings.ToLower(filter)) {
			continue
		}
		color := "|10"
		if t.Dir == "DL" {
			color = "|11"
		}
		fmt.Fprintf(&sb, "|07%s %s%-3s |15%-20.20s |07%-20.20s %5dK |08%s\r\n", boardTime(t.Time).Format("01/02/06 15:04"), color, t.Dir,
			callerText(t.Handle), callerText(t.File), (t.Bytes+1023)/1024, callerText(t.Area))
		shown++
	}
	if shown == 0 {
		sb.WriteString("|07No transfers logged.\r\n")
	}
	wv(c.terminal, sb.String(), c.outputMode)
	e.holdScreen(c.s, c.terminal, c.outputMode, c.termWidth, c.termHeight)
	return u, "", nil
}

// --- EXTRACTFILES --------------------------------------------------------------

// extractMaxBytes caps how much an EXTRACT.ZIP may hold, uncompressed.
const extractMaxBytes = 64 * bytesPerMB

// parseMemberPicks turns "1,3-5" (or "*") into sorted 0-based indexes below n.
func parseMemberPicks(input string, n int) []int {
	input = strings.TrimSpace(input)
	if input == "*" || strings.EqualFold(input, "ALL") {
		out := make([]int, n)
		for i := range out {
			out[i] = i
		}
		return out
	}
	seen := map[int]bool{}
	for _, part := range strings.FieldsFunc(input, func(r rune) bool { return r == ',' || r == ' ' }) {
		lo, hi := part, part
		if a, b, ok := strings.Cut(part, "-"); ok {
			lo, hi = a, b
		}
		from, err1 := strconv.Atoi(strings.TrimSpace(lo))
		to, err2 := strconv.Atoi(strings.TrimSpace(hi))
		if err1 != nil || err2 != nil {
			continue
		}
		if from > to {
			from, to = to, from
		}
		for i := max(from, 1); i <= min(to, n); i++ {
			seen[i-1] = true
		}
	}
	out := make([]int, 0, len(seen))
	for i := range seen {
		out = append(out, i)
	}
	sort.Ints(out)
	return out
}

// buildExtractZip writes the picked members of the zip at src to a new
// EXTRACT.ZIP in dir and returns its path. Directories and members past
// extractMaxBytes are left out.
func buildExtractZip(src, dir string, picks []int) (string, int, error) {
	zr, err := zip.OpenReader(src)
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = zr.Close() }()
	out := filepath.Join(dir, "EXTRACT.ZIP")
	f, err := os.Create(out)
	if err != nil {
		return "", 0, err
	}
	zw := zip.NewWriter(f)
	var total int64
	added := 0
	for _, i := range picks {
		if i < 0 || i >= len(zr.File) {
			continue
		}
		m := zr.File[i]
		if m.FileInfo().IsDir() || total+int64(m.UncompressedSize64) > extractMaxBytes {
			continue
		}
		name := filepath.ToSlash(filepath.Clean("/" + m.Name))[1:]
		if name == "" {
			continue
		}
		rc, err := m.Open()
		if err != nil {
			continue
		}
		hdr := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: m.Modified}
		w, err := zw.CreateHeader(hdr)
		if err == nil {
			_, err = io.Copy(w, io.LimitReader(rc, extractMaxBytes))
		}
		_ = rc.Close()
		if err != nil {
			_ = zw.Close()
			_ = f.Close()
			return "", 0, err
		}
		total += int64(m.UncompressedSize64)
		added++
	}
	if err := zw.Close(); err != nil {
		_ = f.Close()
		return "", 0, err
	}
	return out, added, f.Close()
}

// runExtractFiles is ViSiON/2's archive extraction: pick members of a ZIP
// in the current area and download just those, packed as EXTRACT.ZIP.
func runExtractFiles(c *cmdCtx, _ string) (*user.User, string, error) {
	e := c.e
	u := c.currentUser
	if u == nil {
		return nil, "", nil
	}
	rec, path, retUser, action, err := promptAndResolveFile(e, c.s, c.terminal, u, c.nodeNumber, "extract from", c.outputMode)
	if rec == nil {
		return retUser, action, err
	}
	if ok, err := e.fileAccess(c.s, c.terminal, u, rec, c.outputMode); !ok {
		return u, "", sessionErrOnly(err)
	}
	if area, ok := e.FileMgr.GetAreaByID(rec.AreaID); !ok || (area.ACSDownload != "" && !checkACS(area.ACSDownload, u, c.s, c.terminal, c.sessionStartTime)) {
		e.writeString(c.terminal, c.outputMode, e.Strings().YouCantDownloadHere)
		return u, "", nil
	}
	zr, err := zip.OpenReader(path)
	if err != nil {
		wv(c.terminal, "\r\n|12Only ZIP archives can be extracted.|07\r\n", c.outputMode)
		return u, "", nil
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "\r\n|15Members of %s\r\n", callerText(rec.Filename))
	for i, m := range zr.File {
		fmt.Fprintf(&sb, "|08%3d. |07%-40.40s |15%9d\r\n", i+1, callerText(m.Name), m.UncompressedSize64)
	}
	n := len(zr.File)
	_ = zr.Close()
	wv(c.terminal, sb.String(), c.outputMode)
	wv(c.terminal, "\r\n|07Members to extract |08(|15e.g. 1,3-5|08, |15*|08 for all, Enter quits)|07: |15", c.outputMode)
	line, err := readLineFromSessionIHMax(c.s, c.terminal, 60)
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil, "LOGOFF", io.EOF
		}
		return u, "", nil
	}
	picks := parseMemberPicks(line, n)
	if len(picks) == 0 {
		return u, "", nil
	}
	dir, err := os.MkdirTemp("", "extract-")
	if err != nil {
		return u, "", nil
	}
	defer func() { _ = os.RemoveAll(dir) }()
	out, added, err := buildExtractZip(path, dir, picks)
	if err != nil || added == 0 {
		slog.Warn("building EXTRACT.ZIP", "file", rec.Filename, "error", err)
		wv(c.terminal, "\r\n|12Nothing could be extracted.|07\r\n", c.outputMode)
		return u, "", nil
	}
	wv(c.terminal, fmt.Sprintf("\r\n|07Packed |15%d|07 member(s) into |15EXTRACT.ZIP|07.\r\n", added), c.outputMode)
	proto, ok, perr := e.selectTransferProtocol(c.s, c.terminal, c.outputMode)
	if perr != nil || !ok {
		return u, "", nil
	}
	if sent, _ := e.runTransferSend(c.s, c.terminal, proto, []string{out}, nil, c.outputMode, c.nodeNumber, u); sent > 0 && c.userManager != nil {
		if err := c.userManager.UpdateUser(u); err != nil {
			slog.Error("saving download statistics", "error", err)
		}
	}
	return u, "", nil
}

// sessionErrOnly passes on err only when it ends the session.
func sessionErrOnly(err error) error {
	if err != nil && isSessionFatal(err) {
		return err
	}
	return nil
}
