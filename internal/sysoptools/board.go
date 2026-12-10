// Package sysoptools opens the board's sysop editors and utilities for the
// WFC console. The editors are the same Bubble Tea models the separate
// config, ue, strings and menuedit programs run; this package does the
// setup those programs' main functions do, for a board folder given by path.
package sysoptools

import (
	"fmt"
	"os"
	"path/filepath"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/configeditor"
	"github.com/ViSiON-3/vision-3-bbs/internal/flagedit"
	"github.com/ViSiON-3/vision-3-bbs/internal/menueditor"
	"github.com/ViSiON-3/vision-3-bbs/internal/menuset"
	"github.com/ViSiON-3/vision-3-bbs/internal/stringeditor"
	"github.com/ViSiON-3/vision-3-bbs/internal/usereditor"
	configtemplates "github.com/ViSiON-3/vision-3-bbs/templates/configs"
)

// Board is a board folder (the one holding configs/, data/, menus/).
type Board struct {
	Root string
}

// Open checks that root holds a readable configs/config.json and returns
// the board. root is made absolute.
func Open(root string) (*Board, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(filepath.Join(abs, "configs", "config.json"))
	if err != nil {
		return nil, fmt.Errorf("board folder %s: %w", abs, err)
	}
	_ = f.Close()
	return &Board{Root: abs}, nil
}

// Path joins parts onto the board folder.
func (b *Board) Path(parts ...string) string {
	return filepath.Join(append([]string{b.Root}, parts...)...)
}

func (b *Board) configs() string { return b.Path("configs") }

// ConfigEditor is the Board Settings editor (./config).
func (b *Board) ConfigEditor() (tea.Model, error) {
	m, err := configeditor.New(b.configs())
	if err != nil {
		return nil, err
	}
	return m, nil
}

// UserEditor is the user editor (./ue).
func (b *Board) UserEditor() (tea.Model, error) {
	m, err := usereditor.NewWithConfig(b.Path("data", "users", "users.json"), b.configs())
	if err != nil {
		return nil, err
	}
	return m, nil
}

// StringEditor is the string editor (./strings), with the shipped strings
// as its defaults and the board's colour slots in the preview.
func (b *Board) StringEditor() (tea.Model, error) {
	path := b.Path("configs", "strings.json")
	defaults, err := configtemplates.StringDefaults()
	if err != nil {
		defaults = nil
	}
	ansi.SetColorSlotDefaults(config.BoardColorSlotCodes(b.Root, b.configs(), path, ""))
	m, err := stringeditor.New(path, defaults)
	if err != nil {
		return nil, err
	}
	return m, nil
}

// MenuEditor is the menu editor (./menuedit) on the theme the board runs,
// read and saved through its menus.d overlay.
func (b *Board) MenuEditor() (tea.Model, error) {
	dir, _, err := config.SelectedMenuSet(b.Root, b.configs())
	if err != nil {
		return nil, err
	}
	for _, sub := range []string{"mnu", "cfg"} {
		if st, err := os.Stat(filepath.Join(dir, sub)); err != nil || !st.IsDir() {
			return nil, fmt.Errorf("menu set %s has no %s folder", dir, sub)
		}
	}
	ansi.SetColorSlotDefaults(config.BoardColorSlotCodes(b.Root, b.configs(), "", dir))
	m, err := menueditor.New(menuset.FromPath(dir))
	if err != nil {
		return nil, err
	}
	return m, nil
}

// FlagEditor is the Named Flags editor for configs/roles.json.
func (b *Board) FlagEditor() (tea.Model, error) { return flagedit.New(b.Root) }
