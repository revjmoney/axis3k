package main

import (
	"reflect"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/modem"
)

func TestModemConfigAndAddressKey(t *testing.T) {
	cfg, err := config.ParseServerConfig([]byte(`{"modems":[{"enabled":true,"port":"/dev/ttyUSB0"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	m := cfg.Modems[0]
	if !cfg.ModemsEnabled() || m.Baud != 115200 || m.Answer != "auto" || m.Rings != 1 ||
		m.PlainBelowBps != 7031 || !reflect.DeepEqual(m.Init, []string{"ATZ", "ATE0", "ATS0=1"}) {
		t.Fatalf("defaults: %+v", m)
	}
	if none, _ := config.ParseServerConfig([]byte(`{}`)); none.ModemsEnabled() || len(none.Modems) != 0 {
		t.Fatal("modems on with no config")
	}

	sf10, _ := modem.ParseConnect("CONNECT LORA SF10 BW500 3906/ARQ/LZ")
	sf5, _ := modem.ParseConnect("CONNECT LORA SF5 BW500 62500/ARQ/LZ")
	a := extractIP(&modem.Addr{Line: "ttyUSB0", Info: sf10})
	b := extractIP(&modem.Addr{Line: "ttyUSB0", Info: sf5})
	if a != "modem/ttyUSB0" || a != b {
		t.Fatalf("modem key %q / %q", a, b)
	}

	// One address per line must not shut the line: back-to-back callers
	// pass the per-address limit and the rate ban; max nodes still holds.
	ct := NewConnectionTracker(3, 1, 2, 30, "", "")
	for i := 0; i < 5; i++ {
		ct.RecordFailedLoginAttempt("modem/ttyUSB0")
	}
	if locked, _, _ := ct.IsIPLockedOut("modem/ttyUSB0"); locked {
		t.Fatal("bad passwords locked the whole modem line")
	}
	if ct.RecordFailedLoginAttempt("10.0.0.1"); !ct.RecordFailedLoginAttempt("10.0.0.1") {
		t.Fatal("lockout no longer works for a normal address")
	}
	ct.SetConnRateLimit(true, 2, 60, 10)
	addr := &modem.Addr{Line: "ttyUSB0", Info: sf10}
	for i := 0; i < 3; i++ {
		if ok, why := ct.TryAccept(addr); !ok {
			t.Fatalf("modem caller %d refused: %s", i+1, why)
		}
	}
	if ok, _ := ct.TryAccept(addr); ok {
		t.Fatal("max nodes not enforced for a modem line")
	}
}
