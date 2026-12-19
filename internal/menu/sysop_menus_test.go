package menu

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var sysopMenuNames = []string{"ADMIN", "SYSOPUSERS", "SYSOPMSG", "SYSOPFILES", "SYSOPNODES", "SYSOPSETUP", "SYSOPDIAG"}

// The shipped SysOp menus: every command resolves, every menu is SysOp-only,
// and the art fits an 80x24 screen with room for the prompt.
func TestSysopMenusShipped(t *testing.T) {
	sgr := regexp.MustCompile("\x1b\\[[0-9;]*[A-Za-z]")
	for _, theme := range []string{"circuit", "beach", "inferno", "scrapyard"} {
		base := filepath.Join("..", "..", "menus", theme)
		for _, name := range sysopMenuNames {
			var mnu struct {
				ACS, PASS, FALLBACK string
			}
			data, err := os.ReadFile(filepath.Join(base, "mnu", name+".MNU"))
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(data, &mnu); err != nil {
				t.Fatalf("%s/%s.MNU: %v", theme, name, err)
			}
			if mnu.ACS != "S255" || mnu.PASS != "" || mnu.FALLBACK != name {
				t.Errorf("%s/%s.MNU: ACS %q PASS %q FALLBACK %q", theme, name, mnu.ACS, mnu.PASS, mnu.FALLBACK)
			}

			var cmds []struct {
				KEYS, CMD, ACS string
			}
			data, err = os.ReadFile(filepath.Join(base, "cfg", name+".CFG"))
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(data, &cmds); err != nil {
				t.Fatalf("%s/%s.CFG: %v", theme, name, err)
			}
			keys := map[string]bool{}
			for _, c := range cmds {
				if keys[c.KEYS] {
					t.Errorf("%s/%s: key %s used twice", theme, name, c.KEYS)
				}
				keys[c.KEYS] = true
				if c.ACS != "S255" && (c.KEYS != "Q" || c.ACS != "*") {
					t.Errorf("%s/%s: %s has ACS %q", theme, name, c.KEYS, c.ACS)
				}
				switch {
				case strings.HasPrefix(c.CMD, "RUN:"):
					target := strings.Fields(strings.TrimPrefix(c.CMD, "RUN:"))[0]
					if !IsKnownRunnableTarget(target) {
						t.Errorf("%s/%s: %s runs unknown %s", theme, name, c.KEYS, target)
					}
				case strings.HasPrefix(c.CMD, "GOTO:"):
					to := strings.TrimPrefix(c.CMD, "GOTO:")
					if _, err := os.Stat(filepath.Join(base, "mnu", to+".MNU")); err != nil {
						t.Errorf("%s/%s: %s goes to missing menu %s", theme, name, c.KEYS, to)
					}
				default:
					t.Errorf("%s/%s: unexpected command %q", theme, name, c.CMD)
				}
			}
			if !keys["Q"] {
				t.Errorf("%s/%s: no Q key", theme, name)
			}

			art, err := os.ReadFile(filepath.Join(base, "ansi", name+".ANS"))
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(bytes.ToUpper(art), []byte("VISION")) {
				t.Errorf("%s/%s.ANS still says VISION", theme, name)
			}
			if !bytes.Contains(art, []byte("AXiS/3K")) {
				t.Errorf("%s/%s.ANS has no AXiS/3K branding", theme, name)
			}
			plain := sgr.ReplaceAll(art, nil)
			plain = bytes.ReplaceAll(plain, []byte("{{PENDING_VALIDATIONS}}"), []byte("999"))
			plain = bytes.ReplaceAll(plain, []byte("|NEWUSERS"), []byte("YES"))
			rows := bytes.Split(plain, []byte("\r\n"))
			if len(rows) != 22 {
				t.Errorf("%s/%s.ANS: %d rows, want 22", theme, name, len(rows))
			}
			for i, row := range rows {
				if len(row) > 79 {
					t.Errorf("%s/%s.ANS row %d is %d columns", theme, name, i, len(row))
				}
			}
		}
	}
}
