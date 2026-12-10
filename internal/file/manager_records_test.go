package file

import (
	"testing"
	"time"
)

func TestDownloadsToday(t *testing.T) {
	fm := &FileManager{}
	day := time.Date(2026, 12, 9, 10, 0, 0, 0, time.Local)
	fm.noteDownload(day)
	fm.noteDownload(day.Add(time.Hour))
	if got := fm.DownloadsToday(day.Add(2 * time.Hour)); got != 2 {
		t.Errorf("today = %d, want 2", got)
	}
	if got := fm.DownloadsToday(day.Add(24 * time.Hour)); got != 0 {
		t.Errorf("next day = %d, want 0", got)
	}
}
