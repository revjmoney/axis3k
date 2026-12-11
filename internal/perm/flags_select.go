package perm

import (
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// FlagChoice is one declared named flag as the user editors' flag pickers
// list it: a checkbox per flag, so a sysop ticks flags instead of typing
// names they have to remember.
type FlagChoice struct {
	Name        string
	Description string
	// On is set when the user holds the flag now (a live grant).
	On bool
	// Note describes a grant the user has on record, "until 2027-01-01" or
	// "expired 2026-10-01", "" for a grant with no expiry or none at all.
	Note string
}

// FlagChoices lists every flag roles declares, in file order, with whether
// u holds it at now and any expiry, times shown in loc. Nil roles or no
// declared flags gives an empty list.
func FlagChoices(roles *Roles, u *user.User, loc *time.Location, now time.Time) []FlagChoice {
	held := map[string]TimedGrant{}
	for _, g := range FlagGrants(u) {
		held[g.Name] = g
	}
	var out []FlagChoice
	for _, f := range roles.Flags() {
		c := FlagChoice{Name: f.Name, Description: f.Description}
		if g, ok := held[NormalizeRoleName(f.Name)]; ok {
			c.On = g.Live(now)
			if g.Bad || !g.Expires.IsZero() {
				d := DescribeGrant(g, loc, now)
				c.Note = d[min(len(g.Name)+1, len(d)):]
			}
		}
		out = append(out, c)
	}
	return out
}

// ApplyFlagChoices is u's NamedFlags after a picker: every declared flag
// ticked in on is granted, every live grant of a declared flag left
// unticked is revoked. An expired or unreadable grant left unticked stays
// as stored (it already counts for nothing), so opening the picker and
// saving changes nothing.
// A ticked flag the user already holds live keeps its expiry; one newly
// ticked, or ticked over an expired or unreadable grant, has no expiry.
// Grants of flags roles doesn't declare are kept as they are, so the
// picker never drops something it didn't show. Nil means no flags.
func ApplyFlagChoices(roles *Roles, u *user.User, on []string, now time.Time) map[string]string {
	ticked := map[string]bool{}
	for _, n := range on {
		ticked[NormalizeRoleName(n)] = true
	}
	declared := map[string]bool{}
	for _, f := range roles.Flags() {
		declared[NormalizeRoleName(f.Name)] = true
	}
	out := map[string]string{}
	for _, g := range FlagGrants(u) {
		switch {
		case !declared[g.Name]:
			out[g.Name] = g.Stored
		case ticked[g.Name] && g.Live(now):
			out[g.Name] = g.Stored
		case !ticked[g.Name] && !g.Live(now):
			out[g.Name] = g.Stored
		}
	}
	for n := range ticked {
		if _, ok := out[n]; !ok && declared[n] {
			out[n] = ""
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
