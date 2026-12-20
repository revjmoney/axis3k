package configeditor

import (
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
)

// New User Voting and auto-validation can both be on: auto-validated
// signups start at the new user level and still join the voting queue.
func TestEditorAllowsAutoValidateAndNUVTogether(t *testing.T) {
	cfg := &config.ServerConfig{UseNUV: true}
	if err := fieldByLabel(t, sysFieldsNUV(cfg), "Auto Validate").Set("Y"); err != nil {
		t.Fatalf("enabling Auto Validate while NUV is on: %v", err)
	}
	if !cfg.AutoValidateNewUsers || !cfg.UseNUV {
		t.Errorf("unexpected state: useNuv=%v autoValidate=%v", cfg.UseNUV, cfg.AutoValidateNewUsers)
	}

	cfg = &config.ServerConfig{AutoValidateNewUsers: true}
	if err := fieldByLabel(t, sysFieldsNUV(cfg), "Use NUV").Set("Y"); err != nil {
		t.Fatalf("enabling NUV while Auto Validate is on: %v", err)
	}
	if !cfg.AutoValidateNewUsers || !cfg.UseNUV {
		t.Errorf("unexpected state: useNuv=%v autoValidate=%v", cfg.UseNUV, cfg.AutoValidateNewUsers)
	}
}

// Turning either off leaves the other alone.
func TestEditorAllowsTurningEitherOff(t *testing.T) {
	cfg := &config.ServerConfig{UseNUV: true, AutoValidateNewUsers: true}
	if err := fieldByLabel(t, sysFieldsNUV(cfg), "Use NUV").Set("N"); err != nil {
		t.Fatalf("turning NUV off: %v", err)
	}
	if !cfg.AutoValidateNewUsers || cfg.UseNUV {
		t.Errorf("unexpected state: useNuv=%v autoValidate=%v", cfg.UseNUV, cfg.AutoValidateNewUsers)
	}
}
