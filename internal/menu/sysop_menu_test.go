package menu

import (
	"bytes"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/admin"
	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
)

func TestSysopRunnablesRegistered(t *testing.T) {
	for _, name := range []string{
		"SYSOPEDITOR", "SYSOPCHPASS", "SYSOPTOOL", "SYSOPNODES", "SYSOPKICK",
		"SYSOPSNOOP", "SYSOPPAGES", "SYSOPALERTS", "SYSOPEVENTS", "SYSOPDOCTOR",
		"SYSOPDOCTORFIX", "SYSOPLOGS", "SYSOPRELOAD", "SYSOPFILEIMPORT", "SYSOPZIPLAB",
	} {
		if !IsKnownRunnableTarget(name) {
			t.Errorf("RUN:%s is not registered", name)
		}
	}
	for _, key := range []string{"config", "ue", "strings", "menuedit", "flagedit"} {
		if _, ok := sysopEditors[key]; !ok {
			t.Errorf("SYSOPEDITOR %s missing", key)
		}
	}
	for _, key := range []string{"radnet", "v3mail-fix", "axisimport-users", "axisimport-msgs", "sshkeys"} {
		if _, ok := sysopToolKeys[key]; !ok {
			t.Errorf("SYSOPTOOL %s missing", key)
		}
	}
}

func TestTeaOutputCP437(t *testing.T) {
	var buf bytes.Buffer
	w := newTeaOutputWriter(&buf, ansi.OutputModeCP437)
	// A box corner split across writes, an escape split across writes, and
	// bare LF line ends.
	parts := [][]byte{
		[]byte("\x1b[3"), []byte("1m"), []byte("\xe2\x94"), []byte("\x8c"),
		[]byte("\xe2\x94\x80\n"), []byte("ok\r\n"),
	}
	for _, p := range parts {
		if n, err := w.Write(p); err != nil || n != len(p) {
			t.Fatalf("Write(%q) = %d, %v", p, n, err)
		}
	}
	w.Flush()
	want := []byte("\x1b[31m\xda\xc4\r\nok\r\n")
	if !bytes.Equal(buf.Bytes(), want) {
		t.Errorf("got %q\nwant %q", buf.Bytes(), want)
	}
}

func TestTeaOutputUTF8KeepsRunes(t *testing.T) {
	var buf bytes.Buffer
	w := newTeaOutputWriter(&buf, ansi.OutputModeUTF8)
	if _, err := w.Write([]byte("\u250c\u2500\nx")); err != nil {
		t.Fatal(err)
	}
	w.Flush()
	if got := buf.String(); got != "\u250c\u2500\r\nx" {
		t.Errorf("got %q", got)
	}
}

func TestPendingPages(t *testing.T) {
	t0 := time.Date(2026, 12, 19, 21, 0, 0, 0, time.UTC)
	events := []admin.Event{
		{Time: t0, Type: admin.EventPage, NodeID: 2, Handle: "zed", Message: "help"},
		{Time: t0.Add(time.Minute), Type: admin.EventPage, NodeID: 3, Handle: "amy", Message: "hi"},
		{Time: t0.Add(2 * time.Minute), Type: admin.EventPageCleared, NodeID: 3},
		{Time: t0.Add(3 * time.Minute), Type: admin.EventPage, NodeID: 4, Handle: "bob"},
		{Time: t0.Add(4 * time.Minute), Type: admin.EventPage, NodeID: 5, Handle: "gone"},
		{Time: t0.Add(5 * time.Minute), Type: admin.EventCallerDisconnected, NodeID: 5},
		{Time: t0.Add(6 * time.Minute), Type: admin.EventPage, NodeID: 6, Handle: "offline"},
	}
	nodes := []admin.NodeState{{NodeID: 2}, {NodeID: 3}, {NodeID: 4}, {NodeID: 5}}
	got := pendingPages(events, nodes)
	if len(got) != 2 || got[0].NodeID != 2 || got[1].NodeID != 4 {
		t.Errorf("pending pages = %+v", got)
	}
}

func TestSysopTextHelpers(t *testing.T) {
	if got := sysopSafe("a|15b"); got == "a|15b" {
		t.Errorf("sysopSafe left a pipe code: %q", got)
	}
	if got := fitText("ABCDEFGHIJ", 5); len([]rune(got)) > 5 {
		t.Errorf("fitText = %q", got)
	}
	if got := shortDuration(90 * time.Second); got == "" {
		t.Error("shortDuration is empty")
	}
}
