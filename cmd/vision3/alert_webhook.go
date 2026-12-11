package main

// AXiS/3K: sysop alerts to a phone. When alertWebhookURL is set, the alerts
// the WFC shows (a new user, a sysop page, feedback, an upload, a board
// error, a failed timed event) are also POSTed there as one line of plain
// text, the way ntfy (https://ntfy.sh, or a self-hosted copy) takes them:
// subscribe to the topic in the ntfy app and they arrive as notifications.
// Any service that accepts a plain-text POST works.
//
// The text names what happened and the node, never a caller's handle,
// address or message: a notification service is a third party, and an ntfy
// topic can be read by anyone who guesses its name.

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/admin"
)

// alertBurst caps how many alerts are sent in alertWindow, so a flood of
// signups or errors can't run up a service's limits.
const (
	alertBurst  = 20
	alertWindow = time.Hour
)

// alertText returns the notification line for an event, or false when the
// event isn't an alert.
func alertText(e admin.Event) (string, bool) {
	node := ""
	if e.NodeID > 0 {
		node = fmt.Sprintf(" (node %d)", e.NodeID)
	}
	switch e.Type {
	case admin.EventUserNew:
		return "New user signed up" + node, true
	case admin.EventPage:
		return "A caller is paging the sysop" + node, true
	case admin.EventFeedback:
		return "New feedback to the sysop" + node, true
	case admin.EventFileUpload:
		return "New file uploaded" + node, true
	case admin.EventBoardError:
		return "Board error: check the log", true
	case admin.EventSchedFailed:
		// The message starts with the event's id from events.json.
		id, _, _ := strings.Cut(e.Message, ":")
		return "Timed event failed: " + strings.TrimSpace(id), true
	}
	return "", false
}

// runAlertWebhook forwards alerts from srv to url until ctx ends. Events
// from before it started (the replayed history) are skipped.
func runAlertWebhook(ctx context.Context, srv *admin.Server, url, boardName string) {
	started := time.Now()
	client := &http.Client{Timeout: 10 * time.Second}
	var sent []time.Time
	for e := range srv.Subscribe(ctx) {
		if e.Time.Before(started) {
			continue
		}
		text, ok := alertText(e)
		if !ok {
			continue
		}
		now := time.Now()
		for len(sent) > 0 && now.Sub(sent[0]) > alertWindow {
			sent = sent[1:]
		}
		if len(sent) >= alertBurst {
			slog.Warn("alert webhook: too many alerts this hour, dropping", "alert", text)
			continue
		}
		sent = append(sent, now)
		postAlert(ctx, client, url, boardName, text)
	}
}

func postAlert(ctx context.Context, client *http.Client, url, title, text string) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(text))
	if err != nil {
		slog.Error("alert webhook: bad URL", "error", err)
		return
	}
	req.Header.Set("Content-Type", "text/plain; charset=utf-8")
	if title != "" {
		req.Header.Set("Title", title)
	}
	resp, err := client.Do(req)
	if err != nil {
		slog.Warn("alert webhook: send failed", "error", err)
		return
	}
	_ = resp.Body.Close()
	if resp.StatusCode >= 300 {
		slog.Warn("alert webhook: service refused the alert", "status", resp.StatusCode)
	}
}
