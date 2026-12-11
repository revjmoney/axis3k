package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/admin"
)

func TestAlertTextKeepsCallerDetailsOut(t *testing.T) {
	cases := []struct {
		e    admin.Event
		want string
	}{
		{admin.Event{Type: admin.EventUserNew, NodeID: 2, Handle: "Zorro", Message: "from 8.8.8.8"}, "New user signed up (node 2)"},
		{admin.Event{Type: admin.EventPage, NodeID: 1, Handle: "Zorro", Message: "help me"}, "A caller is paging the sysop (node 1)"},
		{admin.Event{Type: admin.EventSchedFailed, Message: "nightly_backup: exit 1"}, "Timed event failed: nightly_backup"},
		{admin.Event{Type: admin.EventBoardError, Message: "panic at 1.2.3.4"}, "Board error: check the log"},
	}
	for _, c := range cases {
		got, ok := alertText(c.e)
		if !ok || got != c.want {
			t.Errorf("%s: %q, %v; want %q", c.e.Type, got, ok, c.want)
		}
	}
	if _, ok := alertText(admin.Event{Type: admin.EventCallerConnected}); ok {
		t.Error("a caller connecting is not an alert")
	}
}

func TestPostAlert(t *testing.T) {
	got := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		got <- r.Header.Get("Title") + "|" + string(b)
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	postAlert(ctx, srv.Client(), srv.URL, "AXiS/JMSCNC", "New user signed up")
	if s := <-got; !strings.HasPrefix(s, "AXiS/JMSCNC|New user signed up") {
		t.Errorf("posted %q", s)
	}
}
