package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/atomicfile"
)

// Dynamic DNS (ddns.json) defaults and limits.
const (
	// DDNSFileName is the board's dynamic DNS settings file in configs/.
	DDNSFileName = "ddns.json"
	// DDNSProviderNoIP is the No-IP dynamic DNS service, the only provider.
	DDNSProviderNoIP = "noip"
	// DDNSDefaultIntervalMinutes is how often the public IP is checked.
	DDNSDefaultIntervalMinutes = 15
	// DDNSMinIntervalMinutes is the shortest check interval allowed, so a
	// board never polls No-IP faster than its client rules permit.
	DDNSMinIntervalMinutes = 5
	// DDNSMaxIntervalMinutes is the longest check interval allowed (a day).
	DDNSMaxIntervalMinutes = 1440
	// DDNSDefaultIPCheckURL answers a GET with the caller's public IPv4.
	DDNSDefaultIPCheckURL = "https://api.ipify.org"
)

// DDNSConfig is configs/ddns.json: the built-in No-IP dynamic DNS updater.
// It holds the No-IP credentials, so it is always written owner-only (0600).
type DDNSConfig struct {
	Enabled         bool     `json:"enabled"`
	Provider        string   `json:"provider"`
	Hostnames       []string `json:"hostnames"`
	Username        string   `json:"username"`
	Password        string   `json:"password"`
	IntervalMinutes int      `json:"intervalMinutes"`
	IPCheckURL      string   `json:"ipCheckUrl"`
	// Contact is the e-mail address sent in the User-Agent No-IP asks every
	// update client to carry. Blank uses a generic board contact.
	Contact string `json:"contact,omitempty"`
}

// DefaultDDNSConfig is the shipped, disabled configuration.
func DefaultDDNSConfig() DDNSConfig {
	return DDNSConfig{
		Provider:        DDNSProviderNoIP,
		Hostnames:       []string{},
		IntervalMinutes: DDNSDefaultIntervalMinutes,
		IPCheckURL:      DDNSDefaultIPCheckURL,
	}
}

// DDNSConfigFile is the path of ddns.json in configDir.
func DDNSConfigFile(configDir string) string {
	return filepath.Join(configDir, DDNSFileName)
}

// LoadDDNSConfig reads configs/ddns.json. A missing file is the default,
// disabled configuration; a file that does not parse is an error, so a
// caller never overwrites the sysop's settings with defaults.
func LoadDDNSConfig(configDir string) (DDNSConfig, error) {
	data, err := os.ReadFile(DDNSConfigFile(configDir))
	if errors.Is(err, os.ErrNotExist) {
		return DefaultDDNSConfig(), nil
	}
	if err != nil {
		return DefaultDDNSConfig(), fmt.Errorf("reading %s: %w", DDNSFileName, err)
	}
	cfg := DefaultDDNSConfig()
	if err := json.Unmarshal(data, &cfg); err != nil {
		return DefaultDDNSConfig(), fmt.Errorf("parsing %s: %w", DDNSFileName, err)
	}
	return cfg.Normalized(), nil
}

// SaveDDNSConfig writes configs/ddns.json, owner read/write only, since it
// holds the No-IP password.
func SaveDDNSConfig(configDir string, cfg DDNSConfig) error {
	cfg = cfg.Normalized()
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding %s: %w", DDNSFileName, err)
	}
	if err := atomicfile.WriteFile(DDNSConfigFile(configDir), append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("writing %s: %w", DDNSFileName, err)
	}
	return nil
}

// Normalized fills blank settings with their defaults and tidies the
// hostname list (trimmed, lower case, duplicates and blanks dropped). The
// interval is left as written; Interval clamps it.
func (c DDNSConfig) Normalized() DDNSConfig {
	c.Provider = strings.ToLower(strings.TrimSpace(c.Provider))
	if c.Provider == "" {
		c.Provider = DDNSProviderNoIP
	}
	if c.IntervalMinutes == 0 {
		c.IntervalMinutes = DDNSDefaultIntervalMinutes
	}
	c.IPCheckURL = strings.TrimSpace(c.IPCheckURL)
	if c.IPCheckURL == "" {
		c.IPCheckURL = DDNSDefaultIPCheckURL
	}
	c.Username = strings.TrimSpace(c.Username)
	c.Contact = strings.TrimSpace(c.Contact)
	c.Hostnames = CleanDDNSHostnames(c.Hostnames)
	return c
}

// CleanDDNSHostnames trims, lower-cases and de-duplicates hostnames,
// keeping their order and dropping blanks. Never nil.
func CleanDDNSHostnames(hosts []string) []string {
	out := make([]string, 0, len(hosts))
	for _, h := range hosts {
		h = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(h)), ".")
		if h != "" && !slices.Contains(out, h) {
			out = append(out, h)
		}
	}
	return out
}

// ParseDDNSHostnames splits a comma- or space-separated hostname list.
func ParseDDNSHostnames(s string) []string {
	return CleanDDNSHostnames(strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t'
	}))
}

// HostnameList is the hostnames as one comma-separated line.
func (c DDNSConfig) HostnameList() string {
	return strings.Join(c.Hostnames, ",")
}

// Interval is the check interval, clamped to the allowed range.
func (c DDNSConfig) Interval() time.Duration {
	m := c.IntervalMinutes
	switch {
	case m <= 0:
		m = DDNSDefaultIntervalMinutes
	case m < DDNSMinIntervalMinutes:
		m = DDNSMinIntervalMinutes
	case m > DDNSMaxIntervalMinutes:
		m = DDNSMaxIntervalMinutes
	}
	return time.Duration(m) * time.Minute
}

// HasCredentials reports whether a username or password is stored.
func (c DDNSConfig) HasCredentials() bool {
	return c.Username != "" || c.Password != ""
}

// Configured reports whether the updater has what it needs to update:
// at least one hostname, a username and a password.
func (c DDNSConfig) Configured() bool {
	return len(c.Hostnames) > 0 && c.Username != "" && c.Password != ""
}

// Problems lists what is wrong with the settings, for the doctor and the
// editors. A disabled, unconfigured file has none.
func (c DDNSConfig) Problems() []string {
	var out []string
	if c.Provider != "" && !strings.EqualFold(c.Provider, DDNSProviderNoIP) {
		out = append(out, fmt.Sprintf("provider %q is not supported (only %q)", c.Provider, DDNSProviderNoIP))
	}
	for _, h := range c.Hostnames {
		if !ValidDDNSHostname(h) {
			out = append(out, fmt.Sprintf("hostname %q is not a valid DNS name", h))
		}
	}
	if c.IntervalMinutes != 0 && (c.IntervalMinutes < DDNSMinIntervalMinutes || c.IntervalMinutes > DDNSMaxIntervalMinutes) {
		out = append(out, fmt.Sprintf("intervalMinutes %d is outside %d-%d and is clamped", c.IntervalMinutes, DDNSMinIntervalMinutes, DDNSMaxIntervalMinutes))
	}
	if c.IPCheckURL != "" {
		if u, err := url.Parse(c.IPCheckURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			out = append(out, fmt.Sprintf("ipCheckUrl %q is not an http(s) URL", c.IPCheckURL))
		}
	}
	if c.Enabled {
		if len(c.Hostnames) == 0 {
			out = append(out, "enabled but no hostnames are set")
		}
		if c.Username == "" || c.Password == "" {
			out = append(out, "enabled but the No-IP username or password is missing")
		}
	}
	return out
}

// ValidDDNSHostname reports whether h is a plausible fully qualified DNS
// name: dot-separated labels of letters, digits and hyphens.
func ValidDDNSHostname(h string) bool {
	if len(h) == 0 || len(h) > 253 || !strings.Contains(h, ".") {
		return false
	}
	for _, label := range strings.Split(h, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' {
				return false
			}
		}
	}
	return true
}
