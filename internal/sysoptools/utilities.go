package sysoptools

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
)

// NamedUtility is a utility with its Sysop Tools menu key and label.
type NamedUtility struct {
	Key   rune
	Label string
	U     Utility
}

// Utilities are the import and upkeep tools the Sysop Tools menu offers.
// Each runs the board's own command-line program from the board folder.
func (b *Board) Utilities() []NamedUtility {
	return []NamedUtility{
		{'I', "File Import", b.fileImport()},
		{'R', "RadNet Exchange Now", b.radnetExchange()},
		{'A', "AXIS Users Import", axisUsersImport()},
		{'G', "AXIS Message Import", axisMsgsImport()},
		{'X', "Message Base Check", msgBaseCheck()},
		{'K', "SSH Keys", sshKeys()},
	}
}

func yes(v string) bool { return v == "yes" }

// fileAreaTags lists the file area tags in configs/file_areas.json.
func (b *Board) fileAreaTags() ([]string, error) {
	data, err := os.ReadFile(b.Path("configs", "file_areas.json"))
	if err != nil {
		return nil, err
	}
	var areas []struct {
		Tag string `json:"tag"`
	}
	if err := json.Unmarshal(data, &areas); err != nil {
		return nil, err
	}
	var tags []string
	for _, a := range areas {
		if a.Tag != "" {
			tags = append(tags, a.Tag)
		}
	}
	return tags, nil
}

func (b *Board) fileImport() Utility {
	return Utility{
		Title:       "File Import",
		Note:        "Adds every file in a folder to a file area (helper files import).",
		DryRunFirst: true,
		Fields: []Field{
			{Label: "File area", Key: "area", Choices: b.fileAreaTags},
			{Label: "Folder to import", Key: "dir"},
			{Label: "Use FILES.BBS", Key: "filesbbs", Bool: true, Default: "yes"},
			{Label: "Move (not copy)", Key: "move", Bool: true, Default: "no"},
			{Label: "Keep file dates", Key: "dates", Bool: true, Default: "yes"},
		},
		Args: func(v map[string]string, dry bool) (string, []string, error) {
			if strings.TrimSpace(v["dir"]) == "" {
				return "", nil, errors.New("give the folder to import")
			}
			if v["area"] == "" {
				return "", nil, errors.New("pick a file area")
			}
			args := []string{"files", "import", "--dir", v["dir"], "--area", v["area"]}
			if yes(v["filesbbs"]) {
				args = append(args, "--files-bbs")
			}
			if yes(v["move"]) {
				args = append(args, "--move")
			}
			if yes(v["dates"]) {
				args = append(args, "--preserve-dates")
			}
			if dry {
				args = append(args, "--dry-run")
			}
			return "helper", args, nil
		},
	}
}

// radnetExchange runs the radnet_exchange event's command with its own
// arguments; with no such event it asks for the folder and server.
func (b *Board) radnetExchange() Utility {
	u := Utility{
		Title: "RadNet Exchange Now",
		Note:  "Imports the RadNet inbox (and pulls from the server), then writes the outbox.",
	}
	if ev, ok := b.event("radnet_exchange"); ok {
		u.Note += " Uses the radnet_exchange event's settings."
		u.Args = func(map[string]string, bool) (string, []string, error) {
			args := make([]string, len(ev.Args))
			for i, a := range ev.Args {
				args[i] = b.expand(a)
			}
			return b.expand(ev.Command), args, nil
		}
		return u
	}
	u.Fields = []Field{
		{Label: "Exchange folder", Key: "dir", Default: "data/radnet"},
		{Label: "Server URL (optional)", Key: "server"},
	}
	u.Args = func(v map[string]string, _ bool) (string, []string, error) {
		args := []string{"radnet", "exchange", "--dir", v["dir"]}
		if s := strings.TrimSpace(v["server"]); s != "" {
			args = append(args, "--server", s)
		}
		return "helper", args, nil
	}
	return u
}

// event finds a scheduler event by id in configs/events.json.
func (b *Board) event(id string) (config.EventConfig, bool) {
	cfg, err := config.LoadEventsConfig(b.configs())
	if err != nil {
		return config.EventConfig{}, false
	}
	for _, ev := range cfg.Events {
		if ev.ID == id {
			return ev, true
		}
	}
	return config.EventConfig{}, false
}

// expand fills in {BBS_ROOT}. A value that named the board root is a path,
// so its slashes become the OS separator (events.json writes them as "/").
func (b *Board) expand(s string) string {
	if !strings.Contains(s, "{BBS_ROOT}") {
		return s
	}
	return filepath.FromSlash(strings.ReplaceAll(s, "{BBS_ROOT}", b.Root))
}

func axisUsersImport() Utility {
	return Utility{
		Title: "AXIS Users Import",
		Note:  "Merges an AXIS users.dat (a copy) into data/users/users.json. Back up users.json first.",
		Fields: []Field{
			{Label: "AXIS users.dat", Key: "dat"},
		},
		Args: func(v map[string]string, _ bool) (string, []string, error) {
			if strings.TrimSpace(v["dat"]) == "" {
				return "", nil, errors.New("give the users.dat path")
			}
			return "axisimport", []string{"-dat", v["dat"], "-data", "data/users"}, nil
		},
	}
}

func axisMsgsImport() Utility {
	return Utility{
		Title:       "AXIS Message Import",
		Note:        "Posts AXIS message bases (a copy) into AXiS/3K. Areas that already have posts are skipped unless forced (forcing posts them twice).",
		DryRunFirst: true,
		Fields: []Field{
			{Label: "AXIS msgs folder", Key: "dir"},
			{Label: "AXIS axis.ini", Key: "ini"},
			{Label: "Force (duplicates!)", Key: "force", Bool: true, Default: "no"},
		},
		Args: func(v map[string]string, dry bool) (string, []string, error) {
			if strings.TrimSpace(v["dir"]) == "" || strings.TrimSpace(v["ini"]) == "" {
				return "", nil, errors.New("give the msgs folder and axis.ini")
			}
			args := []string{"msgs", "-dir", v["dir"], "-ini", v["ini"], "-config", "configs", "-data", "data"}
			if yes(v["force"]) {
				args = append(args, "-force")
			}
			if dry {
				args = append(args, "-dry-run")
			}
			return "axisimport", args, nil
		},
	}
}

func msgBaseCheck() Utility {
	return Utility{
		Title:       "Message Base Check",
		Note:        "Checks every message base (v3mail fix --all); repairs only if you say so after the check.",
		DryRunFirst: true,
		Args: func(_ map[string]string, dry bool) (string, []string, error) {
			if dry {
				return "v3mail", []string{"fix", "--all"}, nil
			}
			return "v3mail", []string{"fix", "--all", "--repair"}, nil
		},
	}
}

func sshKeys() Utility {
	return Utility{
		Title: "SSH Keys",
		Note:  "Lists, adds or removes a user's SSH login keys (helper users listkeys/addkey/delkey).",
		Fields: []Field{
			{Label: "User handle", Key: "handle"},
			{Label: "Action", Key: "action", Default: "list", Choices: func() ([]string, error) { return []string{"list", "add", "delete"}, nil }},
			{Label: "Key file or number", Key: "key"},
		},
		Args: func(v map[string]string, _ bool) (string, []string, error) {
			h := strings.TrimSpace(v["handle"])
			if h == "" {
				return "", nil, errors.New("give the user's handle")
			}
			key := strings.TrimSpace(v["key"])
			switch v["action"] {
			case "add":
				if key == "" {
					return "", nil, errors.New("give the public key file to add")
				}
				return "helper", []string{"users", "addkey", h, key}, nil
			case "delete":
				if key == "" {
					return "", nil, errors.New("give the key number or fingerprint to remove")
				}
				return "helper", []string{"users", "delkey", h, key}, nil
			}
			return "helper", []string{"users", "listkeys", h}, nil
		},
	}
}
