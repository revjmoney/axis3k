// Package ddns is the board's built-in dynamic DNS updater. It watches the
// board's public IPv4 address and tells No-IP when it changes, so the
// board's hostnames keep pointing at it without a separate updater program.
//
// The service follows No-IP's update client rules: it only sends an update
// when the address or the hostname list changed (or the SysOp asks for one),
// it identifies itself with a descriptive User-Agent, and it stops sending
// automatic updates after an answer that says retrying would not help
// (bad credentials, an unknown hostname, a blocked client) until the
// settings change or the SysOp forces one.
package ddns

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/version"
)

// DefaultUpdateURL is No-IP's update endpoint.
const DefaultUpdateURL = "https://dynupdate.no-ip.com/nic/update"

// DefaultContact is the contact sent in the User-Agent when ddns.json does
// not name one.
const DefaultContact = "sysop@axis3k"

// ServerErrorBackoff is how long automatic updates wait after No-IP answers
// 911 (a problem on its side). No-IP asks clients to wait at least 30
// minutes before trying again.
const ServerErrorBackoff = 30 * time.Minute

// DefaultFallbackIPURLs are asked, in order, when the configured address
// check fails.
var DefaultFallbackIPURLs = []string{"https://ipv4.icanhazip.com", "https://checkip.amazonaws.com"}

// Errors returned by UpdateNow and Check.
var (
	ErrDisabled      = errors.New("dynamic DNS is disabled")
	ErrNotConfigured = errors.New("dynamic DNS needs hostnames, a username and a password")
	ErrPaused        = errors.New("automatic updates are paused until the settings change")
	ErrBackoff       = errors.New("waiting after a No-IP server error")
)

// Status is a snapshot of the updater for the SysOp screens.
type Status struct {
	Enabled    bool
	Configured bool
	Running    bool
	Provider   string
	Hostnames  []string
	Interval   time.Duration
	// CurrentIP is the public address seen at the last check; LastIP is the
	// one No-IP last accepted for the hostnames.
	CurrentIP  string
	LastIP     string
	LastCheck  time.Time
	LastUpdate time.Time
	// LastResult is No-IP's last answer (for example "good 203.0.113.7").
	LastResult string
	LastError  string
	// Paused is set after an answer that makes retrying pointless; automatic
	// updates wait for new settings or a forced update.
	Paused bool
	// RetryAfter is when automatic updates resume after a No-IP server error.
	RetryAfter time.Time
}

// Options tune a Service. The zero value talks to the real No-IP and
// address-check services.
type Options struct {
	// HTTPClient makes every request. Nil uses a client with a 30 second
	// timeout.
	HTTPClient *http.Client
	// UpdateURL replaces DefaultUpdateURL.
	UpdateURL string
	// FallbackIPURLs replaces DefaultFallbackIPURLs; an empty, non-nil
	// slice turns the fallbacks off.
	FallbackIPURLs []string
	// Now replaces time.Now.
	Now func() time.Time
	// Logger replaces slog.Default().
	Logger *slog.Logger
}

// Service is the dynamic DNS updater. Its methods are safe for concurrent use.
type Service struct {
	client    *http.Client
	updateURL string
	fallbacks []string
	now       func() time.Time
	log       *slog.Logger

	// updateMu serialises checks, so a forced update and the timer never
	// talk to No-IP at the same time.
	updateMu sync.Mutex

	mu         sync.Mutex
	cfg        config.DDNSConfig
	lastHosts  string // hostnames No-IP last accepted, comma-joined
	status     Status
	running    bool
	wake       chan struct{}
	cancel     context.CancelFunc
	done       chan struct{}
	retryAfter time.Time
}

// New returns a stopped Service for cfg.
func New(cfg config.DDNSConfig, opts Options) *Service {
	s := &Service{
		client:    opts.HTTPClient,
		updateURL: opts.UpdateURL,
		fallbacks: opts.FallbackIPURLs,
		now:       opts.Now,
		log:       opts.Logger,
		cfg:       cfg.Normalized(),
		wake:      make(chan struct{}, 1),
	}
	if s.client == nil {
		s.client = &http.Client{Timeout: 30 * time.Second}
	}
	if s.updateURL == "" {
		s.updateURL = DefaultUpdateURL
	}
	if s.fallbacks == nil {
		s.fallbacks = DefaultFallbackIPURLs
	}
	if s.now == nil {
		s.now = time.Now
	}
	if s.log == nil {
		s.log = slog.Default()
	}
	return s
}

// Start runs the update loop until ctx ends or Stop is called. A disabled
// service idles, so enabling it later (Reload) takes effect without a
// restart. Starting a running service does nothing.
func (s *Service) Start(ctx context.Context) {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(ctx)
	s.running = true
	s.cancel = cancel
	s.done = make(chan struct{})
	done := s.done
	s.mu.Unlock()
	go func() {
		defer close(done)
		s.loop(ctx)
	}()
}

// Stop ends the update loop and waits for it to finish, up to ten seconds.
func (s *Service) Stop() {
	s.mu.Lock()
	cancel, done := s.cancel, s.done
	s.running = false
	s.cancel = nil
	s.mu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		s.log.Warn("ddns: updater did not stop in time")
	}
}

func (s *Service) loop(ctx context.Context) {
	for {
		if err := s.Check(ctx); err != nil && !quiet(err) && ctx.Err() == nil {
			s.log.Warn("ddns: update check failed", "error", err)
		}
		timer := time.NewTimer(s.Config().Interval())
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		case <-s.wake:
			timer.Stop()
		}
	}
}

// quiet reports errors the loop does not log every interval: states the
// SysOp already sees on the status screen.
func quiet(err error) bool {
	return errors.Is(err, ErrDisabled) || errors.Is(err, ErrNotConfigured) ||
		errors.Is(err, ErrPaused) || errors.Is(err, ErrBackoff)
}

// Config is the configuration in use.
func (s *Service) Config() config.DDNSConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg
}

// Reload replaces the configuration. Changed credentials, hostnames or
// endpoints clear a pause; the loop runs a check straight away.
func (s *Service) Reload(cfg config.DDNSConfig) {
	cfg = cfg.Normalized()
	s.mu.Lock()
	old := s.cfg
	s.cfg = cfg
	if old.Username != cfg.Username || old.Password != cfg.Password ||
		!slices.Equal(old.Hostnames, cfg.Hostnames) || old.IPCheckURL != cfg.IPCheckURL ||
		old.Enabled != cfg.Enabled || old.Provider != cfg.Provider || old.Contact != cfg.Contact {
		s.status.Paused = false
		s.retryAfter = time.Time{}
		if s.status.LastError != "" && !cfg.Enabled {
			s.status.LastError = ""
		}
	}
	s.mu.Unlock()
	s.log.Info("ddns: settings reloaded", "enabled", cfg.Enabled, "hostnames", cfg.HostnameList(), "interval", cfg.Interval())
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Status returns a snapshot of the updater.
func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.status
	st.Enabled = s.cfg.Enabled
	st.Configured = s.cfg.Configured()
	st.Running = s.running
	st.Provider = s.cfg.Provider
	st.Hostnames = slices.Clone(s.cfg.Hostnames)
	st.Interval = s.cfg.Interval()
	st.RetryAfter = s.retryAfter
	return st
}

// Check is one automatic cycle: look up the public address and update
// No-IP if it, or the hostname list, changed since the last accepted
// update. It does nothing while disabled, paused or backing off.
func (s *Service) Check(ctx context.Context) error {
	return s.run(ctx, false)
}

// UpdateNow looks up the public address and sends it to No-IP whatever was
// sent before, and clears a pause. It still refuses while disabled or
// unconfigured.
func (s *Service) UpdateNow(ctx context.Context) error {
	return s.run(ctx, true)
}

func (s *Service) run(ctx context.Context, force bool) error {
	s.updateMu.Lock()
	defer s.updateMu.Unlock()

	s.mu.Lock()
	cfg := s.cfg
	paused := s.status.Paused
	retryAfter := s.retryAfter
	lastIP, lastHosts := s.status.LastIP, s.lastHosts
	s.mu.Unlock()

	switch {
	case !cfg.Enabled:
		return ErrDisabled
	case !cfg.Configured():
		s.setError(ErrNotConfigured.Error())
		return ErrNotConfigured
	case !strings.EqualFold(cfg.Provider, config.DDNSProviderNoIP):
		err := fmt.Errorf("provider %q is not supported", cfg.Provider)
		s.setError(err.Error())
		return err
	case !force && paused:
		return ErrPaused
	case !force && s.now().Before(retryAfter):
		return ErrBackoff
	}

	ip, err := s.publicIP(ctx, cfg.IPCheckURL)
	s.mu.Lock()
	s.status.LastCheck = s.now()
	if err != nil {
		s.status.LastError = err.Error()
		s.mu.Unlock()
		return err
	}
	s.status.CurrentIP = ip
	s.mu.Unlock()

	hosts := cfg.HostnameList()
	if !force && ip == lastIP && hosts == lastHosts {
		s.mu.Lock()
		s.status.LastError = ""
		s.mu.Unlock()
		return nil
	}
	return s.update(ctx, cfg, ip)
}

func (s *Service) setError(msg string) {
	s.mu.Lock()
	s.status.LastError = msg
	s.mu.Unlock()
}

// publicIP asks the configured address-check URL, then the fallbacks, for
// the board's public IPv4 address.
func (s *Service) publicIP(ctx context.Context, primary string) (string, error) {
	urls := []string{primary}
	for _, u := range s.fallbacks {
		if u != primary {
			urls = append(urls, u)
		}
	}
	var errs []error
	for _, u := range urls {
		if u == "" {
			continue
		}
		ip, err := s.fetchIP(ctx, u)
		if err == nil {
			return ip, nil
		}
		errs = append(errs, err)
		if ctx.Err() != nil {
			break
		}
	}
	if len(errs) == 0 {
		return "", errors.New("no address check URL is set")
	}
	return "", fmt.Errorf("public IP lookup failed: %w", errors.Join(errs...))
}

func (s *Service) fetchIP(ctx context.Context, rawURL string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", fmt.Errorf("%s: %w", rawURL, err)
	}
	req.Header.Set("User-Agent", s.userAgent(s.Config()))
	resp, err := s.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("%s: %w", hostOf(rawURL), err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 256))
	if err != nil {
		return "", fmt.Errorf("%s: %w", hostOf(rawURL), err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s: HTTP %d", hostOf(rawURL), resp.StatusCode)
	}
	text := strings.TrimSpace(string(body))
	if !IsIPv4(text) {
		return "", fmt.Errorf("%s: answer %q is not an IPv4 address", hostOf(rawURL), truncate(text, 40))
	}
	return text, nil
}

// IsIPv4 reports whether s is a dotted-quad IPv4 address.
func IsIPv4(s string) bool {
	ip := net.ParseIP(s)
	return ip != nil && ip.To4() != nil && !strings.Contains(s, ":")
}

func hostOf(rawURL string) string {
	if u, err := url.Parse(rawURL); err == nil && u.Host != "" {
		return u.Host
	}
	return rawURL
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func (s *Service) userAgent(cfg config.DDNSConfig) string {
	contact := cfg.Contact
	if contact == "" {
		contact = DefaultContact
	}
	return "AXiS-3K-BBS/" + version.Number + " " + contact
}

// update sends ip for cfg's hostnames to No-IP and records the answer.
func (s *Service) update(ctx context.Context, cfg config.DDNSConfig, ip string) error {
	q := url.Values{}
	q.Set("hostname", cfg.HostnameList())
	q.Set("myip", ip)
	target := s.updateURL
	if strings.Contains(target, "?") {
		target += "&" + q.Encode()
	} else {
		target += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return s.fail(fmt.Errorf("building the No-IP request: %w", err))
	}
	req.SetBasicAuth(cfg.Username, cfg.Password)
	req.Header.Set("User-Agent", s.userAgent(cfg))
	resp, err := s.client.Do(req)
	if err != nil {
		// The URL in a transport error carries no credentials (they travel
		// in the Authorization header), so it is safe to keep.
		return s.fail(fmt.Errorf("request to No-IP failed: %w", err))
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return s.fail(fmt.Errorf("reading the No-IP answer: %w", err))
	}
	text := strings.TrimSpace(string(body))
	if resp.StatusCode != http.StatusOK && text == "" {
		return s.fail(fmt.Errorf("the No-IP server answered HTTP %d", resp.StatusCode))
	}

	res := ParseResponse(text)
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status.LastResult = truncate(strings.Join(strings.Fields(text), " "), 120)
	if res.OK() {
		s.status.LastIP = ip
		if res.IP != "" {
			s.status.LastIP = res.IP
		}
		s.lastHosts = cfg.HostnameList()
		s.status.LastUpdate = now
		s.status.LastError = ""
		s.status.Paused = false
		s.retryAfter = time.Time{}
		s.log.Info("ddns: No-IP update accepted", "hostnames", cfg.HostnameList(), "ip", ip, "result", res.Code)
		return nil
	}
	err = res.Err()
	s.status.LastError = err.Error()
	switch {
	case res.Fatal():
		s.status.Paused = true
		s.log.Error("ddns: No-IP refused the update; automatic updates paused until the settings change", "hostnames", cfg.HostnameList(), "result", res.Code)
	case res.Code == Code911:
		s.retryAfter = now.Add(ServerErrorBackoff)
		s.log.Warn("ddns: No-IP server error; waiting before the next try", "retryAfter", s.retryAfter)
	default:
		s.log.Warn("ddns: No-IP update failed", "hostnames", cfg.HostnameList(), "result", res.Code)
	}
	return err
}

func (s *Service) fail(err error) error {
	s.setError(err.Error())
	return err
}
