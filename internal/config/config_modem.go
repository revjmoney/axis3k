package config

// ModemConfig is one serial modem the BBS answers calls on (AXiS/3K):
// an LFD3K-SM radio modem over USB serial, or a Hayes phone modem.
type ModemConfig struct {
	Enabled       bool     `json:"enabled"`
	Port          string   `json:"port"`          // "/dev/ttyUSB0" or "COM11"
	Baud          int      `json:"baud"`          // default 115200
	Init          []string `json:"init"`          // default ["ATZ","ATE0","ATS0=1"] (ATS0=0 in ring mode)
	Answer        string   `json:"answer"`        // "auto" (modem answers, ATS0=1) or "ring" (BBS sends ATA)
	Rings         int      `json:"rings"`         // rings before ATA in "ring" mode, default 1
	PlainBelowBps int      `json:"plainBelowBps"` // callers slower than this get plain text, default 7031
	UseDCD        bool     `json:"useDCD"`        // end calls on DCD drop; off for USB modems without DCD
	NoDTR         bool     `json:"noDTR"`         // hold DTR and RTS low: Heltec/ESP32 USB modems reset when they change
}

// SanitizeModems fills in defaults for each configured modem.
func (c *ServerConfig) SanitizeModems() {
	for i := range c.Modems {
		m := &c.Modems[i]
		if m.Baud <= 0 {
			m.Baud = 115200
		}
		if m.Answer != "ring" {
			m.Answer = "auto"
		}
		if m.Init == nil {
			// Auto answer needs the modem to pick up by itself; ring
			// answer needs it not to.
			s0 := "ATS0=1"
			if m.Answer == "ring" {
				s0 = "ATS0=0"
			}
			m.Init = []string{"ATZ", "ATE0", s0}
		}
		if m.Rings <= 0 {
			m.Rings = 1
		}
		if m.PlainBelowBps == 0 {
			m.PlainBelowBps = 7031
		}
	}
}

// ModemsEnabled reports whether any modem is turned on.
func (c ServerConfig) ModemsEnabled() bool {
	for _, m := range c.Modems {
		if m.Enabled && m.Port != "" {
			return true
		}
	}
	return false
}
