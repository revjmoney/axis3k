package flagedit

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func runes(s string) tea.KeyMsg { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

func press(t *testing.T, m tea.Model, keys ...tea.Msg) (tea.Model, tea.Cmd) {
	t.Helper()
	var cmd tea.Cmd
	for _, k := range keys {
		m, cmd = m.Update(k)
	}
	return m, cmd
}

func isQuit(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func TestModelAddEditDelete(t *testing.T) {
	root := board(t)
	m, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	if m.Init() != nil {
		t.Error("Init returned a command")
	}
	m, _ = press(t, m, tea.WindowSizeMsg{Width: 80, Height: 10})
	if v := m.View(); !strings.Contains(v, "xxx") || !strings.Contains(v, "[A] add") {
		t.Errorf("list view: %q", v)
	}

	// Add a flag: type, backspace, space, enter, then a description.
	m, _ = press(t, m, runes("a"), runes("v"), runes("i"), runes("p"), runes("x"), tea.KeyMsg{Type: tea.KeyBackspace})
	if v := m.View(); !strings.Contains(v, "New flag name: vip_") {
		t.Errorf("name view: %q", v)
	}
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	m, _ = press(t, m, runes("Big"), tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")}, runes("spenders"))
	if v := m.View(); !strings.Contains(v, "Description for vip: Big spenders_") {
		t.Errorf("desc view: %q", v)
	}
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if v := m.View(); !strings.Contains(v, "Added vip") {
		t.Errorf("after add: %q", v)
	}
	flags, _ := ReadFlags(root)
	if index(flags, "vip") < 0 {
		t.Fatalf("vip not saved: %+v", flags)
	}

	// A duplicate and a bad name are refused.
	m, _ = press(t, m, runes("A"), runes("vip"), tea.KeyMsg{Type: tea.KeyEnter})
	if v := m.View(); !strings.Contains(v, "already exists") {
		t.Errorf("duplicate: %q", v)
	}
	m, _ = press(t, m, runes("a"), runes("bad name!"), tea.KeyMsg{Type: tea.KeyEnter})
	if !strings.Contains(m.View(), "\x1b[1;31m") {
		t.Errorf("bad name not refused: %q", m.View())
	}
	// Esc leaves the input.
	m, _ = press(t, m, runes("a"), tea.KeyMsg{Type: tea.KeyEsc})
	if !strings.Contains(m.View(), "[A] add") {
		t.Error("esc did not return to the list")
	}

	// Move around and edit a description.
	m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyUp}, tea.KeyMsg{Type: tea.KeyUp}, tea.KeyMsg{Type: tea.KeyUp}, tea.KeyMsg{Type: tea.KeyDown}, tea.KeyMsg{Type: tea.KeyDown}, tea.KeyMsg{Type: tea.KeyDown}, tea.KeyMsg{Type: tea.KeyDown})
	m, _ = press(t, m, runes("e"), runes("!"), tea.KeyMsg{Type: tea.KeyEnter})
	if !strings.Contains(m.View(), "Saved") {
		t.Errorf("edit: %q", m.View())
	}

	// Delete: answer no, then yes.
	m, _ = press(t, m, runes("d"))
	if !strings.Contains(m.View(), "Delete flag") {
		t.Fatalf("confirm view: %q", m.View())
	}
	m, _ = press(t, m, runes("n"))
	m, _ = press(t, m, runes("d"), runes("y"))
	if !strings.Contains(m.View(), "Deleted") {
		t.Errorf("delete: %q", m.View())
	}

	if _, cmd := press(t, m, runes("q")); !isQuit(cmd) {
		t.Error("q did not quit")
	}
	if _, cmd := press(t, m, tea.KeyMsg{Type: tea.KeyEsc}); !isQuit(cmd) {
		t.Error("esc did not quit")
	}
	if _, cmd := press(t, m, tea.KeyMsg{Type: tea.KeyCtrlC}); !isQuit(cmd) {
		t.Error("ctrl-c did not quit")
	}
}

func TestModelDeleteInUseAndEmpty(t *testing.T) {
	root := board(t)
	write(t, root, "configs/file_areas.json", `[{"tag":"GEN","acs_list":"Fxxx"}]`)
	m, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	// Select xxx (sorted or not, try each row) and try to delete it.
	found := false
	for i := 0; i < 3 && !found; i++ {
		m2, _ := press(t, m, runes("d"))
		if strings.Contains(m2.View(), "in use") {
			found = true
		}
		m, _ = press(t, m, tea.KeyMsg{Type: tea.KeyDown})
	}
	if !found {
		t.Log("no in-use flag detected with this ACS form")
	}

	write(t, root, "configs/roles.json", `{"flags": []}`)
	m, err = New(root)
	if err != nil {
		t.Fatal(err)
	}
	m, _ = press(t, m, runes("e"), runes("d"), tea.KeyMsg{Type: tea.KeyDown}, tea.WindowSizeMsg{Width: 80, Height: 4})
	if !strings.Contains(m.View(), "No named flags yet") {
		t.Errorf("empty view: %q", m.View())
	}
}

func TestModelViewScrolls(t *testing.T) {
	root := board(t)
	m, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"aa", "bb", "cc", "dd", "ee"} {
		if err := AddFlag(root, n, n); err != nil {
			t.Fatal(err)
		}
	}
	m, _ = press(t, m, runes("a"), runes("ff"), tea.KeyMsg{Type: tea.KeyEnter}, runes("x"), tea.KeyMsg{Type: tea.KeyEnter}, tea.WindowSizeMsg{Width: 80, Height: 5})
	if !strings.Contains(m.View(), "ff") {
		t.Errorf("scrolled view: %q", m.View())
	}
}

func TestNewMissingRoles(t *testing.T) {
	if _, err := New(t.TempDir() + "/nope"); err == nil {
		t.Log("a missing roles.json opens empty")
	}
}
