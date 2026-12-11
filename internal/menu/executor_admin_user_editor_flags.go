package menu

import (
	"fmt"
	"strings"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/editor"
	"github.com/ViSiON-3/vision-3-bbs/internal/perm"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// stageNamedFlags opens a checklist of the flags configs/roles.json
// declares for the selected user: Up/Down move, Space ticks or unticks,
// Enter stages the ticked flags, Esc leaves them as they were, and T goes
// to the typed list (stageNamedFlagsTyped) for setting expiries. A flag the
// user keeps keeps its expiry. With no flags declared it goes straight to
// the typed list, which says so.
func (st *userEditorState) stageNamedFlags() {
	sel := st.users[st.selectedIndex]
	loc := boardLocation()
	roles := perm.Current()
	now := time.Now()

	// Start from what is staged, when a change is waiting to be saved.
	base := sel
	if staged, ok := st.pendingChanges["namedflags"].(string); ok {
		if flags, err := perm.ParseFlagList(staged, roles, loc, now, sel); err == nil {
			base = &user.User{NamedFlags: flags}
		}
	}
	choices := perm.FlagChoices(roles, base, loc, now)
	if len(choices) == 0 {
		st.stageNamedFlagsTyped()
		return
	}

	cursor := 0
	top := max(st.layout.listStartRow, 2)
	draw := func() {
		_ = st.writeAt(top, 1, "|08 "+strings.Repeat("=", 74))
		_ = st.writeAt(top+1, 1, "|15  Named Flags for "+sel.Handle)
		for i, c := range choices {
			box := "[ ]"
			if c.On {
				box = "[|10x|07]"
			}
			text := fmt.Sprintf("%s %-14s %s", box, truncateStr(c.Name, 14), truncateStr(c.Description, 50))
			if c.Note != "" {
				text += " |08(" + c.Note + ")"
			}
			if i == cursor {
				_ = st.writeAt(top+2+i, 1, "\x1b[0;1;37;44m > "+strings.ReplaceAll(strings.ReplaceAll(text, "|10x|07", "x"), "|08", "")+" \x1b[0m")
			} else {
				_ = st.writeAt(top+2+i, 1, "|07   "+text)
			}
		}
		_ = st.writeAt(top+2+len(choices), 1, "|08  [|15Up/Dn|08] move  [|15Space|08] tick  [|15Enter|08] save  [|15T|08] type with expiries  [|15Esc|08] cancel|07")
		_ = st.writeAt(top+3+len(choices), 1, "|08 "+strings.Repeat("=", 74)+"|07")
	}
	draw()

	for {
		key, err := st.ih.ReadKey()
		if err != nil {
			st.statusMessage = fmt.Sprintf("|01Error: %v|07", err)
			return
		}
		switch key {
		case editor.KeyArrowUp, int('k'):
			if cursor > 0 {
				cursor--
			}
		case editor.KeyArrowDown, int('j'):
			if cursor < len(choices)-1 {
				cursor++
			}
		case int(' '), int('x'), int('X'):
			choices[cursor].On = !choices[cursor].On
		case int('t'), int('T'):
			st.stageNamedFlagsTyped()
			return
		case editor.KeyEsc:
			return
		case int('\r'), int('\n'):
			var on []string
			for _, c := range choices {
				if c.On {
					on = append(on, c.Name)
				}
			}
			flags := perm.ApplyFlagChoices(roles, base, on, time.Now())
			if perm.SameFlags(flags, sel.NamedFlags) {
				delete(st.pendingChanges, "namedflags")
				st.statusMessage = "|08No change.|07"
			} else {
				st.pendingChanges["namedflags"] = perm.FormatFlagList(&user.User{NamedFlags: flags}, loc)
				st.statusMessage = "|10Field marked for update.|07"
			}
			return
		default:
			continue
		}
		draw()
	}
}
