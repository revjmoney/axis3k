package wfcui

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
)

// hosted is a sysop editor running inside the console. It is a Bubble Tea
// model like the console itself, so the console keeps reading snapshots and
// events (and ringing the bell) while the editor has the screen.
type hosted struct {
	id    int // tells this editor's quit apart from an earlier one's
	name  string
	model tea.Model
}

// subClosedMsg replaces an editor's tea.Quit: it closes the editor, not the
// console.
type subClosedMsg struct{ id int }

// openSub shows sm full screen. It gets the current size and its Init.
func (m Model) openSub(name string, sm tea.Model) (Model, tea.Cmd) {
	m.subSeq++
	id := m.subSeq
	init := sm.Init()
	sm, sized := sm.Update(tea.WindowSizeMsg{Width: m.width, Height: m.height})
	m.sub = &hosted{id: id, name: name, model: sm}
	m.subHidden = false
	return m, tea.Batch(wrapSubCmd(id, init), wrapSubCmd(id, sized))
}

// wrapSubCmd runs an editor's command and turns a quit into subClosedMsg.
// Batches are unwrapped so a quit inside one is caught too. A window title
// change is dropped: the console owns the title.
func wrapSubCmd(id int, cmd tea.Cmd) tea.Cmd {
	if cmd == nil {
		return nil
	}
	return func() tea.Msg {
		msg := cmd()
		switch v := msg.(type) {
		case tea.QuitMsg:
			return subClosedMsg{id: id}
		case tea.BatchMsg:
			out := make(tea.BatchMsg, 0, len(v))
			for _, c := range v {
				if w := wrapSubCmd(id, c); w != nil {
					out = append(out, w)
				}
			}
			return out
		}
		if fmt.Sprintf("%T", msg) == "tea.setWindowTitleMsg" {
			return nil
		}
		return msg
	}
}

// subShown reports whether an editor has the screen.
func (m Model) subShown() bool { return m.sub != nil && !m.subHidden }

// ownMsg reports whether msg belongs to the console itself (its link to the
// board and its own commands); those never go to an editor.
func ownMsg(msg tea.Msg) bool {
	switch msg.(type) {
	case tickMsg, snapshotMsg, subscribedMsg, eventMsg, connLostMsg,
		dialResultMsg, kickResultMsg, snoopOpenedMsg, snoopResult,
		localOpenedMsg, localDoneMsg:
		return true
	}
	return false
}

// routeSub sends msg to the open editor when it is the editor's to handle.
// handled=false lets the console's own Update take it.
func (m Model) routeSub(msg tea.Msg) (Model, tea.Cmd, bool) {
	switch v := msg.(type) {
	case subClosedMsg:
		if v.id == m.sub.id {
			m.sub = nil
			m.subHidden = false
		}
		return m, nil, true
	case tea.WindowSizeMsg:
		m.width, m.height = v.Width, v.Height
		return m.toSub(msg)
	case tea.KeyMsg:
		if v.Type == tea.KeyF12 {
			m.subHidden = !m.subHidden
			return m, nil, true
		}
		if m.subHidden {
			return m, nil, false
		}
		return m.toSub(msg)
	}
	if ownMsg(msg) {
		return m, nil, false
	}
	return m.toSub(msg)
}

func (m Model) toSub(msg tea.Msg) (Model, tea.Cmd, bool) {
	sm, cmd := m.sub.model.Update(msg)
	h := *m.sub
	h.model = sm
	m.sub = &h
	return m, wrapSubCmd(h.id, cmd), true
}
