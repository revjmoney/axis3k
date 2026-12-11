package flagedit

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/perm"
)

// FlagUses lists where a flag is in use: users who hold it, and every line
// of the board's config and menu files whose ACS names FLAG:<name> (any
// case). An empty list means it can be deleted safely.
func FlagUses(root, name string) ([]string, error) {
	norm := perm.NormalizeRoleName(name)
	var uses []string

	// Users who hold it.
	data, err := os.ReadFile(filepath.Join(root, "data", "users", "users.json"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err == nil {
		var users []struct {
			Handle     string            `json:"handle"`
			NamedFlags map[string]string `json:"namedFlags"`
		}
		if err := json.Unmarshal(data, &users); err != nil {
			return nil, fmt.Errorf("users.json: %w", err)
		}
		for _, u := range users {
			for f := range u.NamedFlags {
				if perm.NormalizeRoleName(f) == norm {
					uses = append(uses, "user "+u.Handle)
				}
			}
		}
	}

	// ACS strings: FLAG:name not followed by another name character.
	re := regexp.MustCompile(`(?i)flag:` + regexp.QuoteMeta(norm) + `(?:[^a-z0-9_-]|$)`)
	scan := func(path string) error {
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		for i, line := range strings.Split(string(b), "\n") {
			if re.MatchString(line) {
				uses = append(uses, fmt.Sprintf("%s line %d", filepath.ToSlash(rel), i+1))
			}
		}
		return nil
	}
	walk := func(dir string, want func(string) bool) error {
		err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !want(p) {
				return nil
			}
			return scan(p)
		})
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	isJSON := func(p string) bool {
		return strings.EqualFold(filepath.Ext(p), ".json") && filepath.Base(p) != "roles.json"
	}
	isMenu := func(p string) bool {
		switch strings.ToLower(filepath.Ext(p)) {
		case ".cfg", ".mnu", ".bar", ".json":
			return true
		}
		return false
	}
	if err := walk(filepath.Join(root, "configs"), isJSON); err != nil {
		return nil, err
	}
	for _, dir := range []string{"menus", "menus.d"} {
		if err := walk(filepath.Join(root, dir), isMenu); err != nil {
			return nil, err
		}
	}
	return uses, nil
}
