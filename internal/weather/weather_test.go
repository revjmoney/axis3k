package weather

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const sample = `{"latitude":33.700768,"longitude":-78.89445,"utc_offset_seconds":-18000,"timezone":"America/New_York",
"current":{"time":"2026-12-10T02:45","interval":900,"temperature_2m":47.7,"relative_humidity_2m":95,"apparent_temperature":45.9,"is_day":0,"weather_code":53,"wind_speed_10m":2.2,"wind_direction_10m":327},
"daily":{"time":["2026-12-10","2026-12-11","2026-12-12","2026-12-13"],"weather_code":[63,1,3,80],"temperature_2m_max":[53.4,54.6,56.0,66.9],"temperature_2m_min":[46.5,42.3,42.3,54.4],
"sunrise":["2026-12-10T07:09","2026-12-11T07:10","2026-12-12T07:10","2026-12-13T07:11"],"sunset":["2026-12-10T17:07","2026-12-11T17:07","2026-12-12T17:07","2026-12-13T17:08"]}}`

func sampleReport(t *testing.T) Report {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("latitude") != "33.6891" || r.URL.Query().Get("temperature_unit") != "fahrenheit" {
			http.Error(w, "bad query "+r.URL.RawQuery, 400)
			return
		}
		_, _ = w.Write([]byte(sample))
	}))
	defer srv.Close()
	r, err := Fetch(context.Background(), srv.Client(), srv.URL, 33.6891, -78.8867)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestFetchParsesOpenMeteo(t *testing.T) {
	r := sampleReport(t)
	if r.TempF != 47.7 || r.FeelsF != 45.9 || r.Humidity != 95 || r.Code != 53 || r.IsDay || r.WindDir != 327 {
		t.Errorf("current = %+v", r)
	}
	if r.HiF != 53.4 || r.LoF != 46.5 || r.Sunrise.Format("15:04") != "07:09" || r.Sunset.Format("15:04") != "17:07" {
		t.Errorf("today = %+v", r)
	}
	if len(r.Days) != 3 || r.Days[0].Code != 1 || r.Days[2].HiF != 66.9 || r.Days[0].Date.Weekday() != time.Friday {
		t.Errorf("days = %+v", r.Days)
	}
}

func TestCondition(t *testing.T) {
	cases := []struct {
		code int
		day  bool
		want string
	}{
		{0, true, "SUNNY"}, {0, false, "NIGHT"}, {2, true, "PARTLY"}, {2, false, "NIGHT"}, {3, true, "CLOUDY"},
		{45, true, "FOG"}, {53, false, "RAIN"}, {63, true, "RAIN"}, {81, true, "RAIN"}, {73, true, "SNOW"},
		{86, true, "SNOW"}, {95, true, "STORM"}, {99, false, "STORM"},
	}
	for _, c := range cases {
		if got := Condition(c.code, c.day); got != c.want {
			t.Errorf("Condition(%d, %v) = %s, want %s", c.code, c.day, got, c.want)
		}
	}
}

func TestOverlayShowsTheReadings(t *testing.T) {
	r := sampleReport(t)
	out := string(Overlay(r, "Myrtle Beach, SC"))
	for _, want := range []string{"Myrtle Beach, SC", "Drizzle", "Feels like 46\xf8F", "Humidity 95%", "Wind NW 2 mph",
		"High 53\xf8", "Low 47\xf8", "Sunrise 7:09a", "Sunset 5:07p", "Fri", "Sat", "Sun", "\x1b[", "\xdb"} {
		if !strings.Contains(out, want) {
			t.Errorf("overlay is missing %q", want)
		}
	}
}

func TestServiceCachesAndKeepsAStaleReport(t *testing.T) {
	now := time.Date(2026, 12, 10, 3, 0, 0, 0, time.UTC)
	calls, fail := 0, false
	svc := &Service{
		fetch: func(context.Context) (Report, error) {
			calls++
			if fail {
				return Report{}, errors.New("down")
			}
			return Report{TempF: float64(calls)}, nil
		},
		now: func() time.Time { return now },
	}
	if r, err := svc.Get(context.Background()); err != nil || r.TempF != 1 {
		t.Fatalf("first = %v %v", r, err)
	}
	now = now.Add(5 * time.Minute)
	if r, _ := svc.Get(context.Background()); r.TempF != 1 || calls != 1 {
		t.Errorf("within 10m fetched again: calls=%d", calls)
	}
	fail = true
	now = now.Add(20 * time.Minute)
	if r, err := svc.Get(context.Background()); err != nil || r.TempF != 1 {
		t.Errorf("service down: want the stale report, got %v %v", r, err)
	}
	now = now.Add(4 * time.Hour)
	if _, err := svc.Get(context.Background()); err == nil {
		t.Error("a report hours old should not be shown")
	}
}
