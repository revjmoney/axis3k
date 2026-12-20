package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/ddns"
	"github.com/ViSiON-3/vision-3-bbs/internal/menu"
)

type doctorRow struct {
	name     string
	severity doctorSeverity
	message  string
}

func collectDoctor(rows *[]doctorRow) func(string, doctorSeverity, string, string) {
	return func(name string, sev doctorSeverity, message, _ string) {
		*rows = append(*rows, doctorRow{name, sev, message})
	}
}

func TestCheckDDNS(t *testing.T) {
	dir := t.TempDir()
	var rows []doctorRow
	checkDDNS(dir, collectDoctor(&rows))
	if len(rows) != 0 {
		t.Errorf("missing file: %+v", rows)
	}

	write := func(body string) {
		t.Helper()
		if err := os.WriteFile(config.DDNSConfigFile(dir), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("{bad")
	rows = nil
	checkDDNS(dir, collectDoctor(&rows))
	if len(rows) != 1 || rows[0].severity != doctorFail {
		t.Errorf("bad json: %+v", rows)
	}

	// The shipped template: off, nothing to warn about.
	tmpl, err := os.ReadFile(filepath.Join("..", "..", "templates", "configs", "ddns.json"))
	if err != nil {
		t.Fatal(err)
	}
	write(string(tmpl))
	rows = nil
	checkDDNS(dir, collectDoctor(&rows))
	if len(rows) != 1 || rows[0].severity != doctorInfo {
		t.Errorf("template: %+v", rows)
	}

	write(`{"enabled":true,"hostnames":["axis3k.hopto.org"],"username":"u","password":"p","intervalMinutes":20}`)
	rows = nil
	checkDDNS(dir, collectDoctor(&rows))
	if len(rows) != 1 || rows[0].severity != doctorOK || !strings.Contains(rows[0].message, "axis3k.hopto.org, every 20 minutes") {
		t.Errorf("enabled: %+v", rows)
	}

	write(`{"enabled":true,"hostnames":["bad_host"],"intervalMinutes":1,"typo":1}`)
	rows = nil
	checkDDNS(dir, collectDoctor(&rows))
	warns := 0
	for _, r := range rows {
		if r.severity == doctorWarn {
			warns++
		}
		if r.severity == doctorOK {
			t.Errorf("problem config reported OK: %+v", r)
		}
	}
	if warns != 4 { // unknown key, hostname, interval, credentials
		t.Errorf("problems: %+v", rows)
	}
}

func TestDoctorDDNSPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no mode bits on Windows")
	}
	root := t.TempDir()
	cfgDir := filepath.Join(root, "configs")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	permRows := func() []doctorRow {
		var rows []doctorRow
		checkIPLists(config.ServerConfig{}, root, collectDoctor(&rows))
		var out []doctorRow
		for _, r := range rows {
			if r.name == "configs/ddns.json permissions" {
				out = append(out, r)
			}
		}
		return out
	}
	// The template has no credentials: no warning even when world-readable.
	tmpl, err := os.ReadFile(filepath.Join("..", "..", "templates", "configs", "ddns.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config.DDNSConfigFile(cfgDir), tmpl, 0o644); err != nil {
		t.Fatal(err)
	}
	if rows := permRows(); len(rows) != 0 {
		t.Errorf("template warned: %+v", rows)
	}
	cfg := config.DefaultDDNSConfig()
	cfg.Username, cfg.Password = "u", "p"
	if err := config.SaveDDNSConfig(cfgDir, cfg); err != nil {
		t.Fatal(err)
	}
	if rows := permRows(); len(rows) != 0 {
		t.Errorf("0600 warned: %+v", rows)
	}
	if err := os.Chmod(config.DDNSConfigFile(cfgDir), 0o640); err != nil {
		t.Fatal(err)
	}
	if rows := permRows(); len(rows) != 1 || rows[0].severity != doctorWarn {
		t.Errorf("0640 not warned: %+v", rows)
	}
}

type recordingDDNS struct {
	mu   sync.Mutex
	cfgs []config.DDNSConfig
}

func (r *recordingDDNS) Status() ddns.Status             { return ddns.Status{} }
func (r *recordingDDNS) UpdateNow(context.Context) error { return nil }
func (r *recordingDDNS) Reload(cfg config.DDNSConfig) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cfgs = append(r.cfgs, cfg)
}

func TestReloadDDNS(t *testing.T) {
	dir := t.TempDir()
	(&ConfigWatcher{rootConfigPath: dir}).reloadDDNS() // no executor: no panic
	e := &menu.MenuExecutor{}
	cw := &ConfigWatcher{rootConfigPath: dir, menuExecutor: e}
	cw.reloadDDNS() // no updater: no panic

	rec := &recordingDDNS{}
	e.DDNS = rec
	cfg := config.DefaultDDNSConfig()
	cfg.Enabled = true
	cfg.Hostnames = []string{"axis3k.hopto.org"}
	if err := config.SaveDDNSConfig(dir, cfg); err != nil {
		t.Fatal(err)
	}
	cw.reloadDDNS()
	if err := os.WriteFile(config.DDNSConfigFile(dir), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	cw.reloadDDNS() // bad file: not applied
	rec.mu.Lock()
	defer rec.mu.Unlock()
	if len(rec.cfgs) != 1 || !rec.cfgs[0].Enabled || rec.cfgs[0].HostnameList() != "axis3k.hopto.org" {
		t.Errorf("reloads = %+v", rec.cfgs)
	}
}
