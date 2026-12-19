package flagedit

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ViSiON-3/vision-3-bbs/internal/perm"
)

type step int

const (
	stepList    step = iota
	stepName         // typing a new flag's name
	stepDesc         // typing a description (new flag or edit)
	stepConfirm      // Y/N to delete
)

// Model is the Named Flags editor screen.
type Model struct {
	root   string
	flags  []perm.Flag
	sel    int
	step   step
	input  []rune
	name   string // flag being added or edited
	adding bool
	msg    string
	msgErr bool
	width  int
	height int
}

// New opens the editor on the board folder root.
func New(root string) (tea.Model, error) {
	flags, err := ReadFlags(root)
	if err != nil {
		return nil, err
	}
	return Model{root: root, flags: flags, width: 80, height: 24}, nil
}

// Init implements tea.Model; the flag editor needs no startup command.
func (m Model) Init() tea.Cmd { return nil }

func (m *Model) reload() {
	if flags, err := ReadFlags(m.root); err == nil {
		m.flags = flags
	}
	if m.sel >= len(m.flags) {
		m.sel = len(m.flags) - 1
	}
	if m.sel < 0 {
		m.sel = 0
	}
}

func (m *Model) say(text string, isErr bool) { m.msg, m.msgErr = text, isErr }

// Update implements tea.Model, handling keys and window resizes.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch v := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = v.Width, v.Height
	case tea.KeyMsg:
		if v.Type == tea.KeyCtrlC {
			return m, tea.Quit
		}
		switch m.step {
		case stepList:
			return m.listKey(v)
		case stepName, stepDesc:
			return m.inputKey(v)
		case stepConfirm:
			return m.confirmKey(v)
		}
	}
	return m, nil
}

func (m Model) listKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch k.Type {
	case tea.KeyEsc:
		return m, tea.Quit
	case tea.KeyUp:
		if m.sel > 0 {
			m.sel--
		}
	case tea.KeyDown:
		if m.sel < len(m.flags)-1 {
			m.sel++
		}
	case tea.KeyRunes:
		switch strings.ToUpper(string(k.Runes)) {
		case "Q":
			return m, tea.Quit
		case "A":
			m.step, m.adding, m.input, m.msg = stepName, true, nil, ""
		case "E":
			if len(m.flags) > 0 {
				f := m.flags[m.sel]
				m.step, m.adding, m.name, m.input, m.msg = stepDesc, false, f.Name, []rune(f.Description), ""
			}
		case "D":
			if len(m.flags) > 0 {
				name := m.flags[m.sel].Name
				uses, err := FlagUses(m.root, name)
				switch {
				case err != nil:
					m.say(err.Error(), true)
				case len(uses) > 0:
					m.say(fmt.Sprintf("Can't delete %s, in use: %s", name, strings.Join(uses, "; ")), true)
				default:
					m.step, m.name, m.msg = stepConfirm, name, ""
				}
			}
		}
	}
	return m, nil
}

func (m Model) inputKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch k.Type {
	case tea.KeyEsc:
		m.step, m.input = stepList, nil
		return m, nil
	case tea.KeyBackspace:
		if n := len(m.input); n > 0 {
			m.input = m.input[:n-1]
		}
		return m, nil
	case tea.KeyRunes, tea.KeySpace:
		if len(m.input) < 60 {
			m.input = append(m.input, k.Runes...)
		}
		return m, nil
	case tea.KeyEnter:
		text := strings.TrimSpace(string(m.input))
		m.input = nil
		if m.step == stepName {
			if err := perm.CheckFlagName(text); err != nil {
				m.say(err.Error(), true)
				m.step = stepList
				return m, nil
			}
			if index(m.flags, text) >= 0 {
				m.say(fmt.Sprintf("Flag %s already exists", text), true)
				m.step = stepList
				return m, nil
			}
			m.name, m.step = text, stepDesc
			return m, nil
		}
		var err error
		if m.adding {
			err = AddFlag(m.root, m.name, text)
		} else {
			err = SetDescription(m.root, m.name, text)
		}
		m.step = stepList
		if err != nil {
			m.say(err.Error(), true)
			return m, nil
		}
		m.reload()
		if m.adding {
			m.sel = index(m.flags, m.name)
			m.say("Added "+m.name+". Grant it in the User Editor, Named Flags.", false)
		} else {
			m.say("Saved "+m.name, false)
		}
	}
	return m, nil
}

func (m Model) confirmKey(k tea.KeyMsg) (tea.Model, tea.Cmd) {
	m.step = stepList
	if k.Type == tea.KeyRunes && strings.EqualFold(string(k.Runes), "y") {
		if err := DeleteFlag(m.root, m.name); err != nil {
			m.say(err.Error(), true)
			return m, nil
		}
		m.reload()
		m.say("Deleted "+m.name, false)
	}
	return m, nil
}

// View implements tea.Model and draws the named flag list.
func (m Model) View() string {
	var b strings.Builder
	b.WriteString("\x1b[1;36m Named Flags\x1b[0m   configs/roles.json\n\n")
	if len(m.flags) == 0 {
		b.WriteString("  No named flags yet. Press A to add one.\n")
	}
	rows := max(m.height-8, 3)
	first := 0
	if m.sel >= rows {
		first = m.sel - rows + 1
	}
	for i := first; i < len(m.flags) && i < first+rows; i++ {
		f := m.flags[i]
		line := fmt.Sprintf("  %-24s %s", f.Name, f.Description)
		if i == m.sel && m.step == stepList {
			line = "\x1b[7m" + line + "\x1b[0m"
		}
		b.WriteString(line + "\n")
	}
	b.WriteString("\n")
	switch m.step {
	case stepName:
		b.WriteString(" New flag name: " + string(m.input) + "_\n")
	case stepDesc:
		b.WriteString(" Description for " + m.name + ": " + string(m.input) + "_\n")
	case stepConfirm:
		b.WriteString(" Delete flag " + m.name + "? (y/N)\n")
	default:
		b.WriteString(" [A] add  [E] edit description  [D] delete  [Q] back\n")
	}
	if m.msg != "" {
		color := "32"
		if m.msgErr {
			color = "31"
		}
		b.WriteString(" \x1b[1;" + color + "m" + m.msg + "\x1b[0m\n")
	}
	return b.String()
}
