package menu

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/file"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// A caller with more file areas than fit on one 80x24 screen can arrow down
// past the bottom of the lightbar: the list scrolls and the last area can be
// picked. Uses the crt theme's real FILEAREA screens (the live board has 32).
func TestFileAreaLightbarScrollsPastOneScreen(t *testing.T) {
	menuSet, err := filepath.Abs(filepath.Join("..", "..", "menus", "crt"))
	if err != nil {
		t.Fatal(err)
	}
	const n = 32
	var areas []string
	for i := 1; i <= n; i++ {
		areas = append(areas, fmt.Sprintf(`{"id":%d,"tag":"AREA%02d","name":"Test Area %02d","path":"a%02d","acs_list":""}`, i, i, i, i))
	}
	dataDir, cfgDir := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(cfgDir, "file_areas.json"), []byte("["+strings.Join(areas, ",")+"]"), 0o644); err != nil {
		t.Fatal(err)
	}
	fm, err := file.NewFileManager(dataDir, cfgDir)
	if err != nil {
		t.Fatalf("NewFileManager: %v", err)
	}
	um, err := user.NewUserManager(t.TempDir())
	if err != nil {
		t.Fatalf("NewUserManager: %v", err)
	}
	u, err := um.AddUser("password", "Tester", "Real Name", "Loc")
	if err != nil {
		t.Fatalf("AddUser: %v", err)
	}
	u.AccessLevel = 255

	e := &MenuExecutor{FileMgr: fm, MenuSetPath: menuSet}
	ts := newTestSession(strings.Repeat("\x1b[B", n-1) + "\r")
	c := &cmdCtx{
		e: e, s: ts, terminal: newTestTerminal(ts), userManager: um, currentUser: u,
		nodeNumber: 1, outputMode: ansi.OutputModeUTF8, termWidth: 80, termHeight: 24,
	}
	if _, _, err := runSelectFileAreaLightbar(c, ""); err != nil {
		t.Fatalf("runSelectFileAreaLightbar: %v", err)
	}
	if u.CurrentFileAreaID != n {
		t.Errorf("picked area %d, want %d (the last one, below the first screen)", u.CurrentFileAreaID, n)
	}
	if !strings.Contains(ts.output(), "Test Area 32") {
		t.Errorf("area 32 was never drawn, so the list did not scroll")
	}
}
