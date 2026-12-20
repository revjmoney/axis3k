package menu

import (
	"fmt"
	"strconv"
	"time"

	"github.com/gliderlabs/ssh"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/dailylog"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// classicMCIKeys are the ViSiON/2 |XX codes (its PrintFile) that AXiS/3K
// did not already have. Codes AXiS/3K already gives another meaning, such
// as |LC (the last caller), keep that meaning.
//
// ViSiON/2 stored a phone number, a subscription expiry and hack attempts;
// AXiS/3K does not, so |UP, |AC, |PX and |SX are blank, |EX is "Never" and
// |HA is 0.
var classicMCIKeys = []string{
	"|UP", "|AC", "|PX", "|SX", "|FP", "|TT", "|TC", "|CT", "|UU",
	"|LN", "|SN", "|CP", "|CD", "|TI", "|HA", "|RN", "|AT", "|ML",
	"|KL", "|DT", "|CS", "|MT", "|LO", "|LT", "|UD", "|RK", "|PR",
	"|RU", "|KD", "|PC", "|EX",
}

func percentOf(a, b int64) string {
	if b <= 0 {
		return "0%"
	}
	return fmt.Sprintf("%d%%", a*100/b)
}

// addClassicMCI fills the classic ViSiON/2 codes into placeholders for u
// (nil before login) on session s, which began at sessionStart.
func (e *MenuExecutor) addClassicMCI(placeholders map[string]string, s ssh.Session, um *user.UserMgr, u *user.User, sessionStart time.Time) {
	cfg := e.GetServerConfig()
	now := config.NowIn(cfg.Timezone)
	for _, k := range []string{"|UP", "|AC", "|PX", "|SX"} {
		placeholders[k] = ""
	}
	placeholders["|LN"] = cfg.BoardName
	placeholders["|SN"] = cfg.BoardName
	placeholders["|CD"] = now.Format("01/02/06")
	placeholders["|TI"] = now.Format("3:04 pm")
	placeholders["|MT"] = "AXiS/3K"
	placeholders["|EX"] = "Never"
	placeholders["|HA"] = "0"
	for _, k := range []string{"|FP", "|UU", "|AT", "|KL", "|DT", "|TC"} {
		placeholders[k] = "0"
	}
	for _, k := range []string{"|TT", "|ML", "|CP"} {
		placeholders[k] = "0"
	}
	placeholders["|RN"] = ""
	placeholders["|CS"] = ""
	placeholders["|LO"], placeholders["|LT"] = "Never", "Never"
	for _, k := range []string{"|UD", "|RK", "|PR"} {
		placeholders[k] = "Exempt"
	}
	for _, k := range []string{"|RU", "|KD", "|PC"} {
		placeholders[k] = "0%"
	}
	if u == nil {
		placeholders["|CT"] = "0"
		e.addBoardCallCounts(placeholders, um)
		return
	}

	placeholders["|FP"] = strconv.Itoa(u.FilePoints)
	placeholders["|UU"] = strconv.Itoa(u.ID)
	placeholders["|RN"] = callerText(u.RealName)
	placeholders["|ML"] = strconv.Itoa(u.ScreenHeight)
	if !sessionStart.IsZero() {
		placeholders["|TT"] = strconv.Itoa(int(time.Since(sessionStart).Minutes()))
	}
	placeholders["|AT"] = strconv.Itoa(dailylog.UserMinutes(e.dataDir(), u.ID))
	fp := e.classicConfig().FilePoints
	if fp.Enabled && fp.DailyKBLimit > 0 && u.AccessLevel < fp.ExemptLevel {
		placeholders["|KL"] = strconv.Itoa(fp.DailyKBLimit)
	}
	placeholders["|DT"] = strconv.FormatInt(u.DownloadedKBOn(dailylog.DateKey(now)), 10)
	if fp.Enabled && fp.RatioEnforced && u.AccessLevel < fp.ExemptLevel {
		if fp.MinUploadRatio > 0 {
			placeholders["|UD"] = strconv.Itoa(fp.MinUploadRatio) + "%"
		}
		if fp.MinKBRatio > 0 {
			placeholders["|RK"] = strconv.Itoa(fp.MinKBRatio) + "%"
		}
	}
	placeholders["|RU"] = percentOf(int64(u.NumUploads), int64(u.NumDownloads))
	placeholders["|KD"] = percentOf(u.UploadedBytes, u.DownloadedBytes)
	placeholders["|PC"] = percentOf(int64(u.MessagesPosted), int64(u.TimesCalled))
	if !u.PreviousLogin.IsZero() {
		prev := u.PreviousLogin.In(now.Location())
		placeholders["|LO"] = prev.Format("01/02/06")
		placeholders["|LT"] = prev.Format("3:04 pm")
	}
	placeholders["|CS"] = "Remote"
	if isLocalSession(s) {
		placeholders["|CS"] = "Local Login"
	}
	e.addBoardCallCounts(placeholders, um)
}

// addBoardCallCounts fills |TC (total calls) and |CT (calls today).
func (e *MenuExecutor) addBoardCallCounts(placeholders map[string]string, um *user.UserMgr) {
	if um != nil {
		placeholders["|TC"] = strconv.FormatUint(um.GetTotalCalls(), 10)
	}
	if days, err := dailylog.Recent(e.dataDir(), 1); err == nil && len(days) > 0 {
		placeholders["|CT"] = strconv.Itoa(days[0].Calls)
	} else {
		placeholders["|CT"] = "0"
	}
}

// isLocalSession reports whether s is a local login. Test sessions may be
// nil pointers inside the interface, so the address is only read when s
// itself is usable.
func isLocalSession(s ssh.Session) (local bool) {
	defer func() { _ = recover() }()
	if s == nil {
		return false
	}
	a := s.RemoteAddr()
	return a != nil && a.Network() == "local"
}
