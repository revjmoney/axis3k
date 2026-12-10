package menu

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
	"github.com/ViSiON-3/vision-3-bbs/internal/weather"
)

// parseWeatherArgs reads a WEATHER step's data: "Place name|latitude|longitude".
func parseWeatherArgs(args string) (place string, lat, lon float64, ok bool) {
	parts := strings.Split(args, "|")
	if len(parts) != 3 {
		return "", 0, 0, false
	}
	place = strings.TrimSpace(parts[0])
	lat, err1 := strconv.ParseFloat(strings.TrimSpace(parts[1]), 64)
	lon, err2 := strconv.ParseFloat(strings.TrimSpace(parts[2]), 64)
	if place == "" || err1 != nil || err2 != nil || lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		return "", 0, 0, false
	}
	return place, lat, lon, true
}

// weatherStep is the login sequence's WEATHER data, "" when there is none.
func (e *MenuExecutor) weatherStep() string {
	for _, item := range e.GetLoginSequence() {
		if strings.EqualFold(item.Command, "WEATHER") {
			return item.Data
		}
	}
	return ""
}

// WeatherPlace is the place the login WEATHER step reports on, for the
// web page's weather tab; false when login.json has no usable WEATHER step.
func (e *MenuExecutor) WeatherPlace() (string, bool) {
	place, _, _, ok := parseWeatherArgs(e.weatherStep())
	return place, ok
}

// WeatherTabLabel names the web page tab for a place: "Myrtle Beach, SC"
// is "MYRTLE BEACH WEATHER".
func WeatherTabLabel(place string) string {
	town, _, _ := strings.Cut(place, ",")
	return strings.ToUpper(strings.TrimSpace(town)) + " WEATHER"
}

// weatherArt finds the picture for a condition: WX_<COND>.ANS from the
// theme first (a theme may style its own), else the shared assets/weather
// folder.
func (e *MenuExecutor) weatherArt(cond string) ([]byte, error) {
	name := "WX_" + cond + ".ANS"
	if path, _, ok, err := e.Menus().Locate("ansi", name); err == nil && ok {
		return ansi.GetAnsiFileContent(path)
	}
	return ansi.GetAnsiFileContent(filepath.Join(e.RootAssetsPath, "weather", name))
}

// weatherScreen builds the weather screen for a WEATHER step's data: the
// condition picture with the readings drawn over it (CP437 ANSI).
func (e *MenuExecutor) weatherScreen(ctx context.Context, args string) ([]byte, error) {
	place, lat, lon, ok := parseWeatherArgs(args)
	if !ok {
		return nil, errors.New(`WEATHER needs data "Place|latitude|longitude"`)
	}
	r, err := weather.For(lat, lon).Get(ctx)
	if err != nil {
		return nil, err
	}
	cond := weather.Condition(r.Code, r.IsDay)
	art, err := e.weatherArt(cond)
	if err != nil {
		slog.Warn("weather picture missing", "condition", cond, "error", err)
		art = nil
	}
	screen := append([]byte("\x1b[0m\x1b[2J\x1b[H"), art...)
	return append(screen, weather.Overlay(r, place)...), nil
}

// WeatherScreen is the login weather screen for the web page's weather tab.
func (e *MenuExecutor) WeatherScreen(ctx context.Context) ([]byte, error) {
	return e.weatherScreen(ctx, e.weatherStep())
}

// runLoginWeather shows the weather screen (AXiS/3K). When the forecast
// cannot be had, it says so in one line and the login goes on.
func runLoginWeather(c *cmdCtx, args string) (*user.User, string, error) {
	screen, err := c.e.weatherScreen(context.Background(), args)
	if err != nil {
		slog.Info("weather unavailable at login", "node", c.nodeNumber, "error", err)
		_ = writeArt(c.terminal, []byte("\r\n\x1b[0;1;30m  (the weather report is not available right now)\x1b[0m\r\n"), c.outputMode, c.termWidth)
		return c.currentUser, "", nil
	}
	_ = writeArt(c.terminal, screen, c.outputMode, c.termWidth) // best-effort display
	return c.currentUser, "", nil
}
