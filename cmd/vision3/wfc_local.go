package main

import (
	"log/slog"
	"net"
	"sync/atomic"

	"github.com/gliderlabs/ssh"

	"github.com/ViSiON-3/vision-3-bbs/internal/admin"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// errorAlerts is where board errors go as WFC alerts; nil until the admin
// server starts. Logging can happen on any goroutine, hence atomic.
var errorAlerts atomic.Pointer[admin.Server]

// localLoginAllowed decides the WFC local sysop login: a shell opened with a
// still-authorized WFC admin key (handle and key from wfcVerifiedIdentity),
// from this machine (loopback), by a full SysOp, with wfcLocalLogin on.
// Such a session skips the handle and password prompt; everything else in
// the login runs as for a caller.
func localLoginAllowed(handle string, key []byte, remote net.Addr, localOn bool, sysopLevel int) (*user.User, bool) {
	if !localOn || handle == "" || len(key) == 0 || !isLoopback(remote) {
		return nil, false
	}
	if !authorizeAdminKey(handle, key) {
		return nil, false
	}
	u, ok := userMgr.GetUser(handle)
	if !ok || u == nil || u.AccessLevel < sysopLevel {
		return nil, false
	}
	return u, true
}

// localLoginUser applies localLoginAllowed to a shell session.
func localLoginUser(s ssh.Session) (*user.User, bool) {
	handle, key := wfcVerifiedIdentity(s.Context())
	if handle == "" {
		return nil, false
	}
	cfg := menuExecutor.GetServerConfig()
	level := cfg.SysOpLevel
	if level <= 0 {
		level = 255
	}
	u, ok := localLoginAllowed(handle, key, s.RemoteAddr(), cfg.LocalLoginOn(), level)
	if !ok {
		slog.Info("wfc key shell is not a local login; normal login follows", "user", handle, "addr", s.RemoteAddr())
	}
	return u, ok
}

// isLoopback reports whether addr is this machine (127.0.0.0/8 or ::1).
func isLoopback(addr net.Addr) bool {
	var ip net.IP
	switch a := addr.(type) {
	case *net.TCPAddr:
		ip = a.IP
	default:
		if addr == nil {
			return false
		}
		host, _, err := net.SplitHostPort(addr.String())
		if err != nil {
			return false
		}
		ip = net.ParseIP(host)
	}
	return ip != nil && ip.IsLoopback()
}
