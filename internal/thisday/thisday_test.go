package thisday

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStarterDataCoversEveryDay(t *testing.T) {
	for m := time.January; m <= time.December; m++ {
		entries := Month("", m)
		if len(entries) == 0 {
			t.Fatalf("no starter data for %s", m)
		}
		days := map[int]bool{}
		for _, e := range entries {
			days[e.Day] = true
		}
		last := time.Date(2024, m+1, 0, 0, 0, 0, 0, time.UTC).Day()
		missing := 0
		for d := 1; d <= last; d++ {
			if !days[d] {
				missing++
			}
		}
		if missing > 0 {
			t.Errorf("%s: %d days with no entries", m, missing)
		}
	}
}

func TestForSplitsEventsAndBirths(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, Dir), 0o755); err != nil {
		t.Fatal(err)
	}
	data := "# comment\n\n20|E|1983|AXiS goes online\n20|B|-44|Somebody old\n20|E|1969|Earlier event\n21|E|2000|Not today\nbad line\n20|X|1999|bad kind\nxx|E|1999|bad day\n20|E|yy|bad year\n20|E|1999|   \n40|E|1999|day out of range\n"
	if err := os.WriteFile(filepath.Join(dir, Dir, "DEC.txt"), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	ev, bi := For(dir, time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC))
	if len(ev) != 2 || ev[0].Year != 1969 || ev[1].Text != "AXiS goes online" {
		t.Errorf("events = %+v", ev)
	}
	if len(bi) != 1 || YearString(bi[0].Year) != "44 BC" {
		t.Errorf("births = %+v", bi)
	}
	// Another month falls back to the starter data.
	ev2, _ := For(dir, time.Date(2026, 7, 20, 0, 0, 0, 0, time.UTC))
	if len(ev2) == 0 {
		t.Error("no starter events for July 20")
	}
}

func TestMonthFileAndYear(t *testing.T) {
	if MonthFile(time.September) != "SEP.txt" {
		t.Error(MonthFile(time.September))
	}
	if YearString(1984) != "1984" {
		t.Error(YearString(1984))
	}
	if got := Parse(strings.NewReader("")); got != nil {
		t.Errorf("empty parse = %v", got)
	}
}
