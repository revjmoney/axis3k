package discord

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
)

func TestCleanStripsControlAndPipeCodes(t *testing.T) {
	got := Clean("\x1b[31mHi\x1b[0m |12there|07\r\nfriend\x07")
	if strings.Contains(got, "\x1b") || strings.Contains(got, "|12") || strings.Contains(got, "\n") {
		t.Errorf("Clean left codes: %q", got)
	}
	if !strings.Contains(got, "Hi") || !strings.Contains(got, "there") || !strings.Contains(got, "friend") {
		t.Errorf("Clean dropped text: %q", got)
	}
}

func TestPostUserMessageSendsCleanTextWithoutMentions(t *testing.T) {
	got := make(chan map[string]any, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		got <- m
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	c := New(config.DiscordConfig{Enabled: true, WebhookURL: srv.URL})
	if _, err := c.PostUserMessage("Bob", "|12Hello\x1b[0m @everyone"); err != nil {
		t.Fatalf("PostUserMessage: %v", err)
	}
	select {
	case m := <-got:
		content, _ := m["content"].(string)
		if !strings.Contains(content, "Bob") || !strings.Contains(content, "Hello") || strings.Contains(content, "|12") {
			t.Errorf("content = %q", content)
		}
		am, _ := m["allowed_mentions"].(map[string]any)
		if p, ok := am["parse"].([]any); !ok || len(p) != 0 {
			t.Errorf("allowed_mentions = %v, want no parsing", m["allowed_mentions"])
		}
	case <-time.After(5 * time.Second):
		t.Fatal("webhook was not called")
	}
}

func TestInactiveWebhookPostsNothing(t *testing.T) {
	c := New(config.DiscordConfig{Enabled: false, WebhookURL: "http://127.0.0.1:1"})
	c.AnnounceLogin("Bob", 1, false)
	if c.UserMessagesAllowed() {
		t.Error("user messages allowed while disabled")
	}
	if _, err := c.PostUserMessage("Bob", "hi"); err == nil {
		t.Error("PostUserMessage succeeded while disabled")
	}
}
