package configeditor

import (
	"fmt"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/uitext"
)

// Field definitions for the Discord Webhook inner menu, which edits
// discord.json. The webhook URL lets anyone who has it post to the channel,
// so the file is always written owner-only and the URL is shown masked.

// discordMenuItems returns the Discord Webhook inner menu.
func discordMenuItems() []sysConfigMenuItem {
	return []sysConfigMenuItem{
		{Label: "Discord Webhook", Build: func(m *Model) []fieldDef { return discordFields(&m.configs.Discord) }},
	}
}

// discordNote explains why nothing will be posted yet, or "".
func discordNote(cfg *config.DiscordConfig) string {
	if !cfg.Enabled {
		return "Discord posts are off"
	}
	if p := cfg.Problems(); len(p) > 0 {
		return p[0]
	}
	return ""
}

// discordFields returns fields for the Discord Webhook sub-screen.
func discordFields(cfg *config.DiscordConfig) []fieldDef {
	return []fieldDef{
		{
			Label: "Enabled", Help: "Post new users, logins and caller messages to the Discord webhook", Type: ftYesNo, Col: 3, Row: 1, Width: 1,
			Get: func() string { return uitext.BoolToYN(cfg.Enabled) },
			Set: func(val string) error { cfg.Enabled = uitext.YNToBool(val); return nil },
		},
		{
			Label: "Webhook URL", Help: "Discord channel webhook URL (Server Settings > Integrations > Webhooks)", Type: ftString, Col: 3, Row: 2, Width: 45, MaxLen: 255, Masked: true,
			Get: func() string { return cfg.WebhookURL },
			Set: func(val string) error {
				val = strings.TrimSpace(val)
				if val != "" && !config.ValidDiscordWebhookURL(val) {
					return fmt.Errorf("the webhook URL must start with https://")
				}
				cfg.WebhookURL = val
				return nil
			},
		},
		{
			Label: "New Users", Help: "Post each completed signup", Type: ftYesNo, Col: 3, Row: 3, Width: 1,
			Get: func() string { return uitext.BoolToYN(cfg.NewUsersOn()) },
			Set: func(val string) error { v := uitext.YNToBool(val); cfg.AnnounceNewUsers = &v; return nil },
		},
		{
			Label: "Logins", Help: "Post each caller login (hidden logins are never posted)", Type: ftYesNo, Col: 3, Row: 4, Width: 1,
			Get: func() string { return uitext.BoolToYN(cfg.LoginsOn()) },
			Set: func(val string) error { v := uitext.YNToBool(val); cfg.AnnounceLogins = &v; return nil },
		},
		{
			Label: "User Messages", Help: "Let callers at level 50 and up push a message with DISCORDPOST", Type: ftYesNo, Col: 3, Row: 5, Width: 1,
			Get: func() string { return uitext.BoolToYN(cfg.UserMessagesOn()) },
			Set: func(val string) error { v := uitext.YNToBool(val); cfg.AllowUserMessages = &v; return nil },
		},
		{
			Label: "Post As", Help: "Name Discord shows for the board's posts (blank: the webhook's name)", Type: ftString, Col: 3, Row: 6, Width: 45, MaxLen: 80,
			Get: func() string { return cfg.Username },
			Set: func(val string) error { cfg.Username = strings.TrimSpace(val); return nil },
		},
		{
			Label: "Note", Help: "Settings that keep Discord posts from going out", Type: ftDisplay, Col: 3, Row: 8, Width: 48,
			Get: func() string { return discordNote(cfg) },
		},
	}
}
