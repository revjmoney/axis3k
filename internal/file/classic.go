package file

import (
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// SendToAllows reports whether the account id, handle may download r as far
// as SendTo goes: anyone when SendTo is empty, else the named caller or the
// uploader. Co-sysops are let through by the caller of this check.
func (r FileRecord) SendToAllows(id int, handle string) bool {
	to := strings.TrimSpace(r.SendTo)
	if to == "" {
		return true
	}
	return strings.EqualFold(to, strings.TrimSpace(handle)) || r.UploadedByAccount(id)
}

// HasPassword reports whether downloading r needs a password.
func (r FileRecord) HasPassword() bool { return r.PasswordHash != "" }

// PasswordMatches reports whether pw is r's download password. A record
// with no password matches anything.
func (r FileRecord) PasswordMatches(pw string) bool {
	if r.PasswordHash == "" {
		return true
	}
	return bcrypt.CompareHashAndPassword([]byte(r.PasswordHash), []byte(strings.TrimSpace(pw))) == nil
}

// HashFilePassword returns the hash to store as PasswordHash for pw, or ""
// for a blank pw, which removes the password.
func HashFilePassword(pw string) (string, error) {
	pw = strings.TrimSpace(pw)
	if pw == "" {
		return "", nil
	}
	h, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(h), nil
}
