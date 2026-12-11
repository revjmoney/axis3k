package menu

// AXiS/3K: the Shop Directory (RUN:SHOPDIRECTORY), who builds with what.
// Callers list the board's members by the machines, controller and CAM
// software they entered, search it by any word (GRBL, laser, Fusion), and
// edit their own entry. Everything here is public, and the edit screen says
// so before it asks.

import (
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

func runShopDirectory(c *cmdCtx, _ string) (*user.User, string, error) {
	sc := &shopCalc{c: c}
	query := ""
	for {
		sc.clear()
		if err := shopDirList(c, sc, query); err != nil {
			return nil, "", err
		}
		sc.say("\r\n|07 |15S|07earch   |15E|07dit my entry   |15A|07ll   |15Q|07uit: ")
		key, err := getSessionIH(c.s).ReadKey()
		if err != nil {
			return nil, "", err
		}
		switch strings.ToUpper(string(rune(key))) {
		case "S":
			sc.say("S\r\n")
			q, qErr := sc.text("Search for (a machine, control, CAM or handle)", 30)
			if qErr != nil && !errors.Is(qErr, errShopCalcBack) {
				return nil, "", qErr
			}
			query = q
		case "A":
			query = ""
		case "E":
			sc.say("E\r\n")
			if err := shopDirEdit(c, sc); err != nil {
				if errors.Is(err, io.EOF) {
					return nil, "LOGOFF", err
				}
				return nil, "", err
			}
		default:
			return nil, "", nil
		}
	}
}

// shopDirList prints the matching members a screen at a time.
func shopDirList(c *cmdCtx, sc *shopCalc, query string) error {
	var rows []*user.User
	if c.userManager != nil {
		for _, u := range c.userManager.GetAllUsers() {
			if u.DeletedUser || !u.Validated || !u.HasShopProfile() || !u.ShopProfileMatches(query) {
				continue
			}
			rows = append(rows, u)
		}
	}
	sort.Slice(rows, func(i, j int) bool { return strings.ToLower(rows[i].Handle) < strings.ToLower(rows[j].Handle) })

	title := "SHOP DIRECTORY"
	if query != "" {
		title += ": " + query
	}
	sc.say("|15 " + title + "|08  (" + fmt.Sprint(len(rows)) + " shown)\r\n")
	sc.say("|09 Handle           Machines                 Controller     CAM\r\n")
	sc.say("|09 ---------------- ------------------------ -------------- ----------------\r\n")
	if len(rows) == 0 {
		sc.say("|08 Nobody yet. Press |15E|08 to add what you run.\r\n")
		return nil
	}
	page := max(c.termHeight-7, 5)
	for i, u := range rows {
		if i > 0 && i%page == 0 {
			c.e.pauseEnter(c.s, c.terminal, c.outputMode, "|08 -- more, press |15Enter|08 --|07")
			sc.say("\r\x1b[2K")
		}
		sc.say(fmt.Sprintf("|15 %-16s |07%-24s %-14s %-16s\r\n",
			ansi.TruncateRunes(u.Handle, 16, ""), ansi.TruncateRunes(u.Machines, 24, ""),
			ansi.TruncateRunes(u.Controller, 14, ""), ansi.TruncateRunes(u.CAMSoftware, 16, "")))
	}
	return nil
}

// shopDirEdit lets the caller change their own entry. Enter keeps a value;
// a single "-" clears it.
func shopDirEdit(c *cmdCtx, sc *shopCalc) error {
	if c.currentUser == nil || c.userManager == nil {
		return nil
	}
	u, ok := c.userManager.GetUser(c.currentUser.Handle)
	if !ok || u == nil {
		return nil
	}
	sc.say("\r\n|14 Your entry is shown to every caller.|08 Enter keeps a value, a dash (-) clears it.\r\n\r\n")
	fields := []struct {
		label string
		val   *string
	}{
		{"Machines (router, mill, lathe, laser, 3D printer...)", &u.Machines},
		{"Controller (GRBL, Mach3, Mach4, LinuxCNC, Centroid...)", &u.Controller},
		{"CAM software (RotatoCAM Pro, Fusion, VCarve...)", &u.CAMSoftware},
	}
	for _, f := range fields {
		sc.say("|07 " + f.label + "\r\n|08 now: |07" + orDash(*f.val) + "\r\n|07 : ")
		in, err := styledInput(c.terminal, c.s, c.outputMode, user.ShopFieldMax, "")
		sc.say("\r\n")
		if err != nil && !errors.Is(err, errInputAborted) {
			return err
		}
		switch v := strings.TrimSpace(in); {
		case v == "-":
			*f.val = ""
		case v != "":
			*f.val = ansi.TruncateRunes(stripControl(v), user.ShopFieldMax, "")
		}
	}
	if err := c.userManager.UpdateUser(u); err != nil {
		sc.say("|12 Could not save your entry.|07\r\n")
		return nil
	}
	c.currentUser.Machines, c.currentUser.Controller, c.currentUser.CAMSoftware = u.Machines, u.Controller, u.CAMSoftware
	sc.say("|10 Saved.|07\r\n")
	c.e.pauseEnter(c.s, c.terminal, c.outputMode, "|08 Press |15Enter|08.|07")
	return nil
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// stripControl drops control characters and pipe codes' leading bar, so a
// profile can't recolour or move the cursor on other callers' screens.
func stripControl(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r < 32 || r == 127 || r == '|' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
