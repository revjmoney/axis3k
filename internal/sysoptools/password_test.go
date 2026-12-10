package sysoptools

import (
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
)

func TestCheckPassword(t *testing.T) {
	b, err := Open(testBoard(t))
	if err != nil {
		t.Fatal(err)
	}
	if set, err := b.PasswordSet(); err != nil || set {
		t.Fatalf("fresh board: PasswordSet = %v, %v; want false, nil", set, err)
	}
	hash, err := HashPassword("test-pw-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := config.UpdateServerConfig(b.Path("configs"), func(c *config.ServerConfig) error {
		c.WFCPasswordHash = hash
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if set, err := b.PasswordSet(); err != nil || !set {
		t.Fatalf("PasswordSet = %v, %v; want true, nil", set, err)
	}
	if ok, err := b.CheckPassword("test-pw-1"); err != nil || !ok {
		t.Errorf("right password: %v, %v", ok, err)
	}
	if ok, _ := b.CheckPassword("wrong"); ok {
		t.Error("wrong password accepted")
	}
	if ok, _ := b.CheckPassword(""); ok {
		t.Error("empty password accepted")
	}
}
