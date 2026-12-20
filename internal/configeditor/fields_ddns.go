package configeditor

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/uitext"
)

// Field definitions for the Dynamic DNS (No-IP) inner menu, which edits
// ddns.json: the board's built-in No-IP updater. The file holds the No-IP
// password, so it is always written owner-only.

// ddnsMenuItems returns the Dynamic DNS inner menu.
func ddnsMenuItems() []sysConfigMenuItem {
	return []sysConfigMenuItem{
		{Label: "No-IP Updater", Build: func(m *Model) []fieldDef { return ddnsFields(&m.configs.DDNS) }},
	}
}

// ddnsNote explains why the settings will not update anything yet, or "".
func ddnsNote(cfg *config.DDNSConfig) string {
	if !cfg.Enabled {
		return "Updater is off"
	}
	if p := cfg.Problems(); len(p) > 0 {
		return p[0]
	}
	return ""
}

// ddnsFields returns fields for the No-IP Updater sub-screen.
func ddnsFields(cfg *config.DDNSConfig) []fieldDef {
	return []fieldDef{
		{
			Label: "Enabled", Help: "Keep the hostnames below pointed at this board's public IP", Type: ftYesNo, Col: 3, Row: 1, Width: 1,
			Get: func() string { return uitext.BoolToYN(cfg.Enabled) },
			Set: func(val string) error { cfg.Enabled = uitext.YNToBool(val); return nil },
		},
		{
			Label: "Hostnames", Help: "No-IP hostnames, comma-separated (e.g. myboard.hopto.org)", Type: ftString, Col: 3, Row: 2, Width: 45, MaxLen: 255,
			Get: func() string { return cfg.HostnameList() },
			Set: func(val string) error {
				hosts := config.ParseDDNSHostnames(val)
				for _, h := range hosts {
					if !config.ValidDDNSHostname(h) {
						return fmt.Errorf("%q is not a valid hostname", h)
					}
				}
				cfg.Hostnames = hosts
				return nil
			},
		},
		{
			Label: "Username", Help: "No-IP DDNS Key username, or the account e-mail", Type: ftString, Col: 3, Row: 3, Width: 45, MaxLen: 120,
			Get: func() string { return cfg.Username },
			Set: func(val string) error { cfg.Username = strings.TrimSpace(val); return nil },
		},
		{
			Label: "Password", Help: "No-IP DDNS Key password, or the account password", Type: ftString, Col: 3, Row: 4, Width: 45, MaxLen: 120, Masked: true,
			Get: func() string { return cfg.Password },
			Set: func(val string) error { cfg.Password = val; return nil },
		},
		{
			Label: "Interval Mins", Help: fmt.Sprintf("Minutes between public IP checks (%d-%d)", config.DDNSMinIntervalMinutes, config.DDNSMaxIntervalMinutes), Type: ftInteger, Col: 3, Row: 5, Width: 4,
			Min: config.DDNSMinIntervalMinutes, Max: config.DDNSMaxIntervalMinutes,
			Get: func() string { return strconv.Itoa(int(cfg.Interval().Minutes())) },
			Set: func(val string) error {
				n, err := strconv.Atoi(val)
				if err != nil {
					return err
				}
				cfg.IntervalMinutes = n
				return nil
			},
		},
		{
			Label: "IP Check URL", Help: "Web address that answers with the public IPv4 address", Type: ftString, Col: 3, Row: 6, Width: 45, MaxLen: 255,
			Get: func() string { return cfg.IPCheckURL },
			Set: func(val string) error {
				val = strings.TrimSpace(val)
				if val == "" {
					val = config.DDNSDefaultIPCheckURL
				}
				cfg.IPCheckURL = val
				return nil
			},
		},
		{
			Label: "Contact", Help: "E-mail sent to No-IP with each update (optional)", Type: ftString, Col: 3, Row: 7, Width: 45, MaxLen: 120,
			Get: func() string { return cfg.Contact },
			Set: func(val string) error { cfg.Contact = strings.TrimSpace(val); return nil },
		},
		{
			Label: "Note", Help: "Settings that keep the updater from running", Type: ftDisplay, Col: 3, Row: 9, Width: 48,
			Get: func() string { return ddnsNote(cfg) },
		},
	}
}
