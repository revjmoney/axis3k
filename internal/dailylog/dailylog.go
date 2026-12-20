// Package dailylog keeps the board's per-day activity counters, the
// ViSiON/2 "daily log" (AD): calls, minutes online, new users, posts, mail,
// feedback, uploads and downloads with their kilobytes, one record per day
// in data/dailylog.json. It also keeps each account's total minutes online
// (data/user_minutes.json), which the |AT code shows.
//
// Every function takes the data directory, so the package holds no
// configuration of its own and any part of the BBS that knows the data
// directory can count. Writes are serialised in-process by one mutex and
// land atomically (temp file and rename), so a crash never leaves half a
// file. Counting is best effort: a failure is logged, never returned, since
// a missed tally must not fail the call, post or transfer that caused it.
package dailylog

import (
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"
)

// FileName and UserMinutesFile are the stores, under the data directory.
const (
	FileName        = "dailylog.json"
	UserMinutesFile = "user_minutes.json"
)

// KeepDays is how many days of history the log keeps; older days are
// dropped on the next write.
const KeepDays = 400

// Day is one day's activity. Date is YYYY-MM-DD in the board's local time.
type Day struct {
	Date       string `json:"date"`
	Calls      int    `json:"calls,omitempty"`
	Minutes    int    `json:"minutes,omitempty"`
	NewUsers   int    `json:"newUsers,omitempty"`
	Posts      int    `json:"posts,omitempty"`
	Mail       int    `json:"mail,omitempty"`
	Feedback   int    `json:"feedback,omitempty"`
	Uploads    int    `json:"uploads,omitempty"`
	UploadKB   int64  `json:"uploadKB,omitempty"`
	Downloads  int    `json:"downloads,omitempty"`
	DownloadKB int64  `json:"downloadKB,omitempty"`
}

// Field names one counter, for Add.
type Field int

// The counters Add can bump.
const (
	Calls Field = iota
	Minutes
	NewUsers
	Posts
	Mail
	Feedback
	Uploads
	UploadKB
	Downloads
	DownloadKB
)

var mu sync.Mutex

// Now is the clock the log dates by; tests replace it.
var Now = time.Now

// DateKey is the log's key for t: its local calendar date.
func DateKey(t time.Time) string { return t.Format("2006-01-02") }

// Add adds n to field on today's record. A blank dataDir does nothing.
func Add(dataDir string, field Field, n int64) {
	if n == 0 {
		return
	}
	Update(dataDir, func(d *Day) { apply(d, field, n) })
}

func apply(d *Day, field Field, n int64) {
	switch field {
	case Calls:
		d.Calls += int(n)
	case Minutes:
		d.Minutes += int(n)
	case NewUsers:
		d.NewUsers += int(n)
	case Posts:
		d.Posts += int(n)
	case Mail:
		d.Mail += int(n)
	case Feedback:
		d.Feedback += int(n)
	case Uploads:
		d.Uploads += int(n)
	case UploadKB:
		d.UploadKB += n
	case Downloads:
		d.Downloads += int(n)
	case DownloadKB:
		d.DownloadKB += n
	}
}

// Update applies fn to today's record and saves the log.
func Update(dataDir string, fn func(*Day)) {
	if dataDir == "" || fn == nil {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	days, err := load(dataDir)
	if err != nil {
		slog.Warn("dailylog: reading log", "error", err)
		return
	}
	today := DateKey(Now())
	i := sort.Search(len(days), func(i int) bool { return days[i].Date >= today })
	if i == len(days) || days[i].Date != today {
		days = append(days, Day{})
		copy(days[i+1:], days[i:])
		days[i] = Day{Date: today}
	}
	fn(&days[i])
	days = trim(days, Now())
	if err := writeJSON(filepath.Join(dataDir, FileName), days); err != nil {
		slog.Warn("dailylog: saving log", "error", err)
	}
}

// trim drops days older than KeepDays before now.
func trim(days []Day, now time.Time) []Day {
	cutoff := DateKey(now.AddDate(0, 0, -KeepDays))
	i := sort.Search(len(days), func(i int) bool { return days[i].Date > cutoff })
	return days[i:]
}

// Recent returns the last n days ending today, newest first. A day with no
// activity is still listed, with zero counts, so the log reads as a
// calendar.
func Recent(dataDir string, n int) ([]Day, error) {
	if n <= 0 {
		return nil, nil
	}
	mu.Lock()
	days, err := load(dataDir)
	mu.Unlock()
	if err != nil {
		return nil, err
	}
	byDate := make(map[string]Day, len(days))
	for _, d := range days {
		byDate[d.Date] = d
	}
	now := Now()
	out := make([]Day, 0, n)
	for i := 0; i < n; i++ {
		key := DateKey(now.AddDate(0, 0, -i))
		d, ok := byDate[key]
		if !ok {
			d = Day{Date: key}
		}
		out = append(out, d)
	}
	return out, nil
}

// Totals sums days.
func Totals(days []Day) Day {
	var t Day
	for _, d := range days {
		t.Calls += d.Calls
		t.Minutes += d.Minutes
		t.NewUsers += d.NewUsers
		t.Posts += d.Posts
		t.Mail += d.Mail
		t.Feedback += d.Feedback
		t.Uploads += d.Uploads
		t.UploadKB += d.UploadKB
		t.Downloads += d.Downloads
		t.DownloadKB += d.DownloadKB
	}
	return t
}

func load(dataDir string) ([]Day, error) {
	b, err := os.ReadFile(filepath.Join(dataDir, FileName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var days []Day
	if err := json.Unmarshal(b, &days); err != nil {
		return nil, err
	}
	sort.Slice(days, func(i, j int) bool { return days[i].Date < days[j].Date })
	return days, nil
}

// AddUserMinutes adds minutes to account id's total time online.
func AddUserMinutes(dataDir string, id, minutes int) {
	if dataDir == "" || id <= 0 || minutes <= 0 {
		return
	}
	mu.Lock()
	defer mu.Unlock()
	totals, err := loadMinutes(dataDir)
	if err != nil {
		slog.Warn("dailylog: reading user minutes", "error", err)
		return
	}
	totals[strconv.Itoa(id)] += minutes
	if err := writeJSON(filepath.Join(dataDir, UserMinutesFile), totals); err != nil {
		slog.Warn("dailylog: saving user minutes", "error", err)
	}
}

// UserMinutes is account id's total time online in minutes.
func UserMinutes(dataDir string, id int) int {
	if dataDir == "" || id <= 0 {
		return 0
	}
	mu.Lock()
	defer mu.Unlock()
	totals, err := loadMinutes(dataDir)
	if err != nil {
		return 0
	}
	return totals[strconv.Itoa(id)]
}

func loadMinutes(dataDir string) (map[string]int, error) {
	totals := map[string]int{}
	b, err := os.ReadFile(filepath.Join(dataDir, UserMinutesFile))
	if errors.Is(err, fs.ErrNotExist) {
		return totals, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &totals); err != nil {
		return nil, err
	}
	return totals, nil
}

func writeJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(path, b)
}

// writeAtomic replaces path with b through a temporary file.
func writeAtomic(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(b); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Rename(name, path); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}
