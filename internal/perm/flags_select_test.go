package perm

import (
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

func TestFlagChoicesAndApply(t *testing.T) {
	r := flagRoles(t)
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	u := &user.User{NamedFlags: map[string]string{
		"donor":   "2027-01-01T00:00:00Z", // live, with an expiry
		"beta":    "2026-01-01T00:00:00Z", // expired
		"retired": "",                     // not declared
	}}

	got := FlagChoices(r, u, time.UTC, now)
	if len(got) != 3 {
		t.Fatalf("choices %+v", got)
	}
	if !got[0].On || got[0].Note == "" || got[1].On || got[1].Note == "" || got[2].On || got[2].Note != "" {
		t.Fatalf("choices %+v", got)
	}

	// Keep donor (and its expiry), tick beta again (now permanent), add
	// old-timer; the undeclared grant stays untouched.
	flags := ApplyFlagChoices(r, u, []string{"Donor", "beta", "old-timer"}, now)
	want := map[string]string{"donor": "2027-01-01T00:00:00Z", "beta": "", "old-timer": "", "retired": ""}
	if !SameFlags(flags, want) {
		t.Fatalf("applied %v", flags)
	}

	// Untick everything: the live donor goes; the expired beta and the
	// undeclared grant stay as stored.
	flags = ApplyFlagChoices(r, u, nil, now)
	if !SameFlags(flags, map[string]string{"beta": "2026-01-01T00:00:00Z", "retired": ""}) {
		t.Fatalf("cleared %v", flags)
	}
	if ApplyFlagChoices(r, &user.User{}, nil, now) != nil {
		t.Fatal("no flags should be nil")
	}
}
