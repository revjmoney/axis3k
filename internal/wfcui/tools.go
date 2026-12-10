package wfcui

import (
	"fmt"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"
)

// ToolItem is one entry of the Sysop Tools menu.
type ToolItem struct {
	Key     rune
	Label   string
	Section string
	// Open builds the editor or utility screen; it runs inside the console.
	Open func() (tea.Model, error)
}

// beginTools is T: open the Sysop Tools menu.
func (m Model) beginTools() (tea.Model, tea.Cmd) {
	if m.readOnly() {
		m.setStatus("Read-only console: tools are disabled", true)
		return m, nil
	}
	if m.sub != nil {
		// One editor or utility at a time: opening another would drop the
		// hidden one's unsaved work or orphan its child process.
		m.setStatus("Close the open "+m.sub.name+" first (F12 goes back to it)", true)
		return m, nil
	}
	if m.opts.Tools == nil || len(m.opts.Tools()) == 0 {
		m.setStatus("Sysop tools are not available here (start wfc with --board)", true)
		return m, nil
	}
	m.mode = modeTools
	if m.toolSel >= len(m.opts.Tools()) {
		m.toolSel = 0
	}
	return m, nil
}

// handleKeyTools handles keys while the tools menu is up.
func (m Model) handleKeyTools(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	items := m.opts.Tools()
	switch msg.Type {
	case tea.KeyEsc, tea.KeyBackspace:
		m.mode = modeList
		return m, nil
	case tea.KeyUp:
		if m.toolSel > 0 {
			m.toolSel--
		}
		return m, nil
	case tea.KeyDown:
		if m.toolSel < len(items)-1 {
			m.toolSel++
		}
		return m, nil
	case tea.KeyHome:
		m.toolSel = 0
		return m, nil
	case tea.KeyEnd:
		m.toolSel = len(items) - 1
		return m, nil
	case tea.KeyEnter:
		if m.toolSel >= 0 && m.toolSel < len(items) {
			return m.openTool(items[m.toolSel])
		}
		return m, nil
	case tea.KeyRunes:
		if len(msg.Runes) != 1 {
			return m, nil
		}
		r := unicode.ToUpper(msg.Runes[0])
		if r == 'Q' {
			m.mode = modeList
			return m, nil
		}
		for i, it := range items {
			if unicode.ToUpper(it.Key) == r {
				m.toolSel = i
				return m.openTool(it)
			}
		}
	}
	return m, nil
}

// openTool builds the item's screen and shows it. A failure stays on the menu.
func (m Model) openTool(it ToolItem) (tea.Model, tea.Cmd) {
	sm, err := it.Open()
	if err != nil {
		m.setStatus(it.Label+": "+errText(err), true)
		return m, nil
	}
	if sm == nil {
		return m, nil
	}
	return m.openSub(it.Label, sm)
}

// drawTools paints the tools menu box: items under their section headings.
func (m Model) drawTools(s *screen, g geometry) {
	items := m.opts.Tools()
	type row struct {
		head string
		item int
	}
	var rows []row
	section := ""
	for i, it := range items {
		if it.Section != section {
			section = it.Section
			rows = append(rows, row{head: section, item: -1})
		}
		rows = append(rows, row{item: i})
	}
	boxW := min(56, g.boxW)
	visible := min(len(rows), max(g.h-8, 3))
	boxH := visible + 4
	x := (g.w - boxW) / 2
	y := max((g.h-boxH)/2, 1)
	s.fill(x, y, boxW, boxH, ' ', cLightGray, cBlack)
	s.box(x, y, boxW, boxH, boxColors{dim: cLightCyan, bright: cLightCyan})
	s.tab(x+1, y+1, boxW-2, "Sysop Tools", cCyan, cWhite, cCyan)
	// Keep the selected item in view.
	selRow := 0
	for i, r := range rows {
		if r.item == m.toolSel {
			selRow = i
		}
	}
	first := 0
	if selRow >= visible {
		first = selRow - visible + 1
	}
	for i := 0; i < visible && first+i < len(rows); i++ {
		r := rows[first+i]
		if r.item < 0 {
			s.text(x+2, y+3+i, r.head, cLightCyan, cBlack, x+boxW-2)
			continue
		}
		it := items[r.item]
		fg, bg := cLightGray, cBlack
		if r.item == m.toolSel {
			fg, bg = cBlack, cLightGray
		}
		s.textPad(x+4, y+3+i, boxW-6, fmt.Sprintf("%c  %s", unicode.ToUpper(it.Key), it.Label), fg, bg)
	}
}
