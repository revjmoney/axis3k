package config

import (
	"net"
	"strings"
)

// StaffLoginRefused reports whether a login at accessLevel from ip must be
// turned away by StaffLoginLocalOnly: the switch is on, the account is at
// coSysOpLevel or above (sysOpLevel when coSysOpLevel is unset), and ip is
// not this machine or a home network. ip is the caller's address as the
// login code keys it: a bare IP, or a modem line's "modem/<port>" key,
// which never counts as local (a radio call can come from anyone in range).
func (c ServerConfig) StaffLoginRefused(accessLevel int, ip string) bool {
	if !c.StaffLoginLocalOnly {
		return false
	}
	staff := c.CoSysOpLevel
	if staff <= 0 {
		staff = c.SysOpLevel
	}
	if staff <= 0 || accessLevel < staff {
		return false
	}
	return !IsLocalAddress(ip)
}

// IsLocalAddress reports whether ip (a bare address, brackets and an IPv6
// zone allowed) is loopback, private (10/8, 172.16/12, 192.168/16, fc00::/7)
// or link-local. Anything that does not parse is not local.
func IsLocalAddress(ip string) bool {
	ip = strings.Trim(strings.TrimSpace(ip), "[]")
	if i := strings.IndexByte(ip, '%'); i >= 0 {
		ip = ip[:i]
	}
	addr := net.ParseIP(ip)
	if addr == nil {
		return false
	}
	return addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast()
}
