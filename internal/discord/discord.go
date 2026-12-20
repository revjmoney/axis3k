// Package discord posts board events and caller messages to a Discord
// channel through an incoming webhook (configs/discord.json).
//
// Every post is asynchronous: callers queue a message and return at once,
// and one background worker sends them with a short timeout. A slow or
// failing Discord never slows down a login or a signup, a full queue drops
// the newest post, and the webhook URL is never written to the log.
package discord

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/config"
)

const (
	queueSize      = 64
	requestTimeout = 5 * time.Second
	// discordContentMax is Discord's limit for a webhook message.
	discordContentMax = 2000
)

// Client posts to the configured webhook from one worker goroutine.
type Client struct {
	mu     sync.RWMutex
	cfg    config.DiscordConfig
	client *http.Client
	queue  chan job
	stop   chan struct{}
	done   chan struct{}
	once   sync.Once

	// rateMu guards the per-caller DISCORDPOST limits.
	rateMu sync.Mutex
	last   map[string]time.Time
	recent []time.Time
}

type job struct {
	url      string
	username string
	content  string
}

// UserCooldown is the least time between two DISCORDPOST messages from one
// caller.
const UserCooldown = 60 * time.Second

// BoardBurst and BoardWindow cap DISCORDPOST messages from all callers
// together: at most BoardBurst in BoardWindow.
const (
	BoardBurst  = 10
	BoardWindow = 10 * time.Minute
)

// New returns a client with cfg and starts its worker.
func New(cfg config.DiscordConfig) *Client {
	c := &Client{
		cfg:    cfg.Normalized(),
		client: &http.Client{Timeout: requestTimeout},
		queue:  make(chan job, queueSize),
		stop:   make(chan struct{}),
		done:   make(chan struct{}),
		last:   map[string]time.Time{},
	}
	go c.run()
	return c
}

// Stop ends the worker. Queued posts that were not sent yet are dropped.
func (c *Client) Stop() {
	c.once.Do(func() { close(c.stop) })
	<-c.done
}

// Reload applies new settings, for a changed discord.json.
func (c *Client) Reload(cfg config.DiscordConfig) {
	c.mu.Lock()
	c.cfg = cfg.Normalized()
	c.mu.Unlock()
}

// Config is the settings in use.
func (c *Client) Config() config.DiscordConfig {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.cfg
}

func (c *Client) run() {
	defer close(c.done)
	for {
		select {
		case <-c.stop:
			return
		case j := <-c.queue:
			c.send(j)
		}
	}
}

// enqueue queues content if the webhook is active and pick allows it for
// the current settings. It never blocks.
func (c *Client) enqueue(content string, pick func(config.DiscordConfig) bool) bool {
	cfg := c.Config()
	if !cfg.Active() || !pick(cfg) {
		return false
	}
	content = strings.TrimSpace(content)
	if content == "" {
		return false
	}
	if utf8.RuneCountInString(content) > discordContentMax {
		content = string([]rune(content)[:discordContentMax-1]) + "…"
	}
	select {
	case c.queue <- job{url: cfg.WebhookURL, username: cfg.Username, content: content}:
		return true
	default:
		slog.Warn("discord: queue full, dropping a post")
		return false
	}
}

// AnnounceNewUser posts a completed signup when announceNewUsers is on.
func (c *Client) AnnounceNewUser(handle string, level int, validated bool, node int) {
	if c == nil {
		return
	}
	state := "awaiting validation"
	if validated {
		state = "auto-validated"
	}
	c.enqueue(fmt.Sprintf("🆕 **New user:** %s signed up on node %d at level %d (%s).", escapeMarkdown(Clean(handle)), node, level, state),
		func(cfg config.DiscordConfig) bool { return cfg.NewUsersOn() })
}

// AnnounceLogin posts a caller login when announceLogins is on. Hidden
// (invisible) logins are not announced.
func (c *Client) AnnounceLogin(handle string, node int, invisible bool) {
	if c == nil || invisible {
		return
	}
	c.enqueue(fmt.Sprintf("📞 **Login:** %s connected on node %d.", escapeMarkdown(Clean(handle)), node),
		func(cfg config.DiscordConfig) bool { return cfg.LoginsOn() })
}

// UserMessagesAllowed reports whether callers may push messages now.
func (c *Client) UserMessagesAllowed() bool {
	if c == nil {
		return false
	}
	cfg := c.Config()
	return cfg.Active() && cfg.UserMessagesOn()
}

// ErrRateLimited is returned by PostUserMessage when the caller or the
// board has posted too recently.
var ErrRateLimited = errors.New("discord: rate limited")

// PostUserMessage queues a caller's DISCORDPOST message. The text is
// cleaned of control codes, ANSI and pipe codes, mentions are defused, and
// per-caller and board-wide rate limits apply. wait is how long the caller
// must wait when ErrRateLimited is returned.
func (c *Client) PostUserMessage(handle, text string) (wait time.Duration, err error) {
	if !c.UserMessagesAllowed() {
		return 0, errors.New("discord: caller messages are off")
	}
	text = Clean(text)
	if text == "" {
		return 0, errors.New("discord: empty message")
	}
	if utf8.RuneCountInString(text) > config.DiscordUserMessageMax {
		text = string([]rune(text)[:config.DiscordUserMessageMax])
	}
	now := time.Now()
	key := strings.ToLower(handle)
	c.rateMu.Lock()
	if t, ok := c.last[key]; ok && now.Sub(t) < UserCooldown {
		c.rateMu.Unlock()
		return UserCooldown - now.Sub(t), ErrRateLimited
	}
	kept := c.recent[:0]
	for _, t := range c.recent {
		if now.Sub(t) < BoardWindow {
			kept = append(kept, t)
		}
	}
	c.recent = kept
	if len(c.recent) >= BoardBurst {
		w := BoardWindow - now.Sub(c.recent[0])
		c.rateMu.Unlock()
		return w, ErrRateLimited
	}
	c.last[key] = now
	c.recent = append(c.recent, now)
	c.rateMu.Unlock()

	c.enqueue(fmt.Sprintf("💬 **%s** says: %s", escapeMarkdown(Clean(handle)), escapeMarkdown(text)),
		func(cfg config.DiscordConfig) bool { return cfg.UserMessagesOn() })
	return 0, nil
}

func (c *Client) send(j job) {
	body := map[string]any{
		"content": j.content,
		// Never ping anyone: @everyone, @here, roles and users stay text.
		"allowed_mentions": map[string]any{"parse": []string{}},
	}
	if j.username != "" {
		body["username"] = j.username
	}
	data, err := json.Marshal(body)
	if err != nil {
		slog.Warn("discord: encoding a post failed", "error", err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, j.url, bytes.NewReader(data))
	if err != nil {
		slog.Warn("discord: bad webhook URL in discord.json")
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "AXiS/3K BBS")
	resp, err := c.client.Do(req)
	if err != nil {
		slog.Warn("discord: post failed", "error", scrubURL(err, j.url))
		return
	}
	_ = resp.Body.Close()
	if resp.StatusCode >= 300 {
		slog.Warn("discord: webhook refused the post", "status", resp.StatusCode)
	}
}

// scrubURL removes the webhook URL, and its path (the secret token), from
// an error's text.
func scrubURL(err error, webhook string) string {
	msg := err.Error()
	var ue *url.Error
	if errors.As(err, &ue) {
		msg = ue.Err.Error()
		if ue.Err == nil {
			msg = "request failed"
		}
	}
	msg = strings.ReplaceAll(msg, webhook, "<webhook>")
	if p, perr := url.Parse(webhook); perr == nil {
		if p.Host != "" {
			msg = strings.ReplaceAll(msg, p.Host, "<discord>")
		}
		for _, part := range strings.Split(p.Path, "/") {
			if len(part) >= 16 {
				msg = strings.ReplaceAll(msg, part, "<secret>")
			}
		}
	}
	return msg
}

// Clean strips ANSI escape sequences, pipe colour codes and control
// characters from text bound for Discord, and collapses whitespace.
func Clean(s string) string {
	s = ansi.StripAnsi(s)
	s = stripPipeCodes(s)
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || r == '\r' {
			return ' '
		}
		if unicode.IsControl(r) || (r >= 0x7F && r <= 0x9F) {
			return -1
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}

// stripPipeCodes removes |XX colour codes and |!X cursor codes, and turns
// "||" into "|".
func stripPipeCodes(s string) string {
	stripped := string(ansi.ReplacePipeCodes([]byte(s)))
	// ReplacePipeCodes turns codes into ANSI escapes; drop those.
	return ansi.StripAnsi(stripped)
}

// escapeMarkdown escapes Discord markdown so a handle or message shows as
// typed.
func escapeMarkdown(s string) string {
	var b strings.Builder
	for _, r := range s {
		if strings.ContainsRune("\\*_~`|>[]()", r) {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return b.String()
}
