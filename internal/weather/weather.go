// Package weather fetches a forecast from Open-Meteo (free, no key) and
// draws the login weather screen's readings over a condition picture
// (AXiS/3K). Nothing about callers is sent: only the board's coordinates.
package weather

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DefaultBaseURL is Open-Meteo's forecast endpoint.
const DefaultBaseURL = "https://api.open-meteo.com/v1/forecast"

const (
	freshFor   = 10 * time.Minute // a report this new is not fetched again
	staleFor   = 3 * time.Hour    // an older one is not shown when the service is down
	retryAfter = 2 * time.Minute  // after a failed fetch, logins do not wait on another
	fetchWait  = 12 * time.Second // a cold fetch is ~1s on the board; allow for a busy moment just after a restart
)

// Day is one forecast day.
type Day struct {
	Date     time.Time
	Code     int
	HiF, LoF float64
}

// Report is the current weather plus today and the next three days.
type Report struct {
	TempF, FeelsF   float64
	Humidity        int
	WindMPH         float64
	WindDir         int
	Code            int
	IsDay           bool
	HiF, LoF        float64
	Sunrise, Sunset time.Time
	Days            []Day // the days after today
	Updated         time.Time
}

// Fetch asks Open-Meteo for the weather at lat, lon in °F and mph.
func Fetch(ctx context.Context, client *http.Client, baseURL string, lat, lon float64) (Report, error) {
	q := url.Values{}
	q.Set("latitude", strconv.FormatFloat(lat, 'f', -1, 64))
	q.Set("longitude", strconv.FormatFloat(lon, 'f', -1, 64))
	q.Set("current", "temperature_2m,relative_humidity_2m,apparent_temperature,is_day,weather_code,wind_speed_10m,wind_direction_10m")
	q.Set("daily", "weather_code,temperature_2m_max,temperature_2m_min,sunrise,sunset")
	q.Set("temperature_unit", "fahrenheit")
	q.Set("wind_speed_unit", "mph")
	q.Set("timezone", "auto")
	q.Set("forecast_days", "4")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"?"+q.Encode(), nil)
	if err != nil {
		return Report{}, err
	}
	req.Header.Set("User-Agent", "AXiS3K-BBS")
	resp, err := client.Do(req)
	if err != nil {
		return Report{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return Report{}, fmt.Errorf("open-meteo: %s", resp.Status)
	}
	var raw struct {
		Offset  int `json:"utc_offset_seconds"`
		Current struct {
			Time     string  `json:"time"`
			Temp     float64 `json:"temperature_2m"`
			Humidity int     `json:"relative_humidity_2m"`
			Feels    float64 `json:"apparent_temperature"`
			IsDay    int     `json:"is_day"`
			Code     int     `json:"weather_code"`
			Wind     float64 `json:"wind_speed_10m"`
			WindDir  int     `json:"wind_direction_10m"`
		} `json:"current"`
		Daily struct {
			Time    []string  `json:"time"`
			Code    []int     `json:"weather_code"`
			Max     []float64 `json:"temperature_2m_max"`
			Min     []float64 `json:"temperature_2m_min"`
			Sunrise []string  `json:"sunrise"`
			Sunset  []string  `json:"sunset"`
		} `json:"daily"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&raw); err != nil {
		return Report{}, fmt.Errorf("open-meteo: %w", err)
	}
	loc := time.FixedZone("local", raw.Offset)
	parse := func(layout, v string) time.Time {
		t, _ := time.ParseInLocation(layout, v, loc)
		return t
	}
	d := raw.Daily
	n := min(len(d.Time), len(d.Code), len(d.Max), len(d.Min))
	if n == 0 {
		return Report{}, errors.New("open-meteo: no forecast days")
	}
	c := raw.Current
	r := Report{TempF: c.Temp, FeelsF: c.Feels, Humidity: c.Humidity, WindMPH: c.Wind, WindDir: c.WindDir,
		Code: c.Code, IsDay: c.IsDay == 1, HiF: d.Max[0], LoF: d.Min[0],
		Updated: parse("2006-01-02T15:04", c.Time)}
	if len(d.Sunrise) > 0 && len(d.Sunset) > 0 {
		r.Sunrise, r.Sunset = parse("2006-01-02T15:04", d.Sunrise[0]), parse("2006-01-02T15:04", d.Sunset[0])
	}
	for i := 1; i < n; i++ {
		r.Days = append(r.Days, Day{Date: parse("2006-01-02", d.Time[i]), Code: d.Code[i], HiF: d.Max[i], LoF: d.Min[i]})
	}
	return r, nil
}

// Condition sorts a WMO weather code into one of the picture names:
// SUNNY, NIGHT, PARTLY, CLOUDY, FOG, RAIN, SNOW, STORM.
func Condition(code int, isDay bool) string {
	switch {
	case code <= 2 && !isDay:
		return "NIGHT"
	case code == 0:
		return "SUNNY"
	case code <= 2:
		return "PARTLY"
	case code == 3:
		return "CLOUDY"
	case code == 45 || code == 48:
		return "FOG"
	case (code >= 71 && code <= 77) || code == 85 || code == 86:
		return "SNOW"
	case code >= 95:
		return "STORM"
	default:
		return "RAIN"
	}
}

// Describe is a short name for a WMO weather code.
func Describe(code int) string {
	switch code {
	case 0:
		return "Clear"
	case 1:
		return "Mostly Clear"
	case 2:
		return "Partly Cloudy"
	case 3:
		return "Overcast"
	case 45, 48:
		return "Fog"
	case 51, 53, 55:
		return "Drizzle"
	case 56, 57:
		return "Freezing Drizzle"
	case 61, 63:
		return "Rain"
	case 65:
		return "Heavy Rain"
	case 66, 67:
		return "Freezing Rain"
	case 71, 73, 75, 77:
		return "Snow"
	case 80, 81:
		return "Showers"
	case 82:
		return "Heavy Showers"
	case 85, 86:
		return "Snow Showers"
	case 95:
		return "Thunderstorms"
	case 96, 99:
		return "Storms + Hail"
	}
	return "Unsettled"
}

// Service keeps the latest report for one place.
type Service struct {
	fetch func(context.Context) (Report, error)
	now   func() time.Time

	mu       sync.Mutex
	last     Report
	have     bool
	goodAt   time.Time // when last was fetched
	lastTry  time.Time
	lastFail bool
	lastErr  error // why the most recent fetch failed, for the error returned to callers
}

var (
	servicesMu sync.Mutex
	services   = map[string]*Service{}
)

// For returns the shared service for lat, lon (one per place, so every
// login shares one cache).
func For(lat, lon float64) *Service {
	key := fmt.Sprintf("%.4f,%.4f", lat, lon)
	servicesMu.Lock()
	defer servicesMu.Unlock()
	if s, ok := services[key]; ok {
		return s
	}
	client := &http.Client{Timeout: fetchWait}
	s := &Service{
		fetch: func(ctx context.Context) (Report, error) { return Fetch(ctx, client, DefaultBaseURL, lat, lon) },
		now:   time.Now,
	}
	services[key] = s
	return s
}

// Get returns a report no older than freshFor when the service answers,
// or the last one (up to staleFor old) when it does not.
func (s *Service) Get(ctx context.Context) (Report, error) {
	_ = ctx // the fetch deliberately runs detached from the caller's context
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if s.have && now.Sub(s.goodAt) < freshFor {
		return s.last, nil
	}
	if !s.lastFail || now.Sub(s.lastTry) >= retryAfter {
		// The fetch runs on a detached context, not the caller's: a web
		// visitor reloading or disconnecting must not cancel the shared
		// fetch. That was failing it and locking out retries for retryAfter,
		// blanking the weather for everyone until a later request happened to
		// finish without being cancelled.
		fctx, cancel := context.WithTimeout(context.Background(), fetchWait)
		r, err := s.fetch(fctx)
		cancel()
		s.lastTry = now
		s.lastFail = err != nil
		s.lastErr = err
		if err == nil {
			s.last, s.have, s.goodAt = r, true, now
			return r, nil
		}
	}
	if s.have && now.Sub(s.goodAt) < staleFor {
		return s.last, nil
	}
	if s.lastErr != nil {
		return Report{}, fmt.Errorf("weather unavailable: %w", s.lastErr)
	}
	return Report{}, errors.New("weather unavailable")
}

// ---- drawing ----------------------------------------------------------

// Panel is where the readings go: the art's frame on the right, cols 48-79
// and rows 2-21 (1-based, as cursor positions).
const (
	panelLeft  = 48
	panelWidth = 31
)

// DOS colors as SGR.
const (
	sgrWhite   = "\x1b[0;1;37m"
	sgrGray    = "\x1b[0;37m"
	sgrDark    = "\x1b[0;1;30m"
	sgrYellow  = "\x1b[0;1;33m"
	sgrCyan    = "\x1b[0;1;36m"
	sgrLBlue   = "\x1b[0;1;34m"
	sgrLGreen  = "\x1b[0;1;32m"
	sgrLRed    = "\x1b[0;1;31m"
	sgrMagenta = "\x1b[0;1;35m"
)

func tempColor(f float64) string {
	switch {
	case f < 40:
		return sgrLBlue
	case f < 60:
		return sgrCyan
	case f < 75:
		return sgrLGreen
	case f < 88:
		return sgrYellow
	}
	return sgrLRed
}

// big digits, 3 wide and 5 tall, in full blocks (CP437 219)
var bigFont = map[rune][5]string{
	'0': {"###", "# #", "# #", "# #", "###"}, '1': {" # ", "## ", " # ", " # ", "###"},
	'2': {"###", "  #", "###", "#  ", "###"}, '3': {"###", "  #", " ##", "  #", "###"},
	'4': {"# #", "# #", "###", "  #", "  #"}, '5': {"###", "#  ", "###", "  #", "###"},
	'6': {"###", "#  ", "###", "# #", "###"}, '7': {"###", "  #", "  #", "  #", "  #"},
	'8': {"###", "# #", "###", "# #", "###"}, '9': {"###", "# #", "###", "  #", "###"},
	'-': {"   ", "   ", "###", "   ", "   "},
}

func at(row, col int) string { return fmt.Sprintf("\x1b[%d;%dH", row, col) }

// center writes text centered in the panel on row.
func center(b *strings.Builder, row int, sgr, text string) {
	col := panelLeft + max(0, (panelWidth-len(text))/2)
	b.WriteString(at(row, col) + sgr + text)
}

func compass(deg int) string {
	dirs := []string{"N", "NE", "E", "SE", "S", "SW", "W", "NW"}
	return dirs[((deg%360+360)%360*2+45)/90%8]
}

func clock(t time.Time) string {
	if t.IsZero() {
		return "--"
	}
	h := t.Hour() % 12
	if h == 0 {
		h = 12
	}
	ap := "a"
	if t.Hour() >= 12 {
		ap = "p"
	}
	return fmt.Sprintf("%d:%02d%s", h, t.Minute(), ap)
}

func deg(f float64) string { return strconv.Itoa(int(math.Round(f))) + "\xf8" }

// Overlay draws the readings (CP437, cursor positioned) to send after the
// condition picture: place, big temperature, details and three days.
func Overlay(r Report, place string) []byte {
	var b strings.Builder
	center(&b, 2, sgrWhite, place)
	// big temperature: digits, then a small °F beside the top row
	t := strconv.Itoa(int(math.Round(r.TempF)))
	w := len(t)*4 - 1 + 3
	col := panelLeft + max(0, (panelWidth-w)/2)
	tc := tempColor(r.TempF)
	for row := 0; row < 5; row++ {
		b.WriteString(at(4+row, col) + tc)
		for i, ch := range t {
			if i > 0 {
				b.WriteString(" ")
			}
			b.WriteString(strings.ReplaceAll(bigFont[ch][row], "#", "\xdb"))
		}
		if row == 0 {
			b.WriteString(" \xf8F")
		}
	}
	center(&b, 10, sgrYellow, Describe(r.Code))
	center(&b, 12, sgrGray, "Feels like "+deg(r.FeelsF)+"F")
	center(&b, 13, sgrGray, fmt.Sprintf("Humidity %d%%", r.Humidity))
	center(&b, 14, sgrGray, fmt.Sprintf("Wind %s %d mph", compass(r.WindDir), int(math.Round(r.WindMPH))))
	center(&b, 15, sgrCyan, "High "+deg(r.HiF)+"  Low "+deg(r.LoF))
	center(&b, 16, sgrDark, "Sunrise "+clock(r.Sunrise)+"  Sunset "+clock(r.Sunset))
	for i, d := range r.Days {
		if i >= 3 {
			break
		}
		line := fmt.Sprintf("%s  %4s/%-4s %s", d.Date.Format("Mon"), deg(d.HiF), deg(d.LoF), Describe(d.Code))
		if len(line) > panelWidth {
			line = line[:panelWidth]
		}
		b.WriteString(at(18+i, panelLeft+1) + sgrMagenta + line[:3] + sgrWhite + line[3:])
	}
	if !r.Updated.IsZero() {
		center(&b, 22, sgrDark, "updated "+clock(r.Updated)+" \xfa open-meteo.com")
	}
	b.WriteString("\x1b[0m" + at(24, 1))
	return []byte(b.String())
}
