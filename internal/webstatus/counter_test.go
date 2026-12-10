package webstatus

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCounterCountsVisitorsNotRefreshes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "visitors.txt")
	c := NewCounter(path)
	now := time.Date(2026, 12, 10, 1, 0, 0, 0, time.UTC)
	if n := c.Hit("1.2.3.4", now); n != 1 {
		t.Fatalf("first visit = %d, want 1", n)
	}
	if n := c.Hit("1.2.3.4", now.Add(30*time.Second)); n != 1 {
		t.Errorf("refresh 30s later counted: %d", n)
	}
	if n := c.Hit("5.6.7.8", now.Add(time.Minute)); n != 2 {
		t.Errorf("second visitor = %d, want 2", n)
	}
	if n := c.Hit("1.2.3.4", now.Add(45*time.Minute)); n != 3 {
		t.Errorf("same caller back after 45m = %d, want 3", n)
	}
	// the count survives a restart; the addresses do not
	if n := NewCounter(path).Hit("1.2.3.4", now.Add(46*time.Minute)); n != 4 {
		t.Errorf("after reload = %d, want 4", n)
	}
}

func TestPageShowsVisitorCounterAndCenteredScreen(t *testing.T) {
	b, err := Page(snap(time.Now()), Info{Host: "bbs.example", TelnetPort: 2322, Visitors: 42})
	if err != nil {
		t.Fatal(err)
	}
	p := string(b)
	for _, want := range []string{"Visitors", ">0<", ">4<", ">2<", "╔", "╝", `class="scr"`} {
		if !strings.Contains(p, want) {
			t.Errorf("page is missing %q", want)
		}
	}
}
