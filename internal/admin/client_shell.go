package admin

import (
	"fmt"
	"io"
	"time"

	gossh "golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// ShellSession is an interactive login on the board (the WFC's local
// sysop login): the board's output to read, keys to write, and the pty to
// resize.
type ShellSession struct {
	Stdin  io.Writer
	Stdout io.Reader
	// Resize changes the board's idea of the terminal size.
	Resize func(w, h int) error
	// Close hangs up.
	Close func() error
}

// OpenShell logs on to the board's SSH port with the console's key and
// starts a shell on a w x h pty. The board treats a shell from its own WFC
// key on this machine as the sysop's local login.
func OpenShell(cfg SSHDialConfig, w, h int) (*ShellSession, error) {
	var hostKeyCallback gossh.HostKeyCallback
	if cfg.Insecure {
		hostKeyCallback = gossh.InsecureIgnoreHostKey() //nolint:gosec // intentionally insecure in dev
	} else {
		cb, err := knownhosts.New(cfg.KnownHostsPath)
		if err != nil {
			return nil, fmt.Errorf("admin: load known_hosts %q: %w", cfg.KnownHostsPath, err)
		}
		hostKeyCallback = cb
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	client, err := gossh.Dial("tcp", cfg.Addr, &gossh.ClientConfig{
		User:            cfg.User,
		Auth:            []gossh.AuthMethod{gossh.PublicKeys(cfg.Signer)},
		HostKeyCallback: hostKeyCallback,
		Timeout:         timeout,
	})
	if err != nil {
		return nil, fmt.Errorf("admin: ssh dial %s: %w", cfg.Addr, err)
	}
	sess, err := client.NewSession()
	if err != nil {
		_ = client.Close()
		return nil, err
	}
	fail := func(err error) (*ShellSession, error) {
		_ = sess.Close()
		_ = client.Close()
		return nil, err
	}
	// xterm-256color: plain "xterm" wider than 80 columns reads as a retro
	// terminal to the board and gets CP437.
	if err := sess.RequestPty("xterm-256color", h, w, gossh.TerminalModes{gossh.ECHO: 0}); err != nil {
		return fail(err)
	}
	in, err := sess.StdinPipe()
	if err != nil {
		return fail(err)
	}
	out, err := sess.StdoutPipe()
	if err != nil {
		return fail(err)
	}
	if err := sess.Shell(); err != nil {
		return fail(err)
	}
	return &ShellSession{
		Stdin:  in,
		Stdout: out,
		Resize: func(w, h int) error { return sess.WindowChange(h, w) },
		Close: func() error {
			_ = sess.Close()
			return client.Close()
		},
	}, nil
}
