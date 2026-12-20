// Package thisday answers ViSiON/2's "This Day in History" (RUMORS.PAS,
// DATA\TODAY.<Mon>): famous birthdays and historical events for a calendar
// day.
//
// Each month is a text file named for its three-letter abbreviation
// (JAN.txt ... DEC.txt), one entry per line:
//
//	DD|E|YEAR|text    an event on day DD
//	DD|B|YEAR|text    someone born on day DD
//
// Blank lines and lines starting with # are skipped; a negative YEAR is BC.
// A sysop's own file in <data>/thisday/ replaces the shipped month of the
// same name, so a board can curate its own history (BBS lore, its callers'
// birthdays); otherwise the starter data built into the BBS is used.
package thisday

import (
	"bufio"
	"embed"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

//go:embed data/*.txt
var starter embed.FS

// Dir is the folder, under the data directory, that holds a board's own
// month files.
const Dir = "thisday"

// Entry is one line of a month file.
type Entry struct {
	Day  int
	Kind byte // 'E' event, 'B' birthday
	Year int
	Text string
}

// MonthFile is the file name for month m.
func MonthFile(m time.Month) string {
	return strings.ToUpper(m.String()[:3]) + ".txt"
}

// For returns the events and births for t's month and day, each oldest
// first. dataDir may be blank, which reads only the starter data.
func For(dataDir string, t time.Time) (events, births []Entry) {
	entries := Month(dataDir, t.Month())
	for _, e := range entries {
		if e.Day != t.Day() {
			continue
		}
		switch e.Kind {
		case 'E':
			events = append(events, e)
		case 'B':
			births = append(births, e)
		}
	}
	return events, births
}

// Month returns every entry for month m: the sysop's file when there is
// one, else the starter data.
func Month(dataDir string, m time.Month) []Entry {
	name := MonthFile(m)
	if dataDir != "" {
		if f, err := os.Open(filepath.Join(dataDir, Dir, name)); err == nil {
			defer func() { _ = f.Close() }()
			return Parse(f)
		}
	}
	f, err := starter.Open("data/" + name)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	return Parse(f)
}

// Parse reads month-file lines from r, skipping comments and lines that do
// not parse. Entries come back ordered by day, then year.
func Parse(r io.Reader) []Entry {
	var out []Entry
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "|", 4)
		if len(parts) != 4 {
			continue
		}
		day, err := strconv.Atoi(strings.TrimSpace(parts[0]))
		if err != nil || day < 1 || day > 31 {
			continue
		}
		kind := strings.ToUpper(strings.TrimSpace(parts[1]))
		if kind != "E" && kind != "B" {
			continue
		}
		year, err := strconv.Atoi(strings.TrimSpace(parts[2]))
		if err != nil {
			continue
		}
		text := strings.TrimSpace(parts[3])
		if text == "" {
			continue
		}
		out = append(out, Entry{Day: day, Kind: kind[0], Year: year, Text: text})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Day != out[j].Day {
			return out[i].Day < out[j].Day
		}
		return out[i].Year < out[j].Year
	})
	return out
}

// YearString formats a year, with BC for negative years.
func YearString(y int) string {
	if y < 0 {
		return strconv.Itoa(-y) + " BC"
	}
	return strconv.Itoa(y)
}
