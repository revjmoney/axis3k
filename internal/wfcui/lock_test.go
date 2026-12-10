package wfcui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

type fakePassword struct {
	pw  string
	set bool
}

func (f fakePassword) PasswordSet() (bool, error)            { return f.set, nil }
func (f fakePassword) CheckPassword(pw string) (bool, error) { return pw == f.pw, nil }

func typeText(t *testing.T, m Model, s string) Model {
	t.Helper()
	for _, r := range s {
		m, _ = update(t, m, keyRune(r))
	}
	return m
}

func pwModel(t *testing.T, set bool) (Model, *clock) {
	var opened string
	return newTestModel(newFakeClient(), Options{Tools: fakeTools(&opened), Password: fakePassword{pw: "test-pw", set: set}})
}

func TestGateNoPassword(t *testing.T) {
	m, _ := pwModel(t, false)
	m, _ = update(t, m, keyRune('t'))
	if m.mode != modeTools {
		t.Fatalf("no password set: mode = %v, want modeTools", m.mode)
	}
}

func TestGateUnlockAndIdle(t *testing.T) {
	m, ck := pwModel(t, true)
	m, _ = update(t, m, keyRune('t'))
	if m.mode != modePassword {
		t.Fatalf("mode = %v, want modePassword", m.mode)
	}
	if strings.Contains(m.View(), "test-pw") {
		t.Fatal("password prompt shows typed text")
	}
	m = typeText(t, m, "test-pw")
	if strings.Contains(m.View(), "test-pw") {
		t.Fatal("password prompt shows typed text")
	}
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.mode != modeTools {
		t.Fatalf("right password: mode = %v, want modeTools", m.mode)
	}
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	ck.t = ck.t.Add(14 * time.Minute)
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyDown}) // a key pushes the idle lock back
	ck.t = ck.t.Add(14 * time.Minute)
	m, _ = update(t, m, keyRune('t'))
	if m.mode != modeTools {
		t.Fatalf("within 15 idle minutes: mode = %v, want modeTools", m.mode)
	}
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	ck.t = ck.t.Add(16 * time.Minute)
	m, _ = update(t, m, keyRune('t'))
	if m.mode != modePassword {
		t.Fatalf("after 16 idle minutes: mode = %v, want modePassword", m.mode)
	}
}

func TestGateThreeStrikes(t *testing.T) {
	m, ck := pwModel(t, true)
	for i := 0; i < 3; i++ {
		m, _ = update(t, m, keyRune('t'))
		if m.mode != modePassword {
			t.Fatalf("try %d: mode = %v, want modePassword", i+1, m.mode)
		}
		m = typeText(t, m, "nope")
		m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	}
	if m.mode == modeTools {
		t.Fatal("wrong passwords opened the tools")
	}
	m, _ = update(t, m, keyRune('t'))
	if m.mode == modePassword || m.mode == modeTools {
		t.Fatalf("locked: mode = %v, want neither prompt nor tools", m.mode)
	}
	if !strings.Contains(m.status, "Locked") {
		t.Errorf("status = %q, want a Locked message", m.status)
	}
	ck.t = ck.t.Add(61 * time.Second)
	m, _ = update(t, m, keyRune('t'))
	m = typeText(t, m, "test-pw")
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.mode != modeTools {
		t.Fatalf("after the lock: mode = %v, want modeTools", m.mode)
	}
}

func TestPasswordEscCancels(t *testing.T) {
	m, _ := pwModel(t, true)
	m, _ = update(t, m, keyRune('t'))
	m = typeText(t, m, "abc")
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.mode != modeList || len(m.pwInput) != 0 {
		t.Fatalf("Esc: mode = %v, input %d runes", m.mode, len(m.pwInput))
	}
}
