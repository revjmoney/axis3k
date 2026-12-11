// Package modem answers callers on serial modems (a Hayes phone modem, or
// the LFD3K-SM LoRa radio modem over USB serial) and turns each call into
// a normal BBS session.
//
// Part of AXiS/3K by Rev. J. Money (fork of ViSiON/3).
package modem

import (
	"strconv"
	"strings"
)

// ConnectInfo is what a modem's CONNECT result line said about the call.
type ConnectInfo struct {
	Raw          string   // the whole result line, trimmed
	Kind         string   // "lora" or "phone"
	Tier         string   // "SF10" for LoRa, "" otherwise
	BandwidthKHz int      // 500 for BW500, 0 otherwise
	Bps          int      // 3906, 2400, 0 if not given
	Extras       []string // "ARQ", "LZ", ...
}

// ParseConnect reads a CONNECT result line such as "CONNECT 2400",
// "CONNECT 14400/ARQ/V42BIS" or "CONNECT LORA SF10 BW500 3906/ARQ/LZ".
// It returns false for any line that is not a CONNECT result.
func ParseConnect(line string) (ConnectInfo, bool) {
	raw := strings.TrimSpace(line)
	fields := strings.Fields(raw)
	if len(fields) == 0 || fields[0] != "CONNECT" {
		return ConnectInfo{}, false
	}
	info := ConnectInfo{Raw: raw, Kind: "phone"}
	for _, f := range fields[1:] {
		switch {
		case f == "LORA":
			info.Kind = "lora"
		case len(f) > 2 && strings.HasPrefix(f, "SF") && allDigits(f[2:]):
			info.Tier = f
		case len(f) > 2 && strings.HasPrefix(f, "BW") && allDigits(f[2:]):
			info.BandwidthKHz, _ = strconv.Atoi(f[2:])
		default:
			parts := strings.Split(f, "/")
			if allDigits(parts[0]) && info.Bps == 0 {
				info.Bps, _ = strconv.Atoi(parts[0])
				for _, e := range parts[1:] {
					if e != "" {
						info.Extras = append(info.Extras, e)
					}
				}
			}
		}
	}
	return info, true
}

// Summary is a short label for logs and the node list:
// "LORA SF10 3906bps", "2400bps" or "CONNECT".
func (c ConnectInfo) Summary() string {
	var parts []string
	if c.Kind == "lora" {
		parts = append(parts, "LORA")
		if c.Tier != "" {
			parts = append(parts, c.Tier)
		}
	}
	if c.Bps > 0 {
		parts = append(parts, strconv.Itoa(c.Bps)+"bps")
	}
	if len(parts) == 0 {
		return "CONNECT"
	}
	return strings.Join(parts, " ")
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
