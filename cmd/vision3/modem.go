package main

// AXiS/3K: answer callers on serial modems. Each enabled modem gets a
// modem.Line; a connected call becomes a normal BBS session through the
// same accept path telnet callers use.

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/modem"
	"go.bug.st/serial"
)

// isModemLine reports whether a connection key (extractIP) is a modem line.
// A line carries one call at a time, and every caller on it shares the
// key, so per-address limits, the connection-rate ban and the failed-login
// lockout would only shut the line to everyone; max nodes, the blocklist
// and the per-call login tries still apply.
func isModemLine(key string) bool { return strings.HasPrefix(key, "modem/") }

// startModems starts one line per enabled modem and returns a function that
// hangs up every caller and closes the ports (at most about 5 s).
func startModems(cfgs []config.ModemConfig, open func(config.ModemConfig) modem.Opener) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	for _, mc := range cfgs {
		if !mc.Enabled || mc.Port == "" {
			continue
		}
		name := filepath.Base(mc.Port)
		line := modem.NewLine(modem.LineConfig{
			Name:          name,
			Init:          mc.Init,
			Answer:        mc.Answer,
			Rings:         mc.Rings,
			PlainBelowBps: mc.PlainBelowBps,
		}, open(mc))
		slog.Info("configuring modem", "port", mc.Port, "baud", mc.Baud, "answer", mc.Answer)
		wg.Add(1)
		go func() {
			defer wg.Done()
			line.Run(ctx, func(call *modem.Call) { modemSessionHandler(name, call) })
		}()
	}
	return func() {
		cancel()
		done := make(chan struct{})
		go func() { wg.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(6 * time.Second):
			slog.Warn("modem lines did not stop in time")
		}
	}
}

// modemSessionHandler runs one modem caller, like telnetSessionHandler.
// The line hangs up when it returns.
func modemSessionHandler(lineName string, call *modem.Call) {
	adapter := modem.NewSessionAdapter(lineName, call)
	canAccept, reason := connectionTracker.TryAccept(adapter.RemoteAddr())
	if !canAccept {
		slog.Info("rejecting modem caller", "addr", adapter.RemoteAddr(), "reason", reason)
		_, _ = fmt.Fprintf(adapter, "\r\nConnection rejected: %s\r\n", reason) // best-effort display
		_, _ = fmt.Fprintf(adapter, "Please try again later.\r\n")             // best-effort display
		time.Sleep(2 * time.Second)
		return
	}
	defer connectionTracker.RemoveConnection(adapter.RemoteAddr())
	sessionHandler(adapter)
}

// openSerialModem opens a real serial port for a modem.
func openSerialModem(mc config.ModemConfig) modem.Opener {
	return func() (modem.Port, error) {
		mode := &serial.Mode{BaudRate: mc.Baud}
		if mc.NoDTR {
			// Heltec/ESP32 USB modems reset when DTR/RTS change.
			mode.InitialStatusBits = &serial.ModemOutputBits{DTR: false, RTS: false}
		} else {
			mode.InitialStatusBits = &serial.ModemOutputBits{DTR: true, RTS: true}
		}
		p, err := serial.Open(mc.Port, mode)
		if err != nil {
			return nil, err
		}
		if mc.UseDCD {
			return dcdPort{p}, nil
		}
		return p, nil
	}
}

// dcdPort reports the modem's carrier detect line.
type dcdPort struct{ serial.Port }

func (d dcdPort) Carrier() (bool, error) {
	bits, err := d.GetModemStatusBits()
	if err != nil {
		return false, err
	}
	return bits.DCD, nil
}
