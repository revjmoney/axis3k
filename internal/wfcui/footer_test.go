package wfcui

import (
	"strings"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/admin"
)

// fullConsole is a sysop console with every feature on: tools, local
// login, write access. Its key bar is the longest the WFC ever shows.
func fullConsole(w, h int) Model {
	var opened string
	m := makeModel(Options{
		Tools:      fakeTools(&opened),
		LocalLogin: func(w, h int) (*admin.ShellSession, error) { return nil, nil },
	}, w, h)
	m.snapshot = mockupSnapshot(m.now())
	return m
}

var everyListKey = []string{
	"select", "[TAB] view", "scroll", "[ENTER] details", "[K] kick", "[S] snoop",
	"[P] pages", "[T] tools", "[A] alerts", "[L] local", "[R] refresh", "[Q] quit",
}

// TestKeyBarShowsEveryKey: at the sizes sysops really run (80x25 minimum,
// Rev's 100x34 window, a wide 200x60) the bottom of the list screen names
// every key the console answers to, with none cut off.
func TestKeyBarShowsEveryKey(t *testing.T) {
	for _, size := range [][2]int{{80, 25}, {100, 34}, {200, 60}} {
		m := fullConsole(size[0], size[1])
		r := rows(m.View())
		bar := r[len(r)-2] + "\n" + r[len(r)-1]
		for _, k := range everyListKey {
			if !strings.Contains(bar, k) {
				t.Errorf("%dx%d key bar is missing %q:\n%s", size[0], size[1], k, bar)
			}
		}
	}
}

// TestKeyBarRowsDependOnWidthOnly: the bar never changes height with mode
// or callers, so the lower box does not jump when a status line flashes.
func TestKeyBarRowsDependOnWidthOnly(t *testing.T) {
	if n := barRowsFor(200); n != 1 {
		t.Errorf("200 cols: %d bar rows, want 1", n)
	}
	for _, w := range []int{80, 100} {
		if n := barRowsFor(w); n != 2 {
			t.Errorf("%d cols: %d bar rows, want 2", w, n)
		}
	}
	m := fullConsole(100, 34)
	before := m.lowerRows()
	m.status = "Saved"
	if m.lowerRows() != before {
		t.Error("lower box height changed with a status line")
	}
	if g := layout(100, 34, 1, 2); g.cmdY != 32 || g.eventY+boxChrome+g.eventRows != 32 {
		t.Errorf("100x34 with a 2-row bar: %+v", g)
	}
}

// TestKeyBarHidesKeysThatDoNotWork: read-only and featureless consoles do
// not advertise tools, local login, kick or snoop.
func TestKeyBarHidesKeysThatDoNotWork(t *testing.T) {
	m := makeModel(Options{}, 100, 34)
	m.snapshot = mockupSnapshot(m.now())
	r := rows(m.View())
	bar := r[len(r)-2] + r[len(r)-1]
	for _, k := range []string{"[T] tools", "[L] local"} {
		if strings.Contains(bar, k) {
			t.Errorf("console without that feature shows %q: %s", k, bar)
		}
	}
	ro := fullConsole(100, 34)
	ro.opts.ReadOnly = true
	r = rows(ro.View())
	bar = r[len(r)-2] + r[len(r)-1]
	for _, k := range []string{"[T] tools", "[L] local", "[K] kick", "[S] snoop"} {
		if strings.Contains(bar, k) {
			t.Errorf("read-only console shows %q: %s", k, bar)
		}
	}
}
