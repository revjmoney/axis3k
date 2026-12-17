package telnetserver

import (
	"crypto/tls"
	"fmt"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/util"
)

// SessionHandler is called when a new telnet session is established.
type SessionHandler func(*TelnetSessionAdapter)

// Config holds telnet server configuration.
type Config struct {
	Port           int
	Host           string
	SessionHandler SessionHandler
	// HTTPFiles, when set, lets a web client download these files from the
	// telnet port (see httpfile.go). Each new connection then waits up to
	// httpSniffWait, if it sends nothing, for a web request before telnet
	// starts.
	HTTPFiles []HTTPFile
	// WebTerminal lets the board's web page call in from a browser: a
	// WebSocket at WebTerminalPath runs as a telnet connection (see
	// websocket.go). Needs HTTPFiles.
	WebTerminal bool
	// TLS, when set, also accepts encrypted connections on the same port: a
	// client whose first byte starts a TLS handshake is answered with TLS,
	// and what it sends inside (a web request, the web terminal's
	// WebSocket, or telnet) is handled as on a plain connection.
	TLS *tls.Config
}

// tlsHandshakeWait bounds a TLS client's handshake.
const tlsHandshakeWait = 15 * time.Second

// Server is a telnet server that listens for TCP connections
// and wraps them with telnet protocol handling.
type Server struct {
	listener net.Listener
	config   Config
	mu       sync.Mutex
}

// NewServer creates a new telnet server instance.
func NewServer(cfg Config) (*Server, error) {
	if cfg.SessionHandler == nil {
		return nil, fmt.Errorf("session handler is required")
	}
	if cfg.Port <= 0 {
		return nil, fmt.Errorf("invalid port: %d", cfg.Port)
	}
	if cfg.Host == "" {
		cfg.Host = "0.0.0.0"
	}

	return &Server{config: cfg}, nil
}

// ListenAndServe starts listening for telnet connections and blocks.
func (s *Server) ListenAndServe() error {
	addr := util.ListenAddress(s.config.Host, s.config.Port)
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("failed to listen on %s: %w", addr, err)
	}

	s.mu.Lock()
	s.listener = listener
	s.mu.Unlock()

	slog.Info("telnet server listening", "addr", addr)

	for {
		conn, err := listener.Accept()
		if err != nil {
			// Check if server was closed
			s.mu.Lock()
			closed := s.listener == nil
			s.mu.Unlock()
			if closed {
				return nil // Clean shutdown
			}
			slog.Error("telnet accept error", "error", err)
			// Out of file descriptors and the like: don't spin.
			time.Sleep(100 * time.Millisecond)
			continue
		}

		go s.handleConnection(conn)
	}
}

// handleConnection processes a new telnet connection.
func (s *Server) handleConnection(conn net.Conn) {
	remoteAddr := conn.RemoteAddr().String()
	slog.Info("telnet connection", "remote", remoteAddr)

	defer func() {
		if r := recover(); r != nil {
			slog.Error("telnet panic handling connection", "remote", remoteAddr, "panic", r)
		}
		_ = conn.Close() // best-effort close on teardown
		slog.Info("telnet connection closed", "remote", remoteAddr)
	}()

	if s.config.TLS != nil || len(s.config.HTTPFiles) > 0 {
		isHTTP, pre := sniffHTTP(conn)
		if len(pre) == 0 {
			// Tells the sysop which callers' clients wait out httpSniffWait.
			slog.Info("telnet port: client sent nothing, telnet starts after the web wait", "remote", remoteAddr, "wait", httpSniffWait)
		}
		if !isHTTP && s.config.TLS != nil && len(pre) > 0 && pre[0] == tlsRecordHandshake {
			tc := tls.Server(&prefixConn{Conn: conn, pre: pre}, s.config.TLS)
			_ = tc.SetDeadline(time.Now().Add(tlsHandshakeWait)) // best-effort handshake deadline
			if err := tc.Handshake(); err != nil {
				slog.Info("telnet port: TLS handshake failed", "remote", remoteAddr, "error", err)
				return
			}
			_ = tc.SetDeadline(time.Time{})
			slog.Info("telnet port: TLS connection", "remote", remoteAddr, "sni", tc.ConnectionState().ServerName)
			conn = tc
			isHTTP, pre = false, nil
			if len(s.config.HTTPFiles) > 0 {
				isHTTP, pre = sniffHTTP(conn)
			}
		}
		if isHTTP {
			ws := serveHTTP(&prefixConn{Conn: conn, pre: pre}, s.config.HTTPFiles, s.config.WebTerminal)
			if ws == nil {
				return
			}
			conn = ws
		} else {
			if len(pre) > 0 {
				conn = &prefixConn{Conn: conn, pre: pre}
			}
			if len(s.config.HTTPFiles) > 0 {
				conn = &lateHTTPConn{Conn: conn}
			}
		}
	}

	// Create telnet-aware connection wrapper
	tc := NewTelnetConn(conn)

	// Negotiate telnet options (ECHO, SGA, NAWS, etc.)
	if err := tc.Negotiate(); err != nil {
		slog.Error("telnet negotiation failed", "remote", remoteAddr, "error", err)
		return
	}

	// Detect actual usable terminal size via ANSI CPR (primary), NAWS (fallback), defaults
	// CPR detects status bars (e.g., SyncTerm reports 25 via NAWS but only 24 rows usable)
	w, h, method := tc.DetectTerminalSize()
	slog.Info("telnet session", "remote", remoteAddr, "width", w, "height", h, "method", method)

	// Create session adapter that implements ssh.Session
	adapter := NewTelnetSessionAdapter(tc)

	// Call the session handler (same as SSH sessions use)
	s.config.SessionHandler(adapter)
}

// Close shuts down the telnet server.
func (s *Server) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.listener != nil {
		err := s.listener.Close()
		s.listener = nil
		return err
	}
	return nil
}
