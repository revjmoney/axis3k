package webstatus

import (
	"strings"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/admin"
)

func snap(now time.Time, nodes ...admin.NodeState) *admin.SystemSnapshot {
	return &admin.SystemSnapshot{
		Time: now, SystemName: "AXiS/JMSCNC", Nodes: nodes,
		Counters: admin.Counters{TotalUsers: 9, CallsToday: 3},
	}
}

func TestPageShowsCallersAndHowToCall(t *testing.T) {
	now := time.Date(2026, 12, 10, 1, 0, 0, 0, time.UTC)
	s := snap(now,
		admin.NodeState{NodeID: 1, Status: admin.StatusOnline, Handle: "J0hnny A1pha", Activity: "Playing L.O.R.D", RemoteAddr: "108.216.156.236:5555", ConnectedAt: now.Add(-12 * time.Minute)},
		admin.NodeState{NodeID: 2, Status: admin.StatusInMenu, Handle: "Ghost", Invisible: true, RemoteAddr: "10.0.0.9:1"},
		admin.NodeState{NodeID: 3, Status: admin.StatusLogin, RemoteAddr: "45.33.32.156:2"},
		admin.NodeState{NodeID: 4, Status: admin.StatusInMenu, Handle: "<script>x</script>", CurrentMenu: "MAIN", ConnectedAt: now.Add(-2 * time.Hour)},
	)
	b, err := Page(s, Info{Host: "axisunderground.hopto.org", TelnetPort: 2322, SSHPort: 2332})
	if err != nil {
		t.Fatal(err)
	}
	p := string(b)
	for _, want := range []string{"AXiS/JMSCNC", "J0hnny A1pha", "Playing L.O.R.D", "12m",
		"telnet://axisunderground.hopto.org:2322", "2332", "Total users", "9", "Calls today",
		"&lt;script&gt;x&lt;/script&gt;", "2h0m", `http-equiv="refresh"`} {
		if !strings.Contains(p, want) {
			t.Errorf("page is missing %q", want)
		}
	}
	for _, bad := range []string{"Ghost", "108.216", "45.33.32", "10.0.0.9", "<script>x"} {
		if strings.Contains(p, bad) {
			t.Errorf("page leaks %q", bad)
		}
	}
}

func TestPageEmptyBoardAndNoSSH(t *testing.T) {
	b, err := Page(snap(time.Now()), Info{Host: "bbs.example", TelnetPort: 23})
	if err != nil {
		t.Fatal(err)
	}
	p := string(b)
	if !strings.Contains(p, "Nobody online right now") || strings.Contains(p, "SSH") {
		t.Errorf("empty board / no SSH page wrong:\n%s", p)
	}
	if !strings.Contains(p, "telnet://bbs.example:23") {
		t.Error("telnet link missing")
	}
}

func TestHostFromHeader(t *testing.T) {
	cases := map[string]string{
		"axisunderground.hopto.org:2322": "axisunderground.hopto.org",
		"192.168.1.162:2322":             "192.168.1.162",
		"Example.COM":                    "Example.COM",
		"[::1]:2322":                     "",
		"evil\"><script>:2322":           "",
		"":                               "",
	}
	for in, want := range cases {
		if got := HostFromHeader(in); got != want {
			t.Errorf("HostFromHeader(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestPageWithoutHostStillSaysPort(t *testing.T) {
	b, err := Page(snap(time.Now()), Info{TelnetPort: 2322})
	if err != nil {
		t.Fatal(err)
	}
	if p := string(b); strings.Contains(p, "telnet://:") || !strings.Contains(p, "2322") {
		t.Errorf("no-host page wrong:\n%s", p)
	}
}

func TestPagesHaveTabs(t *testing.T) {
	b, err := Page(snap(time.Now()), Info{Host: "bbs.example", TelnetPort: 23, WeatherTab: "MYRTLE BEACH WEATHER"})
	if err != nil {
		t.Fatal(err)
	}
	out := string(b)
	for _, want := range []string{`href="/weather"`, "MYRTLE BEACH WEATHER", `href="/"`, "BBS STATUS"} {
		if !strings.Contains(out, want) {
			t.Errorf("status page is missing %q", want)
		}
	}
	plain, _ := Page(snap(time.Now()), Info{Host: "bbs.example", TelnetPort: 23})
	if strings.Contains(string(plain), "/weather") {
		t.Error("no weather tab configured, but the page links one")
	}
}

func TestWeatherPage(t *testing.T) {
	scr := []byte("\x1b[2J\x1b[H\x1b[1;33mSUN\x1b[3;48H\x1b[1;37mMyrtle Beach, SC<b>")
	b, err := WeatherPage("AXiS/JMSCNC", scr, Info{Host: "bbs.example", TelnetPort: 23, WeatherTab: "MYRTLE BEACH WEATHER"})
	if err != nil {
		t.Fatal(err)
	}
	out := string(b)
	for _, want := range []string{"SUN", "Myrtle Beach, SC&lt;b&gt;", `href="/"`, `href="/weather"`, "telnet bbs.example:23", `class="scr"`} {
		if !strings.Contains(out, want) {
			t.Errorf("weather page is missing %q", want)
		}
	}
	none, err := WeatherPage("AXiS/JMSCNC", nil, Info{TelnetPort: 23, WeatherTab: "MYRTLE BEACH WEATHER"})
	if err != nil || !strings.Contains(string(none), "not available") {
		t.Errorf("no report: %v %q", err, none)
	}
}
