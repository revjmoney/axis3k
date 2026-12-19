package menu

import (
	"fmt"
	"log/slog"
	"path/filepath"
	"strings"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/terminalio"
	"github.com/ViSiON-3/vision-3-bbs/internal/ziplab"
)

// scanFile is S in the file list: the caller has the highlighted file
// virus-scanned before downloading it. It shows the ZipLab status screen
// (ZIPLAB.ANS / ZIPLAB.NFO) lighting the integrity, unpack and scan steps as
// they run, then says what was found. The file is only read: an infected file
// stays where it is, and the find is logged for the sysop.
func (lb *fileLightbar) scanFile() (refresh bool) {
	if len(lb.allFiles) == 0 {
		return false
	}
	sel := &lb.allFiles[lb.selectedIndex]
	e := lb.e
	write := func(s string) {
		_ = terminalio.WriteProcessedBytes(lb.terminal, ansi.ReplacePipeCodes([]byte(s)), lb.outputMode)
	}
	write(ansi.ClearScreen())

	path, err := e.FileMgr.GetFilePath(sel.ID)
	if err != nil {
		slog.Error("scan: no path for file", "node", lb.nodeNumber, "id", sel.ID, "error", err)
		write("\r\n|12That file could not be found on the board.|07\r\n")
		e.pauseEnter(lb.s, lb.terminal, lb.outputMode, e.Strings().FilePausePrompt)
		lb.ih = getSessionIH(lb.s)
		return true
	}
	cfg, err := ziplab.LoadConfig(e.RootConfigPath)
	if err != nil {
		slog.Warn("scan: failed to load ziplab config", "node", lb.nodeNumber, "error", err)
	}
	proc := ziplab.NewProcessor(cfg, filepath.Join(filepath.Dir(e.RootConfigPath), "ziplab"))

	slog.Info("caller scan", "node", lb.nodeNumber, "user", lb.currentUser.Handle, "file", sel.Filename)
	var res ziplab.ScanResult
	ansiContent, _ := ansi.GetAnsiFileContent(e.menuFile("ansi", "ZIPLAB.ANS"))
	ansiContent = ziplab.FillClamAVUpdated(ansiContent)
	if ansiContent != nil {
		// DisplayScan writes the art raw, so put it in the encoding
		// the caller's terminal expects first.
		utf8Out := lb.outputMode != ansi.OutputModeCP437
		ansiContent = ansi.ArtForOutput(ansiContent, lb.outputMode)
		_, termWidth := resolveTermSize(lb.s)
		ansiContent = fitArt(lb.terminal, ansiContent, termWidth, utf8Out)
		nfo, _ := ziplab.ParseNFO(e.menuFile("ansi", "ZIPLAB.NFO"))
		res = proc.DisplayScan(lb.terminal, nfo, ansiContent, path, lb.outputMode)
	} else {
		write(fmt.Sprintf("\r\n|11Scanning |15%s|11...|07\r\n", callerText(sel.Filename)))
		res = proc.ScanFile(path, nil)
	}

	name := callerText(sel.Filename)
	switch res.Verdict {
	case ziplab.ScanClean:
		write(fmt.Sprintf("\r\n|15%s|07: |10CLEAN|07. No viruses found.\r\n", name))
	case ziplab.ScanInfected:
		write(fmt.Sprintf("\r\n|15%s|07: |12|16INFECTED|07. Do not download it. The sysop has been told.\r\n", name))
		for i, f := range res.Found {
			if i == 5 {
				write(fmt.Sprintf("|08  ...and %d more|07\r\n", len(res.Found)-5))
				break
			}
			write("|12  " + callerText(f) + "|07\r\n")
		}
	case ziplab.ScanDamaged:
		write(fmt.Sprintf("\r\n|15%s|07: |14DAMAGED|07. The archive failed its integrity test.\r\n", name))
	default:
		msg := "The scan could not finish."
		if res.Error != nil && strings.Contains(res.Error.Error(), "turned off") {
			msg = "Virus scanning is turned off on this board."
		}
		write(fmt.Sprintf("\r\n|15%s|07: |14NOT SCANNED|07. %s\r\n", name, msg))
	}
	e.pauseEnter(lb.s, lb.terminal, lb.outputMode, e.Strings().FilePausePrompt)
	// pauseEnter reads through the session's input handler.
	lb.ih = getSessionIH(lb.s)
	return true
}
