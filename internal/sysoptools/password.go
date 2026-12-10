package sysoptools

import (
	"golang.org/x/crypto/bcrypt"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
)

// HashPassword returns the bcrypt hash stored as wfcPasswordHash.
func HashPassword(pw string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(h), nil
}

// hash reads wfcPasswordHash from config.json as it is on disk now, so a
// password set or cleared while the WFC runs takes effect at once.
func (b *Board) hash() (string, error) {
	c, err := config.LoadServerConfig(b.configs())
	if err != nil {
		return "", err
	}
	return c.WFCPasswordHash, nil
}

// PasswordSet reports whether the WFC password is set.
func (b *Board) PasswordSet() (bool, error) {
	h, err := b.hash()
	return h != "", err
}

// CheckPassword reports whether pw is the WFC password.
func (b *Board) CheckPassword(pw string) (bool, error) {
	h, err := b.hash()
	if err != nil || h == "" || pw == "" {
		return false, err
	}
	return bcrypt.CompareHashAndPassword([]byte(h), []byte(pw)) == nil, nil
}
