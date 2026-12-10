package main

import (
	"net"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// otherKeyLine is a second throwaway key (no private half anywhere).
const otherKeyLine = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIC1T4FBSEGNSXLA8LapHXfZBAjrZqJsrhQqMtWB5YFAH other@fixture"

func TestLocalLoginAllowed(t *testing.T) {
	keyBytes := mustKeyBytes(t, testKeyLine)
	adminMinLevel = func() int { return 250 }
	wfcEnabled = func() bool { return true }
	t.Cleanup(func() { userMgr, adminMinLevel, wfcEnabled = nil, nil, nil })
	userMgr = user.NewUserMgrForTest(
		&user.User{Handle: "boss", AccessLevel: 255, PublicKeys: []string{testKeyLine}},
		&user.User{Handle: "cosy", AccessLevel: 250, PublicKeys: []string{otherKeyLine}},
	)
	loop := &net.TCPAddr{IP: net.ParseIP("127.0.0.1"), Port: 5000}
	loop6 := &net.TCPAddr{IP: net.ParseIP("::1"), Port: 5000}
	lan := &net.TCPAddr{IP: net.ParseIP("192.168.1.50"), Port: 5000}

	if u, ok := localLoginAllowed("boss", keyBytes, loop, true, 255); !ok || u == nil || u.Handle != "boss" {
		t.Errorf("sysop key from loopback: got %v, %v; want boss, true", u, ok)
	}
	if _, ok := localLoginAllowed("boss", keyBytes, loop6, true, 255); !ok {
		t.Error("IPv6 loopback refused")
	}
	if _, ok := localLoginAllowed("boss", keyBytes, lan, true, 255); ok {
		t.Error("LAN address allowed")
	}
	if _, ok := localLoginAllowed("cosy", mustKeyBytes(t, otherKeyLine), loop, true, 255); ok {
		t.Error("co-sysop (level 250) allowed")
	}
	if _, ok := localLoginAllowed("", nil, loop, true, 255); ok {
		t.Error("no WFC key identity allowed")
	}
	if _, ok := localLoginAllowed("boss", keyBytes, loop, false, 255); ok {
		t.Error("allowed with wfcLocalLogin off")
	}
	if _, ok := localLoginAllowed("boss", mustKeyBytes(t, otherKeyLine), loop, true, 255); ok {
		t.Error("a key not on the account allowed")
	}
}
