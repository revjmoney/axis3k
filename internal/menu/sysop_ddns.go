package menu

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/ddns"
	"github.com/ViSiON-3/vision-3-bbs/internal/editor"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// DDNSController is the running dynamic DNS updater the SysOp menu shows
// and drives. *ddns.Service is one.
type DDNSController interface {
	Status() ddns.Status
	UpdateNow(ctx context.Context) error
	Reload(cfg config.DDNSConfig)
}

// ddnsUpdateTimeout bounds a forced update from the SysOp menu.
var ddnsUpdateTimeout = 60 * time.Second

// ddnsWhen shows a time as "Dec 20 03:52 (5m ago)", or "never".
func ddnsWhen(t, now time.Time) string {
	if t.IsZero() {
		return "|08never"
	}
	return "|15" + t.Local().Format("Jan 02 15:04 MST") + " |08(" + shortDuration(now.Sub(t)) + " ago)"
}

// runSysopDDNS is the No-IP dynamic DNS screen (RUN:SYSOPDDNS): live status
// of the built-in updater, a forced update, and its settings. Every change
// is written to configs/ddns.json (owner-only) and applied to the running
// updater at once.
func runSysopDDNS(c *cmdCtx, _ string) (*user.User, string, error) {
	if !c.sysopOnly() {
		return nil, "", nil
	}
	c.sysopHeader("Dynamic DNS")
	c.w("|07The No-IP settings hold your account password.\r\n")
	ok, err := c.sysopTerminalUnlock("Dynamic DNS (No-IP) settings")
	if err != nil || !ok {
		return nil, "", err
	}
	for {
		cfg, lerr := config.LoadDDNSConfig(c.e.RootConfigPath)
		if lerr != nil {
			c.sysopHeader("Dynamic DNS")
			c.w("|12Cannot read ddns.json: " + sysopSafe(lerr.Error()) + "|07\r\n")
			return nil, "", c.sysopPause()
		}
		svc := c.e.shared().DDNS
		c.drawDDNSStatus(cfg, svc)
		key, kerr := getSessionIH(c.s).ReadKey()
		if kerr != nil {
			return nil, "", kerr
		}
		var change string
		switch key {
		case 'u', 'U':
			if err := c.ddnsUpdateNow(svc); err != nil {
				return nil, "", err
			}
			continue
		case 'e', 'E':
			cfg.Enabled = !cfg.Enabled
			change = "enabled=" + strconv.FormatBool(cfg.Enabled)
			if cfg.Enabled && !cfg.Configured() {
				c.w("\r\n\r\n|14Enabled, but it needs hostnames, a username and a password before it can update.|07\r\n")
				if err := c.sysopPause(); err != nil {
					return nil, "", err
				}
			}
		case 'h', 'H':
			c.w("\r\n\r\n|07Current: |15" + sysopSafe(cfg.HostnameList()) + "|07\r\n")
			line, err := c.sysopAsk("|15Hostnames|08 (comma-separated, Enter keeps): |07", 200)
			if err != nil {
				return nil, "", err
			}
			if line == "" {
				continue
			}
			hosts := config.ParseDDNSHostnames(line)
			var bad []string
			for _, h := range hosts {
				if !config.ValidDDNSHostname(h) {
					bad = append(bad, h)
				}
			}
			if len(bad) > 0 || len(hosts) == 0 {
				c.w("|12Not a valid hostname: " + sysopSafe(strings.Join(bad, ", ")) + ". Nothing changed.|07\r\n")
				if err := c.sysopPause(); err != nil {
					return nil, "", err
				}
				continue
			}
			cfg.Hostnames = hosts
			change = "hostnames=" + cfg.HostnameList()
		case 'c', 'C':
			changed, err := c.ddnsAskCredentials(&cfg)
			if err != nil {
				return nil, "", err
			}
			if !changed {
				continue
			}
			change = "credentials"
		case 'i', 'I':
			line, err := c.sysopAsk(fmt.Sprintf("\r\n\r\n|15Check every how many minutes|08 (%d-%d, Enter keeps %d): |07",
				config.DDNSMinIntervalMinutes, config.DDNSMaxIntervalMinutes, int(cfg.Interval().Minutes())), 4)
			if err != nil {
				return nil, "", err
			}
			if line == "" {
				continue
			}
			n, perr := strconv.Atoi(line)
			if perr != nil || n < config.DDNSMinIntervalMinutes || n > config.DDNSMaxIntervalMinutes {
				c.w(fmt.Sprintf("|12Enter a number from %d to %d. Nothing changed.|07\r\n", config.DDNSMinIntervalMinutes, config.DDNSMaxIntervalMinutes))
				if err := c.sysopPause(); err != nil {
					return nil, "", err
				}
				continue
			}
			cfg.IntervalMinutes = n
			change = "intervalMinutes=" + line
		case 'q', 'Q', editor.KeyEsc, editor.KeyEnter:
			return nil, "", nil
		default:
			continue
		}
		if err := c.saveDDNS(cfg, svc, change); err != nil {
			return nil, "", err
		}
	}
}

// drawDDNSStatus draws the status screen and the command line.
func (c *cmdCtx) drawDDNSStatus(cfg config.DDNSConfig, svc DDNSController) {
	now := time.Now()
	c.sysopHeader("Dynamic DNS")
	c.w("|07Updater ........... " + onOff(cfg.Enabled, "ON", "OFF") + "|07")
	if svc == nil {
		c.w("  |12not running in this BBS process (restart to start it)")
	}
	c.w("|07\r\n|07Provider .......... |15No-IP|08 (" + sysopSafe(cfg.Provider) + ")|07\r\n")
	hosts := "|08(none)"
	if len(cfg.Hostnames) > 0 {
		hosts = "|15" + sysopSafe(strings.Join(cfg.Hostnames, ", "))
	}
	c.w("|07Hostnames ......... " + hosts + "|07\r\n")
	userText := "|08(not set)"
	if cfg.Username != "" {
		userText = "|15" + sysopSafe(cfg.Username)
	}
	passText := "|08(not set)"
	if cfg.Password != "" {
		passText = "|15********"
	}
	c.w("|07Username .......... " + userText + "|07\r\n")
	c.w("|07Password .......... " + passText + "|07\r\n")
	c.w(fmt.Sprintf("|07Check interval .... |15%d minutes|07\r\n", int(cfg.Interval().Minutes())))
	if svc != nil {
		st := svc.Status()
		c.w("\r\n|03Live status|07\r\n")
		cur := "|08unknown"
		if st.CurrentIP != "" {
			cur = "|15" + sysopSafe(st.CurrentIP)
		}
		last := "|08none yet"
		if st.LastIP != "" {
			last = "|15" + sysopSafe(st.LastIP)
		}
		c.w("|07Public IP ......... " + cur + "|07\r\n")
		c.w("|07Last IP sent ...... " + last + "|07\r\n")
		c.w("|07Last check ........ " + ddnsWhen(st.LastCheck, now) + "|07\r\n")
		c.w("|07Last update ....... " + ddnsWhen(st.LastUpdate, now) + "|07\r\n")
		res := "|08none yet"
		if st.LastResult != "" {
			res = "|15" + sysopSafe(st.LastResult)
		}
		c.w("|07Last result ....... " + res + "|07\r\n")
		if st.LastError != "" {
			c.w("|07Last error ........ |12" + sysopSafe(st.LastError) + "|07\r\n")
		}
		if st.Paused {
			c.w("|12Automatic updates are paused until the settings change or you force an update.|07\r\n")
		}
		if !st.RetryAfter.IsZero() && now.Before(st.RetryAfter) {
			c.w("|14No-IP had a server problem; the next try is at " + st.RetryAfter.Local().Format("15:04 MST") + ".|07\r\n")
		}
	}
	c.w("\r\n |08[|15U|08] |07Update now  |08[|15E|08] |07On/off  |08[|15H|08] |07Hostnames  |08[|15C|08] |07Login  |08[|15I|08] |07Interval  |08[|15Q|08] |07Back\r\n|15Choice|08: |07")
}

// ddnsUpdateNow forces an update and shows the answer.
func (c *cmdCtx) ddnsUpdateNow(svc DDNSController) error {
	c.w("\r\n\r\n")
	if svc == nil {
		c.w("|12The updater is not running in this BBS process. Restart the BBS to start it.|07\r\n")
		return c.sysopPause()
	}
	c.w("|07Contacting No-IP...\r\n")
	ctx, cancel := context.WithTimeout(context.Background(), ddnsUpdateTimeout)
	err := svc.UpdateNow(ctx)
	cancel()
	st := svc.Status()
	switch {
	case err == nil:
		slog.Info("sysop menu forced a ddns update", "node", c.nodeNumber, "handle", c.currentUser.Handle, "result", st.LastResult)
		c.w("|10No-IP accepted the update:|15 " + sysopSafe(st.LastResult) + "|07\r\n")
	case errors.Is(err, ddns.ErrDisabled):
		c.w("|14The updater is off. Press E to turn it on first.|07\r\n")
	default:
		slog.Warn("sysop menu ddns update failed", "node", c.nodeNumber, "handle", c.currentUser.Handle, "error", err)
		c.w("|12Update failed: " + sysopSafe(err.Error()) + "|07\r\n")
	}
	return c.sysopPause()
}

// ddnsAskCredentials asks for the No-IP username and password; a blank
// answer keeps the current value. It reports whether either changed.
func (c *cmdCtx) ddnsAskCredentials(cfg *config.DDNSConfig) (bool, error) {
	c.w("\r\n\r\n|08Use your No-IP DDNS Key username and password, or your account e-mail and password.|07\r\n")
	name, err := c.sysopAsk("|15No-IP username|08 (Enter keeps): |07", 120)
	if err != nil {
		return false, err
	}
	c.w("|15No-IP password|08 (Enter keeps): |07")
	pw, err := readPasswordSecurely(c.s, c.terminal, c.outputMode)
	if errors.Is(err, errInputAborted) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	changed := false
	if name != "" && name != cfg.Username {
		cfg.Username = name
		changed = true
	}
	if pw != "" && pw != cfg.Password {
		cfg.Password = pw
		changed = true
	}
	return changed, nil
}

// saveDDNS writes ddns.json and hands the settings to the running updater.
func (c *cmdCtx) saveDDNS(cfg config.DDNSConfig, svc DDNSController, change string) error {
	if err := config.SaveDDNSConfig(c.e.RootConfigPath, cfg); err != nil {
		c.w("\r\n|12Could not save ddns.json: " + sysopSafe(err.Error()) + "|07\r\n")
		return c.sysopPause()
	}
	if svc != nil {
		svc.Reload(cfg)
	}
	// change never carries the password: credentials are logged as a word.
	slog.Info("sysop menu changed ddns.json", "node", c.nodeNumber, "handle", c.currentUser.Handle, "change", change)
	return nil
}
