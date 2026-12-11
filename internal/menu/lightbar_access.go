package menu

import "strings"

// visibleLightbarOptions drops the lightbar options the caller can't use:
// an option whose hotkey only maps to commands whose ACS the caller fails
// (for example the adult area behind FLAG:xxx) is not drawn, so the menu
// doesn't advertise it. An option with no matching command, or whose
// command has no ACS, stays.
func (st *runLoopState) visibleLightbarOptions(options []LightbarOption) []LightbarOption {
	commands, err := LoadCommands(st.currentMenuName, st.e.Menus())
	if err != nil {
		return options
	}
	allowed := make(map[string]bool) // hotkey -> some command for it passes
	for _, cmd := range commands {
		ok := cmd.ACS == "" || checkACS(cmd.ACS, st.currentUser, st.s, st.terminal, st.sessionStartTime)
		for _, key := range strings.Fields(strings.ToUpper(cmd.Keys)) {
			allowed[key] = allowed[key] || ok
		}
	}
	kept := options[:0:0]
	for _, opt := range options {
		if ok, known := allowed[opt.HotKey]; known && !ok {
			continue
		}
		kept = append(kept, opt)
	}
	return kept
}
