package user

import (
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/dailylog"
)

func TestDownloadedKBTally(t *testing.T) {
	u := &User{}
	day := time.Date(2026, 12, 20, 9, 0, 0, 0, time.Local)
	u.AddDownloadedKB(day, 100)
	u.AddDownloadedKB(day, 50)
	u.AddDownloadedKB(day, 0)
	if got := u.DownloadedKBOn("2026-12-20"); got != 150 {
		t.Errorf("today = %d", got)
	}
	if got := u.DownloadedKBOn("2026-12-21"); got != 0 {
		t.Errorf("tomorrow = %d", got)
	}
	u.AddDownloadedKB(day.AddDate(0, 0, 1), 7)
	if got := u.DownloadedKBOn("2026-12-21"); got != 7 {
		t.Errorf("new day = %d", got)
	}
	var nilUser *User
	nilUser.AddDownloadedKB(day, 5)
	if nilUser.DownloadedKBOn("2026-12-20") != 0 {
		t.Error("nil user")
	}
}

func TestCallsAndSignupsReachTheDailyLog(t *testing.T) {
	dir := t.TempDir()
	um, err := NewUserManager(dir)
	if err != nil {
		t.Fatal(err)
	}
	u, err := um.AddUser("pw-123456", "Logger", "Log Ger", "")
	if err != nil {
		t.Fatal(err)
	}
	um.AddCallRecord(CallRecord{UserID: u.ID, Handle: u.Handle, Duration: 12 * time.Minute})
	days, err := dailylog.Recent(dir, 1)
	if err != nil {
		t.Fatal(err)
	}
	if days[0].NewUsers != 1 || days[0].Calls != 1 || days[0].Minutes != 12 {
		t.Errorf("today = %+v", days[0])
	}
	if got := dailylog.UserMinutes(dir, u.ID); got != 12 {
		t.Errorf("user minutes = %d", got)
	}
}
