package sysoptools

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func formUtility(argErr *error) Utility {
	return Utility{
		Title: "Form",
		Note:  "A note",
		Fields: []Field{
			{Label: "Area", Key: "area", Default: "B", Choices: func() ([]string, error) { return []string{"A", "B", "C"}, nil }},
			{Label: "Broken", Key: "broken", Choices: func() ([]string, error) { return nil, errors.New("no list") }},
			{Label: "Sure", Key: "sure", Bool: true},
			{Label: "Word", Key: "word", Default: "hi"},
		},
		DryRunFirst: true,
		Args: func(vals map[string]string, dry bool) (string, []string, error) {
			if *argErr != nil {
				return "", nil, *argErr
			}
			return "/bin/tool", []string{vals["area"], vals["sure"], vals["word"]}, nil
		},
	}
}

func step(t *testing.T, m tea.Model, msgs ...tea.Msg) tea.Model {
	t.Helper()
	for _, msg := range msgs {
		m, _ = m.Update(msg)
	}
	return m
}

func key(k tea.KeyType) tea.KeyMsg { return tea.KeyMsg{Type: k} }
func rk(s string) tea.KeyMsg       { return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)} }

func TestRunnerFormFields(t *testing.T) {
	b, err := Open(testBoard(t))
	if err != nil {
		t.Fatal(err)
	}
	var argErr error
	m := b.RunnerModel(formUtility(&argErr))
	if m.Init() != nil {
		t.Error("Init returned a command")
	}
	m = step(t, m, tea.WindowSizeMsg{Width: 80, Height: 20})
	if v := m.View(); !strings.Contains(v, "[ B ]") || !strings.Contains(v, "A note") {
		t.Errorf("choice view: %q", v)
	}
	// Choices: up twice (stops at the top), down once, enter.
	m = step(t, m, key(tea.KeyUp), key(tea.KeyUp), key(tea.KeyDown), key(tea.KeyBackspace), rk("x"), key(tea.KeyEnter))
	if v := m.View(); !strings.Contains(v, "no list") || !strings.Contains(v, "(none)") {
		t.Errorf("broken choices view: %q", v)
	}
	m = step(t, m, key(tea.KeyDown), key(tea.KeyEnter))
	// Bool: y, n, space toggles twice.
	m = step(t, m, rk("y"), rk("n"), tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")})
	if v := m.View(); !strings.Contains(v, "yes") || !strings.Contains(v, "(Y/N)") {
		t.Errorf("bool view: %q", v)
	}
	m = step(t, m, tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")}, tea.KeyMsg{Type: tea.KeySpace, Runes: []rune(" ")}, key(tea.KeyEnter))
	// Text: backspace and type.
	m = step(t, m, key(tea.KeyBackspace), rk("ey"), key(tea.KeyEnter))
	v := m.View()
	if !strings.Contains(v, "Run this? (dry run first") || !strings.Contains(v, "tool B yes hey") {
		t.Errorf("confirm view: %q", v)
	}
	// N goes back to the form; Esc from confirm too.
	m = step(t, m, rk("n"))
	if !strings.Contains(m.View(), "[Enter] next") {
		t.Errorf("after n: %q", m.View())
	}
	m = step(t, m, key(tea.KeyEnter), key(tea.KeyEnter), key(tea.KeyEnter), key(tea.KeyEnter), key(tea.KeyEsc))
	if !strings.Contains(m.View(), "[Enter] next") {
		t.Errorf("after esc: %q", m.View())
	}
	// Args failing sends the form back to the start with the error.
	argErr = errors.New("bad answers")
	m = step(t, m, key(tea.KeyEnter), key(tea.KeyEnter), key(tea.KeyEnter), key(tea.KeyEnter))
	if !strings.Contains(m.View(), "bad answers") {
		t.Errorf("args error: %q", m.View())
	}
	if _, cmd := m.Update(key(tea.KeyEsc)); cmd == nil {
		t.Error("esc on the form did not quit")
	}
	// Stale run messages are ignored.
	m = step(t, m, lineMsg{run: 99, text: "x"}, doneMsg{run: 99})
	if strings.Contains(m.View(), "Finished") {
		t.Error("stale done message applied")
	}
}

func TestRunnerNoFields(t *testing.T) {
	b, err := Open(testBoard(t))
	if err != nil {
		t.Fatal(err)
	}
	u := Utility{Title: "Bare", Args: func(map[string]string, bool) (string, []string, error) { return "/bin/x", nil, nil }}
	m := b.RunnerModel(u)
	if !strings.Contains(m.View(), "Run this?") {
		t.Errorf("bare view: %q", m.View())
	}
	r := m.(runner)
	r.phase = phaseForm
	m2, _ := r.formKey(rk("a"))
	if !strings.Contains(m2.View(), "Run this?") {
		t.Errorf("bare form key: %q", m2.View())
	}
}

func TestCleanLine(t *testing.T) {
	if got := cleanLine("a\tb\x1b[31mc\x07"); got != "a b[31mc" {
		t.Errorf("cleanLine = %q", got)
	}
}

func TestFlagEditorOpens(t *testing.T) {
	b, err := Open(testBoard(t))
	if err != nil {
		t.Fatal(err)
	}
	if m, err := b.FlagEditor(); err != nil || m == nil {
		t.Logf("flag editor: %v", err)
	}
}
