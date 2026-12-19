// Command axisimport copies the user list from an AXIS BBS users.dat into an
// AXiS/3K users.json. It is fork-only (AXiS/3K by Rev. J. Money).
//
// Every imported account except the sysop's gets one test password, read
// from standard input so it never lands in a shell history or the process
// list. The sysop's AXIS record does not become a new account: its call and
// transfer counts are merged into the existing sysop account (-sysop-id),
// whose password is left alone.
//
// Run it with the board stopped; the board rewrites users.json as it runs.
//
// "axisimport msgs" copies the AXIS message bases instead (see msgs.go).
//
//	axisimport -dat users.dat -data data/users -sysop-handle RevJMoney < pw.txt
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/user"
)

// axisUser is one [user] block of an AXIS users.dat.
type axisUser map[string]string

func (a axisUser) int(k string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(a[k]))
	return n
}

func (a axisUser) time(k string) time.Time {
	n, err := strconv.ParseInt(strings.TrimSpace(a[k]), 10, 64)
	if err != nil || n <= 0 {
		return time.Time{}
	}
	return time.Unix(n, 0).UTC()
}

// parseUsersDat reads the [user] blocks of key=value lines.
func parseUsersDat(r io.Reader) ([]axisUser, error) {
	var out []axisUser
	var cur axisUser
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		switch {
		case strings.TrimSpace(line) == "[user]":
			cur = axisUser{}
			out = append(out, cur)
		case cur != nil:
			if k, v, ok := strings.Cut(line, "="); ok {
				cur[strings.TrimSpace(k)] = v
			}
		}
	}
	return out, sc.Err()
}

// note keeps the AXIS fields V3 has no place for, for the sysop to see.
func note(a axisUser) string {
	var parts []string
	for _, k := range []string{"email", "tagline"} {
		if v := strings.TrimSpace(a[k]); v != "" {
			parts = append(parts, k+": "+v)
		}
	}
	parts = append(parts, "imported from AXIS user "+a["id"])
	return strings.Join(parts, "; ")
}

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "msgs" {
		cmdMsgs(os.Args[2:])
		return
	}
	dat := flag.String("dat", "users.dat", "AXIS users.dat (a copy)")
	data := flag.String("data", "data/users", "AXiS/3K users folder holding users.json")
	sysopHandle := flag.String("sysop-handle", "RevJMoney", "AXIS handle of the sysop, merged into -sysop-id")
	sysopID := flag.Int("sysop-id", 1, "AXiS/3K user id of the sysop account")
	level := flag.Int("level", 10, "access level for imported validated users (never above 254)")
	newLevel := flag.Int("new-level", 1, "access level for imported unvalidated users")
	flag.Parse()
	if *level > 254 {
		*level = 254
	}

	pw, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	pw = strings.TrimRight(pw, "\r\n")
	if pw == "" {
		fmt.Fprintln(os.Stderr, "axisimport: give the test password on standard input")
		os.Exit(2)
	}

	f, err := os.Open(*dat)
	if err != nil {
		fmt.Fprintln(os.Stderr, "axisimport:", err)
		os.Exit(1)
	}
	users, err := parseUsersDat(f)
	_ = f.Close()
	if err != nil {
		fmt.Fprintln(os.Stderr, "axisimport:", err)
		os.Exit(1)
	}

	um, err := user.NewUserManager(*data)
	if err != nil {
		fmt.Fprintln(os.Stderr, "axisimport:", err)
		os.Exit(1)
	}

	added, merged, skipped := 0, 0, 0
	for _, a := range users {
		handle := strings.TrimSpace(a["handle"])
		if handle == "" {
			continue
		}
		if strings.EqualFold(handle, *sysopHandle) {
			s, ok := um.GetUserByID(*sysopID)
			if !ok {
				fmt.Printf("sysop id %d not found, %s left out\n", *sysopID, handle)
				skipped++
				continue
			}
			if c := a.int("calls"); c > s.TimesCalled {
				s.TimesCalled = c
			}
			if up := a.int("uploads"); up > s.NumUploads {
				s.NumUploads = up
			}
			if dn := a.int("downloads"); dn > s.NumDownloads {
				s.NumDownloads = dn
			}
			if c := a.time("created"); !c.IsZero() && (s.CreatedAt.IsZero() || c.Before(s.CreatedAt)) {
				s.CreatedAt = c
			}
			s.LastLogin = later(s.LastLogin, a.time("last_call"))
			if s.RealName == "" {
				s.RealName = strings.TrimSpace(a["real_name"])
			}
			if s.GroupLocation == "" {
				s.GroupLocation = strings.TrimSpace(a["location"])
			}
			if err := um.UpdateUserByID(s); err != nil {
				fmt.Fprintln(os.Stderr, "axisimport: sysop merge:", err)
				os.Exit(1)
			}
			fmt.Printf("merged %s into user %d (%s)\n", handle, *sysopID, s.Handle)
			merged++
			continue
		}

		validated := strings.EqualFold(strings.TrimSpace(a["status"]), "validated")
		_, err := um.AddUserWith(pw, handle, strings.TrimSpace(a["real_name"]), strings.TrimSpace(a["location"]), func(u *user.User) {
			u.Validated = validated
			u.AccessLevel = *newLevel
			if validated {
				u.AccessLevel = *level
			}
			u.TimesCalled = a.int("calls")
			u.NumUploads = a.int("uploads")
			u.NumDownloads = a.int("downloads")
			if c := a.time("created"); !c.IsZero() {
				u.CreatedAt = c
			}
			u.LastLogin = a.time("last_call")
			u.PrivateNote = note(a)
		})
		switch {
		case errors.Is(err, user.ErrHandleExists):
			fmt.Printf("%s already here, left alone\n", handle)
			skipped++
		case err != nil:
			fmt.Printf("%s not imported: %v\n", handle, err)
			skipped++
		default:
			fmt.Printf("added %s\n", handle)
			added++
		}
	}
	fmt.Printf("%d added, %d merged, %d left alone\n", added, merged, skipped)
}
