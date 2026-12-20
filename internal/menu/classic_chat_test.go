package menu

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/dailylog"
)

func init() {
	// The ELIZA offer would otherwise wait 30 seconds on every unanswered
	// page in the tests that leave the session open.
	elizaOfferWait = 20 * time.Millisecond
}

// keepSysopAvailable restores the shared availability switch after a test.
func keepSysopAvailable(t *testing.T) {
	t.Helper()
	was := SysopAvailable()
	t.Cleanup(func() { SetSysopAvailable(was) })
}

func TestSysopAvailability(t *testing.T) {
	keepSysopAvailable(t)
	SetSysopAvailable(true)
	if !SysopAvailable() {
		t.Fatal("not available after SetSysopAvailable(true)")
	}
	if ToggleSysopAvailable() {
		t.Error("toggle from available should report unavailable")
	}
	if !ToggleSysopAvailable() {
		t.Error("toggle back should report available")
	}

	env := newMenuEnv(t)
	r := env.runCmd("SYSOPAVAIL", env.sysop, "off", "")
	if SysopAvailable() || !r.has("not available") {
		t.Errorf("OFF:\n%s", r.text())
	}
	r = env.runCmd("SYSOPAVAIL", env.sysop, "ON", "")
	if !SysopAvailable() || !r.has("now available") {
		t.Errorf("ON:\n%s", r.text())
	}
	env.runCmd("SYSOPAVAIL", env.sysop, "", "")
	if SysopAvailable() {
		t.Error("toggle did not turn it off")
	}
}

func TestElizaCommand(t *testing.T) {
	env := newMenuEnv(t)
	r := env.runCmd("ELIZA", env.caller, "", "I am sad about my modem\rbye\r")
	if r.err != nil || r.next != "" {
		t.Fatalf("ELIZA = %q %v", r.next, r.err)
	}
	if !r.has("Chatting with the SysOp's assistant", "Caller: ") {
		t.Fatalf("no chat header:\n%s", r.text())
	}
	lines := strings.Count(r.text(), "the SysOp's assistant: ")
	if lines < 3 { // greeting, one reply, goodbye
		t.Errorf("only %d ELIZA lines:\n%s", lines, r.text())
	}

	// Two blank lines end it too.
	if r := env.runCmd("ELIZA", env.caller, "", "\r\r"); r.next != "" || strings.Count(r.text(), "the SysOp's assistant: ") != 3 {
		t.Errorf("blank lines:\n%s", r.text())
	}
	// A hang-up mid-chat logs off.
	if r := env.runCmd("ELIZA", env.caller, "", "hello\r"); r.next != "LOGOFF" {
		t.Errorf("EOF next = %q", r.next)
	}
	// Without a login the caller is "You".
	if r := env.runCmd("ELIZA", nil, "", "bye\r"); !r.has("You: ") {
		t.Errorf("guest:\n%s", r.text())
	}
}

func TestPageSysopOffersEliza(t *testing.T) {
	keepSysopAvailable(t)
	SetSysopAvailable(true)
	env := newMenuEnv(t)
	env.e.Pager = &fakePager{}

	out := runPageSysopFor(t, env, "PsElizaYes", "Yhello there\rbye\r")
	if !strings.Contains(out, "not available") || !strings.Contains(out, "instead?") {
		t.Fatalf("no offer: %q", out)
	}
	if !strings.Contains(out, "Chatting with") {
		t.Errorf("Y did not start the chat: %q", out)
	}

	out = runPageSysopFor(t, env, "PsElizaNo", "n")
	if !strings.Contains(out, "instead?") || strings.Contains(out, "Chatting with") {
		t.Errorf("N: %q", out)
	}

	// No answer at all is a no.
	out = runPageSysopFor(t, env, "PsElizaWait", "")
	if strings.Contains(out, "Chatting with") {
		t.Errorf("timeout started a chat: %q", out)
	}
}

func TestPageSysopWhileUnavailable(t *testing.T) {
	keepSysopAvailable(t)
	env := newMenuEnv(t)
	p := &fakePager{consoles: 1}
	env.e.Pager = p
	SetSysopAvailable(false)
	out := runPageSysopFor(t, env, "PsAway", "N")
	if !strings.Contains(out, "not available") || len(p.raised) != 0 {
		t.Errorf("away page rang: %v %q", p.raised, out)
	}
}

func TestElizaFallbackOff(t *testing.T) {
	keepSysopAvailable(t)
	SetSysopAvailable(true)
	env := newMenuEnv(t)
	env.e.Pager = &fakePager{}
	if err := os.WriteFile(filepath.Join(env.cfgDir(), "classic.json"), []byte(`{"elizaFallback": false}`), 0o644); err != nil {
		t.Fatal(err)
	}
	out := runPageSysopFor(t, env, "PsNoEliza", "Y")
	if strings.Contains(out, "instead?") {
		t.Errorf("offer shown with elizaFallback off: %q", out)
	}
	if r := elizaFallbackResult(errInputAborted); r != nil {
		t.Errorf("non-fatal error kept: %v", r)
	}
}

func privMailCount(t *testing.T, env *menuEnv) (int, int) {
	t.Helper()
	area, ok := env.e.MessageMgr.GetAreaByTag("PRIVMAIL")
	if !ok {
		t.Fatal("no PRIVMAIL area")
	}
	n, err := env.e.MessageMgr.GetMessageCountForArea(area.ID)
	if err != nil {
		t.Fatal(err)
	}
	return area.ID, n
}

func TestMatrixMail(t *testing.T) {
	env := newMenuEnv(t)
	r := env.runCmd("MATRIXMAIL", nil, "", "Visitor\rHello there\rI lost my password\r\r")
	if r.err != nil || !r.has("Your message has been sent") {
		t.Fatalf("send: %v\n%s", r.err, r.text())
	}
	areaID, n := privMailCount(t, env)
	if n != 1 {
		t.Fatalf("%d messages", n)
	}
	m, err := env.e.MessageMgr.GetMessage(areaID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if m.From != "Visitor (matrix)" || m.To != "Sysop" || m.Subject != "Matrix feedback" || !m.IsPrivate {
		t.Errorf("message = %q -> %q %q private %v", m.From, m.To, m.Subject, m.IsPrivate)
	}
	if !strings.Contains(m.Body, "Hello there") || !strings.Contains(m.Body, "I lost my password") {
		t.Errorf("body = %q", m.Body)
	}

	if days, err := dailylog.Recent(env.dataDir(), 1); err != nil || days[0].Feedback != 1 || days[0].Mail != 0 {
		t.Errorf("daily log = %+v %v (matrix mail has no sender account, so it is feedback only)", days, err)
	}

	if r := env.runCmd("MATRIXMAIL", nil, "", "Visitor\r\r"); !r.has("Nothing sent") {
		t.Errorf("empty letter:\n%s", r.text())
	}
	if r := env.runCmd("MATRIXMAIL", nil, "", "\r"); r.has("Enter your message") {
		t.Errorf("blank name went on:\n%s", r.text())
	}
	if _, n := privMailCount(t, env); n != 1 {
		t.Errorf("%d messages after the empty tries", n)
	}

	// No sysop account to write to.
	env.writeUsers()
	if r := env.runCmd("MATRIXMAIL", nil, "", "Visitor\r"); !r.has("can't be left") {
		t.Errorf("no sysop:\n%s", r.text())
	}
}

func TestMatrixChat(t *testing.T) {
	keepSysopAvailable(t)
	SetSysopAvailable(true)
	env := newMenuEnv(t)
	env.e.Pager = &fakePager{}
	r := env.runCmd("MATRIXCHAT", nil, "", "Visitor\rN")
	if !r.has("not available", "instead?") {
		t.Errorf("matrix chat:\n%s", r.text())
	}
	if r := env.runCmd("MATRIXCHAT", nil, "", "\r"); r.has("not available") {
		t.Errorf("blank name paged:\n%s", r.text())
	}
}

func TestMatrixHiddenKeys(t *testing.T) {
	env := newMenuEnv(t)
	r := chatcovMatrix(env, "EVisitor\rHi from the matrix\r\rD")
	if r.next != "DISCONNECT" {
		t.Fatalf("next = %q\n%s", r.next, r.text())
	}
	if !r.has("Your message has been sent") {
		t.Errorf("E did not run Matrix E-Mail:\n%s", r.text())
	}
	if r.has("Matrix E-Mail") {
		t.Error("hidden option drawn")
	}
	if _, n := privMailCount(t, env); n != 1 {
		t.Errorf("%d messages", n)
	}

	env.e.Pager = &fakePager{}
	keepSysopAvailable(t)
	SetSysopAvailable(true)
	r = chatcovMatrix(env, "PVisitor\rND")
	if !r.has("instead?") || r.next != "DISCONNECT" {
		t.Errorf("P did not run Matrix Chat (%q):\n%s", r.next, r.text())
	}
}
