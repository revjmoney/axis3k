package configeditor

import (
	"os"
	"runtime"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
)

func TestDDNSTopMenuOpensUpdater(t *testing.T) {
	m := newTUIModel(t)
	m = hit(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	if m.mode != modeSysConfigMenu || m.sysMenuTitle != "Dynamic DNS (No-IP)" || len(m.sysMenuItems) != 1 {
		t.Fatalf("mode %v title %q items %d", m.mode, m.sysMenuTitle, len(m.sysMenuItems))
	}
	if fields := m.sysMenuItems[0].Build(&m); len(fields) == 0 {
		t.Fatal("no fields")
	}
	if last := m.topItems[len(m.topItems)-1]; last.Key != "Q" {
		t.Errorf("last top item = %+v", last)
	}
}

func TestDDNSFieldsRoundTrip(t *testing.T) {
	cfg := config.DefaultDDNSConfig()
	fields := ddnsFields(&cfg)
	set := func(label, val string) error {
		t.Helper()
		return zipLabField(t, fields, label).Set(val)
	}
	get := func(label string) string {
		t.Helper()
		return zipLabField(t, fields, label).Get()
	}
	if get("Note") != "Updater is off" || get("Interval Mins") != "15" || get("IP Check URL") != config.DDNSDefaultIPCheckURL {
		t.Errorf("defaults: note %q interval %q", get("Note"), get("Interval Mins"))
	}
	for label, val := range map[string]string{
		"Enabled":       "Y",
		"Hostnames":     "axis3k.hopto.org, AXISunderground.hopto.org",
		"Username":      " jason ",
		"Password":      "p@ss word",
		"Interval Mins": "30",
		"IP Check URL":  "https://ip.example/",
		"Contact":       "sysop@example.com",
	} {
		if err := set(label, val); err != nil {
			t.Fatalf("Set %s: %v", label, err)
		}
	}
	if !cfg.Enabled || cfg.HostnameList() != "axis3k.hopto.org,axisunderground.hopto.org" || cfg.Username != "jason" || cfg.Password != "p@ss word" || cfg.IntervalMinutes != 30 || cfg.IPCheckURL != "https://ip.example/" || cfg.Contact != "sysop@example.com" {
		t.Errorf("after sets: %+v", cfg)
	}
	if get("Note") != "" || get("Enabled") != "Y" {
		t.Errorf("configured note %q", get("Note"))
	}
	if !zipLabField(t, fields, "Password").Masked {
		t.Error("password not masked")
	}
	if err := set("Hostnames", "bad_host"); err == nil || cfg.HostnameList() != "axis3k.hopto.org,axisunderground.hopto.org" {
		t.Errorf("bad hostname accepted: %v", err)
	}
	if err := set("Interval Mins", "x"); err == nil {
		t.Error("bad interval accepted")
	}
	if err := set("IP Check URL", " "); err != nil || cfg.IPCheckURL != config.DDNSDefaultIPCheckURL {
		t.Errorf("blank url: %v %q", err, cfg.IPCheckURL)
	}
	cfg.Password = ""
	if !strings.Contains(get("Note"), "password is missing") {
		t.Errorf("missing password note %q", get("Note"))
	}
}

func TestSaveAllWritesDDNSOwnerOnly(t *testing.T) {
	dir := t.TempDir()
	ac, err := loadAllConfigs(dir)
	if err != nil {
		t.Fatal(err)
	}
	m := &Model{configPath: dir, dirty: true, configs: &ac}
	if !m.saveAll() {
		t.Fatalf("saveAll: %s", m.message)
	}
	path := config.DDNSConfigFile(dir)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("ddns.json written for untouched defaults (%v)", err)
	}
	m.configs.DDNS.Enabled = true
	m.configs.DDNS.Hostnames = []string{"axis3k.hopto.org"}
	m.configs.DDNS.Username, m.configs.DDNS.Password = "u", "secret"
	m.dirty = true
	if !m.saveAll() {
		t.Fatalf("saveAll: %s", m.message)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("mode %04o", info.Mode().Perm())
	}
	got, err := config.LoadDDNSConfig(dir)
	if err != nil || !got.Configured() || !got.Enabled {
		t.Errorf("saved %+v %v", got, err)
	}

	// A ddns.json that does not parse stops the load rather than being
	// overwritten with defaults.
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadAllConfigs(dir); err == nil || !strings.Contains(err.Error(), "loading ddns") {
		t.Errorf("bad ddns.json: %v", err)
	}
}
