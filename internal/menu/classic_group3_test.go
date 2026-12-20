package menu

import (
	"strings"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/snoop"
)

func TestSplitActionChain(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"RUN:CLEARSCREEN;RUN:SHOWSTATS;GOTO:MAIN", "RUN:CLEARSCREEN|RUN:SHOWSTATS|GOTO:MAIN"},
		{" run:clearscreen ; logoff ", "run:clearscreen|logoff"},
		{"RUN:CLEARSCREEN", ""},
		{"RUN:DISPLAYFILE a;b.ans", ""},
		{"DOOR:GAME;DOOR:OTHER", "DOOR:GAME|DOOR:OTHER"},
		{"RUN:X;", ""},
	}
	for _, tc := range tests {
		got := strings.Join(SplitActionChain(tc.in), "|")
		if got != tc.want {
			t.Errorf("SplitActionChain(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestHelpFileName(t *testing.T) {
	for in, want := range map[string]string{"MAIN": "MAIN.ANS", "help.ans": "help.ans", "": "", "../x": "", "a/b": "", ".hidden": ""} {
		if got := helpFileName(in); got != want {
			t.Errorf("helpFileName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestMakeUserAddsAccount(t *testing.T) {
	env := newMenuEnv(t)
	r := env.runCmd("MAKEUSER", env.sysop, "", "Newbie\rsecret\r25\rnote here\r\r")
	if r.err != nil {
		// A pause reads one key; running out of input is fine.
		t.Logf("err: %v", r.err)
	}
	u, ok := env.um.GetUser("Newbie")
	if !ok {
		t.Fatalf("MAKEUSER did not add the account; output %q", r.raw)
	}
	if u.AccessLevel != 25 || u.PrivateNote != "note here" {
		t.Errorf("added user level %d note %q", u.AccessLevel, u.PrivateNote)
	}

	r = env.runCmd("MAKEUSER", env.caller, "", "Nope\rx\r5\r\r")
	if _, ok := env.um.GetUser("Nope"); ok {
		t.Errorf("a caller was allowed to make a user; output %q", r.raw)
	}
}

func TestSwitchUser(t *testing.T) {
	env := newMenuEnv(t)
	r := env.runCmd("SWITCHUSER", env.sysop, "", env.caller.Handle+"\r\r")
	if r.err != nil {
		t.Logf("err: %v", r.err)
	}
	if r.user == nil || r.user.ID != env.caller.ID {
		t.Fatalf("sysop switch returned %+v; output %q", r.user, r.raw)
	}

	// A caller must give the other account's password.
	r = env.runCmd("SWITCHUSER", env.caller, env.sysop.Handle, "wrong\r\r")
	if r.user != nil && r.user.ID != env.caller.ID {
		t.Errorf("caller switched with a wrong password; output %q", r.raw)
	}
}

func TestTapCallControls(t *testing.T) {
	tap := snoop.NewTap()
	if c := tap.AdjustTime(5 * time.Minute); c.TimeAdjust != 5*time.Minute {
		t.Errorf("adjust = %v", c.TimeAdjust)
	}
	if c := tap.AdjustTime(-10 * time.Minute); c.TimeAdjust != -5*time.Minute {
		t.Errorf("adjust = %v", c.TimeAdjust)
	}
	if !tap.ToggleNoLimit().NoLimit || tap.ToggleNoLimit().NoLimit {
		t.Error("no-limit toggle")
	}
	if !tap.ToggleTempSysOp().TempSysOp {
		t.Error("temp sysop toggle")
	}
	tap.Close()
}
