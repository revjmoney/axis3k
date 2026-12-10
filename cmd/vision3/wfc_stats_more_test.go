package main

import (
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/file"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

func TestCountUploadsToday(t *testing.T) {
	now := time.Date(2026, 12, 9, 15, 0, 0, 0, time.Local)
	recs := []file.FileRecord{
		{UploadedAt: now.Add(-time.Hour), UploadedByID: 4},
		{UploadedAt: now.Add(-20 * time.Hour), UploadedByID: 4},            // yesterday
		{UploadedAt: now.Add(-time.Hour), UploadedByID: file.NoUploaderID}, // an import
	}
	if got := countUploadsToday(recs, now); got != 1 {
		t.Errorf("uploads today = %d, want 1", got)
	}
}

func TestLastCaller(t *testing.T) {
	t0 := time.Date(2026, 12, 9, 10, 0, 0, 0, time.Local)
	recs := []user.CallRecord{
		{Handle: "Old", DisconnectTime: t0},
		{Handle: "Ghost", DisconnectTime: t0.Add(2 * time.Hour), Invisible: true},
		{Handle: "Zed", DisconnectTime: t0.Add(time.Hour)},
	}
	h, at := lastCaller(recs)
	if h != "Zed" || !at.Equal(t0.Add(time.Hour)) {
		t.Errorf("last caller = %q at %v, want Zed", h, at)
	}
	if h, _ := lastCaller(nil); h != "" {
		t.Errorf("no calls gave %q", h)
	}
}

func TestSysopAccounts(t *testing.T) {
	users := []*user.User{
		{ID: 1, Handle: "Rev", AccessLevel: 255},
		{ID: 2, Handle: "Co", AccessLevel: 250},
		{ID: 3, Handle: "Gone", AccessLevel: 255, DeletedUser: true},
	}
	got := sysopAccounts(users, 255)
	if len(got) != 1 || got[0].Handle != "Rev" {
		t.Errorf("sysops = %v", got)
	}
}
