package menu

import (
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
)

func TestParseWeatherArgs(t *testing.T) {
	place, lat, lon, ok := parseWeatherArgs("Myrtle Beach, SC|33.6891|-78.8867")
	if !ok || place != "Myrtle Beach, SC" || lat != 33.6891 || lon != -78.8867 {
		t.Errorf("got %q %v %v %v", place, lat, lon, ok)
	}
	for _, bad := range []string{"", "Myrtle Beach", "x|1", "x|abc|2", "x|95|0", "|1|2"} {
		if _, _, _, ok := parseWeatherArgs(bad); ok {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestWeatherPlaceComesFromTheLoginStep(t *testing.T) {
	e := &MenuExecutor{}
	if _, ok := e.WeatherPlace(); ok {
		t.Error("no WEATHER step, but a place was found")
	}
	e.SetLoginSequence([]config.LoginItem{{Command: "FASTLOGIN"}, {Command: "WEATHER", Data: "Myrtle Beach, SC|33.6891|-78.8867"}})
	if p, ok := e.WeatherPlace(); !ok || p != "Myrtle Beach, SC" {
		t.Errorf("place = %q %v", p, ok)
	}
	if got := WeatherTabLabel("Myrtle Beach, SC"); got != "MYRTLE BEACH WEATHER" {
		t.Errorf("tab label = %q", got)
	}
}
