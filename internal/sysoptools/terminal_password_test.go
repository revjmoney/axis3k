package sysoptools

import (
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
)

func TestTerminalPasswordDefault(t *testing.T) {
	if !CheckTerminalPasswordHash("", DefaultTerminalPassword) {
		t.Fatal("the default password is refused when no hash is stored")
	}
	if !CheckTerminalPasswordHash(defaultTerminalPasswordHash, "coolsysop") {
		t.Fatal("the built-in hash is not the hash of coolsysop")
	}
	for _, pw := range []string{"", "wrong", "COOLSYSOP", "coolsysop "} {
		if CheckTerminalPasswordHash("", pw) {
			t.Errorf("%q accepted as the default password", pw)
		}
	}
	if !TerminalPasswordIsDefault("") || !TerminalPasswordIsDefault(defaultTerminalPasswordHash) {
		t.Error("TerminalPasswordIsDefault is false for the default")
	}
}

func TestTerminalPasswordChangeAndReset(t *testing.T) {
	b, err := Open(testBoard(t))
	if err != nil {
		t.Fatal(err)
	}
	dir := b.Path("configs")
	if ok, err := CheckTerminalPassword(dir, "coolsysop"); err != nil || !ok {
		t.Fatalf("fresh board refuses coolsysop: %v, %v", ok, err)
	}
	if err := SetTerminalPassword(dir, "abc"); err != ErrTerminalPasswordShort {
		t.Fatalf("short password: err = %v", err)
	}
	if err := SetTerminalPassword(dir, "n3w-pass"); err != nil {
		t.Fatal(err)
	}
	if ok, _ := CheckTerminalPassword(dir, "coolsysop"); ok {
		t.Error("the default still works after a change")
	}
	if ok, err := CheckTerminalPassword(dir, "n3w-pass"); err != nil || !ok {
		t.Errorf("new password refused: %v, %v", ok, err)
	}
	c, err := config.LoadServerConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if c.SysopTerminalPasswordHash == "" || c.SysopTerminalPasswordHash == "n3w-pass" {
		t.Errorf("stored hash = %q", c.SysopTerminalPasswordHash)
	}
	if c.WFCPasswordHash != "" {
		t.Error("changing the terminal password touched the WFC password")
	}
	if err := ResetTerminalPassword(dir); err != nil {
		t.Fatal(err)
	}
	if ok, _ := CheckTerminalPassword(dir, "coolsysop"); !ok {
		t.Error("reset did not bring back the default")
	}
	if err := ResetTerminalPassword(dir); err != nil {
		t.Errorf("second reset: %v", err)
	}
}

func TestTerminalGateLockout(t *testing.T) {
	g := NewTerminalGate()
	now := time.Date(2026, 12, 19, 20, 0, 0, 0, time.UTC)
	g.SetClock(func() time.Time { return now })
	const node = "node:2"

	if g.TriesLeft(node) != TerminalMaxTries {
		t.Fatalf("tries left = %d", g.TriesLeft(node))
	}
	for i := 0; i < TerminalMaxTries-1; i++ {
		if g.Record(node, false) {
			t.Fatalf("locked after miss %d", i+1)
		}
	}
	if g.TriesLeft(node) != 1 {
		t.Errorf("tries left after two misses = %d", g.TriesLeft(node))
	}
	if !g.Record(node, false) {
		t.Fatal("not locked after three misses")
	}
	if locked, left := g.Locked(node); !locked || left != TerminalLockout {
		t.Fatalf("Locked = %v, %v", locked, left)
	}
	if locked, _ := g.Locked("node:3"); locked {
		t.Error("another node is locked out too")
	}
	now = now.Add(30 * time.Second)
	if locked, left := g.Locked(node); !locked || left != 30*time.Second {
		t.Errorf("half way: Locked = %v, %v", locked, left)
	}
	now = now.Add(31 * time.Second)
	if locked, _ := g.Locked(node); locked {
		t.Fatal("still locked after a minute")
	}
	if g.TriesLeft(node) != TerminalMaxTries {
		t.Errorf("tries not reset after the lockout: %d", g.TriesLeft(node))
	}
	g.Record(node, false)
	g.Record(node, true)
	if g.TriesLeft(node) != TerminalMaxTries {
		t.Error("a right password does not clear the misses")
	}
}
