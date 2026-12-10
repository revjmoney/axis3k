package modem

import (
	"reflect"
	"testing"
)

func TestParseConnect(t *testing.T) {
	cases := []struct {
		line   string
		ok     bool
		kind   string
		tier   string
		bw     int
		bps    int
		extras []string
	}{
		{"CONNECT", true, "phone", "", 0, 0, nil},
		{"CONNECT 2400", true, "phone", "", 0, 2400, nil},
		{"CONNECT 14400/ARQ/V42BIS", true, "phone", "", 0, 14400, []string{"ARQ", "V42BIS"}},
		{"CONNECT LORA SF10 BW500 3906/ARQ/LZ", true, "lora", "SF10", 500, 3906, []string{"ARQ", "LZ"}},
		{"CONNECT LORA SF5 BW500 62500/ARQ/LZ", true, "lora", "SF5", 500, 62500, []string{"ARQ", "LZ"}},
		{" CONNECT 2400 \r", true, "phone", "", 0, 2400, nil},
		{"CONNECTED", false, "", "", 0, 0, nil},
		{"NO CARRIER", false, "", "", 0, 0, nil},
		{"CONNECT LORA weird", true, "lora", "", 0, 0, nil},
	}
	for _, c := range cases {
		got, ok := ParseConnect(c.line)
		if ok != c.ok {
			t.Errorf("%q: ok=%v want %v", c.line, ok, c.ok)
			continue
		}
		if !ok {
			continue
		}
		if got.Kind != c.kind || got.Tier != c.tier || got.BandwidthKHz != c.bw || got.Bps != c.bps || !reflect.DeepEqual(got.Extras, c.extras) {
			t.Errorf("%q: got %+v", c.line, got)
		}
	}
	if got, _ := ParseConnect("CONNECT LORA weird"); got.Raw != "CONNECT LORA weird" {
		t.Errorf("raw not kept: %q", got.Raw)
	}
}

func TestConnectSummary(t *testing.T) {
	lora, _ := ParseConnect("CONNECT LORA SF10 BW500 3906/ARQ/LZ")
	phone, _ := ParseConnect("CONNECT 2400")
	bare, _ := ParseConnect("CONNECT")
	for got, want := range map[string]string{
		lora.Summary():  "LORA SF10 3906bps",
		phone.Summary(): "2400bps",
		bare.Summary():  "CONNECT",
	} {
		if got != want {
			t.Errorf("summary %q want %q", got, want)
		}
	}
}
