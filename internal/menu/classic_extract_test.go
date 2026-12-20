//go:build !windows

package menu

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/file"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// The extract test sends through doorcovSendProtocol, a shell-script
// transfer protocol that only exists on non-Windows builds.

func TestExtractFilesCommand(t *testing.T) {
	env := newMenuEnv(t)
	id, path := addReviewUpload(t, env, 1, "PACK.ZIP", 1)
	makeZip(t, path, [][2]string{{"a.txt", "aaa"}, {"b.txt", "bbb"}, {"c.txt", "ccc"}})
	dest := doorcovSendProtocol(t, env, "0")
	env.sysop.CurrentFileAreaID = 1

	r := env.runCmd("EXTRACTFILES", env.sysop, "", "PACK.ZIP\r1,3\r\r")
	if r.err != nil || !r.has("Members of PACK.ZIP", "a.txt", "c.txt", "Packed 2 member(s)") {
		t.Fatalf("output:\n%s", r.text())
	}
	if got := strings.Join(zipNames(t, filepath.Join(dest, "EXTRACT.ZIP")), ","); got != "a.txt,c.txt" {
		t.Errorf("EXTRACT.ZIP = %s", got)
	}
	if r := env.runCmd("EXTRACTFILES", env.sysop, "", "PACK.ZIP\r\r"); r.has("Packed") {
		t.Errorf("Enter extracted:\n%s", r.text())
	}

	// Below the area's download ACS.
	env.caller.CurrentFileAreaID = 1
	if r := env.runCmd("EXTRACTFILES", env.caller, "", "PACK.ZIP\r"); r.has("Members of") {
		t.Errorf("caller below download ACS:\n%s", r.text())
	}
	// Not a zip.
	if err := os.WriteFile(path, []byte("not a zip"), 0o644); err != nil {
		t.Fatal(err)
	}
	if r := env.runCmd("EXTRACTFILES", env.sysop, "", "PACK.ZIP\r"); !r.has("Only ZIP archives") {
		t.Errorf("non-zip:\n%s", r.text())
	}
	// Private to someone else.
	setFileRecord(t, env, id, func(r *file.FileRecord) { r.SendTo = "Sysop" })
	elevated := &user.User{ID: 4, Handle: "Elev", AccessLevel: 100, CurrentFileAreaID: 1}
	if r := env.runCmd("EXTRACTFILES", elevated, "", "PACK.ZIP\r"); !r.has("not for") {
		t.Errorf("private:\n%s", r.text())
	}
	if r := env.runCmd("EXTRACTFILES", nil, "", ""); r.raw != "" {
		t.Errorf("logged out: %q", r.raw)
	}
}
