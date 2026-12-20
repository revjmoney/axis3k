package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestLoadDDNSConfigMissingIsDefault(t *testing.T) {
	cfg, err := LoadDDNSConfig(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Enabled || cfg.Provider != DDNSProviderNoIP || cfg.IntervalMinutes != 15 || cfg.IPCheckURL != DDNSDefaultIPCheckURL || cfg.Hostnames == nil {
		t.Errorf("default = %+v", cfg)
	}
	if len(cfg.Problems()) != 0 || cfg.Configured() || cfg.HasCredentials() {
		t.Errorf("default problems %v", cfg.Problems())
	}
}

func TestLoadDDNSConfigErrors(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(DDNSConfigFile(dir), []byte("{nope"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadDDNSConfig(dir); err == nil || !strings.Contains(err.Error(), "parsing ddns.json") {
		t.Errorf("parse error: %v", err)
	}
	// A directory where the file should be cannot be read.
	dir2 := t.TempDir()
	if err := os.Mkdir(DDNSConfigFile(dir2), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadDDNSConfig(dir2); err == nil {
		t.Error("read error not reported")
	}
	if err := SaveDDNSConfig(filepath.Join(dir, "missing", "dir"), DefaultDDNSConfig()); err == nil {
		t.Error("save into a missing directory succeeded")
	}
}

func TestSaveDDNSConfigRoundTripAndMode(t *testing.T) {
	dir := t.TempDir()
	in := DDNSConfig{
		Enabled:         true,
		Provider:        " NoIP ",
		Hostnames:       []string{" Axis3K.hopto.org. ", "axisunderground.hopto.org", "axis3k.hopto.org", ""},
		Username:        " jason ",
		Password:        "p@ss \"word\"",
		IntervalMinutes: 30,
	}
	if err := SaveDDNSConfig(dir, in); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(DDNSConfigFile(dir))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %04o, want 0600", info.Mode().Perm())
	}
	out, err := LoadDDNSConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if out.Provider != "noip" || out.HostnameList() != "axis3k.hopto.org,axisunderground.hopto.org" || out.Username != "jason" || out.Password != in.Password || out.IntervalMinutes != 30 || out.IPCheckURL != DDNSDefaultIPCheckURL {
		t.Errorf("round trip = %+v", out)
	}
	if !out.Configured() || !out.HasCredentials() || len(out.Problems()) != 0 {
		t.Errorf("configured %v problems %v", out.Configured(), out.Problems())
	}
}

func TestDDNSInterval(t *testing.T) {
	for in, want := range map[int]time.Duration{0: 15 * time.Minute, -3: 15 * time.Minute, 1: 5 * time.Minute, 5: 5 * time.Minute, 60: time.Hour, 99999: 24 * time.Hour} {
		if got := (DDNSConfig{IntervalMinutes: in}).Interval(); got != want {
			t.Errorf("Interval(%d) = %v, want %v", in, got, want)
		}
	}
}

func TestParseDDNSHostnames(t *testing.T) {
	got := ParseDDNSHostnames("axis3k.hopto.org, AXISunderground.hopto.org;axis3k.hopto.org  x.y\t")
	if strings.Join(got, ",") != "axis3k.hopto.org,axisunderground.hopto.org,x.y" {
		t.Errorf("parsed %v", got)
	}
	if got := ParseDDNSHostnames(" , "); got == nil || len(got) != 0 {
		t.Errorf("empty = %#v", got)
	}
}

func TestDDNSProblems(t *testing.T) {
	cfg := DDNSConfig{Enabled: true, Provider: "dyndns", Hostnames: []string{"bad_host.example", "nodot", "-a.example", strings.Repeat("a", 64) + ".example"}, IntervalMinutes: 2, IPCheckURL: "ftp://x"}
	probs := strings.Join(cfg.Problems(), "\n")
	for _, want := range []string{"provider \"dyndns\"", "bad_host.example", "nodot", "-a.example", "intervalMinutes 2", "ipCheckUrl", "username or password"} {
		if !strings.Contains(probs, want) {
			t.Errorf("problems missing %q:\n%s", want, probs)
		}
	}
	if p := (DDNSConfig{Enabled: true}).Problems(); len(p) != 2 {
		t.Errorf("enabled empty problems = %v", p)
	}
	for h, want := range map[string]bool{"axis3k.hopto.org": true, "a-b.c": true, "": false, "a..b": false, "a.b-": false, strings.Repeat("a.", 130) + "com": false} {
		if ValidDDNSHostname(h) != want {
			t.Errorf("ValidDDNSHostname(%q) != %v", h, want)
		}
	}
}
