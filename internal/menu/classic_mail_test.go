package menu

import (
	"os"
	"strings"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

func TestZippyMail(t *testing.T) {
	env := newMenuEnv(t)
	r := env.runCmd("ZIPPYMAIL", env.caller, "", "sysop\rQuick note.\x1a")
	if r.err != nil || strings.Count(r.text(), "Subject:") != 1 { // the editor header only
		t.Fatalf("zippy asked for a subject or failed: %v\n%s", r.err, r.text())
	}
	areaID, n := privMailCount(t, env)
	if n != 1 {
		t.Fatalf("%d messages", n)
	}
	m, err := env.e.MessageMgr.GetMessage(areaID, 1)
	if err != nil || m.Subject != zippySubject || m.To != "Sysop" || !strings.Contains(m.Body, "Quick note.") {
		t.Errorf("message %+v %v", m, err)
	}
}

func TestMailAnnouncementShownToSender(t *testing.T) {
	env := newMenuEnv(t)
	sysop := *env.sysop
	sysop.Classic.MailAnnouncement = "Back Monday.\nNo |12colour |07tricks"
	env.writeUsers(&sysop, env.caller)
	r := env.runCmd("SENDPRIVMAIL", env.caller, "", "sysop\r")
	if !r.has("Sysop's mail announcement:", "Back Monday.", "No colour tricks") {
		t.Errorf("announcement:\n%s", r.text())
	}
	if r := env.runCmd("SENDPRIVMAIL", env.sysop, "", "caller\r"); r.has("mail announcement") {
		t.Errorf("empty announcement shown:\n%s", r.text())
	}
}

func TestEmailAnnounceCommand(t *testing.T) {
	env := newMenuEnv(t)
	r := env.runCmd("EMAILANNOUNCE", env.caller, "", "CLine one\rLine two\r\rQ")
	if r.err != nil || !r.has("You have no mail announcement", "Saved.") {
		t.Fatalf("create:\n%s", r.text())
	}
	if got := env.mustDiskUser(2).Classic.MailAnnouncement; got != "Line one\nLine two" {
		t.Errorf("saved %q", got)
	}
	// Five lines at most.
	r = env.runCmd("EMAILANNOUNCE", env.caller, "", "C1\r2\r3\r4\r5\r6\rQ")
	if got := env.mustDiskUser(2).Classic.MailAnnouncement; got != "1\n2\n3\n4\n5" {
		t.Errorf("capped %q", got)
	}
	r = env.runCmd("EMAILANNOUNCE", env.caller, "", "C\rDQ")
	if got := env.mustDiskUser(2).Classic.MailAnnouncement; got != "" {
		t.Errorf("after delete %q\n%s", got, r.text())
	}
	if r := env.runCmd("EMAILANNOUNCE", env.caller, "", ""); r.next != "LOGOFF" {
		t.Errorf("EOF next %q", r.next)
	}
	if r := env.runCmd("EMAILANNOUNCE", env.caller, "", "C"); r.next != "LOGOFF" {
		t.Errorf("EOF in lines next %q", r.next)
	}
}

func TestReturnReceipts(t *testing.T) {
	env := newMenuEnv(t)
	r := env.runCmd("SENDPRIVMAIL", env.caller, "", "sysop\rLunch?\rNoon.\x1aY")
	if !r.has("Return Receipt?", "You'll get a receipt") {
		t.Fatalf("receipt prompt:\n%s", r.text())
	}
	list := loadReceipts(env.dataDir())
	if len(list) != 1 || list[0].Sender != "Caller" || list[0].RecipientID != 1 || list[0].Subject != "Lunch?" {
		t.Fatalf("receipts %+v", list)
	}
	areaID := list[0].AreaID

	// Not read yet: nothing goes out.
	if n := env.e.deliverReadReceipts(areaID, env.sysop); n != 0 {
		t.Errorf("sent %d before reading", n)
	}
	// Another reader never triggers it.
	if err := env.e.MessageMgr.SetLastRead(areaID, "Caller", 5); err != nil {
		t.Fatal(err)
	}
	if n := env.e.deliverReadReceipts(areaID, env.caller); n != 0 {
		t.Errorf("sender's own reading sent %d", n)
	}
	if err := env.e.MessageMgr.SetLastRead(areaID, "Sysop", list[0].MsgNum); err != nil {
		t.Fatal(err)
	}
	if n := env.e.deliverReadReceipts(areaID, env.sysop); n != 1 {
		t.Fatalf("sent %d", n)
	}
	if _, err := os.Stat(receiptsPath(env.dataDir())); !os.IsNotExist(err) {
		t.Errorf("receipts file left: %v", err)
	}
	_, n := privMailCount(t, env)
	m, err := env.e.MessageMgr.GetMessage(areaID, n)
	if err != nil || m.To != "Caller" || m.Subject != "Return receipt: Lunch?" || !strings.Contains(m.Body, "Your letter to Sysop") {
		t.Errorf("receipt %+v %v", m, err)
	}

	// Saying no records nothing.
	env.runCmd("SENDPRIVMAIL", env.caller, "", "sysop\rAgain\rBody.\x1aN")
	if list := loadReceipts(env.dataDir()); len(list) != 0 {
		t.Errorf("N recorded %+v", list)
	}
	// READPRIVMAIL delivers what is due when the reader leaves it.
	env.runCmd("SENDPRIVMAIL", env.caller, "", "sysop\rThird\rBody.\x1aY")
	if list := loadReceipts(env.dataDir()); len(list) != 1 {
		t.Fatalf("third receipt %+v", list)
	}
	if err := env.e.MessageMgr.SetLastRead(areaID, "Sysop", 100); err != nil {
		t.Fatal(err)
	}
	env.runCmd("READPRIVMAIL", env.sysop, "", "Q")
	if list := loadReceipts(env.dataDir()); len(list) != 0 {
		t.Errorf("READPRIVMAIL left %+v", list)
	}
}

func TestReceiptStoreErrors(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(receiptsPath(dir), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := loadReceipts(dir); got != nil {
		t.Errorf("bad file = %v", got)
	}
	if err := saveReceipts(dir, nil); err != nil {
		t.Errorf("clear: %v", err)
	}
	if err := saveReceipts(dir, nil); err != nil {
		t.Errorf("clear twice: %v", err)
	}
	env := newMenuEnv(t)
	if n := env.e.deliverReadReceipts(1, nil); n != 0 {
		t.Error("nil reader")
	}
	env.e.askReadReceipt(&cmdCtx{}, 1, 0, env.caller, env.sysop, "x") // no message number: no prompt
}

func TestQwkMaxPerArea(t *testing.T) {
	env := newMenuEnv(t)
	u := &user.User{}
	if got := env.e.qwkMaxPerArea(u); got != 0 {
		t.Errorf("defaults = %d", got)
	}
	u.Classic.QwkMaxPerArea = 50
	if got := env.e.qwkMaxPerArea(u); got != 50 {
		t.Errorf("own = %d", got)
	}
	writeClassic(t, env, `{"maxQwkPerArea": 30}`)
	if got := env.e.qwkMaxPerArea(u); got != 30 {
		t.Errorf("board lower = %d", got)
	}
	u.Classic.QwkMaxPerArea = 10
	if got := env.e.qwkMaxPerArea(u); got != 10 {
		t.Errorf("own lower = %d", got)
	}
	if got := env.e.qwkMaxPerArea(nil); got != 30 {
		t.Errorf("nil user = %d", got)
	}

	r := env.runCmd("CFG_QWKMAX", env.caller, "", "25\r")
	if !r.has("Saved") || env.mustDiskUser(2).Classic.QwkMaxPerArea != 25 {
		t.Errorf("set 25:\n%s", r.text())
	}
	if r := env.runCmd("CFG_QWKMAX", env.caller, "abc", ""); !r.has("from 0 to 10000") {
		t.Errorf("bad:\n%s", r.text())
	}
	env.runCmd("CFG_QWKMAX", env.caller, "0", "")
	if env.mustDiskUser(2).Classic.QwkMaxPerArea != 0 {
		t.Error("0 not saved")
	}
	if r := env.runCmd("CFG_QWKMAX", env.caller, "", "\r"); r.has("Saved") {
		t.Error("Enter saved")
	}
	if r := env.runCmd("CFG_QWKMAX", env.caller, "", ""); r.next != "LOGOFF" {
		t.Errorf("EOF next %q", r.next)
	}
}
