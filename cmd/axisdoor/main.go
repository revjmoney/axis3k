// Command axisdoor runs a DOS door for AXiS/3K on Windows, where the BBS has
// no DOS emulator of its own. It is fork-only (AXiS/3K by Rev. J. Money).
//
// The BBS starts axisdoor as a native door (STDIO). axisdoor starts the AXIS
// door runtime (doorhost.exe, an 8086 emulator with a built-in FOSSIL driver
// and DOOR.SYS) listening for one telnet caller on a free local port,
// connects to it, and passes bytes both ways until either side ends.
//
//	axisdoor -doorhost C:\AXIS3K\doorhost.exe -dir C:\AXIS3K\doors\LORD
//	         -exe LORD.EXE -args "1 NOEMS /DREW" -alias {USERHANDLE}
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"time"
)

const (
	iac  = 255
	sb   = 250
	se   = 240
	will = 251
	wont = 252
	do   = 253
	dont = 254
)

// freePort asks the system for a free local TCP port.
func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer func() { _ = l.Close() }()
	return l.Addr().(*net.TCPAddr).Port, nil
}

// telnetFilter removes telnet commands from the door runtime's output and
// turns IAC IAC back into one 0xFF byte. It keeps state across reads.
type telnetFilter struct {
	state int // 0 data, 1 after IAC, 2 option byte, 3 in SB, 4 IAC in SB
}

func (f *telnetFilter) filter(in []byte) []byte {
	out := in[:0:0]
	for _, b := range in {
		switch f.state {
		case 0:
			if b == iac {
				f.state = 1
			} else {
				out = append(out, b)
			}
		case 1:
			switch {
			case b == iac:
				out = append(out, iac)
				f.state = 0
			case b >= will && b <= dont:
				f.state = 2
			case b == sb:
				f.state = 3
			default:
				f.state = 0
			}
		case 2:
			f.state = 0
		case 3:
			if b == iac {
				f.state = 4
			}
		case 4:
			if b == se {
				f.state = 0
			} else {
				f.state = 3
			}
		}
	}
	return out
}

// escapeIAC doubles 0xFF so the runtime's telnet layer reads it as data.
func escapeIAC(in []byte) []byte {
	if !containsByte(in, iac) {
		return in
	}
	out := make([]byte, 0, len(in)+4)
	for _, b := range in {
		out = append(out, b)
		if b == iac {
			out = append(out, iac)
		}
	}
	return out
}

func containsByte(b []byte, c byte) bool {
	for _, x := range b {
		if x == c {
			return true
		}
	}
	return false
}

func dial(port int, deadline time.Time) (net.Conn, error) {
	for {
		c, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), time.Second)
		if err == nil {
			return c, nil
		}
		if time.Now().After(deadline) {
			return nil, err
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func main() {
	host := flag.String("doorhost", "doorhost.exe", "path to the AXIS door runtime")
	dir := flag.String("dir", "", "the door's folder (its C: drive)")
	exe := flag.String("exe", "", "the door program, e.g. LORD.EXE")
	args := flag.String("args", "", "the door program's command line")
	alias := flag.String("alias", "", "the caller's handle")
	drop := flag.String("drop", "doorsys", "drop file: doorsys or dorinfo")
	flag.Parse()
	if *dir == "" || *exe == "" {
		fmt.Fprintln(os.Stderr, "axisdoor: -dir and -exe are required")
		os.Exit(2)
	}

	port, err := freePort()
	if err != nil {
		fmt.Fprintln(os.Stderr, "axisdoor:", err)
		os.Exit(1)
	}
	cmd := exec.Command(*host, "--dir", *dir, "--exe", *exe, "--args", *args,
		"--telnet", strconv.Itoa(port), "--drop", *drop)
	if *alias != "" {
		cmd.Args = append(cmd.Args, "--alias", *alias)
	}
	cmd.Stdout = io.Discard // its status lines are for a console, not the caller
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "axisdoor:", err)
		os.Exit(1)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	conn, err := dial(port, time.Now().Add(10*time.Second))
	if err != nil {
		_ = cmd.Process.Kill()
		fmt.Fprintln(os.Stderr, "axisdoor: door runtime did not answer:", err)
		os.Exit(1)
	}

	var once sync.Once
	stop := func() { once.Do(func() { _ = conn.Close() }) }

	// Door to caller.
	go func() {
		defer stop()
		var f telnetFilter
		w := bufio.NewWriterSize(os.Stdout, 4096)
		buf := make([]byte, 4096)
		for {
			n, err := conn.Read(buf)
			if n > 0 {
				if out := f.filter(buf[:n]); len(out) > 0 {
					_, _ = w.Write(out)
					_ = w.Flush()
				}
			}
			if err != nil {
				return
			}
		}
	}()
	// Caller to door.
	go func() {
		defer stop()
		buf := make([]byte, 1024)
		for {
			n, err := os.Stdin.Read(buf)
			if n > 0 {
				if _, werr := conn.Write(escapeIAC(buf[:n])); werr != nil {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()

	err = <-done
	stop()
	var ee *exec.ExitError
	if err != nil && !errors.As(err, &ee) {
		fmt.Fprintln(os.Stderr, "axisdoor:", err)
		os.Exit(1)
	}
}
