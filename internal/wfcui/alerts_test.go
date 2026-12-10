package wfcui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ViSiON-3/vision-3-bbs/internal/admin"
)

func TestAlertForBellRules(t *testing.T) {
	cases := []struct {
		typ  admin.EventType
		bell bool
		want string
	}{
		{admin.EventPage, true, "Page"},
		{admin.EventUserNew, true, "New user"},
		{admin.EventFeedback, true, "Feedback"},
		{admin.EventSchedFailed, true, "Event failed"},
		{admin.EventFileUpload, false, "Upload"},
		{admin.EventDoorStart, false, "door"},
		{admin.EventDoorEnd, false, "left"},
		{admin.EventBoardError, false, "Board error"},
	}
	for _, c := range cases {
		text, bell, ok := alertFor(admin.Event{Type: c.typ, NodeID: 2, Handle: "Zed", Message: "x\x1b[2J"})
		if !ok {
			t.Errorf("%s: not an alert", c.typ)
			continue
		}
		if bell != c.bell {
			t.Errorf("%s: bell = %v, want %v", c.typ, bell, c.bell)
		}
		if !strings.Contains(text, c.want) {
			t.Errorf("%s: text %q lacks %q", c.typ, text, c.want)
		}
		if strings.Contains(text, "\x1b") {
			t.Errorf("%s: text not sanitized: %q", c.typ, text)
		}
	}
	for _, typ := range []admin.EventType{admin.EventMenuChanged, admin.EventCallerConnected, admin.EventActivityChanged} {
		if _, _, ok := alertFor(admin.Event{Type: typ}); ok {
			t.Errorf("%s should not be an alert", typ)
		}
	}
}

// alertModel is a connected console that counts bells.
func alertModel(t *testing.T) (Model, *clock, *int) {
	t.Helper()
	rings := new(int)
	opts := Options{}
	opts.bell = func() { *rings++ }
	m, ck := newTestModel(newFakeClient(), opts)
	return m, ck, rings
}

func sendEvent(t *testing.T, m Model, ev admin.Event) Model {
	t.Helper()
	m, cmd := update(t, m, eventMsg{connID: m.connID, ch: make(chan admin.Event), ev: ev, ok: true})
	return run(t, m, cmd)
}

func TestBannerOverSub(t *testing.T) {
	m, ck, rings := alertModel(t)
	m, _, _ = openFake(t, m)
	m = sendEvent(t, m, admin.Event{Type: admin.EventUserNew, Handle: "Zed", Time: ck.t})
	lines := strings.Split(m.View(), "\n")
	if last := lines[len(lines)-1]; !strings.Contains(last, "New user: Zed") {
		t.Errorf("last row = %q, want the banner", last)
	}
	if *rings != 1 {
		t.Errorf("bells = %d, want 1", *rings)
	}
	ck.t = ck.t.Add(9 * time.Second)
	lines = strings.Split(m.View(), "\n")
	if strings.Contains(lines[len(lines)-1], "New user") {
		t.Error("banner still up after 8 s")
	}
}

func TestReplayNoBell(t *testing.T) {
	m, ck, rings := alertModel(t)
	m = sendEvent(t, m, admin.Event{Type: admin.EventUserNew, Handle: "Old", Time: ck.t.Add(-10 * time.Minute)})
	if *rings != 0 {
		t.Errorf("replayed event rang %d times", *rings)
	}
	if len(m.alerts) != 1 {
		t.Errorf("replayed alert not listed: %d", len(m.alerts))
	}
	if strings.Contains(m.View(), "New user: Old") && m.bannerOn() {
		t.Error("replayed event raised a banner")
	}
}

func TestUploadNoBell(t *testing.T) {
	m, ck, rings := alertModel(t)
	m = sendEvent(t, m, admin.Event{Type: admin.EventFileUpload, Handle: "Zed", Message: "a.zip (1 KB) to UTIL", Time: ck.t})
	if *rings != 0 {
		t.Errorf("upload rang %d times", *rings)
	}
	if !strings.Contains(m.View(), "Upload by Zed") {
		t.Error("upload banner missing")
	}
}

func TestAlertsKeyMarksRead(t *testing.T) {
	m, ck, _ := alertModel(t)
	m = sendEvent(t, m, admin.Event{Type: admin.EventUserNew, Handle: "Zed", Time: ck.t})
	m = sendEvent(t, m, admin.Event{Type: admin.EventFeedback, Handle: "Amy", Message: "mail to Rev: hi", Time: ck.t})
	if m.unreadAlerts() != 2 {
		t.Fatalf("unread = %d", m.unreadAlerts())
	}
	ck.t = ck.t.Add(10 * time.Second)
	m, _ = update(t, m, keyRune('a'))
	if m.mode != modeAlerts {
		t.Fatal("A did not open the alert list")
	}
	v := m.View()
	if i, j := strings.Index(v, "Feedback from Amy"), strings.Index(v, "New user: Zed"); i < 0 || j < 0 || i > j {
		t.Errorf("list not newest first:\n%s", v)
	}
	m, _ = update(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.mode != modeList || m.unreadAlerts() != 0 {
		t.Errorf("mode %v unread %d after leaving", m.mode, m.unreadAlerts())
	}
}

func TestStatsSchema3(t *testing.T) {
	for _, w := range []int{80, 132} {
		m, _ := newTestModel(newFakeClient(), Options{})
		m.width = w
		snap := &admin.SystemSnapshot{Schema: 3, Counters: admin.Counters{TotalUsers: 9, CallsToday: 3, NewUsers: 1, MailWaiting: 0,
			UploadsToday: 4, DownloadsToday: 7, FeedbackWaiting: 2, LastCaller: "Zed"}}
		m, _ = update(t, m, snapshotMsg{connID: m.connID, snap: snap})
		row := strings.Split(m.View(), "\n")[statsY]
		if w == 132 && (!strings.Contains(row, "UL: 4") || !strings.Contains(row, "Zed")) {
			t.Errorf("132 wide stats = %q", row)
		}
		if w == 80 && !strings.Contains(row, "Calls") {
			t.Errorf("80 wide lost the old counters: %q", row)
		}
	}
}

func TestOldDaemonNoNewCounters(t *testing.T) {
	m, _ := newTestModel(newFakeClient(), Options{})
	m.width = 132
	m, _ = update(t, m, snapshotMsg{connID: m.connID, snap: &admin.SystemSnapshot{Schema: 2}})
	if row := strings.Split(m.View(), "\n")[statsY]; strings.Contains(row, "Uploads") {
		t.Errorf("schema 2 shows new counters: %q", row)
	}
}

func TestReconnectReplayNoDuplicateAlert(t *testing.T) {
	m, ck, rings := alertModel(t)
	ev := admin.Event{Type: admin.EventUserNew, Handle: "Zed", Time: ck.t}
	m = sendEvent(t, m, ev)
	m = sendEvent(t, m, ev) // the ring buffer replayed after a reconnect
	if len(m.alerts) != 1 || *rings != 1 {
		t.Errorf("alerts %d rings %d after replay; want 1 and 1", len(m.alerts), *rings)
	}
}
