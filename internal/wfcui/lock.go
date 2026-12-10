package wfcui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// PasswordChecker checks the WFC's optional password.
type PasswordChecker interface {
	PasswordSet() (bool, error)
	CheckPassword(pw string) (bool, error)
}

const (
	unlockIdle  = 15 * time.Minute // unlocked until this long with no key
	lockoutTime = time.Minute      // after maxBadTries wrong passwords
	maxBadTries = 3
)

// gateTarget is what the password prompt opens once passed.
type gateTarget int

const (
	gateTools gateTarget = iota
	gateLocal
)

// gate opens target, first asking for the WFC password when one is set and
// the console is not already unlocked.
func (m Model) gate(target gateTarget) (tea.Model, tea.Cmd) {
	if m.opts.Password == nil {
		return m.passGate(target)
	}
	set, err := m.opts.Password.PasswordSet()
	if err != nil {
		// Fail closed: a password may be set that cannot be read.
		m.setStatus("Cannot read the WFC password setting: "+errText(err), true)
		return m, nil
	}
	if !set || m.now().Before(m.unlockedUntil) {
		return m.passGate(target)
	}
	if left := m.lockedUntil.Sub(m.now()); left > 0 {
		m.setStatus(fmt.Sprintf("Locked for %ds after %d wrong passwords", int(left.Seconds()+0.999), maxBadTries), true)
		return m, nil
	}
	m.pwFor = target
	m.pwInput = nil
	m.pwPrev = m.mode
	m.mode = modePassword
	return m, nil
}

// passGate opens target after the gate.
func (m Model) passGate(target gateTarget) (tea.Model, tea.Cmd) {
	switch target {
	case gateLocal:
		return m.startLocalLogin()
	}
	return m.beginTools()
}

// touchUnlock pushes the idle relock back on every key while unlocked.
func (m *Model) touchUnlock() {
	if !m.unlockedUntil.IsZero() && m.now().Before(m.unlockedUntil) {
		m.unlockedUntil = m.now().Add(unlockIdle)
	}
}

// handleKeyPassword handles keys at the password prompt. Typed text is
// never drawn.
func (m Model) handleKeyPassword(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyEsc:
		m.pwInput = nil
		m.mode = m.pwPrev
		return m, nil
	case tea.KeyBackspace:
		if n := len(m.pwInput); n > 0 {
			m.pwInput = m.pwInput[:n-1]
		}
		return m, nil
	case tea.KeyRunes, tea.KeySpace:
		if len(m.pwInput) < 128 {
			m.pwInput = append(m.pwInput, msg.Runes...)
		}
		return m, nil
	case tea.KeyEnter:
		pw := string(m.pwInput)
		m.pwInput = nil
		m.mode = m.pwPrev
		ok, err := m.opts.Password.CheckPassword(pw)
		if err != nil {
			m.setStatus("Cannot check the WFC password: "+errText(err), true)
			return m, nil
		}
		if !ok {
			m.badTries++
			if m.badTries >= maxBadTries {
				m.badTries = 0
				m.lockedUntil = m.now().Add(lockoutTime)
				m.setStatus(fmt.Sprintf("Wrong password. Locked for %d seconds.", int(lockoutTime.Seconds())), true)
				return m, nil
			}
			m.setStatus("Wrong password", true)
			return m, nil
		}
		m.badTries = 0
		m.unlockedUntil = m.now().Add(unlockIdle)
		return m.passGate(m.pwFor)
	}
	return m, nil
}

// drawPassword paints the password prompt: one asterisk per typed rune.
func (m Model) drawPassword(s *screen, g geometry) {
	boxW := min(44, g.boxW)
	boxH := 5
	x := (g.w - boxW) / 2
	y := max((g.h-boxH)/2, 1)
	s.fill(x, y, boxW, boxH, ' ', cLightGray, cBlack)
	s.box(x, y, boxW, boxH, boxColors{dim: cYellow, bright: cYellow})
	s.tab(x+1, y+1, boxW-2, "WFC Password", cBrown, cWhite, cBrown)
	stars := strings.Repeat("*", min(len(m.pwInput), boxW-20))
	s.textPad(x+2, y+3, boxW-4, "Password: "+stars+"_", cWhite, cBlack)
}

