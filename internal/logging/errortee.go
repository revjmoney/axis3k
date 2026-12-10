package logging

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// errorTee passes every record on to the next handler and, for ERROR
// records, also calls notify with the message (AXiS/3K: the WFC's board
// error alert). The same message notifies at most once per every.
type errorTee struct {
	slog.Handler
	st *teeState
}

type teeState struct {
	notify func(string)
	every  time.Duration
	mu     sync.Mutex
	last   map[string]time.Time
}

// maxAlertRunes caps the message passed to notify.
const maxAlertRunes = 120

// NewErrorTee wraps next so ERROR records also reach notify, rate limited
// per message.
func NewErrorTee(next slog.Handler, notify func(msg string), every time.Duration) slog.Handler {
	return &errorTee{Handler: next, st: &teeState{notify: notify, every: every, last: map[string]time.Time{}}}
}

func (t *errorTee) Handle(ctx context.Context, r slog.Record) error {
	if r.Level >= slog.LevelError && t.st.notify != nil {
		msg := r.Message
		if rs := []rune(msg); len(rs) > maxAlertRunes {
			msg = string(rs[:maxAlertRunes])
		}
		now := time.Now()
		t.st.mu.Lock()
		at, seen := t.st.last[msg]
		send := !seen || now.Sub(at) >= t.st.every
		if send {
			t.st.last[msg] = now
			if len(t.st.last) > 1000 {
				t.st.last = map[string]time.Time{msg: now}
			}
		}
		t.st.mu.Unlock()
		if send {
			t.st.notify(msg)
		}
	}
	return t.Handler.Handle(ctx, r)
}

func (t *errorTee) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &errorTee{Handler: t.Handler.WithAttrs(attrs), st: t.st}
}

func (t *errorTee) WithGroup(name string) slog.Handler {
	return &errorTee{Handler: t.Handler.WithGroup(name), st: t.st}
}
