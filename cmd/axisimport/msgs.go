package main

// axisimport msgs: copies the message bases of an AXIS BBS (its sd/msgs
// folder) into AXiS/3K's JAM message areas, keeping each post's date.
//
// Each AXIS area named in axis.ini (msgareaN=id|name) becomes a local
// AXiS/3K area tagged with the id in capitals, unless an area with that tag
// is already there (GENERAL), in which case the posts go into it. Areas that
// are only folders of posts (sn_support) get a name from extraNames. AXIS's
// email.msg is private mail and goes into PRIVMAIL. New areas copy their
// access, conference and new-user setting from the GENERAL area.
//
// Posts by the sysop's AXIS names (-sysop-names) are credited to the
// AXiS/3K sysop account. It writes through the same message code as the
// board, so it can run with the board up; run it once per area, since it
// does not look for posts it copied before (an area that already has posts
// is skipped unless -force).
//
//	axisimport msgs -dir sd/msgs -ini axis.ini -config configs -data data

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/message"
)

// axisPost is one message of an AXIS .msg file.
type axisPost struct {
	From, To, Subject, Body string
	Date                    time.Time
}

// extraNames names AXIS message folders that axis.ini does not list.
var extraNames = map[string]string{
	"sn_support": "Sysop Net: Support",
}

// parseAxisMsgs reads an AXIS .msg file: each post starts with a \x01MSG
// line, then key=value lines (num, from, to, subj, date, net), a blank line
// and the body up to the next \x01MSG line. Dates are local time.
func parseAxisMsgs(r io.Reader, loc *time.Location) ([]axisPost, error) {
	var out []axisPost
	var cur *axisPost
	inBody := false
	var body []string
	flush := func() {
		if cur != nil {
			cur.Body = strings.TrimRight(strings.Join(body, "\n"), "\n")
			out = append(out, *cur)
		}
	}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		if line == "\x01MSG" {
			flush()
			cur, inBody, body = &axisPost{}, false, nil
			continue
		}
		if cur == nil {
			continue
		}
		if inBody {
			body = append(body, line)
			continue
		}
		if line == "" {
			inBody = true
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		switch k {
		case "from":
			cur.From = v
		case "to":
			cur.To = v
		case "subj":
			cur.Subject = v
		case "date":
			if t, err := time.ParseInLocation("2006-01-02 15:04", v, loc); err == nil {
				cur.Date = t
			}
		}
	}
	flush()
	return out, sc.Err()
}

// readMsgAreaNames returns axis.ini's msgareaN=id|name lines as id to name.
func readMsgAreaNames(path string) (map[string]string, []string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = f.Close() }()
	names := map[string]string{}
	var order []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		k, v, ok := strings.Cut(line, "=")
		if !ok || !strings.HasPrefix(k, "msgarea") {
			continue
		}
		id, name, ok := strings.Cut(v, "|")
		id = strings.TrimSpace(id)
		if !ok || id == "" {
			continue
		}
		if _, seen := names[id]; !seen {
			order = append(order, id)
		}
		names[id] = strings.TrimSpace(name)
	}
	return names, order, sc.Err()
}

// userIDs maps lower-case handles to account IDs from users.json.
func userIDs(path string) (map[string]int, string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}
	var list []struct {
		ID     int    `json:"id"`
		Handle string `json:"handle"`
	}
	if err := json.Unmarshal(b, &list); err != nil {
		return nil, "", err
	}
	ids := map[string]int{}
	sysop := ""
	for _, u := range list {
		ids[strings.ToLower(u.Handle)] = u.ID
		if u.ID == 1 {
			sysop = u.Handle
		}
	}
	return ids, sysop, nil
}

func cmdMsgs(args []string) {
	fs := flag.NewFlagSet("msgs", flag.ExitOnError)
	dir := fs.String("dir", "sd/msgs", "AXIS msgs folder (a copy)")
	ini := fs.String("ini", "axis.ini", "AXIS axis.ini (a copy), for the area names")
	configDir := fs.String("config", "configs", "AXiS/3K config folder")
	dataDir := fs.String("data", "data", "AXiS/3K data folder")
	sysopNames := fs.String("sysop-names", "Rev,RevJMoney,Sysop", "AXIS names that are the sysop, comma separated")
	force := fs.Bool("force", false, "post into areas that already have posts")
	dryRun := fs.Bool("dry-run", false, "show what would be posted without writing")
	_ = fs.Parse(args)

	names, order, err := readMsgAreaNames(*ini)
	if err != nil {
		fmt.Fprintln(os.Stderr, "axisimport msgs:", err)
		os.Exit(1)
	}
	ids, sysop, err := userIDs(filepath.Join(*dataDir, "users", "users.json"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "axisimport msgs: users:", err)
		os.Exit(1)
	}
	isSysop := map[string]bool{}
	for _, n := range strings.Split(*sysopNames, ",") {
		isSysop[strings.ToLower(strings.TrimSpace(n))] = true
	}
	who := func(name string) (string, int) {
		if isSysop[strings.ToLower(name)] && sysop != "" {
			return sysop, 1
		}
		return name, ids[strings.ToLower(name)]
	}

	// Areas: every one axis.ini names, then any other .msg file.
	files, _ := filepath.Glob(filepath.Join(*dir, "*.msg"))
	sort.Strings(files)
	for _, f := range files {
		id := strings.TrimSuffix(filepath.Base(f), ".msg")
		if _, ok := names[id]; !ok && id != "email" {
			names[id] = extraNames[id]
			if names[id] == "" {
				names[id] = id
			}
			order = append(order, id)
		}
	}
	order = append(order, "email")

	serverCfg, err := config.LoadServerConfig(*configDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "axisimport msgs: config.json:", err)
		os.Exit(1)
	}
	mm, err := message.NewMessageManager(*dataDir, *configDir, serverCfg.BoardName, map[string]string{})
	if err != nil {
		fmt.Fprintln(os.Stderr, "axisimport msgs:", err)
		os.Exit(1)
	}
	defer func() { _ = mm.Close() }()
	tmpl, ok := mm.GetAreaByTag("GENERAL")
	if !ok {
		fmt.Fprintln(os.Stderr, "axisimport msgs: no GENERAL area to copy settings from")
		os.Exit(1)
	}

	loc := time.Local
	posted := 0
	for _, id := range order {
		tag := strings.ToUpper(id)
		private := id == "email"
		if private {
			tag = "PRIVMAIL"
		}
		area, exists := mm.GetAreaByTag(tag)
		if !exists {
			if *dryRun {
				fmt.Printf("would add area %s (%s)\n", tag, names[id])
			} else {
				newID, err := mm.AddArea(message.MessageArea{
					Tag: tag, Name: names[id], Description: names[id] + " (from AXIS)",
					ACSRead: tmpl.ACSRead, ACSWrite: tmpl.ACSWrite, ConferenceID: tmpl.ConferenceID,
					BasePath: "msgbases/loc_" + strings.ToLower(strings.ReplaceAll(id, "-", "_")),
					AreaType: "local", AutoJoin: tmpl.AutoJoin,
				})
				if err != nil {
					fmt.Fprintf(os.Stderr, "axisimport msgs: area %s: %v\n", tag, err)
					os.Exit(1)
				}
				fmt.Printf("added area %s (%s), id %d\n", tag, names[id], newID)
				area, _ = mm.GetAreaByID(newID)
			}
		}

		f, err := os.Open(filepath.Join(*dir, id+".msg"))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "axisimport msgs:", err)
			os.Exit(1)
		}
		posts, err := parseAxisMsgs(f, loc)
		_ = f.Close()
		if err != nil {
			fmt.Fprintln(os.Stderr, "axisimport msgs:", id, err)
			os.Exit(1)
		}
		if area != nil && !*force {
			if n, _ := mm.GetMessageCountForArea(area.ID); n > 0 {
				fmt.Printf("%s already has %d posts, skipped (use -force)\n", tag, n)
				continue
			}
		}
		for _, p := range posts {
			from, fromID := who(p.From)
			to, toID := who(p.To)
			if *dryRun || area == nil {
				fmt.Printf("  %s: %s -> %s  %q  %s\n", tag, from, to, p.Subject, p.Date.Format("2006-01-02 15:04"))
				continue
			}
			opts := message.PostOptions{Date: p.Date, Private: private, SenderID: fromID}
			if private {
				opts.RecipientID = toID
			}
			if _, err := mm.Post(area.ID, from, to, p.Subject, p.Body, opts); err != nil {
				fmt.Fprintf(os.Stderr, "axisimport msgs: %s %q: %v\n", tag, p.Subject, err)
				os.Exit(1)
			}
			posted++
		}
		fmt.Printf("%s: %d posts\n", tag, len(posts))
	}
	fmt.Printf("%d posts written\n", posted)
}
