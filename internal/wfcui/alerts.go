package wfcui

import (
	"fmt"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ViSiON-3/vision-3-bbs/internal/admin"
)

// alertFreshness is how recent an event must be to ring or pop up; older
// ones are history the board replays after a reconnect.
const alertFreshness = 30 * time.Second

// alertFor turns a board event into a sysop alert line. bell says whether it
// rings; ok is false for events that are not alerts (menu moves and the like).
func alertFor(ev admin.Event) (text string, bell bool, ok bool) {
	who := sanitizeTerminal(ev.Handle)
	if who == "" {
		who = "someone"
	}
	msg := sanitizeTerminal(ev.Message)
	switch ev.Type {
	case admin.EventPage:
		return fmt.Sprintf("Page from %s (node %d): %s", who, ev.NodeID, msg), true, true
	case admin.EventUserNew:
		return "New user: " + who, true, true
	case admin.EventFeedback:
		return fmt.Sprintf("Feedback from %s: %s", who, msg), true, true
	case admin.EventSchedFailed:
		return "Event failed: " + msg, true, true
	case admin.EventFileUpload:
		return fmt.Sprintf("Upload by %s: %s", who, msg), false, true
	case admin.EventDoorStart:
		return fmt.Sprintf("%s opened door %s", who, msg), false, true
	case admin.EventDoorEnd:
		return fmt.Sprintf("%s left %s", who, msg), false, true
	case admin.EventBoardError:
		return "Board error: " + msg, false, true
	}
	return "", false, false
}

// freshAlert reports whether an event is recent enough to ring.
func freshAlert(at, now time.Time) bool {
	d := now.Sub(at)
	return d <= alertFreshness && d >= -alertFreshness
}

// alert is one sysop alert in the A list.
type alert struct {
	at   time.Time
	text string
	read bool
}

const (
	maxAlerts  = 100
	bannerTime = 8 * time.Second
)

// noteAlert records ev when it is an alert, raises the banner for a fresh
// one, and returns the bell to ring (nil for none). Pages ring through
// applyPageEvent, so they never ring here.
func (m *Model) noteAlert(ev admin.Event) tea.Cmd {
	text, bell, ok := alertFor(ev)
	if !ok {
		return nil
	}
	at := ev.Time
	if at.IsZero() {
		at = m.now()
	}
	m.alerts = append(m.alerts, alert{at: at, text: text})
	if len(m.alerts) > maxAlerts {
		m.alerts = m.alerts[len(m.alerts)-maxAlerts:]
	}
	if !freshAlert(at, m.now()) {
		return nil
	}
	m.bannerText = text
	m.bannerUntil = m.now().Add(bannerTime)
	if bell && ev.Type != admin.EventPage && !m.opts.NoBell && m.opts.bell != nil {
		return m.ringBell()
	}
	return nil
}

// bannerOn reports whether the alert banner is up.
func (m Model) bannerOn() bool {
	return m.bannerText != "" && m.now().Before(m.bannerUntil)
}

// unreadAlerts counts alerts not yet seen in the A list.
func (m Model) unreadAlerts() int {
	n := 0
	for _, a := range m.alerts {
		if !a.read {
			n++
		}
	}
	return n
}

// bannerLine is the banner as a w-wide styled row.
func (m Model) bannerLine(w int) string {
	s := newScreen(w, 1)
	s.fill(0, 0, w, 1, ' ', cWhite, cRed)
	s.text(1, 0, "! "+m.bannerText, cYellow, cRed, w)
	return s.render(newStyler(m.opts))
}

// withBanner replaces the last row of view with the banner when it is up.
func (m Model) withBanner(view string) string {
	if !m.bannerOn() || m.width <= 0 {
		return view
	}
	lines := strings.Split(view, "\n")
	lines[len(lines)-1] = m.bannerLine(m.width)
	return strings.Join(lines, "\n")
}

// handleKeyAlerts handles keys in the alert list: Esc, A or Q leaves it and
// marks everything read; the arrows and PgUp/PgDn scroll.
func (m Model) handleKeyAlerts(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.Type {
	case tea.KeyUp:
		m.alertTop = max(m.alertTop-1, 0)
	case tea.KeyDown:
		m.alertTop = min(m.alertTop+1, max(len(m.alerts)-1, 0))
	case tea.KeyPgUp:
		m.alertTop = max(m.alertTop-10, 0)
	case tea.KeyPgDown:
		m.alertTop = min(m.alertTop+10, max(len(m.alerts)-1, 0))
	case tea.KeyEsc, tea.KeyEnter:
		return m.leaveAlerts(), nil
	case tea.KeyRunes:
		switch string(msg.Runes) {
		case "a", "A", "q", "Q":
			return m.leaveAlerts(), nil
		}
	}
	return m, nil
}

func (m Model) leaveAlerts() Model {
	for i := range m.alerts {
		m.alerts[i].read = true
	}
	m.mode = modeList
	return m
}

// drawAlerts paints the alert list, newest first, unread in white.
func (m Model) drawAlerts(s *screen, g geometry) {
	boxW := min(76, g.boxW)
	visible := max(g.h-8, 3)
	boxH := visible + 4
	x := (g.w - boxW) / 2
	y := max((g.h-boxH)/2, 1)
	s.fill(x, y, boxW, boxH, ' ', cLightGray, cBlack)
	s.box(x, y, boxW, boxH, boxColors{dim: cLightRed, bright: cLightRed})
	s.tab(x+1, y+1, boxW-2, fmt.Sprintf("Alerts (%d new)", m.unreadAlerts()), cRed, cWhite, cRed)
	if len(m.alerts) == 0 {
		s.text(x+2, y+3, "No alerts yet.", cLightGray, cBlack, x+boxW-2)
		return
	}
	row := 0
	for i := len(m.alerts) - 1 - m.alertTop; i >= 0 && row < visible; i-- {
		a := m.alerts[i]
		fg := cLightGray
		if !a.read {
			fg = cWhite
		}
		s.textPad(x+2, y+3+row, boxW-4, a.at.Local().Format("15:04")+"  "+a.text, fg, cBlack)
		row++
	}
}
