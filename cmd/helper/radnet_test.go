package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/message"
)

// radnetTestManager is a board with a flagged FIELD_REPORTS area, a flagged
// EMERGENCY area and an unflagged GENERAL area.
func radnetTestManager(t *testing.T) (*message.MessageManager, []*message.MessageArea) {
	t.Helper()
	tmp := t.TempDir()
	configDir, dataDir := filepath.Join(tmp, "configs"), filepath.Join(tmp, "data")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatal(err)
	}
	areas := `[
	 {"id":1,"position":1,"tag":"GENERAL","name":"General","base_path":"msgbases/general","area_type":"local"},
	 {"id":2,"position":2,"tag":"FIELD_REPORTS","name":"Field Reports","base_path":"msgbases/field","area_type":"local","radnet":true},
	 {"id":3,"position":3,"tag":"EMERGENCY","name":"Emergency Information","base_path":"msgbases/emerg","area_type":"local","radnet":true}]`
	if err := os.WriteFile(filepath.Join(configDir, "message_areas.json"), []byte(areas), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configDir, "config.json"), []byte(`{"boardName":"AXiS/JMSCNC"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	mm, _, flagged, err := openRadnetManager(configDir, dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = mm.Close() })
	return mm, flagged
}

func TestRadnetFlaggedAreasOnly(t *testing.T) {
	_, flagged := radnetTestManager(t)
	if len(flagged) != 2 || flagged[0].Tag != "FIELD_REPORTS" || flagged[1].Tag != "EMERGENCY" {
		t.Fatalf("flagged = %v", flagged)
	}
}

func TestRadnetRoundTrip(t *testing.T) {
	mm, flagged := radnetTestManager(t)
	field := flagged[0]
	if _, err := mm.Post(1, "Rev", "All", "local only", "never leaves", message.PostOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := mm.Post(field.ID, "Rev", "All", "|09LP-008 check", "river is up\r\x1b[0mbridge open", message.PostOptions{}); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	res, err := radnetExport(mm, "AXiS_JMSCNC", flagged, &out)
	if err != nil {
		t.Fatal(err)
	}
	if res.boards != 2 || res.posts != 1 {
		t.Fatalf("export = %+v", res)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	var head, board, post map[string]any
	for i, p := range []*map[string]any{&head, &board, &post} {
		if err := json.Unmarshal([]byte(lines[i]), p); err != nil {
			t.Fatal(err)
		}
	}
	if head["format"] != "radnet-bridge" || head["version"] != float64(1) || head["network"] != "axis" || head["records"] != float64(3) {
		t.Errorf("head = %v", head)
	}
	if board["origin"] != "axis:AXiS_JMSCNC:FIELD_REPORTS" || board["title"] != "Field Reports" {
		t.Errorf("board = %v", board)
	}
	if post["origin"] != "axis:AXiS_JMSCNC:FIELD_REPORTS.1" || post["title"] != "LP-008 check" ||
		post["body"] != "river is up\nbridge open" || post["author"] != "Rev" || post["parent"] != nil {
		t.Errorf("post = %v", post)
	}
	if strings.Contains(out.String(), "never leaves") {
		t.Error("an unflagged area was exported")
	}

	// RadNet sends back: our own post (skipped), a reply on our board, a post
	// on its own board titled like our Emergency area, one on a board we lack.
	bundle := strings.Join([]string{
		`{"format":"radnet-bridge","version":1,"network":"radnet","station":"st-1","records":6}`,
		`{"type":"board","origin":"axis:AXiS_JMSCNC:FIELD_REPORTS","title":"Field Reports","author":"AXiS_JMSCNC"}`,
		`{"type":"post","origin":"axis:AXiS_JMSCNC:FIELD_REPORTS.1","board":"axis:AXiS_JMSCNC:FIELD_REPORTS","parent":null,"author":"Rev","title":"LP-008 check","body":"x"}`,
		`{"type":"post","origin":"radnet:st-1:e1","board":"axis:AXiS_JMSCNC:FIELD_REPORTS","parent":null,"author":"Longwood","title":"Re: LP-008 – heard","body":"copy that ☃"}`,
		`{"type":"board","origin":"radnet:st-1:b2","title":"emergency information","author":"Longwood"}`,
		`{"type":"post","origin":"radnet:st-1:e2","board":"radnet:st-1:b2","parent":null,"author":"Longwood","title":"Shelter","body":"school gym"}`,
		`{"type":"post","origin":"radnet:st-1:e3","board":"radnet:st-1:b9","parent":null,"author":"Longwood","title":"Other","body":"y"}`,
	}, "\n") + "\n"
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	ir, err := radnetImport(mm, flagged, []byte(bundle), now, false)
	if err != nil {
		t.Fatal(err)
	}
	if ir.posts != 2 || ir.fromAxis != 1 || ir.noArea != 1 || ir.rejected != 0 || ir.perArea["FIELD_REPORTS"] != 1 || ir.perArea["EMERGENCY"] != 1 {
		t.Fatalf("import = %+v", ir)
	}
	m, err := mm.GetMessage(field.ID, 2)
	if err != nil {
		t.Fatal(err)
	}
	if m.From != "Longwood" || m.Subject != "Re: LP-008 – heard" || !strings.Contains(m.Body, "copy that ☃") ||
		!strings.Contains(m.Body, "[via radnet, unverified]") {
		t.Errorf("imported = %q %q %q", m.From, m.Subject, m.Body)
	}

	// A second import takes nothing; a second export does not send RadNet's posts back.
	ir, err = radnetImport(mm, flagged, []byte(bundle), now, false)
	if err != nil {
		t.Fatal(err)
	}
	if ir.posts != 0 || ir.duplicates != 2 {
		t.Errorf("second import = %+v", ir)
	}
	out.Reset()
	res, err = radnetExport(mm, "AXiS_JMSCNC", flagged, &out)
	if err != nil {
		t.Fatal(err)
	}
	if res.posts != 1 || res.skipped != 2 {
		t.Errorf("second export = %+v", res)
	}
}

// A RadNet reply to one of our posts, or to a RadNet post already here,
// threads under it; a parent in another area or not here is ignored.
func TestRadnetImportThreadsReplies(t *testing.T) {
	mm, flagged := radnetTestManager(t)
	field := flagged[0]
	if _, err := mm.Post(field.ID, "Rev", "All", "[TEST] First Contact", "reply please", message.PostOptions{}); err != nil {
		t.Fatal(err)
	}
	bundle := strings.Join([]string{
		`{"format":"radnet-bridge","version":1,"network":"radnet","station":"st-1","records":4}`,
		`{"type":"post","origin":"radnet:st-1:r1","board":"axis:AXiS_JMSCNC:FIELD_REPORTS","parent":"axis:AXiS_JMSCNC:FIELD_REPORTS.1","author":"Longwood","title":"Re: [TEST] First Contact","body":"woot"}`,
		`{"type":"post","origin":"radnet:st-1:r2","board":"axis:AXiS_JMSCNC:FIELD_REPORTS","parent":"radnet:st-1:r1","author":"Other","title":"Re: Re:","body":"me too"}`,
		`{"type":"post","origin":"radnet:st-1:r3","board":"axis:AXiS_JMSCNC:FIELD_REPORTS","parent":"axis:AXiS_JMSCNC:EMERGENCY.1","author":"Other","title":"wrong area","body":"x"}`,
		`{"type":"post","origin":"radnet:st-1:r4","board":"axis:AXiS_JMSCNC:FIELD_REPORTS","parent":"axis:AXiS_JMSCNC:FIELD_REPORTS.9","author":"Other","title":"gone","body":"x"}`,
	}, "\n") + "\n"
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

	dry, err := radnetImport(mm, flagged, []byte(bundle), now, true)
	if err != nil {
		t.Fatal(err)
	}
	if dry.posts != 4 || dry.threaded != 1 {
		t.Errorf("dry run = %+v", dry)
	}
	ir, err := radnetImport(mm, flagged, []byte(bundle), now, false)
	if err != nil {
		t.Fatal(err)
	}
	if ir.posts != 4 || ir.threaded != 2 {
		t.Fatalf("import = %+v", ir)
	}
	for num, want := range map[int]int{2: 1, 3: 2, 4: 0, 5: 0} {
		m, err := mm.GetMessage(field.ID, num)
		if err != nil {
			t.Fatal(err)
		}
		if m.ReplyToNum != want {
			t.Errorf("#%d %q replies to %d, want %d", num, m.Subject, m.ReplyToNum, want)
		}
	}
}

func TestRadnetImportRefusesBadHeader(t *testing.T) {
	mm, flagged := radnetTestManager(t)
	for _, b := range []string{"", `{"format":"radnet-bridge","version":2,"network":"radnet"}`, "nope"} {
		if _, err := radnetImport(mm, flagged, []byte(b), time.Now(), false); err == nil {
			t.Errorf("%q: no error", b)
		}
	}
}

func TestRadnetExchange(t *testing.T) {
	mm, flagged := radnetTestManager(t)
	dir := t.TempDir()
	inbox := filepath.Join(dir, "inbox")
	if err := os.MkdirAll(inbox, 0o755); err != nil {
		t.Fatal(err)
	}
	good := `{"format":"radnet-bridge","version":1,"network":"radnet","station":"st-1","records":2}
{"type":"board","origin":"radnet:st-1:b1","title":"Field Reports","author":"Longwood"}
{"type":"post","origin":"radnet:st-1:e1","board":"radnet:st-1:b1","parent":null,"author":"Longwood","title":"Gauge","body":"9 ft"}
`
	for name, body := range map[string]string{"a.jsonl": good, "b.jsonl": "not a bundle", "c.txt": good} {
		if err := os.WriteFile(filepath.Join(inbox, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2026, 12, 8, 4, 10, 0, 0, time.UTC)
	report, err := radnetExchange(mm, flagged, dir, "AXiS_JMSCNC", now)
	if err != nil {
		t.Fatal(err, report)
	}
	exists := func(p string) bool { _, err := os.Stat(filepath.Join(dir, p)); return err == nil }
	if !exists("inbox/done/20261208-041000-a.jsonl") || !exists("inbox/bad/20261208-041000-b.jsonl") ||
		!exists("inbox/c.txt") || exists("inbox/a.jsonl") || exists("inbox/b.jsonl") {
		t.Errorf("inbox not sorted: %v", report)
	}
	if n, _ := mm.GetMessageCountForArea(flagged[0].ID); n != 1 {
		t.Errorf("Field Reports has %d posts, want 1", n)
	}
	out, err := os.ReadFile(filepath.Join(dir, "outbox", "axis-AXiS_JMSCNC-20261208-041000.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"origin":"axis:AXiS_JMSCNC:FIELD_REPORTS"`) || strings.Contains(string(out), "radnet:st-1:e1") {
		t.Errorf("outbox = %s", out)
	}
	if latest, err := os.ReadFile(filepath.Join(dir, "outbox", "axis-latest.jsonl")); err != nil || !bytes.Equal(latest, out) {
		t.Errorf("axis-latest.jsonl = %d bytes, %v", len(latest), err)
	}
}

func TestRadnetPull(t *testing.T) {
	good := "{\"format\":\"radnet-bridge\",\"version\":1,\"network\":\"radnet\",\"station\":\"st-1\",\"records\":0}\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest.jsonl":
			_, _ = w.Write([]byte(good))
		case "/page":
			_, _ = w.Write([]byte("<html>not a bundle</html>"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	inbox := filepath.Join(t.TempDir(), "inbox")
	now := time.Date(2026, 12, 8, 4, 10, 0, 0, time.UTC)

	name, err := radnetPull(srv.Client(), srv.URL+"/latest.jsonl", inbox, now)
	if err != nil || name != "pull-20261208-041000.jsonl" {
		t.Fatalf("pull = %q, %v", name, err)
	}
	if b, _ := os.ReadFile(filepath.Join(inbox, name)); string(b) != good {
		t.Errorf("saved %q", b)
	}
	later := now.Add(time.Minute)
	for _, u := range []string{srv.URL + "/page", srv.URL + "/missing", "ftp://x/y", "nope"} {
		if _, err := radnetPull(srv.Client(), u, inbox, later); err == nil {
			t.Errorf("%s: no error", u)
		}
	}
	if files, _ := filepath.Glob(filepath.Join(inbox, "*")); len(files) != 1 {
		t.Errorf("inbox = %v", files)
	}
	if got := radnetURLLabel("https://u:secret@h.example/x.jsonl?k=1"); got != "https://h.example/x.jsonl" {
		t.Errorf("label = %q", got)
	}
}
