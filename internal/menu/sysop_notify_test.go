package menu

import (
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"
)

type notifyPager struct {
	fakePager
	got []string
}

func (p *notifyPager) NotifySysop(kind string, node int, handle, msg string) {
	p.got = append(p.got, kind+"|"+handle+"|"+msg)
}

func TestNotifySysopReachesPager(t *testing.T) {
	p := &notifyPager{}
	e := &MenuExecutor{Pager: p}
	e.notifySysop(SysopUpload, "Zed", 2, uploadAlert("cool.zip", 2048, "UTIL"))
	if len(p.got) != 1 || p.got[0] != "file.upload|Zed|cool.zip (2.0 KB) to UTIL" {
		t.Errorf("got %q", p.got)
	}
	// A pager without NotifySysop and no pager at all are both fine.
	(&MenuExecutor{Pager: &fakePager{}}).notifySysop(SysopUpload, "Zed", 2, "x")
	(&MenuExecutor{}).notifySysop(SysopUpload, "Zed", 2, "x")
}

func TestDoorEndAlert(t *testing.T) {
	if got := doorEndAlert("LORD", 125*time.Second, 0); got != "LORD after 2 min, exit 0" {
		t.Errorf("got %q", got)
	}
	if got := feedbackAlert("Rev", "Hi there"); !strings.Contains(got, "mail to Rev: Hi there") {
		t.Errorf("feedback %q", got)
	}
}

func TestNativeDoorResultKeepsExitCode(t *testing.T) {
	ctx := &DoorCtx{}
	err := exec.Command("sh", "-c", "exit 3").Run()
	if nativeDoorResult(ctx, err) != nil {
		t.Fatal("nonzero exit should not be an error")
	}
	if ctx.ExitCode != 3 {
		t.Errorf("ExitCode = %d, want 3", ctx.ExitCode)
	}
	_ = errors.New
}

func TestDoorAlertsSkippedForScripts(t *testing.T) {
	p := &notifyPager{}
	ctx := &DoorCtx{Executor: &MenuExecutor{Pager: p}, DoorName: "LORD", NoAlert: true}
	ctx.alertDoor()()
	if len(p.got) != 0 {
		t.Errorf("script door alerted: %q", p.got)
	}
	ctx.NoAlert = false
	ctx.alertDoor()()
	if len(p.got) != 2 {
		t.Errorf("menu door alerts = %q, want start and end", p.got)
	}
}
