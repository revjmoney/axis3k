package flagedit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ViSiON-3/vision-3-bbs/internal/perm"
)

const testRoles = `{
    "roles": [
        {"name": "validator", "description": "Reviews new accounts", "permissions": ["users.validate"]}
    ],
    "groups": [{"name": "crew", "description": "Crew"}],
    "flags": [
        {"name": "xxx", "description": "Adult areas"},
        {"name": "radnet", "description": "RadNet bases"}
    ]
}
`

// board makes a board folder with roles.json, an empty user list and no
// ACS that names a flag.
func board(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	write(t, root, "configs/roles.json", testRoles)
	write(t, root, "data/users/users.json", `[{"id":1,"handle":"Rev"}]`)
	write(t, root, "configs/file_areas.json", `[{"tag":"GEN","acs_list":"s10"}]`)
	return root
}

func write(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func loadRoles(t *testing.T, root string) *perm.Roles {
	t.Helper()
	r, _, err := perm.Load(filepath.Join(root, "configs"))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestListFlags(t *testing.T) {
	flags, err := ReadFlags(board(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(flags) != 2 || flags[0].Name != "xxx" || flags[1].Name != "radnet" {
		t.Fatalf("flags = %+v", flags)
	}
	m, err := New(board(t))
	if err != nil {
		t.Fatal(err)
	}
	v := m.View()
	for _, want := range []string{"xxx", "Adult areas", "radnet"} {
		if !strings.Contains(v, want) {
			t.Errorf("view lacks %q", want)
		}
	}
}

func TestAddFlag(t *testing.T) {
	root := board(t)
	if err := AddFlag(root, "test1", "A test flag"); err != nil {
		t.Fatal(err)
	}
	r := loadRoles(t, root)
	if !r.FlagDefined("test1") || !r.FlagDefined("xxx") {
		t.Fatalf("flags after add: %v", r.FlagNames())
	}
	if r.Len() != 1 || !r.GroupDefined("crew") {
		t.Error("roles or groups changed by adding a flag")
	}
	if err := AddFlag(root, "test1", ""); err == nil {
		t.Error("duplicate flag accepted")
	}
}

func TestAddRejectsBadName(t *testing.T) {
	root := board(t)
	for _, bad := range []string{"a", "level", "bad name", ""} {
		if err := AddFlag(root, bad, ""); err == nil {
			t.Errorf("AddFlag(%q) accepted", bad)
		}
	}
}

func TestEditDescription(t *testing.T) {
	root := board(t)
	if err := SetDescription(root, "xxx", "Adults only"); err != nil {
		t.Fatal(err)
	}
	flags, _ := ReadFlags(root)
	if flags[0].Description != "Adults only" {
		t.Errorf("description = %q", flags[0].Description)
	}
}

func TestDeleteRefusedWhenUsed(t *testing.T) {
	root := board(t)
	write(t, root, "data/users/users.json", `[{"id":1,"handle":"Rev. J. Money","namedFlags":{"xxx":""}}]`)
	err := DeleteFlag(root, "xxx")
	if err == nil {
		t.Fatal("deleted a flag a user holds")
	}
	if !strings.Contains(err.Error(), "Rev. J. Money") {
		t.Errorf("error does not name the user: %v", err)
	}
	if !loadRoles(t, root).FlagDefined("xxx") {
		t.Error("flag removed despite refusal")
	}
}

func TestDeleteRefusedWhenACSUses(t *testing.T) {
	root := board(t)
	write(t, root, "configs/file_areas.json", `[{"tag":"XXX_FILES","acs_list":"s10&FLAG:xxx"}]`)
	write(t, root, "menus/matrix/cfg/MAIN.CFG", "Z RUN:SELECTFILEAREA XXX s10&flag:XXX\n")
	uses, err := FlagUses(root, "xxx")
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(uses, "\n")
	if !strings.Contains(joined, "file_areas.json") || !strings.Contains(joined, "MAIN.CFG") {
		t.Fatalf("uses = %v", uses)
	}
	if err := DeleteFlag(root, "xxx"); err == nil {
		t.Fatal("deleted a flag an ACS string uses")
	}
	// FLAG:xxxtra is another flag, not a use of xxx.
	write(t, root, "configs/file_areas.json", `[{"tag":"A","acs_list":"FLAG:xxxtra"}]`)
	write(t, root, "menus/matrix/cfg/MAIN.CFG", "")
	if uses, _ := FlagUses(root, "xxx"); len(uses) != 0 {
		t.Errorf("FLAG:xxxtra counted as a use of xxx: %v", uses)
	}
}

func TestDeleteUnused(t *testing.T) {
	root := board(t)
	if err := DeleteFlag(root, "radnet"); err != nil {
		t.Fatal(err)
	}
	r := loadRoles(t, root)
	if r.FlagDefined("radnet") || !r.FlagDefined("xxx") {
		t.Errorf("flags after delete: %v", r.FlagNames())
	}
}

func TestModelQuits(t *testing.T) {
	m, err := New(board(t))
	if err != nil {
		t.Fatal(err)
	}
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd == nil {
		t.Fatal("Esc returned no command")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Error("Esc did not quit the editor")
	}
}
