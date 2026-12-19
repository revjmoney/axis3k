package ziplab

import (
	"errors"
	"fmt"
	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ScanVerdict is what a caller's scan of a file found.
type ScanVerdict int

const (
	// ScanClean means every step passed: the archive tested whole and the
	// virus scanner found nothing.
	ScanClean ScanVerdict = iota
	// ScanInfected means the virus scanner reported a find (exit status 1,
	// as clamscan and clamdscan use).
	ScanInfected
	// ScanDamaged means the archive failed its integrity test or would not
	// unpack.
	ScanDamaged
	// ScanFailed means the scan could not run: scanning is off, the scanner
	// is missing, timed out or reported an error of its own.
	ScanFailed
)

// ScanResult holds the outcome of ScanFile.
type ScanResult struct {
	Verdict ScanVerdict
	// Found is the scanner's report lines naming what it found ("... FOUND").
	Found       []string
	StepResults []StepResult
	Error       error
}

// ScanFile checks a file already on the board for a caller who is about to
// download it: steps 1 to 3 of the upload pipeline (test integrity, unpack to
// a temp folder, virus scan), and nothing else. It only reads path: the file
// is never changed, moved or deleted, whatever is found, and steps 5 to 7 are
// not run. A file that is not an archive ZipLab knows is copied to a temp
// folder in step 2 and scanned there. The virus scan step must be enabled in
// ziplab.json; the integrity and extract steps run whatever their settings
// say, because the scan needs them.
func (p *Processor) ScanFile(path string, statusFn StatusCallback) ScanResult {
	if statusFn == nil {
		statusFn = func(StepNumber, Status) {}
	}
	var res ScanResult
	vs := p.config.Steps.VirusScan
	if !vs.Enabled || vs.Command == "" {
		res.Verdict, res.Error = ScanFailed, errors.New("virus scanning is turned off")
		return res
	}

	at, isArchive := p.config.GetArchiveType(path)
	if isArchive {
		sr := p.runStep(StepIntegrity, "Test Integrity", statusFn, func() error {
			if at.Native {
				return p.testZipIntegrity(path)
			}
			return p.runExternalCommand(at.TestCommand, at.TestArgs, map[string]string{"{ARCHIVE}": path}, "", 0)
		})
		res.StepResults = append(res.StepResults, sr)
		if sr.Error != nil {
			res.Verdict, res.Error = ScanDamaged, fmt.Errorf("integrity test failed: %w", sr.Error)
			return res
		}
	}

	workDir, err := os.MkdirTemp("", "ziplab-scan-*")
	if err != nil {
		res.Verdict, res.Error = ScanFailed, err
		return res
	}
	defer func() { _ = os.RemoveAll(workDir) }() // best-effort temp cleanup

	sr := p.runStep(StepExtract, "Extract", statusFn, func() error {
		if !isArchive {
			return copyFileTo(path, filepath.Join(workDir, filepath.Base(path)))
		}
		if at.Native {
			return p.extractZip(path, workDir)
		}
		vars := map[string]string{"{ARCHIVE}": path, "{OUTDIR}": workDir}
		return p.runExternalCommand(at.ExtractCommand, at.ExtractArgs, vars, workDir, 0)
	})
	res.StepResults = append(res.StepResults, sr)
	if sr.Error != nil {
		res.Verdict = ScanFailed
		if isArchive {
			res.Verdict = ScanDamaged
		}
		res.Error = fmt.Errorf("extraction failed: %w", sr.Error)
		return res
	}

	sr = p.runStep(StepVirusScan, "Virus Scan", statusFn, func() error {
		return p.runExternalCommand(vs.Command, vs.Args, map[string]string{"{FILE}": path, "{WORKDIR}": workDir}, workDir, vs.Timeout)
	})
	res.StepResults = append(res.StepResults, sr)
	if sr.Error == nil {
		res.Verdict = ScanClean
		return res
	}
	res.Error = sr.Error
	var exitErr *exec.ExitError
	if errors.As(sr.Error, &exitErr) && exitErr.ExitCode() == 1 {
		res.Verdict = ScanInfected
		out := sr.Error.Error()
		if _, after, ok := strings.Cut(out, "(output: "); ok {
			out = after
		}
		for _, line := range strings.Split(out, "\n") {
			line = strings.TrimSpace(line)
			if strings.HasSuffix(line, "FOUND") {
				// Name what was found inside the file, not the temp folder.
				// The temp folder can be followed by either separator: the test
				// scanner's shell prints "<workdir>/hello.txt" on Windows.
				found := strings.ReplaceAll(line, workDir+string(filepath.Separator), "")
				found = strings.ReplaceAll(found, workDir+"/", "")
				found = strings.ReplaceAll(found, filepath.ToSlash(workDir)+"/", "")
				res.Found = append(res.Found, found)
			}
		}
		slog.Warn("caller scan found a virus", "path", path, "found", res.Found)
		return res
	}
	res.Verdict = ScanFailed
	slog.Warn("caller scan could not finish", "path", path, "error", sr.Error)
	return res
}

// DisplayScan shows the ZIPLAB.ANS screen and runs ScanFile, lighting each
// step's NFO indicator as it goes, the way DisplayPipeline does for uploads.
// outputMode is the encoding the caller's terminal expects; ansiContent
// should already be in it (see ansi.ArtForOutput).
func (p *Processor) DisplayScan(w io.Writer, nfo *NFOConfig, ansiContent []byte, path string, outputMode ansi.OutputMode) ScanResult {
	if ansiContent != nil {
		_, _ = w.Write(ansi.ArtForOutput(ansiContent, outputMode)) // best-effort display
	}
	statusFn := func(step StepNumber, status Status) {
		if nfo == nil {
			return
		}
		if seq := nfo.BuildStatusSequenceFor(int(step), status, outputMode); seq != "" {
			_, _ = w.Write([]byte(seq)) // best-effort display
		}
	}
	res := p.ScanFile(path, statusFn)
	if nfo != nil {
		if maxRow := nfo.MaxRow(); maxRow > 0 {
			_, _ = fmt.Fprintf(w, "\x1b[%d;1H", maxRow+1) // best-effort display
		}
	}
	return res
}

func copyFileTo(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}
