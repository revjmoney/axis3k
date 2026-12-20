package menu

import (
	"os"
	"path/filepath"
	"strings"
)

// The menu fields ViSiON/2 had and AXiS/3K kept only as reserved keys:
// HELPMENU and FORCEHELPLEVEL (the menu's help screen, and the level at or
// below which it replaces the menu), MES_CONF and FILE_CONF (force a
// conference on entry), plus HIDE (no menu screen) and NOPAUSE (no More
// prompts while the menu is showing).

// helpFileName turns a HELPMENU value into a file name in the ansi folder,
// or "" when it is empty or not a plain file name.
func helpFileName(h string) string {
	h = strings.TrimSpace(h)
	if h == "" || h != filepath.Base(h) || strings.ContainsAny(h, `/\`) || strings.HasPrefix(h, ".") {
		return ""
	}
	if filepath.Ext(h) == "" {
		h += ".ANS"
	}
	return h
}

// applyMenuEntryFields applies NOPAUSE and the forced conferences when a
// menu is entered.
func (st *runLoopState) applyMenuEntryFields(menuRec *MenuRecord) {
	setSessionNoPause(st.s, menuRec.NoPause)
	u := st.currentUser
	if u == nil || st.e.ConferenceMgr == nil || st.userManager == nil {
		return
	}
	for _, id := range []int{menuRec.MesConf, menuRec.FileConf} {
		if id <= 0 {
			continue
		}
		conf, ok := st.e.ConferenceMgr.GetByID(id)
		if !ok {
			for _, c := range st.e.ConferenceMgr.ListConferences() {
				if c.Position == id {
					conf, ok = c, true
					break
				}
			}
		}
		if !ok || (u.CurrentMsgConferenceID == conf.ID && u.CurrentFileConferenceID == conf.ID) {
			continue
		}
		if !checkACS(conf.ACS, u, st.s, st.terminal, st.sessionStartTime) {
			continue
		}
		st.e.commitConferenceJoin(st.s, st.terminal, st.userManager, u, conf.ID, st.sessionStartTime)
	}
}

// showMenuHelp shows the menu's help screen, reporting false when the menu
// has none or the file is missing.
func (st *runLoopState) showMenuHelp(menuRec *MenuRecord) bool {
	name := helpFileName(menuRec.HelpMenu)
	if name == "" {
		return false
	}
	if _, err := os.Stat(st.e.menuFile("ansi", name)); err != nil {
		return false
	}
	_ = st.e.displayFileIfPresent(st.terminal, name, st.outputMode, st.termWidth, st.termHeight)
	return true
}

// menuBindsKey reports whether the menu has a command for key.
func menuBindsKey(commands []CommandRecord, key string) bool {
	for _, c := range commands {
		for _, k := range strings.Fields(strings.ToUpper(c.Keys)) {
			if k == key {
				return true
			}
		}
	}
	return false
}

// forcedHelp reports whether the caller is at or below FORCEHELPLEVEL.
func forcedHelp(menuRec *MenuRecord, st *runLoopState) bool {
	return menuRec.ForceHelpLevel > 0 && st.currentUser != nil && st.currentUser.AccessLevel <= menuRec.ForceHelpLevel
}
