package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/config"
	"github.com/ViSiON-3/vision-3-bbs/internal/message"
)

// --- radnet command ---
//
// `helper radnet` moves posts between this board's message areas and
// NecroTechs RadNet (github.com/longwoodgeek/necrotechs-radnet) as a
// radnet-bridge v1 bundle: JSON Lines that `python -m radnet bridge
// export|import` reads and writes. The sysop carries the file, or exchange
// --server downloads a RadNet station's published export (an http(s) URL)
// into the inbox first; nothing is ever sent. Only areas with "radnet": true in message_areas.json
// (helper areas set --radnet on) take part, both ways.
//
// Export writes every post of each flagged area. A post's origin is
// axis:<station>:<TAG>.<number> and its board's axis:<station>:<TAG>, titled
// with the area's name. Posts that came from RadNet are not sent back.
//
// Import posts each RadNet post into the flagged area its board belongs to:
// the area a board origin of ours names, else the flagged area whose name is
// the board's title (any case). Posts on other boards are counted and left.
// An imported post keeps its origin in a RADNET-ORIGIN kludge, which is how a
// second import skips it and how export knows it came from RadNet. Posts
// whose origin starts "axis:" are AXIS posts already and are skipped. Nothing
// in a bundle is signed, so imported posts end "[via <network>, unverified]".
// A post whose parent is one of our posts in the same area (axis:..:TAG.<n>)
// or a RadNet post already imported there is posted as a reply to it, so it
// threads; any other parent is ignored.

const (
	radnetFormat     = "radnet-bridge"
	radnetMaxBytes   = 8 << 20 // RadNet's import caps
	radnetMaxLine    = 16 << 10
	radnetMaxRecords = 5000
	radnetOriginKey  = "RADNET-ORIGIN:"
	radnetSubjectMax = 72
)

var (
	radnetNetworkRe = regexp.MustCompile(`^[a-z0-9-]{1,16}$`)
	radnetStationRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
	radnetIDRe      = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)
	ansiEscapeRe    = regexp.MustCompile("\x1b(\\[[\x20-\x3f]*[\x40-\x7e]|.)")
	pipeColourRe    = regexp.MustCompile(`\|([01][0-9]|2[0-3])`)
)

func printRadnetHelp(errMsg string) {
	w := os.Stderr
	printHeader()
	_, _ = fmt.Fprintln(w)
	if errMsg != "" {
		_, _ = fmt.Fprintln(w, bullet(errMsg))
	}
	_, _ = fmt.Fprintln(w, bullet("Required Format: helper radnet <export|import> [options] <file>"))
	_, _ = fmt.Fprintln(w, bullet("              or helper radnet exchange [options]"))
	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, helpcmd("EXPORT", "Write the RadNet-flagged areas to a new radnet-bridge v1 bundle"))
	_, _ = fmt.Fprintln(w, helpcmd("IMPORT", "Post a bundle's RadNet posts into the matching flagged areas"))
	_, _ = fmt.Fprintln(w, helpcmd("EXCHANGE", "Import every bundle in --dir/inbox, then export a new one to --dir/outbox"))
	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, helpopt("--station NAME", "This board's station name in origins (export; default: board name)"))
	_, _ = fmt.Fprintln(w, helpopt("--config DIR", "Config directory (default: configs)"))
	_, _ = fmt.Fprintln(w, helpopt("--data DIR", "Data directory (default: data)"))
	_, _ = fmt.Fprintln(w, helpopt("--dry-run", "Import: show what would be posted without writing"))
	_, _ = fmt.Fprintln(w, helpopt("--dir DIR", "Exchange: folder holding inbox/ and outbox/ (default: data/radnet)"))
	_, _ = fmt.Fprintln(w, helpopt("--server URL", "Exchange: first download a RadNet export from this http(s) URL"))
	_, _ = fmt.Fprintln(w)
	_, _ = fmt.Fprintln(w, "  Flag an area first: helper areas set --tag FIELD_REPORTS --radnet on")
	_, _ = fmt.Fprintln(w)
}

func cmdRadnet(args []string) {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})))
	if len(args) < 1 {
		printRadnetHelp("")
		os.Exit(1)
	}
	switch strings.ToLower(args[0]) {
	case "export":
		os.Exit(runRadnetExport(args[1:]))
	case "import":
		os.Exit(runRadnetImport(args[1:]))
	case "exchange":
		os.Exit(runRadnetExchange(args[1:]))
	case "help", "--help", "-h":
		printRadnetHelp("")
	default:
		printRadnetHelp(fmt.Sprintf("Unknown subcommand: %s", args[0]))
		os.Exit(1)
	}
}

// openRadnetManager opens the message areas and returns the flagged ones.
func openRadnetManager(configDir, dataDir string) (*message.MessageManager, string, []*message.MessageArea, error) {
	boardName := "AXIS3K"
	if cfg, err := config.LoadServerConfig(configDir); err == nil && cfg.BoardName != "" {
		boardName = cfg.BoardName
	}
	mm, err := message.NewMessageManager(dataDir, configDir, boardName, nil)
	if err != nil {
		return nil, "", nil, err
	}
	var flagged []*message.MessageArea
	for _, a := range mm.ListAreas() {
		if a.RadNet {
			flagged = append(flagged, a)
		}
	}
	sort.SliceStable(flagged, func(i, j int) bool { return flagged[i].Position < flagged[j].Position })
	return mm, boardName, flagged, nil
}

func runRadnetExport(args []string) int {
	fs := flag.NewFlagSet("radnet export", flag.ContinueOnError)
	station := fs.String("station", "", "Station name in origins (default: the board name, made safe)")
	configDir := fs.String("config", "configs", "Config directory")
	dataDir := fs.String("data", "data", "Data directory")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		printRadnetHelp("export needs one output file")
		return 2
	}
	out := fs.Arg(0)
	mm, boardName, areas, err := openRadnetManager(*configDir, *dataDir)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}
	defer func() { _ = mm.Close() }()
	if *station == "" {
		*station = radnetIDPart(boardName, 64)
	}
	if len(areas) == 0 {
		_, _ = fmt.Fprintln(os.Stderr, "Error: no message area has radnet on (helper areas set --tag TAG --radnet on)")
		return 1
	}
	var buf bytes.Buffer
	res, err := radnetExport(mm, *station, areas, &buf)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}
	if err := writeNewFile(out, buf.Bytes()); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}
	fmt.Printf("%s: %d board(s), %d post(s), %d from RadNet not sent back, station %s\n",
		filepath.Base(out), res.boards, res.posts, res.skipped, *station)
	return 0
}

// writeNewFile writes data to a file that must not exist yet: a bundle
// already handed on is never overwritten.
func writeNewFile(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return err
	}
	return f.Close()
}

func runRadnetImport(args []string) int {
	fs := flag.NewFlagSet("radnet import", flag.ContinueOnError)
	configDir := fs.String("config", "configs", "Config directory")
	dataDir := fs.String("data", "data", "Data directory")
	dryRun := fs.Bool("dry-run", false, "Show what would be posted without writing")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		printRadnetHelp("import needs one bundle file")
		return 2
	}
	data, err := readCappedFile(fs.Arg(0), radnetMaxBytes)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}
	mm, _, areas, err := openRadnetManager(*configDir, *dataDir)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}
	defer func() { _ = mm.Close() }()
	if len(areas) == 0 {
		_, _ = fmt.Fprintln(os.Stderr, "Error: no message area has radnet on (helper areas set --tag TAG --radnet on)")
		return 1
	}
	res, err := radnetImport(mm, areas, data, time.Now(), *dryRun)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}
	verb := "posted"
	if *dryRun {
		verb = "would post"
	}
	for _, a := range areas {
		if n := res.perArea[a.Tag]; n > 0 {
			fmt.Printf("  %s: %s %d\n", a.Tag, verb, n)
		}
	}
	fmt.Printf("%s %d (%d as replies), already here %d, AXIS posts skipped %d, on boards with no flagged area %d, rejected %d\n",
		verb, res.posts, res.threaded, res.duplicates, res.fromAxis, res.noArea, res.rejected)
	for _, e := range res.errors {
		fmt.Println("  " + e)
	}
	return 0
}

func readCappedFile(path string, max int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > max {
		return nil, errors.New("bundle is over 8 MB")
	}
	return data, nil
}

// --- text ---

// radnetPlain is s as UTF-8 plain text: ANSI escapes and |00..|23 pipe
// colours removed, CR line ends as LF, other control characters as spaces.
func radnetPlain(s string) string {
	s = ansiEscapeRe.ReplaceAllString(s, "")
	s = pipeColourRe.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) {
			return ' '
		}
		return r
	}, s)
}

// radnetCut keeps at most n characters, as RadNet counts them; a cut text
// ends " [truncated]" like RadNet's own.
func radnetCut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	const tag = " [truncated]"
	r := []rune(s)
	return string(r[:n-len(tag)]) + tag
}

// radnetIDPart makes s safe for one part of an origin.
func radnetIDPart(s string, max int) string {
	b := []byte(s)
	for i, c := range b {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-') {
			b[i] = '_'
		}
	}
	if len(b) == 0 {
		return "_"
	}
	if len(b) > max {
		b = b[:max]
	}
	return string(b)
}

// radnetOriginOK is RadNet's origin pattern: network:station:id.
func radnetOriginOK(o string) bool {
	parts := strings.SplitN(o, ":", 3)
	return len(parts) == 3 && radnetNetworkRe.MatchString(parts[0]) &&
		radnetStationRe.MatchString(parts[1]) && radnetIDRe.MatchString(parts[2])
}

// radnetHeader is a one-line header field: plain, single spaced, at most max
// characters, or fallback when nothing is left.
func radnetHeader(s, fallback string, max int) string {
	s = strings.Join(strings.Fields(radnetPlain(s)), " ")
	if s == "" {
		return fallback
	}
	if r := []rune(s); len(r) > max {
		s = string(r[:max])
	}
	return s
}

// --- export ---

type radnetExportResult struct{ boards, posts, skipped int }

// radnetLine writes v as one JSON line, keys sorted, with no HTML escaping.
func radnetLine(w *bytes.Buffer, v map[string]any) error {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return err
	}
	w.Write(b.Bytes())
	return nil
}

// radnetOrigins maps each message number in an area that came from RadNet
// to the RADNET-ORIGIN kludge it carries.
func radnetOrigins(mm *message.MessageManager, areaID int) (map[int]string, error) {
	b, err := mm.GetBase(areaID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = b.Close() }()
	total, err := b.GetMessageCount()
	if err != nil {
		return nil, err
	}
	out := map[int]string{}
	for n := 1; n <= total; n++ {
		m, err := b.ReadMessage(n)
		if err != nil {
			continue
		}
		for _, k := range m.Kludges {
			if len(k) > len(radnetOriginKey) && strings.EqualFold(k[:len(radnetOriginKey)], radnetOriginKey) {
				out[n] = strings.TrimSpace(k[len(radnetOriginKey):])
			}
		}
	}
	return out, nil
}

func radnetExport(mm *message.MessageManager, station string, areas []*message.MessageArea, w *bytes.Buffer) (radnetExportResult, error) {
	var res radnetExportResult
	if !radnetStationRe.MatchString(station) {
		return res, errors.New("station must be 1 to 64 of A-Z a-z 0-9 . _ -")
	}
	var records []map[string]any
	for _, a := range areas {
		boardOrigin := "axis:" + station + ":" + radnetIDPart(a.Tag, 128)
		imported, err := radnetOrigins(mm, a.ID)
		if err != nil {
			return res, fmt.Errorf("area %s: %w", a.Tag, err)
		}
		var posts []map[string]any
		err = mm.EachMessage(a.ID, func(m *message.DisplayMessage) bool {
			return !m.IsDeleted && !m.IsPrivate
		}, func(m *message.DisplayMessage) bool {
			if imported[m.MsgNum] != "" {
				res.skipped++
				return true
			}
			body := radnetPlain(ansi.DecodeBody(m.Body, m.Charset))
			posts = append(posts, map[string]any{
				"type":   "post",
				"origin": boardOrigin + "." + strconv.Itoa(m.MsgNum),
				"board":  boardOrigin,
				"parent": nil,
				"author": radnetCut(radnetHeader(ansi.DecodeBody(m.From, m.Charset), "unknown", 1000), 32),
				"title":  radnetCut(radnetHeader(ansi.DecodeBody(m.Subject, m.Charset), "(no subject)", 1000), 100),
				"body":   radnetCut(strings.TrimRight(body, "\n "), 4000),
			})
			return true
		})
		if err != nil {
			return res, fmt.Errorf("area %s: %w", a.Tag, err)
		}
		records = append(records, map[string]any{
			"type": "board", "origin": boardOrigin, "author": station,
			"title": radnetCut(radnetHeader(a.Name, a.Tag, 1000), 100),
		})
		res.boards++
		records = append(records, posts...)
		res.posts += len(posts)
	}
	if err := radnetLine(w, map[string]any{
		"format": radnetFormat, "version": 1, "network": "axis", "station": station, "records": len(records),
	}); err != nil {
		return res, err
	}
	for _, r := range records {
		if err := radnetLine(w, r); err != nil {
			return res, err
		}
	}
	return res, nil
}

// --- import ---

type radnetImportResult struct {
	posts, duplicates, fromAxis, noArea, rejected int
	threaded                                      int // posts made replies to a post here
	perArea                                       map[string]int
	errors                                        []string
}

// radnetLoc is where a post imported from RadNet sits: its area and number.
type radnetLoc struct{ areaID, num int }

// radnetSeen is every RADNET-ORIGIN already in the flagged areas, with where
// that post sits (so a reply to it can be threaded).
func radnetSeen(mm *message.MessageManager, areas []*message.MessageArea) (map[string]radnetLoc, error) {
	seen := map[string]radnetLoc{}
	for _, a := range areas {
		origins, err := radnetOrigins(mm, a.ID)
		if err != nil {
			return nil, fmt.Errorf("area %s: %w", a.Tag, err)
		}
		for n, o := range origins {
			seen[o] = radnetLoc{a.ID, n}
		}
	}
	return seen, nil
}

// radnetParentNum is the number, in area, of the post a RadNet post's parent
// names, or 0 when it is not one we can find there: either one of our own
// posts (axis:<station>:<TAG>.<n> with this area's tag) or a RadNet post
// imported earlier. A reply whose parent is elsewhere is posted unthreaded.
func radnetParentNum(mm *message.MessageManager, area *message.MessageArea, parent string, seen map[string]radnetLoc) int {
	if parent == "" {
		return 0
	}
	if loc, ok := seen[parent]; ok {
		if loc.areaID == area.ID && loc.num > 0 {
			return loc.num
		}
		return 0
	}
	p := strings.SplitN(parent, ":", 3)
	if len(p) != 3 || p[0] != "axis" {
		return 0
	}
	tag, num, ok := strings.Cut(p[2], ".")
	if !ok || !strings.EqualFold(tag, radnetIDPart(area.Tag, 128)) {
		return 0
	}
	n, err := strconv.Atoi(num)
	if err != nil || n < 1 {
		return 0
	}
	if _, err := mm.GetMessage(area.ID, n); err != nil {
		return 0
	}
	return n
}

// radnetString is field k of rec when it is a string.
func radnetString(rec map[string]any, k string) (string, bool) {
	s, ok := rec[k].(string)
	return s, ok
}

func radnetImport(mm *message.MessageManager, areas []*message.MessageArea, data []byte, now time.Time, dryRun bool) (radnetImportResult, error) {
	res := radnetImportResult{perArea: map[string]int{}}
	reject := func(line int, why string) {
		res.rejected++
		if len(res.errors) < 20 {
			res.errors = append(res.errors, fmt.Sprintf("line %d: %s", line, why))
		}
	}
	if len(data) > radnetMaxBytes {
		return res, errors.New("bundle is over 8 MB")
	}
	var lines []string
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 64<<10), radnetMaxLine+2)
	for sc.Scan() {
		lines = append(lines, strings.TrimRight(sc.Text(), "\r"))
	}
	if err := sc.Err(); err != nil {
		return res, fmt.Errorf("bundle line too long or unreadable: %w", err)
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return res, errors.New("empty bundle")
	}
	var head map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &head); err != nil {
		return res, errors.New("not a radnet-bridge v1 bundle")
	}
	network, _ := radnetString(head, "network")
	if f, _ := radnetString(head, "format"); f != radnetFormat || head["version"] != float64(1) || !radnetNetworkRe.MatchString(network) {
		return res, errors.New("not a radnet-bridge v1 bundle")
	}
	if len(lines)-1 > radnetMaxRecords {
		return res, errors.New("too many records")
	}

	byTag := map[string]*message.MessageArea{}
	byName := map[string]*message.MessageArea{}
	for _, a := range areas {
		byTag[strings.ToUpper(radnetIDPart(a.Tag, 128))] = a
		byName[strings.ToLower(strings.TrimSpace(a.Name))] = a
	}
	seen, err := radnetSeen(mm, areas)
	if err != nil {
		return res, err
	}
	boards := map[string]string{} // board origin -> title

	for n := 1; n < len(lines); n++ {
		line := n + 1
		if strings.TrimSpace(lines[n]) == "" {
			continue
		}
		var rec map[string]any
		if err := json.Unmarshal([]byte(lines[n]), &rec); err != nil {
			reject(line, "not a JSON object")
			continue
		}
		origin, ok := radnetString(rec, "origin")
		if !ok || !radnetOriginOK(origin) {
			reject(line, "invalid origin reference")
			continue
		}
		typ, _ := radnetString(rec, "type")
		switch typ {
		case "board":
			title, _ := radnetString(rec, "title")
			boards[origin] = title
			continue
		case "post":
		default:
			reject(line, "unknown record type")
			continue
		}
		board, ok := radnetString(rec, "board")
		if !ok || !radnetOriginOK(board) {
			reject(line, "invalid board reference")
			continue
		}
		if strings.HasPrefix(origin, "axis:") {
			res.fromAxis++
			continue
		}
		if _, dup := seen[origin]; dup {
			res.duplicates++
			continue
		}
		// The area: one of ours named by the board origin, else by title.
		var area *message.MessageArea
		if p := strings.SplitN(board, ":", 3); p[0] == "axis" {
			area = byTag[strings.ToUpper(p[2])]
		}
		if area == nil {
			area = byName[strings.ToLower(strings.TrimSpace(boards[board]))]
		}
		if area == nil {
			res.noArea++
			continue
		}
		title, _ := radnetString(rec, "title")
		author, _ := radnetString(rec, "author")
		body, _ := radnetString(rec, "body")
		subject := radnetHeader(title, "(no subject)", radnetSubjectMax)
		from := radnetHeader(author, "unknown", 36)
		via := strings.SplitN(origin, ":", 2)[0]
		text := strings.TrimRight(radnetPlain(body), "\n ") + "\n\n[via " + via + ", unverified]"
		parent, _ := radnetString(rec, "parent")
		replyTo := radnetParentNum(mm, area, parent, seen)
		num := 0
		if !dryRun {
			n, err := mm.Post(area.ID, from, message.MsgToUserAll, subject, text, message.PostOptions{
				Date:       now,
				ReplyToNum: replyTo,
				Kludges:    []string{"CHRS: UTF-8 4", radnetOriginKey + " " + origin},
			})
			if err != nil {
				reject(line, "the message base did not take it: "+err.Error())
				continue
			}
			num = n
		}
		seen[origin] = radnetLoc{area.ID, num}
		if replyTo > 0 {
			res.threaded++
		}
		res.posts++
		res.perArea[area.Tag]++
	}
	return res, nil
}

// --- exchange ---

// radnetOutboxKeep is how many bundles exchange leaves in outbox/. Each is a
// whole export, so only the newest is needed; a few older ones are kept in
// case one is being copied when the next is written.
const (
	radnetOutboxKeep = 7
	radnetLatestName = "axis-latest.jsonl"
)

// runRadnetExchange is the daily event: every *.jsonl in <dir>/inbox is
// imported, oldest name first, and moved to inbox/done (or inbox/bad when
// the whole bundle is refused); then the flagged areas are exported to a new
// <dir>/outbox/axis-<station>-<time>.jsonl for a RadNet station to take.
func runRadnetExchange(args []string) int {
	fs := flag.NewFlagSet("radnet exchange", flag.ContinueOnError)
	dir := fs.String("dir", filepath.Join("data", "radnet"), "Folder holding inbox/ and outbox/")
	station := fs.String("station", "", "Station name in origins (default: the board name, made safe)")
	configDir := fs.String("config", "configs", "Config directory")
	dataDir := fs.String("data", "data", "Data directory")
	server := fs.String("server", "", "First download a RadNet station's export from this http(s) URL into the inbox")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	mm, boardName, areas, err := openRadnetManager(*configDir, *dataDir)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}
	defer func() { _ = mm.Close() }()
	if *station == "" {
		*station = radnetIDPart(boardName, 64)
	}
	if len(areas) == 0 {
		_, _ = fmt.Fprintln(os.Stderr, "Error: no message area has radnet on (helper areas set --tag TAG --radnet on)")
		return 1
	}
	now := time.Now()
	if *server != "" {
		// A failed download is reported and the exchange goes on: bundles
		// already in the inbox are still imported and the outbox still written.
		client := &http.Client{Timeout: radnetPullTimeout}
		if name, err := radnetPull(client, *server, filepath.Join(*dir, "inbox"), now); err != nil {
			fmt.Printf("server %s: download failed: %v\n", radnetURLLabel(*server), err)
		} else {
			fmt.Printf("server %s: saved inbox/%s\n", radnetURLLabel(*server), name)
		}
	}
	res, err := radnetExchange(mm, areas, *dir, *station, now)
	for _, line := range res {
		fmt.Println(line)
	}
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		return 1
	}
	return 0
}

// radnetExchange does runRadnetExchange's work and returns its report lines.
func radnetExchange(mm *message.MessageManager, areas []*message.MessageArea, dir, station string, now time.Time) ([]string, error) {
	var report []string
	inbox, outbox := filepath.Join(dir, "inbox"), filepath.Join(dir, "outbox")
	done, bad := filepath.Join(inbox, "done"), filepath.Join(inbox, "bad")
	for _, d := range []string{done, bad, outbox} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return report, err
		}
	}
	files, err := filepath.Glob(filepath.Join(inbox, "*.jsonl"))
	if err != nil {
		return report, err
	}
	sort.Strings(files)
	stamp := now.Format("20060102-150405")
	for _, f := range files {
		name := filepath.Base(f)
		to := filepath.Join(done, stamp+"-"+name)
		data, err := readCappedFile(f, radnetMaxBytes)
		var res radnetImportResult
		if err == nil {
			res, err = radnetImport(mm, areas, data, now, false)
		}
		if err != nil {
			to = filepath.Join(bad, stamp+"-"+name)
			report = append(report, fmt.Sprintf("inbox %s refused: %v (moved to inbox/bad)", name, err))
		} else {
			report = append(report, fmt.Sprintf("inbox %s: posted %d (%d as replies), already here %d, AXIS posts %d, no flagged area %d, rejected %d",
				name, res.posts, res.threaded, res.duplicates, res.fromAxis, res.noArea, res.rejected))
			for _, e := range res.errors {
				report = append(report, "  "+e)
			}
		}
		if err := os.Rename(f, to); err != nil {
			return report, fmt.Errorf("moving %s out of the inbox: %w", name, err)
		}
	}

	var buf bytes.Buffer
	res, err := radnetExport(mm, station, areas, &buf)
	if err != nil {
		return report, err
	}
	out := filepath.Join(outbox, "axis-"+station+"-"+stamp+".jsonl")
	if err := writeNewFile(out, buf.Bytes()); err != nil {
		return report, err
	}
	report = append(report, fmt.Sprintf("outbox %s: %d board(s), %d post(s)", filepath.Base(out), res.boards, res.posts))

	// The same bundle under a name that never changes, which the board
	// serves on its telnet port at /radnet/axis-latest.jsonl. Replaced in one
	// rename, so a download never sees half a file.
	tmp := filepath.Join(outbox, ".axis-latest.tmp")
	if err := os.WriteFile(tmp, buf.Bytes(), 0o644); err != nil {
		return report, err
	}
	if err := os.Rename(tmp, filepath.Join(outbox, radnetLatestName)); err != nil {
		return report, err
	}

	old, _ := filepath.Glob(filepath.Join(outbox, "axis-"+station+"-*.jsonl"))
	sort.Strings(old)
	for len(old) > radnetOutboxKeep {
		_ = os.Remove(old[0])
		old = old[1:]
	}
	return report, nil
}

const radnetPullTimeout = 60 * time.Second

// radnetPull downloads the radnet-bridge bundle at rawURL (http or https)
// into inbox as pull-<time>.jsonl and returns that name. It only reads: a
// RadNet station publishes its `bridge export` at the URL, and the exchange
// imports it like any other inbox file, so a bundle pulled twice adds
// nothing. A reply other than 200, a body over radnetMaxBytes, or one whose
// first line is not a v1 header is refused and nothing is saved.
func radnetPull(client *http.Client, rawURL, inbox string, now time.Time) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New("server must be an http:// or https:// URL")
	}
	req, err := http.NewRequest(http.MethodGet, u.String(), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "axis3k-helper-radnet")
	resp, err := client.Do(req)
	if err != nil {
		return "", errors.New(radnetURLError(err, rawURL))
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("server answered %s", resp.Status)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, radnetMaxBytes+1))
	if err != nil {
		return "", errors.New(radnetURLError(err, rawURL))
	}
	if len(data) > radnetMaxBytes {
		return "", errors.New("bundle too large")
	}
	first, _, _ := bytes.Cut(data, []byte("\n"))
	var head struct {
		Format  string `json:"format"`
		Version int    `json:"version"`
	}
	if json.Unmarshal(first, &head) != nil || head.Format != radnetFormat || head.Version != 1 {
		return "", errors.New("not a radnet-bridge v1 bundle")
	}
	if err := os.MkdirAll(inbox, 0o755); err != nil {
		return "", err
	}
	name := "pull-" + now.Format("20060102-150405") + ".jsonl"
	if err := writeNewFile(filepath.Join(inbox, name), data); err != nil {
		return "", err
	}
	return name, nil
}

// radnetURLLabel is rawURL for the event log, without any user:password or
// query, which could hold a secret.
func radnetURLLabel(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return "(bad URL)"
	}
	return u.Scheme + "://" + u.Host + u.Path
}

// radnetURLError is err's text with the full URL replaced by its label.
func radnetURLError(err error, rawURL string) string {
	return strings.ReplaceAll(err.Error(), rawURL, radnetURLLabel(rawURL))
}
