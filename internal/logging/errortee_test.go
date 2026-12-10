package logging

import (
	"context"
	"log/slog"
	"testing"
	"time"
)

func TestErrorTeeRateLimit(t *testing.T) {
	var got []string
	h := NewErrorTee(slog.NewTextHandler(discard{}, nil), func(msg string) { got = append(got, msg) }, time.Minute)
	l := slog.New(h)
	l.Error("disk full", "path", "/x")
	l.Error("disk full", "path", "/y")
	l.Warn("just a warning")
	l.Error("other failure")
	if len(got) != 2 || got[0] != "disk full" || got[1] != "other failure" {
		t.Errorf("notified %q; want [disk full other failure]", got)
	}
	long := make([]byte, 300)
	for i := range long {
		long[i] = 'a'
	}
	l.Error(string(long))
	if n := len([]rune(got[len(got)-1])); n > 120 {
		t.Errorf("long message %d runes, want at most 120", n)
	}
	// With attributes added, the tee still sees records.
	l.With("k", "v").WithGroup("g").Error("grouped")
	if got[len(got)-1] != "grouped" {
		t.Errorf("WithAttrs/WithGroup lost the tee: %q", got)
	}
	_ = context.Background()
}

type discard struct{}

func (discard) Write(p []byte) (int, error) { return len(p), nil }
