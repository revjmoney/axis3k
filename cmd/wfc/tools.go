package main

import (
	"fmt"
	"io"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ViSiON-3/vision-3-bbs/internal/sysoptools"
	"github.com/ViSiON-3/vision-3-bbs/internal/wfcui"
)

// boardTools opens the board folder named by --board and returns the Sysop
// Tools menu and the password check for it. With no --board, or one that
// cannot be opened (a warning goes to warn), both are nil and the console
// runs without tools.
func boardTools(dir string, warn io.Writer) (func() []wfcui.ToolItem, wfcui.PasswordChecker) {
	if dir == "" {
		return nil, nil
	}
	b, err := sysoptools.Open(dir)
	if err != nil {
		_, _ = fmt.Fprintf(warn, "wfc: --board: %v (Sysop Tools are off)\n", err)
		return nil, nil
	}
	return func() []wfcui.ToolItem { return toolItems(b) }, b
}

// toolItems is the Sysop Tools menu: the editors, then the utilities.
func toolItems(b *sysoptools.Board) []wfcui.ToolItem {
	items := []wfcui.ToolItem{
		{Key: 'B', Label: "Board configuration", Section: "Editors", Open: b.ConfigEditor},
		{Key: 'U', Label: "Users", Section: "Editors", Open: b.UserEditor},
		{Key: 'S', Label: "Strings", Section: "Editors", Open: b.StringEditor},
		{Key: 'M', Label: "Menus", Section: "Editors", Open: b.MenuEditor},
		{Key: 'F', Label: "Named Flags", Section: "Editors", Open: b.FlagEditor},
	}
	for _, nu := range b.Utilities() {
		u := nu.U
		items = append(items, wfcui.ToolItem{
			Key: nu.Key, Label: nu.Label, Section: "Utilities",
			Open: func() (tea.Model, error) { return b.RunnerModel(u), nil },
		})
	}
	return items
}
