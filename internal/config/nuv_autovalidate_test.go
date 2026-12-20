package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func writeCfg(t *testing.T, m map[string]any) string {
	t.Helper()
	dir := t.TempDir()
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), b, 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	return dir
}

// New User Voting and auto-validation work together: an auto-validated
// signup starts at the new user level and still joins the voting queue.
func TestNUVAndAutoValidateCoexist(t *testing.T) {
	dir := writeCfg(t, map[string]any{"useNuv": true, "autoValidateNewUsers": true})

	cfg, err := LoadServerConfig(dir)
	if err != nil {
		t.Fatalf("LoadServerConfig: %v", err)
	}
	if !cfg.UseNUV || !cfg.AutoValidateNewUsers {
		t.Errorf("both should stay on: useNuv=%v autoValidate=%v", cfg.UseNUV, cfg.AutoValidateNewUsers)
	}
}

// Each on its own is untouched.
func TestEitherSettingAloneIsPreserved(t *testing.T) {
	nuvOnly := writeCfg(t, map[string]any{"useNuv": true, "autoValidateNewUsers": false})
	cfg, err := LoadServerConfig(nuvOnly)
	if err != nil {
		t.Fatalf("LoadServerConfig: %v", err)
	}
	if !cfg.UseNUV || cfg.AutoValidateNewUsers {
		t.Errorf("NUV alone was altered: useNuv=%v autoValidate=%v", cfg.UseNUV, cfg.AutoValidateNewUsers)
	}

	autoOnly := writeCfg(t, map[string]any{"useNuv": false, "autoValidateNewUsers": true})
	cfg, err = LoadServerConfig(autoOnly)
	if err != nil {
		t.Fatalf("LoadServerConfig: %v", err)
	}
	if cfg.UseNUV || !cfg.AutoValidateNewUsers {
		t.Errorf("auto-validate alone was altered: useNuv=%v autoValidate=%v", cfg.UseNUV, cfg.AutoValidateNewUsers)
	}
}

// On by default, with signups at level 15, and New User Voting on so the
// signup still goes to a vote for full access.
func TestAutoValidateDefaultsOn(t *testing.T) {
	cfg, err := LoadServerConfig(t.TempDir()) // no config.json at all
	if err != nil {
		t.Fatalf("LoadServerConfig: %v", err)
	}
	if !cfg.AutoValidateNewUsers {
		t.Error("autoValidateNewUsers defaulted off")
	}
	if cfg.NewUserLevel != 15 {
		t.Errorf("newUserLevel default = %d, want 15", cfg.NewUserLevel)
	}
	if !cfg.UseNUV || !cfg.AutoAddNUV {
		t.Errorf("NUV defaults: useNuv=%v autoAddNuv=%v, want both on", cfg.UseNUV, cfg.AutoAddNUV)
	}
}
