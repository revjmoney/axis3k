package wfcui

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func fakeTools(opened *string) func() []ToolItem {
	return func() []ToolItem {
		return []ToolItem{
			{Key: 'B', Label: "Board Settings", Section: "Editors", Open: func() (tea.Model, error) {
				*opened = "board"
				got := []tea.Msg{}
				return fakeSub{got: &got}, nil
			}},
			{Key: 'U', Label: "User Editor", Section: "Editors", Open: func() (tea.Model, error) {
				return nil, errors.New("users.json missing")
			}},
		}
	}
}

func TestToolsKeyOpensMenu(t *testing.T) {
	var opened string
	m, _ := newTestModel(newFakeClient(), Options{Tools: fakeTools(&opened)})
	m, _ = update(t, m, keyRune('t'))
	if m.mode != modeTools {
		t.Fatalf("mode = %v, want modeTools", m.mode)
	}
	v := m.View()
	for _, want := range []string{"Sysop Tools", "Board Settings", "User Editor", "Editors"} {
		if !strings.Contains(v, want) {
			t.Errorf("tools menu lacks %q", want)
		}
	}
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.mode != modeList {
		t.Errorf("Esc: mode = %v, want modeList", m.mode)
	}
}

func TestToolsReadOnlyRefused(t *testing.T) {
	var opened string
	m, _ := newTestModel(newFakeClient(), Options{Tools: fakeTools(&opened), ReadOnly: true})
	m, _ = update(t, m, keyRune('t'))
	if m.mode == modeTools {
		t.Fatal("read-only console opened the tools menu")
	}
	if !strings.Contains(m.status, "tools are disabled") {
		t.Errorf("status = %q", m.status)
	}
}

func TestToolsNilProvider(t *testing.T) {
	m, _ := newTestModel(newFakeClient(), Options{})
	m, _ = update(t, m, keyRune('t'))
	if m.mode == modeTools {
		t.Fatal("tools menu opened with no tools")
	}
	if !strings.Contains(m.status, "not available here") {
		t.Errorf("status = %q", m.status)
	}
}

func TestToolItemOpensSub(t *testing.T) {
	var opened string
	m, _ := newTestModel(newFakeClient(), Options{Tools: fakeTools(&opened)})
	m, _ = update(t, m, keyRune('t'))
	m, _ = update(t, m, keyRune('b'))
	if opened != "board" || m.sub == nil {
		t.Fatalf("B did not open Board Settings (opened=%q, sub=%v)", opened, m.sub)
	}
	if m.sub.name != "Board Settings" {
		t.Errorf("sub name = %q", m.sub.name)
	}
	// Closing the editor comes back to the tools menu.
	m, _ = update(t, m, subClosedMsg{id: m.sub.id})
	if m.mode != modeTools {
		t.Errorf("after closing: mode = %v, want modeTools", m.mode)
	}
}

func TestToolOpenErrorShown(t *testing.T) {
	var opened string
	m, _ := newTestModel(newFakeClient(), Options{Tools: fakeTools(&opened)})
	m, _ = update(t, m, keyRune('t'))
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyDown})
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.sub != nil {
		t.Fatal("an editor opened despite the error")
	}
	if m.mode != modeTools || !strings.Contains(m.status, "users.json missing") {
		t.Errorf("mode=%v status=%q", m.mode, m.status)
	}
}

func TestToolsRefusedWhileEditorHidden(t *testing.T) {
	opened := ""
	m, _ := newTestModel(newFakeClient(), Options{Tools: fakeTools(&opened)})
	m, _, _ = openFake(t, m)
	first := m.sub
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyF12})
	m, _ = update(t, m, keyRune('t'))
	if m.mode == modeTools {
		t.Fatal("tools menu opened over a hidden editor")
	}
	if m.sub != first {
		t.Fatal("hidden editor replaced")
	}
	if !strings.Contains(m.status, "Fake") {
		t.Errorf("status = %q", m.status)
	}
}
