package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
)

func wfcTestConfigs(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	src, err := os.ReadFile(filepath.Join("..", "..", "templates", "configs", "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), src, 0o640); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestHelperWFCPasswordSet(t *testing.T) {
	dir := wfcTestConfigs(t)
	if err := setWFCPassword(dir, "test-pw-2"); err != nil {
		t.Fatal(err)
	}
	c, err := config.LoadServerConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if bcrypt.CompareHashAndPassword([]byte(c.WFCPasswordHash), []byte("test-pw-2")) != nil {
		t.Error("stored hash does not match the password")
	}
	if err := setWFCPassword(dir, ""); err == nil {
		t.Error("empty password accepted")
	}
}

func TestHelperWFCPasswordClear(t *testing.T) {
	dir := wfcTestConfigs(t)
	before, err := config.LoadServerConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := setWFCPassword(dir, "test-pw-3"); err != nil {
		t.Fatal(err)
	}
	if err := clearWFCPassword(dir); err != nil {
		t.Fatal(err)
	}
	after, err := config.LoadServerConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if after.WFCPasswordHash != "" {
		t.Fatal("hash still set after clear")
	}
	if !reflect.DeepEqual(before, after) {
		t.Error("clearing the password changed other settings")
	}
}
