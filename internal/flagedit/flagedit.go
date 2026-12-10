// Package flagedit is the WFC's Named Flags editor: it declares, describes
// and deletes the named flags in configs/roles.json (the FLAG:name terms in
// ACS strings). Roles and groups in the same file are left as they are.
//
// There is no rename: an ACS string naming a flag that roles.json no longer
// declares fails for every caller, so renaming would lock everyone out of the
// areas and doors gated by the old name. Delete is refused while the flag is
// in use, and the refusal says where.
package flagedit

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/atomicfile"
	"github.com/ViSiON-3/vision-3-bbs/internal/perm"
)

func rolesPath(root string) string { return filepath.Join(root, "configs", "roles.json") }

// readFile returns roles.json's top-level keys, raw, and its flags.
func readFile(root string) (map[string]json.RawMessage, []perm.Flag, error) {
	data, err := os.ReadFile(rolesPath(root))
	if errors.Is(err, os.ErrNotExist) {
		return map[string]json.RawMessage{"roles": json.RawMessage("[]")}, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	top := map[string]json.RawMessage{}
	if err := json.Unmarshal(data, &top); err != nil {
		return nil, nil, fmt.Errorf("roles.json: %w", err)
	}
	var flags []perm.Flag
	if raw, ok := top["flags"]; ok {
		if err := json.Unmarshal(raw, &flags); err != nil {
			return nil, nil, fmt.Errorf("roles.json flags: %w", err)
		}
	}
	return top, flags, nil
}

// writeFlags replaces the flags in roles.json, keeping every other key, and
// checks the result still parses before it is written.
func writeFlags(root string, top map[string]json.RawMessage, flags []perm.Flag) error {
	if len(flags) == 0 {
		delete(top, "flags")
	} else {
		raw, err := json.Marshal(flags)
		if err != nil {
			return err
		}
		top["flags"] = raw
	}
	data, err := json.MarshalIndent(top, "", "    ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if _, _, err := perm.Parse(data); err != nil {
		return fmt.Errorf("roles.json would not load: %w", err)
	}
	mode := os.FileMode(0o640)
	if st, err := os.Stat(rolesPath(root)); err == nil {
		mode = st.Mode().Perm()
	}
	return atomicfile.WriteFile(rolesPath(root), data, mode)
}

// ReadFlags returns the declared named flags in file order.
func ReadFlags(root string) ([]perm.Flag, error) {
	_, flags, err := readFile(root)
	return flags, err
}

func index(flags []perm.Flag, name string) int {
	for i, f := range flags {
		if perm.NormalizeRoleName(f.Name) == perm.NormalizeRoleName(name) {
			return i
		}
	}
	return -1
}

// AddFlag declares a new named flag.
func AddFlag(root, name, description string) error {
	name = strings.TrimSpace(name)
	if err := perm.CheckFlagName(name); err != nil {
		return err
	}
	top, flags, err := readFile(root)
	if err != nil {
		return err
	}
	if index(flags, name) >= 0 {
		return fmt.Errorf("flag %q already exists", name)
	}
	flags = append(flags, perm.Flag{Name: name, Description: strings.TrimSpace(description)})
	return writeFlags(root, top, flags)
}

// SetDescription changes a flag's description.
func SetDescription(root, name, description string) error {
	top, flags, err := readFile(root)
	if err != nil {
		return err
	}
	i := index(flags, name)
	if i < 0 {
		return fmt.Errorf("no flag %q", name)
	}
	flags[i].Description = strings.TrimSpace(description)
	return writeFlags(root, top, flags)
}

// DeleteFlag removes a flag nobody holds and no ACS string names.
func DeleteFlag(root, name string) error {
	uses, err := FlagUses(root, name)
	if err != nil {
		return err
	}
	if len(uses) > 0 {
		return fmt.Errorf("flag %q is in use: %s", name, strings.Join(uses, "; "))
	}
	top, flags, err := readFile(root)
	if err != nil {
		return err
	}
	i := index(flags, name)
	if i < 0 {
		return fmt.Errorf("no flag %q", name)
	}
	flags = append(flags[:i], flags[i+1:]...)
	return writeFlags(root, top, flags)
}
