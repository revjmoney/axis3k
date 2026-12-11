package menu

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// A lightbar option whose command needs a flag the caller lacks is not
// drawn: the adult entry shows only to callers with the xxx flag.
func TestLightbarHidesOptionsTheCallerCantUse(t *testing.T) {
	useRoles(t, `{"roles": [], "flags": [{"name": "xxx"}]}`)
	env := newMenuEnv(t)
	set := filepath.Join(t.TempDir(), "menus", "v3")
	chatcovWriteFile(t, filepath.Join(set, "cfg", "TESTBAR.CFG"), `[
  {"KEYS": "F", "CMD": "RUN:LISTFILES", "ACS": "s10"},
  {"KEYS": "Z", "CMD": "RUN:SELECTFILEAREA XXX", "ACS": "s10&FLAG:xxx"},
  {"KEYS": "G", "CMD": "LOGOFF", "ACS": ""}
]`)
	chatcovWriteFile(t, filepath.Join(set, "bar", "TESTBAR.BAR"),
		"5,10,31,7,F,UNUSED, (F) Files\n5,11,31,7,Z,UNUSED, (Z) Adult (18+)\n5,12,31,7,G,UNUSED, (G) Goodbye\n5,13,31,7,X,UNUSED, (X) No command\n")
	env.e.MenuSetPath = set

	keys := func(u *user.User) string {
		st := &runLoopState{e: env.e, currentMenuName: "TESTBAR", currentUser: u, sessionStartTime: time.Now()}
		opts, err := loadLightbarOptions("TESTBAR", env.e)
		if err != nil {
			t.Fatal(err)
		}
		out := ""
		for _, o := range st.visibleLightbarOptions(opts) {
			out += o.HotKey
		}
		return out
	}
	caller := env.caller.Clone()
	if got := keys(caller); got != "FGX" {
		t.Errorf("without the flag: options %q, want FGX", got)
	}
	caller.NamedFlags = map[string]string{"xxx": ""}
	if got := keys(caller); got != "FZGX" {
		t.Errorf("with the flag: options %q, want FZGX", got)
	}
}
