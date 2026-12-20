package menu

import (
	"context"
	"errors"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/ddns"
)

// fakeDDNS is a DDNSController that records what it is asked to do.
type fakeDDNS struct {
	mu      sync.Mutex
	status  ddns.Status
	err     error
	updates int
	reloads []config.DDNSConfig
}

func (f *fakeDDNS) Status() ddns.Status {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.status
}

func (f *fakeDDNS) UpdateNow(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.updates++
	if f.err == nil {
		f.status.LastResult = "good 203.0.113.7"
	}
	return f.err
}

func (f *fakeDDNS) Reload(cfg config.DDNSConfig) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reloads = append(f.reloads, cfg)
}

func TestSysopDDNSRegisteredAndGuarded(t *testing.T) {
	if !IsKnownRunnableTarget("SYSOPDDNS") {
		t.Fatal("RUN:SYSOPDDNS is not registered")
	}
	env := sysopCovEnv(t)
	if r := env.runCmd("SYSOPDDNS", env.caller, "", ""); !r.has("Access denied") {
		t.Errorf("caller let in: %q", r.text())
	}
	// A wrong terminal password then Esc goes back without the screen.
	if r := env.runCmd("SYSOPDDNS", env.sysop, "", "nope\r\x1b"); r.has("Check interval") {
		t.Errorf("screen shown without the password: %q", r.text())
	}
}

func TestSysopDDNSWithoutService(t *testing.T) {
	env := sysopCovEnv(t)
	r := env.runCmd("SYSOPDDNS", env.sysop, "", "coolsysop\ru\rq")
	if !r.has("Updater", "OFF", "not running in this BBS process", "(none)", "(not set)", "15 minutes", "Restart the BBS") {
		t.Errorf("screen: %q", r.text())
	}
	// Changes still save without a running updater.
	env.runCmd("SYSOPDDNS", env.sysop, "", "coolsysop\re\rq")
	cfg, err := config.LoadDDNSConfig(env.cfgDir())
	if err != nil || !cfg.Enabled {
		t.Errorf("enable without service: %+v %v", cfg, err)
	}
}

func TestSysopDDNSEditsSaveAndReload(t *testing.T) {
	env := sysopCovEnv(t)
	fake := &fakeDDNS{}
	env.e.DDNS = fake
	input := "coolsysop\r" +
		"e\r" + // on, with the not-configured note and a pause
		"haxis3k.hopto.org, AXISunderground.hopto.org\r" +
		"cjason@example.com\rhunter22\r" +
		"i30\r" +
		"u\r" +
		"q"
	r := env.runCmd("SYSOPDDNS", env.sysop, "", input)
	if !r.has("needs hostnames", "No-IP accepted the update", "good 203.0.113.7") {
		t.Errorf("screen: %q", r.text())
	}
	if strings.Contains(r.text(), "hunter22") {
		t.Error("password echoed")
	}
	cfg, err := config.LoadDDNSConfig(env.cfgDir())
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Enabled || cfg.HostnameList() != "axis3k.hopto.org,axisunderground.hopto.org" || cfg.Username != "jason@example.com" || cfg.Password != "hunter22" || cfg.IntervalMinutes != 30 {
		t.Errorf("saved = %+v", cfg)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(config.DDNSConfigFile(env.cfgDir()))
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Errorf("ddns.json mode: %v %v", info, err)
		}
	}
	fake.mu.Lock()
	reloads, updates := len(fake.reloads), fake.updates
	fake.mu.Unlock()
	if reloads != 4 || updates != 1 {
		t.Errorf("reloads %d updates %d", reloads, updates)
	}
}

func TestSysopDDNSRejectsBadInput(t *testing.T) {
	env := sysopCovEnv(t)
	fake := &fakeDDNS{err: ddns.ErrDisabled}
	env.e.DDNS = fake
	input := "coolsysop\r" +
		"hbad_host\r\r" + // invalid hostname, pause
		"h\r" + // keep
		"i2\r\r" + // out of range, pause
		"iabc\r\r" +
		"i\r" + // keep
		"c\r\r" + // nothing changed
		"cx\r\x1b" + // password aborted
		"u\r" + // disabled
		"z" + // unknown key
		"\x1b"
	r := env.runCmd("SYSOPDDNS", env.sysop, "", input)
	if !r.has("Not a valid hostname: bad_host", "Enter a number from 5 to 1440", "Press E to turn it on") {
		t.Errorf("screen: %q", r.text())
	}
	if _, err := os.Stat(config.DDNSConfigFile(env.cfgDir())); err == nil {
		cfg, _ := config.LoadDDNSConfig(env.cfgDir())
		if cfg.Enabled || len(cfg.Hostnames) != 0 || cfg.IntervalMinutes != 15 || cfg.Username != "" {
			t.Errorf("bad input changed the file: %+v", cfg)
		}
	}
	fake.mu.Lock()
	if len(fake.reloads) != 0 {
		t.Errorf("reloads = %d", len(fake.reloads))
	}
	fake.err = errors.New("public IP lookup failed: boom")
	fake.mu.Unlock()
	r = env.runCmd("SYSOPDDNS", env.sysop, "", "coolsysop\ru\rq")
	if !r.has("Update failed: public IP lookup failed: boom") {
		t.Errorf("failure: %q", r.text())
	}
}

func TestSysopDDNSLiveStatus(t *testing.T) {
	env := sysopCovEnv(t)
	now := time.Now()
	env.e.DDNS = &fakeDDNS{status: ddns.Status{
		CurrentIP:  "198.51.100.9",
		LastIP:     "203.0.113.7",
		LastCheck:  now.Add(-2 * time.Minute),
		LastUpdate: now.Add(-3 * time.Hour),
		LastResult: "badauth",
		LastError:  "badauth: No-IP rejected the username or password",
		Paused:     true,
		RetryAfter: now.Add(20 * time.Minute),
	}}
	r := env.runCmd("SYSOPDDNS", env.sysop, "", "coolsysop\rq")
	for _, want := range []string{"198.51.100.9", "203.0.113.7", "2m ago", "3h00m ago", "badauth: No-IP rejected", "paused until", "server problem"} {
		if !r.has(want) {
			t.Errorf("status missing %q: %q", want, r.text())
		}
	}
	env.e.DDNS = &fakeDDNS{}
	if r := env.runCmd("SYSOPDDNS", env.sysop, "", "coolsysop\rq"); !r.has("unknown", "none yet", "never") {
		t.Errorf("empty status: %q", r.text())
	}
}

func TestSysopDDNSBadFile(t *testing.T) {
	env := sysopCovEnv(t)
	if err := os.WriteFile(config.DDNSConfigFile(env.cfgDir()), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := env.runCmd("SYSOPDDNS", env.sysop, "", "coolsysop\r\r"); !r.has("Cannot read ddns.json") {
		t.Errorf("bad file: %q", r.text())
	}
}
