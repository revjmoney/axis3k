package menu

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/conference"
	"github.com/ViSiON-3/vision-3-bbs/internal/file"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// RUN:SELECTFILEAREA <conference tag> opens the area picker on that
// conference (a menu item for one conference, like the board's Adult area),
// but only when the caller may enter it; otherwise the picker opens where
// the caller already is.
func TestFileAreaLightbarOpensOnNamedConference(t *testing.T) {
	menuSet, err := filepath.Abs(filepath.Join("..", "..", "menus", "crt"))
	if err != nil {
		t.Fatal(err)
	}
	dataDir, cfgDir := t.TempDir(), t.TempDir()
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(cfgDir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("conferences.json", `[{"id":1,"position":1,"tag":"LOCAL","name":"Local Areas","acs":"s10"},
		{"id":4,"position":4,"tag":"XXX","name":"Adult (18+)","acs":"s10&FLAG:xxx"}]`)
	write("file_areas.json", `[{"id":1,"tag":"GENERAL","name":"General Files","path":"general","acs_list":"s10","conference_id":1},
		{"id":33,"tag":"XXX_FILES","name":"Adult Files","path":"xxx/files","acs_list":"s10&FLAG:xxx","conference_id":4}]`)
	fm, err := file.NewFileManager(dataDir, cfgDir)
	if err != nil {
		t.Fatalf("NewFileManager: %v", err)
	}
	cm, err := conference.NewConferenceManager(cfgDir)
	if err != nil {
		t.Fatalf("NewConferenceManager: %v", err)
	}
	useRoles(t, `{"roles":[],"flags":[{"name":"xxx","description":"adult"}]}`)
	um, err := user.NewUserManager(t.TempDir())
	if err != nil {
		t.Fatalf("NewUserManager: %v", err)
	}

	for _, tc := range []struct {
		name     string
		flagged  bool
		wantArea int
	}{
		{"with the xxx flag", true, 33},
		{"without the flag", false, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u, err := um.AddUser("password", "Tester"+strings.ReplaceAll(tc.name, " ", ""), "Real Name", "Loc")
			if err != nil {
				t.Fatalf("AddUser: %v", err)
			}
			u.AccessLevel = 10
			u.CurrentFileConferenceID = 1
			if tc.flagged {
				u.NamedFlags = map[string]string{"xxx": ""}
			}
			e := &MenuExecutor{FileMgr: fm, ConferenceMgr: cm, MenuSetPath: menuSet}
			ts := newTestSession("\r")
			c := &cmdCtx{
				e: e, s: ts, terminal: newTestTerminal(ts), userManager: um, currentUser: u,
				nodeNumber: 1, outputMode: ansi.OutputModeUTF8, termWidth: 80, termHeight: 24,
			}
			if _, _, err := runSelectFileAreaLightbar(c, "XXX"); err != nil {
				t.Fatalf("runSelectFileAreaLightbar: %v", err)
			}
			if u.CurrentFileAreaID != tc.wantArea {
				t.Errorf("picked area %d, want %d", u.CurrentFileAreaID, tc.wantArea)
			}
		})
	}
}
