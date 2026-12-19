package menu

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/editor"
	"github.com/ViSiON-3/vision-3-bbs/internal/file"
	"github.com/ViSiON-3/vision-3-bbs/internal/fileimport"
	"github.com/ViSiON-3/vision-3-bbs/internal/terminalio"
	"github.com/ViSiON-3/vision-3-bbs/internal/user"
	"github.com/ViSiON-3/vision-3-bbs/internal/ziplab"
)

// sysopImportChoices are the batch import's switches.
type sysopImportChoices struct {
	move, filesBBS, dates, scan, dryFirst bool
}

func onOff(b bool, on, off string) string {
	if b {
		return "|10" + on
	}
	return "|12" + off
}

// runSysopFileImport is the interactive batch file import
// (RUN:SYSOPFILEIMPORT): pick a folder and a file area, set the switches,
// look at a dry run, then import with each file scanned by ZipLab and the
// progress shown live.
func runSysopFileImport(c *cmdCtx, _ string) (*user.User, string, error) {
	if !c.sysopOnly() {
		return nil, "", nil
	}
	// 1. Source folder.
	var dir string
	var count int
	for {
		c.sysopHeader("Batch File Import")
		c.w("|07Adds every file in a folder on this server to a file area. Each file is\r\n" +
			"|07copied to a private staging folder and checked by ZipLab before it goes in.\r\n\r\n")
		answer, err := c.sysopAsk("|15Source folder |08(Enter to cancel)|15: |07", 70)
		if err != nil || answer == "" {
			return nil, "", err
		}
		dir = c.boardPath(answer)
		st, serr := os.Stat(dir)
		if serr != nil || !st.IsDir() {
			c.w("|12Not a folder: " + sysopSafe(dir) + "|07\r\n")
			if perr := c.sysopPause(); perr != nil {
				return nil, "", perr
			}
			continue
		}
		cands, cerr := fileimport.Candidates(dir)
		if cerr != nil {
			c.w("|12Cannot read the folder: " + sysopSafe(cerr.Error()) + "|07\r\n")
			if perr := c.sysopPause(); perr != nil {
				return nil, "", perr
			}
			continue
		}
		count = len(cands)
		if count == 0 {
			c.w("|14No importable files in " + sysopSafe(dir) + ".|07\r\n")
			if perr := c.sysopPause(); perr != nil {
				return nil, "", perr
			}
			continue
		}
		break
	}

	// 2. Target area.
	areas, err := fileimport.LoadFileAreas(c.e.RootConfigPath)
	if err != nil || len(areas) == 0 {
		c.w("|12No file areas are configured.|07\r\n")
		return nil, "", c.sysopPause()
	}
	area, ok, err := c.pickFileArea(areas, dir, count)
	if err != nil || !ok {
		return nil, "", err
	}

	// 3. Switches.
	ch := sysopImportChoices{filesBBS: true, dates: true, scan: fileimport.ScanDefault(c.e.RootConfigPath), dryFirst: true}
	for {
		c.sysopHeader("Batch File Import: Options")
		c.w(fmt.Sprintf("|07Folder |15%s |08(%d files)|07\r\n|07Area   |15%s |08(%s)|07\r\n\r\n",
			sysopSafe(dir), count, sysopSafe(area.Name), sysopSafe(area.Tag)))
		c.w(" |08[|151|08] |07Mode ............. " + onOff(ch.move, "MOVE |08(source removed after import)", "COPY |08(source kept)") + "|07\r\n")
		c.w(" |08[|152|08] |07Read FILES.BBS ... " + onOff(ch.filesBBS, "YES", "NO") + "|07\r\n")
		c.w(" |08[|153|08] |07Preserve dates ... " + onOff(ch.dates, "YES", "NO") + "|07\r\n")
		c.w(" |08[|154|08] |07ZipLab / ClamAV .. " + onOff(ch.scan, "SCAN EVERY FILE", "OFF") + "|07\r\n")
		c.w(" |08[|155|08] |07Dry run first .... " + onOff(ch.dryFirst, "YES", "NO") + "|07\r\n\r\n")
		c.w(" |08[|15G|08] |10Go     |08[|15Q|08] |07Cancel\r\n\r\n|15Choice|08: |07")
		key, kerr := getSessionIH(c.s).ReadKey()
		if kerr != nil {
			return nil, "", kerr
		}
		switch key {
		case '1':
			ch.move = !ch.move
		case '2':
			ch.filesBBS = !ch.filesBBS
		case '3':
			ch.dates = !ch.dates
		case '4':
			ch.scan = !ch.scan
		case '5':
			ch.dryFirst = !ch.dryFirst
		case 'q', 'Q', editor.KeyEsc:
			return nil, "", nil
		case 'g', 'G', editor.KeyEnter:
			goto run
		}
	}
run:
	opts := fileimport.Options{
		SourceDir: dir, AreaTag: area.Tag, Uploader: c.currentUser.Handle,
		DataDir: c.boardDataDir(), ConfigDir: c.e.RootConfigPath, ZipLabDir: filepath.Join(c.boardRoot(), "ziplab"),
		Move: ch.move, FilesBBS: ch.filesBBS, PreserveDates: ch.dates, Scan: ch.scan,
	}
	if ch.dryFirst {
		opts.DryRun = true
		sum, err := c.runImportBatch("Dry Run", opts)
		if err != nil || sum == nil {
			return nil, "", err
		}
		if sum.Counts.OK == 0 {
			c.w("\r\n|14Nothing would be imported.|07\r\n")
			return nil, "", c.sysopPause()
		}
		yes, yerr := c.sysopYesNo(fmt.Sprintf("Proceed with real import of %d files?", sum.Counts.OK), false)
		if yerr != nil || !yes {
			return nil, "", yerr
		}
		opts.DryRun = false
	} else {
		yes, yerr := c.sysopYesNo(fmt.Sprintf("Import %d files into %s now?", count, area.Tag), false)
		if yerr != nil || !yes {
			return nil, "", yerr
		}
	}
	sum, err := c.runImportBatch("Import", opts)
	if err != nil || sum == nil {
		return nil, "", err
	}
	slog.Info("sysop batch import finished", "node", c.nodeNumber, "handle", c.currentUser.Handle, "area", area.Tag,
		"imported", sum.Counts.OK, "skipped", sum.Counts.Skip, "infected", sum.Counts.Infected, "damaged", sum.Counts.Damaged, "errors", sum.Counts.Errors)
	return nil, "", nil
}

// pickFileArea lists the file areas, numbered, and asks for one by number
// or tag.
func (c *cmdCtx) pickFileArea(areas []file.FileArea, dir string, count int) (file.FileArea, bool, error) {
	page := c.termHeight - 7
	if page < 5 {
		page = 5
	}
	cols := 2
	perPage := page * cols
	start := 0
	for {
		c.sysopHeader("Batch File Import: Target Area")
		c.w(fmt.Sprintf("|07Folder |15%s |08(%d files)|07\r\n", sysopSafe(dir), count))
		end := start + perPage
		if end > len(areas) {
			end = len(areas)
		}
		shown := areas[start:end]
		rows := (len(shown) + cols - 1) / cols
		for r := 0; r < rows; r++ {
			var line strings.Builder
			for col := 0; col < cols; col++ {
				i := col*rows + r
				if i >= len(shown) {
					continue
				}
				a := shown[i]
				fmt.Fprintf(&line, " |08[|15%3d|08] |11%s |03%s", start+i+1, sysopSafe(fitText(a.Tag, 10)), sysopSafe(fitText(a.Name, 22)))
			}
			c.w(line.String() + "|07\r\n")
		}
		more := ""
		if end < len(areas) {
			more = " |08(N = next page)"
		}
		answer, err := c.sysopAsk("\r\n|15Area number or tag"+more+" |08(Enter to cancel)|15: |07", 12)
		if err != nil || answer == "" {
			return file.FileArea{}, false, err
		}
		if strings.EqualFold(answer, "n") && more != "" {
			start = end
			continue
		}
		if strings.EqualFold(answer, "n") || strings.EqualFold(answer, "p") {
			start = 0
			continue
		}
		if n, convErr := strconv.Atoi(answer); convErr == nil && n >= 1 && n <= len(areas) {
			return areas[n-1], true, nil
		}
		if a := fileimport.FindAreaByTag(areas, answer); a != nil {
			return *a, true, nil
		}
		c.w("|12No such area.|07\r\n")
		if perr := c.sysopPause(); perr != nil {
			return file.FileArea{}, false, perr
		}
	}
}

// runImportBatch runs one pass of the import with the live progress line
// and finishes with the summary. Esc or Q stops before the next file.
func (c *cmdCtx) runImportBatch(label string, opts fileimport.Options) (*fileimport.Summary, error) {
	c.sysopHeader("Batch File Import: " + label)
	mode := "COPY"
	if opts.Move {
		mode = "MOVE"
	}
	if opts.DryRun {
		mode = "DRY RUN (nothing is changed)"
	}
	scan := "|12off"
	if opts.Scan {
		scan = "|10on"
	}
	c.w(fmt.Sprintf("|07Area |15%s  |07Mode |15%s  |07ZipLab %s|07   |08Esc stops|07\r\n", sysopSafe(opts.AreaTag), mode, scan))
	c.w("|08" + strings.Repeat("\u2500", c.sysopWidth()-1) + "|07\r\n")

	width := c.sysopWidth() - 1
	ctx, cancel := context.WithCancel(c.s.Context())
	defer cancel()
	done := make(chan struct{})
	watched := make(chan struct{})
	ih := getSessionIH(c.s)
	restore := c.suspendIdle(ih)
	go func() {
		defer close(watched)
		watchPollStopKey(ih, done, cancel)
	}()
	raw := func(s string) { _ = terminalio.WriteProcessedBytes(c.terminal, []byte(s), c.outputMode) }
	shown := false
	hooks := fileimport.Hooks{
		Progress: func(p fileimport.Progress) {
			raw("\r\x1b[K\x1b[0;1;36m" + fileimport.ProgressLine(p, width) + "\x1b[0m")
			shown = true
		},
		Result: func(r fileimport.Result) {
			if shown {
				raw("\r\x1b[K")
			}
			color := map[fileimport.Outcome]string{fileimport.Imported: "\x1b[0;1;32m", fileimport.Skipped: "\x1b[0;37m",
				fileimport.Infected: "\x1b[0;1;31m", fileimport.Damaged: "\x1b[0;33m", fileimport.Failed: "\x1b[0;31m"}[r.Outcome]
			raw(color + ansi.TruncateRunes(fileimport.ResultLine(r), width, "~") + "\x1b[0m\r\n")
			shown = false
		},
	}
	sum, err := fileimport.Run(ctx, opts, hooks)
	close(done)
	<-watched
	restore()
	if shown {
		raw("\r\x1b[K")
	}
	if c.s.Context().Err() != nil {
		return nil, c.s.Context().Err()
	}
	slog.Info("sysop batch import pass", "node", c.nodeNumber, "handle", c.currentUser.Handle, "label", label, "dryRun", opts.DryRun, "error", err)
	if err != nil && sum == nil {
		c.w("\r\n|12Import could not run: " + sysopSafe(err.Error()) + "|07\r\n")
		return nil, c.sysopPause()
	}
	lines := fileimport.SummaryLines(sum)
	if err != nil {
		lines = append(lines, "ERROR: "+err.Error())
	}
	if perr := c.sysopPause(); perr != nil {
		return nil, perr
	}
	if verr := c.sysopViewLines("Batch File Import: "+label+" Summary", lines, false); verr != nil {
		return nil, verr
	}
	return sum, nil
}

// runSysopZipLab shows ZipLab's settings, the ClamAV scanner and its
// database date, the ad and comment files, with quick toggles
// (RUN:SYSOPZIPLAB).
func runSysopZipLab(c *cmdCtx, _ string) (*user.User, string, error) {
	if !c.sysopOnly() {
		return nil, "", nil
	}
	base := filepath.Join(c.boardRoot(), "ziplab")
	resolve := func(p string) string {
		if p == "" || filepath.IsAbs(p) {
			return p
		}
		return filepath.Join(base, p)
	}
	exists := func(p string) string {
		if p == "" {
			return "|08(none)"
		}
		if _, err := os.Stat(p); err != nil {
			return "|12missing"
		}
		return "|10found"
	}
	for {
		cfg, err := ziplab.ReadConfig(c.e.RootConfigPath)
		if err != nil {
			c.sysopHeader("ZipLab Status")
			c.w("|12Cannot read ziplab.json: " + sysopSafe(err.Error()) + "|07\r\n")
			return nil, "", c.sysopPause()
		}
		st := cfg.Steps
		c.sysopHeader("ZipLab Status")
		c.w("|07ZipLab ............ " + onOff(cfg.Enabled, "ON", "OFF") + "|07\r\n")
		c.w("|07Run on uploads .... " + onOff(cfg.RunOnUpload, "YES", "NO") + "|07\r\n")
		c.w("|07On a bad scan ..... |15" + sysopSafe(cfg.ScanFailBehavior) + "|07")
		if cfg.QuarantinePath != "" {
			c.w(" |08-> " + sysopSafe(cfg.QuarantinePath))
		}
		c.w("\r\n\r\n|03Steps|07\r\n")
		c.w(" 1 Test integrity .. " + onOff(st.TestIntegrity.Enabled, "on", "off") + "|07\r\n")
		c.w(" 2 Extract ......... " + onOff(st.ExtractToTemp.Enabled, "on", "off") + "|07\r\n")
		c.w(" 3 Virus scan ...... " + onOff(st.VirusScan.Enabled, "on", "off") + "|08  " +
			sysopSafe(ansi.TruncateRunes(st.VirusScan.Command+" "+strings.Join(st.VirusScan.Args, " "), 46, "~")) + "|07\r\n")
		c.w("   ClamAV database . |15" + ziplab.ClamAVUpdatedText() + "|07\r\n")
		c.w(" 5 Remove ads ...... " + onOff(st.RemoveAds.Enabled, "on", "off") + "|08  " + sysopSafe(resolve(st.RemoveAds.PatternsFile)) + " " + exists(resolve(st.RemoveAds.PatternsFile)) + "|07\r\n")
		c.w(" 6 Add comment ..... " + onOff(st.AddComment.Enabled, "on", "off") + "|08  " + sysopSafe(resolve(st.AddComment.CommentFile)) + " " + exists(resolve(st.AddComment.CommentFile)) + "|07\r\n")
		c.w(" 7 Add ad file ..... " + onOff(st.IncludeFile.Enabled, "on", "off") + "|08  " + sysopSafe(resolve(st.IncludeFile.FilePath)) + " " + exists(resolve(st.IncludeFile.FilePath)) + "|07\r\n")
		c.w("\r\n |08[|15Z|08] |07ZipLab on/off  |08[|15V|08] |07Virus scan on/off  |08[|15U|08] |07Run on uploads  |08[|15Q|08] |07Back\r\n|15Choice|08: |07")
		key, kerr := getSessionIH(c.s).ReadKey()
		if kerr != nil {
			return nil, "", kerr
		}
		var change func(*ziplab.Config)
		switch key {
		case 'z', 'Z':
			change = func(z *ziplab.Config) { z.Enabled = !z.Enabled }
		case 'v', 'V':
			change = func(z *ziplab.Config) { z.Steps.VirusScan.Enabled = !z.Steps.VirusScan.Enabled }
		case 'u', 'U':
			change = func(z *ziplab.Config) { z.RunOnUpload = !z.RunOnUpload }
		case 'q', 'Q', editor.KeyEsc, editor.KeyEnter:
			return nil, "", nil
		default:
			continue
		}
		change(&cfg)
		if err := ziplab.SaveConfig(c.e.RootConfigPath, cfg); err != nil {
			c.w("\r\n|12Could not save ziplab.json: " + sysopSafe(err.Error()) + "|07\r\n")
			if perr := c.sysopPause(); perr != nil {
				return nil, "", perr
			}
			continue
		}
		slog.Info("sysop menu changed ziplab.json", "node", c.nodeNumber, "handle", c.currentUser.Handle, "enabled", cfg.Enabled, "virusScan", cfg.Steps.VirusScan.Enabled, "runOnUpload", cfg.RunOnUpload)
	}
}
