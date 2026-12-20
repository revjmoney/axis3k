package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/atomicfile"
)

// Discord webhook (discord.json) names and limits.
const (
	// DiscordFileName is the board's Discord webhook settings file in configs/.
	DiscordFileName = "discord.json"
	// DiscordUserMessageMax is the longest message a caller may push to
	// Discord with DISCORDPOST, in characters.
	DiscordUserMessageMax = 400
)

// DiscordConfig is configs/discord.json: the Discord webhook the board
// publishes new users, logins and caller messages to. The webhook URL lets
// anyone who has it post to the channel, so the file is always written
// owner-only (0600).
type DiscordConfig struct {
	Enabled    bool   `json:"enabled"`
	WebhookURL string `json:"webhookUrl"`
	// AnnounceNewUsers posts each completed signup.
	AnnounceNewUsers *bool `json:"announceNewUsers"`
	// AnnounceLogins posts each caller login.
	AnnounceLogins *bool `json:"announceLogins"`
	// AllowUserMessages lets callers at level 50 and up push a message to
	// Discord with DISCORDPOST.
	AllowUserMessages *bool `json:"allowUserMessages"`
	// Username is the name Discord shows for the board's posts. Blank uses
	// the webhook's own name.
	Username string `json:"username"`
}

// DefaultDiscordConfig is the shipped, disabled configuration. The three
// toggles are on, so enabling the webhook and pasting its URL is enough.
func DefaultDiscordConfig() DiscordConfig {
	return DiscordConfig{
		AnnounceNewUsers:  boolPtr(true),
		AnnounceLogins:    boolPtr(true),
		AllowUserMessages: boolPtr(true),
	}
}

// DiscordConfigFile is the path of discord.json in configDir.
func DiscordConfigFile(configDir string) string {
	return filepath.Join(configDir, DiscordFileName)
}

// LoadDiscordConfig reads configs/discord.json. A missing file is the
// default, disabled configuration; a file that does not parse is an error.
// Toggles left out of the file keep their default (on).
func LoadDiscordConfig(configDir string) (DiscordConfig, error) {
	data, err := os.ReadFile(DiscordConfigFile(configDir))
	if errors.Is(err, os.ErrNotExist) {
		return DefaultDiscordConfig(), nil
	}
	if err != nil {
		return DefaultDiscordConfig(), fmt.Errorf("reading %s: %w", DiscordFileName, err)
	}
	cfg := DefaultDiscordConfig()
	if err := json.Unmarshal(data, &cfg); err != nil {
		return DefaultDiscordConfig(), fmt.Errorf("parsing %s: %w", DiscordFileName, err)
	}
	return cfg.Normalized(), nil
}

// SaveDiscordConfig writes configs/discord.json, owner read/write only,
// since the webhook URL is a secret.
func SaveDiscordConfig(configDir string, cfg DiscordConfig) error {
	cfg = cfg.Normalized()
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding %s: %w", DiscordFileName, err)
	}
	if err := atomicfile.WriteFile(DiscordConfigFile(configDir), append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("writing %s: %w", DiscordFileName, err)
	}
	return nil
}

// Normalized trims the URL and the name.
func (c DiscordConfig) Normalized() DiscordConfig {
	c.WebhookURL = strings.TrimSpace(c.WebhookURL)
	c.Username = strings.TrimSpace(c.Username)
	return c
}

// HasWebhook reports whether a webhook URL is stored.
func (c DiscordConfig) HasWebhook() bool {
	return strings.TrimSpace(c.WebhookURL) != ""
}

// Active reports whether the board should post anything to Discord.
func (c DiscordConfig) Active() bool {
	return c.Enabled && c.HasWebhook() && ValidDiscordWebhookURL(c.WebhookURL)
}

// ValidDiscordWebhookURL reports whether u is an http(s) URL with a host.
func ValidDiscordWebhookURL(u string) bool {
	p, err := url.Parse(strings.TrimSpace(u))
	return err == nil && (p.Scheme == "https" || p.Scheme == "http") && p.Host != ""
}

// Problems lists what is wrong with the settings, for the doctor and the
// editors. A disabled file with no URL has none. Messages never quote the
// webhook URL itself.
func (c DiscordConfig) Problems() []string {
	var out []string
	if c.HasWebhook() && !ValidDiscordWebhookURL(c.WebhookURL) {
		out = append(out, "webhookUrl is not an http(s) URL")
	}
	if c.Enabled && !c.HasWebhook() {
		out = append(out, "enabled but no webhookUrl is set")
	}
	if c.Enabled && c.HasWebhook() && !c.NewUsersOn() && !c.LoginsOn() && !c.UserMessagesOn() {
		out = append(out, "enabled but every announcement and caller messages are off")
	}
	return out
}

func boolPtr(b bool) *bool { return &b }

func on(b *bool) bool { return b == nil || *b }

// NewUsersOn reports the announceNewUsers toggle (on when left out).
func (c DiscordConfig) NewUsersOn() bool { return on(c.AnnounceNewUsers) }

// LoginsOn reports the announceLogins toggle (on when left out).
func (c DiscordConfig) LoginsOn() bool { return on(c.AnnounceLogins) }

// UserMessagesOn reports the allowUserMessages toggle (on when left out).
func (c DiscordConfig) UserMessagesOn() bool { return on(c.AllowUserMessages) }
