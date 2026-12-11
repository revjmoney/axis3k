package config

import "testing"

func TestStaffLoginRefused(t *testing.T) {
	on := ServerConfig{StaffLoginLocalOnly: true, SysOpLevel: 255, CoSysOpLevel: 250}
	cases := []struct {
		cfg   ServerConfig
		level int
		ip    string
		want  bool
	}{
		{on, 255, "72.106.235.31", true},
		{on, 250, "2600:1700::1", true},
		{on, 255, "modem//dev/ttyUSB0", true},
		{on, 255, "", true},
		{on, 249, "72.106.235.31", false},
		{on, 255, "192.168.1.197", false},
		{on, 255, "10.1.2.3", false},
		{on, 255, "172.20.0.5", false},
		{on, 255, "127.0.0.1", false},
		{on, 255, "::1", false},
		{on, 255, "[fe80::1%eth0]", false},
		{on, 255, "fd12::7", false},
		{ServerConfig{SysOpLevel: 255, CoSysOpLevel: 250}, 255, "72.106.235.31", false},
		{ServerConfig{StaffLoginLocalOnly: true, SysOpLevel: 255}, 255, "8.8.8.8", true},
		{ServerConfig{StaffLoginLocalOnly: true, SysOpLevel: 255}, 254, "8.8.8.8", false},
	}
	for _, c := range cases {
		if got := c.cfg.StaffLoginRefused(c.level, c.ip); got != c.want {
			t.Errorf("level %d from %q: refused = %v, want %v", c.level, c.ip, got, c.want)
		}
	}
}
