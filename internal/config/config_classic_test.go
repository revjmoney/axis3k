package config

import (
	"os"
	"path/filepath"
	"testing"

	configtemplates "github.com/ViSiON-3/vision-3-bbs/templates/configs"
)

func TestClassicConfigDefaultsWhenMissing(t *testing.T) {
	cfg, err := LoadClassicConfig(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if cfg != DefaultClassicConfig() {
		t.Errorf("got %+v", cfg)
	}
	if cfg.FilePoints.Enabled {
		t.Error("file points must ship off")
	}
}

func TestClassicConfigTemplateMatchesDefaults(t *testing.T) {
	b, err := configtemplates.FS.ReadFile(ClassicConfigFile)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ClassicConfigFile), b, 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadClassicConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg != DefaultClassicConfig() {
		t.Errorf("template %+v\ndefaults %+v", cfg, DefaultClassicConfig())
	}
}

func TestClassicConfigNormalizes(t *testing.T) {
	dir := t.TempDir()
	data := `{"topFiveLayout": 9, "topFiveCount": 0, "dailyLogDays": 999, "maxQwkPerArea": -3, "transferLogKeep": -1, "elizaName": "", "filePoints": {"enabled": true, "downloadCost": -5, "dailyKBLimit": 2048}}`
	if err := os.WriteFile(filepath.Join(dir, ClassicConfigFile), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadClassicConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	def := DefaultClassicConfig()
	if cfg.TopFiveLayout != def.TopFiveLayout || cfg.TopFiveCount != def.TopFiveCount || cfg.DailyLogDays != def.DailyLogDays || cfg.MaxQwkPerArea != 0 || cfg.TransferLogKeep != def.TransferLogKeep || cfg.ElizaName != def.ElizaName {
		t.Errorf("not normalized: %+v", cfg)
	}
	if !cfg.FilePoints.Enabled || cfg.FilePoints.DownloadCost != 0 || cfg.FilePoints.DailyKBLimit != 2048 {
		t.Errorf("file points = %+v", cfg.FilePoints)
	}
}

func TestClassicConfigBadJSON(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ClassicConfigFile), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadClassicConfig(dir)
	if err == nil {
		t.Fatal("want parse error")
	}
	if cfg != DefaultClassicConfig() {
		t.Error("bad file should give defaults")
	}
	if err := os.Mkdir(filepath.Join(t.TempDir(), "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	dir2 := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir2, ClassicConfigFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadClassicConfig(dir2); err == nil {
		t.Error("want read error for a directory")
	}
}
