package dailylog

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func fixClock(t *testing.T, at time.Time) {
	t.Helper()
	prev := Now
	Now = func() time.Time { return at }
	t.Cleanup(func() { Now = prev })
}

func TestAddAndRecent(t *testing.T) {
	dir := t.TempDir()
	day1 := time.Date(2026, 12, 18, 10, 0, 0, 0, time.Local)
	fixClock(t, day1)
	Add(dir, Calls, 2)
	Add(dir, Minutes, 30)
	Add(dir, Uploads, 1)
	Add(dir, UploadKB, 512)
	Add(dir, Posts, 0) // no-op

	fixClock(t, day1.AddDate(0, 0, 2))
	for _, f := range []Field{Calls, NewUsers, Posts, Mail, Feedback, Downloads} {
		Add(dir, f, 1)
	}
	Add(dir, DownloadKB, 100)

	days, err := Recent(dir, 3)
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != 3 {
		t.Fatalf("got %d days", len(days))
	}
	if days[0].Date != "2026-12-20" || days[0].Calls != 1 || days[0].DownloadKB != 100 || days[0].Feedback != 1 || days[0].Mail != 1 || days[0].NewUsers != 1 || days[0].Downloads != 1 || days[0].Posts != 1 {
		t.Errorf("today = %+v", days[0])
	}
	if days[1].Date != "2026-12-19" || days[1].Calls != 0 {
		t.Errorf("empty day = %+v", days[1])
	}
	if days[2].Calls != 2 || days[2].Minutes != 30 || days[2].Uploads != 1 || days[2].UploadKB != 512 {
		t.Errorf("first day = %+v", days[2])
	}
	tot := Totals(days)
	if tot.Calls != 3 || tot.Minutes != 30 || tot.UploadKB != 512 || tot.DownloadKB != 100 {
		t.Errorf("totals = %+v", tot)
	}
	if got, _ := Recent(dir, 0); got != nil {
		t.Errorf("Recent(0) = %v", got)
	}
}

func TestTrimDropsOldDays(t *testing.T) {
	dir := t.TempDir()
	start := time.Date(2025, 1, 1, 12, 0, 0, 0, time.Local)
	fixClock(t, start)
	Add(dir, Calls, 1)
	fixClock(t, start.AddDate(0, 0, KeepDays+5))
	Add(dir, Calls, 1)
	days, err := load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != 1 {
		t.Fatalf("kept %d days, want 1: %+v", len(days), days)
	}
}

func TestBlankDirAndBadFile(t *testing.T) {
	Add("", Calls, 1)
	AddUserMinutes("", 1, 5)
	if UserMinutes("", 1) != 0 {
		t.Error("blank dir minutes")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, FileName), []byte("{nope"), 0o644); err != nil {
		t.Fatal(err)
	}
	Add(dir, Calls, 1) // logged, not fatal
	if _, err := Recent(dir, 1); err == nil {
		t.Error("Recent on a corrupt file should fail")
	}
	if err := os.WriteFile(filepath.Join(dir, UserMinutesFile), []byte("{nope"), 0o644); err != nil {
		t.Fatal(err)
	}
	AddUserMinutes(dir, 1, 3)
	if UserMinutes(dir, 1) != 0 {
		t.Error("corrupt minutes file should read as zero")
	}
}

func TestUserMinutesConcurrent(t *testing.T) {
	dir := t.TempDir()
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			AddUserMinutes(dir, 7, 2)
			Add(dir, Calls, 1)
		}()
	}
	wg.Wait()
	if got := UserMinutes(dir, 7); got != 40 {
		t.Errorf("minutes = %d, want 40", got)
	}
	AddUserMinutes(dir, 0, 5)
	AddUserMinutes(dir, 7, 0)
	if got := UserMinutes(dir, 7); got != 40 {
		t.Errorf("minutes after no-ops = %d", got)
	}
	if UserMinutes(dir, 0) != 0 {
		t.Error("id 0")
	}
}

func TestWriteJSONErrors(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "file")
	if err := os.WriteFile(blocker, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(filepath.Join(blocker, "sub", "x.json"), 1); err == nil {
		t.Error("want error writing under a file")
	}
	if err := writeJSON(filepath.Join(dir, "x.json"), func() {}); err == nil {
		t.Error("want marshal error")
	}
}
