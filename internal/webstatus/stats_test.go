package webstatus

import (
	"strings"
	"testing"
)

func TestStatsTokensSanitizesAndHidesPrivate(t *testing.T) {
	// A caller-controlled handle with markup and control bytes, plus private
	// fields that must never reach the public page.
	snap := []byte(`{"ts":1,"board":{"total_calls":88,"calls_today":2,` +
		`"last_caller":{"handle":"<b>Ev\u001bil</b>&\"","from":"x@y"}},` +
		`"net":{"mac":"de:ad:be:ef","ip":"10.0.0.9"},"bbs":{"pid":42}}`)
	tok := StatsTokens(snap)
	if strings.ContainsAny(tok["LASTCALLER"], "<>&\"@\x1b") {
		t.Fatalf("handle not sanitized: %q", tok["LASTCALLER"])
	}
	if tok["CALLS"] != "88" {
		t.Fatalf("CALLS = %q, want 88", tok["CALLS"])
	}
	for _, k := range []string{"MAC", "IP", "PID"} {
		if _, ok := tok[k]; ok {
			t.Fatalf("private field %q exposed on the public page", k)
		}
	}
}

func TestStatsPageRendersTabAndEscapes(t *testing.T) {
	tok := StatsTokens([]byte(`{"ts":1,"board":{"last_caller":{"handle":"ok"}}}`))
	// Inject raw markup through the template itself to prove the render escapes.
	tmpl := FillTemplate([]byte("\x1b[0mcaller @LASTCALLER@ <script>x</script>\r\n"), tok)
	html, err := StatsPage("Test BBS", tmpl, Info{Host: "h", TelnetPort: 23, StatsTab: true})
	if err != nil {
		t.Fatal(err)
	}
	s := string(html)
	if !strings.Contains(s, `href="/stats"`) {
		t.Fatal("STATS tab link missing from the menubar")
	}
	if strings.Contains(s, "<script>x</script>") {
		t.Fatal("raw markup reached the page unescaped")
	}
}

func TestStatsTokensEmptySnapshot(t *testing.T) {
	if StatsTokens(nil)["AGE"] != "-" {
		t.Fatal("empty snapshot should still yield a renderable token map")
	}
	if StatsTokens([]byte("not json"))["AGE"] != "-" {
		t.Fatal("bad json should not panic and should return AGE -")
	}
}
