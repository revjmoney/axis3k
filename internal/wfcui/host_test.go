package wfcui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ViSiON-3/vision-3-bbs/internal/admin"
)

// fakeSubTick is the fake editor's own timer message.
type fakeSubTick struct{}

// fakeSub is a stand-in editor: it records every message it gets, quits on
// "q", and quits through a batch on "b".
type fakeSub struct{ got *[]tea.Msg }

func (f fakeSub) Init() tea.Cmd {
	return func() tea.Msg { return fakeSubTick{} }
}

func (f fakeSub) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	*f.got = append(*f.got, msg)
	if k, ok := msg.(tea.KeyMsg); ok {
		switch k.String() {
		case "q":
			return f, tea.Quit
		case "b":
			return f, tea.Batch(func() tea.Msg { return fakeSubTick{} }, tea.Quit)
		}
	}
	return f, nil
}

func (f fakeSub) View() string { return "FAKE EDITOR" }

func (f fakeSub) count(match func(tea.Msg) bool) int {
	n := 0
	for _, m := range *f.got {
		if match(m) {
			n++
		}
	}
	return n
}

func openFake(t *testing.T, m Model) (Model, fakeSub, tea.Cmd) {
	t.Helper()
	got := []tea.Msg{}
	fs := fakeSub{got: &got}
	m, cmd := m.openSub("Fake", fs)
	if m.sub == nil {
		t.Fatal("openSub: no sub-model open")
	}
	return m, fs, cmd
}

// feedCmd runs cmd and feeds what it produces back into the model, one level.
func feedCmd(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	for _, msg := range collect(cmd) {
		m, _ = update(t, m, msg)
	}
	return m
}

func isKey(s string) func(tea.Msg) bool {
	return func(msg tea.Msg) bool {
		k, ok := msg.(tea.KeyMsg)
		return ok && k.String() == s
	}
}

func TestSubGetsKeysAndSize(t *testing.T) {
	m, _ := newTestModel(newFakeClient(), Options{})
	m = withNodes(m)
	m, fs, _ := openFake(t, m)
	if n := fs.count(func(msg tea.Msg) bool { _, ok := msg.(tea.WindowSizeMsg); return ok }); n != 1 {
		t.Fatalf("size messages on open = %d, want 1", n)
	}
	before := m.selected
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyDown})
	m, _ = update(t, m, tea.WindowSizeMsg{Width: 120, Height: 40})
	if m.selected != before {
		t.Errorf("WFC selection moved while an editor was open")
	}
	if fs.count(isKey("down")) != 1 {
		t.Errorf("editor did not get the Down key")
	}
	if n := fs.count(func(msg tea.Msg) bool { w, ok := msg.(tea.WindowSizeMsg); return ok && w.Width == 120 }); n != 1 {
		t.Errorf("editor did not get the resize")
	}
	if m.width != 120 || m.height != 40 {
		t.Errorf("WFC size = %dx%d, want 120x40", m.width, m.height)
	}
	if !strings.Contains(m.View(), "FAKE EDITOR") {
		t.Errorf("View does not show the editor")
	}
}

func TestSubQuitReturnsToWFC(t *testing.T) {
	m, _ := newTestModel(newFakeClient(), Options{})
	m, _, _ = openFake(t, m)
	m, cmd := update(t, m, keyRune('q'))
	for _, msg := range collect(cmd) {
		if _, ok := msg.(tea.QuitMsg); ok {
			t.Fatal("editor quit reached the WFC as tea.QuitMsg")
		}
		m, _ = update(t, m, msg)
	}
	if m.sub != nil {
		t.Fatal("editor still open after it quit")
	}
	if strings.Contains(m.View(), "FAKE EDITOR") {
		t.Error("View still shows the editor")
	}
}

func TestBatchQuitUnwrapped(t *testing.T) {
	m, _ := newTestModel(newFakeClient(), Options{})
	m, _, _ = openFake(t, m)
	m, cmd := update(t, m, keyRune('b'))
	m = feedCmd(t, m, cmd)
	if m.sub != nil {
		t.Fatal("editor still open after a batched quit")
	}
}

func TestCtrlCGoesToSub(t *testing.T) {
	m, _ := newTestModel(newFakeClient(), Options{})
	m, fs, _ := openFake(t, m)
	_, cmd := update(t, m, tea.KeyMsg{Type: tea.KeyCtrlC})
	for _, msg := range collect(cmd) {
		if _, ok := msg.(tea.QuitMsg); ok {
			t.Fatal("Ctrl+C quit the WFC while an editor was shown")
		}
	}
	if fs.count(isKey("ctrl+c")) != 1 {
		t.Error("editor did not get Ctrl+C")
	}
}

func TestWFCKeepsProcessingWhileSubOpen(t *testing.T) {
	m, _ := newTestModel(newFakeClient(), Options{})
	m, _, _ = openFake(t, m)
	snap := &admin.SystemSnapshot{Time: time.Now(), Nodes: []admin.NodeState{{NodeID: 3, Handle: "zed", Status: admin.StatusInMenu}}}
	m, _ = update(t, m, snapshotMsg{connID: m.connID, snap: snap})
	if m.snapshot != snap {
		t.Error("snapshot not applied while an editor was open")
	}
	ch := make(chan admin.Event)
	m, _ = update(t, m, eventMsg{connID: m.connID, ch: ch, ev: admin.Event{Type: admin.EventCallerLoggedIn, Handle: "zed", Message: "hi"}, ok: true})
	if lastEvent(m) != "hi" {
		t.Error("event not logged while an editor was open")
	}
}

func TestF12TogglesSub(t *testing.T) {
	m, _ := newTestModel(newFakeClient(), Options{})
	m, fs, _ := openFake(t, m)
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyF12})
	if m.sub == nil || !m.subHidden {
		t.Fatal("F12 did not hide the editor")
	}
	if strings.Contains(m.View(), "FAKE EDITOR") {
		t.Error("hidden editor still drawn")
	}
	// The hidden editor keeps getting its own timer messages.
	m, _ = update(t, m, fakeSubTick{})
	if fs.count(func(msg tea.Msg) bool { _, ok := msg.(fakeSubTick); return ok }) != 1 {
		t.Error("hidden editor did not get its tick")
	}
	// Keys go to the WFC while it is hidden; Q does not quit with an editor open.
	_, cmd := update(t, m, keyRune('q'))
	for _, msg := range collect(cmd) {
		if _, ok := msg.(tea.QuitMsg); ok {
			t.Fatal("Q quit the WFC with an editor still open")
		}
	}
	if fs.count(isKey("q")) != 0 {
		t.Error("hidden editor got a key")
	}
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyF12})
	if m.subHidden {
		t.Fatal("second F12 did not show the editor again")
	}
	if !strings.Contains(m.View(), "FAKE EDITOR") {
		t.Error("editor not drawn after F12")
	}
}

func TestStaleSubCloseIgnored(t *testing.T) {
	m, _ := newTestModel(newFakeClient(), Options{})
	m, _, _ = openFake(t, m)
	old := m.sub.id
	m, _, _ = openFake(t, m)
	m, _ = update(t, m, subClosedMsg{id: old})
	if m.sub == nil {
		t.Fatal("a close from an earlier editor closed the current one")
	}
}
