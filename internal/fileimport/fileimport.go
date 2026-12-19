// Package fileimport adds every file in a folder to a file area. It is the
// engine behind both `helper files import` and the SysOp menu's batch file
// import, so the two always behave the same.
//
// Each file is copied to a private staging folder first and, when scanning
// is on, ZipLab works on that copy: archives get the full upload pipeline
// (integrity test, unpack, virus scan, ad removal, comment, the board's ad
// file), other files a virus scan. Only a copy that passes is moved into the
// file area and listed; whatever ZipLab does to a bad file (delete or
// quarantine) happens to the copy, never to the sysop's source file.
package fileimport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ViSiON-3/vision-3-bbs/internal/ansi"
	"github.com/ViSiON-3/vision-3-bbs/internal/archiver"
	"github.com/ViSiON-3/vision-3-bbs/internal/file"
	"github.com/ViSiON-3/vision-3-bbs/internal/ziplab"
)

// Options says what to import and how.
type Options struct {
	SourceDir     string // folder holding the files (required)
	AreaTag       string // target file area tag (required)
	Uploader      string // uploader handle recorded on each file (default "Sysop")
	DataDir       string // board data folder (default "data")
	ConfigDir     string // board configs folder (default "configs")
	ZipLabDir     string // ZipLab's own files (default: "ziplab" beside ConfigDir)
	Move          bool   // remove each source file once it is imported
	DryRun        bool   // report only: nothing is written, moved or changed
	NoDIZ         bool   // do not take FILE_ID.DIZ descriptions from archives
	PreserveDates bool   // upload date is the file's modification time
	FilesBBS      bool   // take descriptions from a FILES.BBS list in SourceDir
	Scan          bool   // run ZipLab on every file (see ScanDefault)
}

// Outcome is what happened to one file.
type Outcome int

// The outcomes. Imported on a dry run means it would be imported.
const (
	Imported Outcome = iota
	Skipped
	Infected
	Damaged
	Failed
)

func (o Outcome) String() string {
	switch o {
	case Imported:
		return "OK"
	case Skipped:
		return "SKIP"
	case Infected:
		return "VIRUS"
	case Damaged:
		return "BAD"
	default:
		return "ERR"
	}
}

// Result is one file's outcome.
type Result struct {
	Name        string
	Size        int64
	Outcome     Outcome
	Reason      string // why it was skipped or refused; empty when imported
	Description string
	Scanned     bool // ZipLab checked it
}

// Counts tallies outcomes.
type Counts struct {
	OK, Skip, Infected, Damaged, Errors int
}

func (c *Counts) add(o Outcome) {
	switch o {
	case Imported:
		c.OK++
	case Skipped:
		c.Skip++
	case Infected:
		c.Infected++
	case Damaged:
		c.Damaged++
	default:
		c.Errors++
	}
}

// Progress is the state of the run as a file moves through its steps.
type Progress struct {
	Index  int    // 1-based number of the file being worked on
	Total  int    // files in the batch
	Name   string // the file
	Step   string // what is happening to it now
	Counts Counts // outcomes so far
}

// Hooks report a run as it goes; any may be nil.
type Hooks struct {
	Progress func(Progress) // a step started
	Result   func(Result)   // a file is done
}

// Summary is the outcome of a whole run.
type Summary struct {
	Area       file.FileArea
	AreaDir    string
	Candidates int
	DryRun     bool
	Scanning   bool // ZipLab ran on the files
	VirusScan  bool // and its virus scan step was on
	Results    []Result
	Counts     Counts
	Stopped    bool // the run was cancelled before every file was done
}

// ScanDefault reports whether ZipLab should scan an import by default: when
// ZipLab is turned on in ziplab.json.
func ScanDefault(configDir string) bool {
	cfg, err := ziplab.LoadConfig(configDir)
	return err == nil && cfg.Enabled
}

// Candidates lists the files in dir an import would consider, sorted by name.
func Candidates(dir string) ([]os.DirEntry, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []os.DirEntry
	for _, e := range entries {
		if e.IsDir() || ShouldSkipFile(e.Name()) {
			continue
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToUpper(out[i].Name()) < strings.ToUpper(out[j].Name()) })
	return out, nil
}

func (o *Options) defaults() {
	if o.Uploader == "" {
		o.Uploader = "Sysop"
	}
	if o.DataDir == "" {
		o.DataDir = "data"
	}
	if o.ConfigDir == "" {
		o.ConfigDir = "configs"
	}
	if o.ZipLabDir == "" {
		o.ZipLabDir = filepath.Join(filepath.Dir(filepath.Clean(o.ConfigDir)), "ziplab")
	}
}

// Run imports the files. An error means the run could not start (or its
// file list could not be saved); per-file problems are in the Summary.
// Cancelling ctx stops before the next file; files already imported stay.
func Run(ctx context.Context, opts Options, hooks Hooks) (*Summary, error) {
	opts.defaults()
	if strings.TrimSpace(opts.SourceDir) == "" || strings.TrimSpace(opts.AreaTag) == "" {
		return nil, errors.New("a source folder and a file area are required")
	}
	st, err := os.Stat(opts.SourceDir)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return nil, fmt.Errorf("%s is not a folder", opts.SourceDir)
	}
	areas, err := LoadFileAreas(opts.ConfigDir)
	if err != nil {
		return nil, err
	}
	area := FindAreaByTag(areas, opts.AreaTag)
	if area == nil {
		return nil, fmt.Errorf("file area %q not found", opts.AreaTag)
	}
	sum := &Summary{Area: *area, AreaDir: filepath.Join(opts.DataDir, "files", area.Path), DryRun: opts.DryRun}

	existing := map[string]bool{}
	if !opts.DryRun {
		if err := os.MkdirAll(sum.AreaDir, 0o755); err != nil {
			return nil, fmt.Errorf("creating area folder %s: %w", sum.AreaDir, err)
		}
	}
	if recs, err := file.ReadAreaMetadata(sum.AreaDir); err == nil {
		for _, r := range recs {
			existing[strings.ToUpper(r.Filename)] = true
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("loading the file list of %s: %w", area.Tag, err)
	}

	candidates, err := Candidates(opts.SourceDir)
	if err != nil {
		return nil, err
	}
	sum.Candidates = len(candidates)

	var listed map[string]string
	if opts.FilesBBS {
		if listed, err = ReadFilesBBS(opts.SourceDir); err != nil {
			return nil, fmt.Errorf("reading FILES.BBS: %w", err)
		}
	}
	arcCfg, _ := archiver.LoadConfig(opts.ConfigDir) // defaults on error

	var proc *ziplab.Processor
	var zcfg ziplab.Config
	if opts.Scan {
		zcfg, err = ziplab.LoadConfig(opts.ConfigDir)
		if err != nil {
			return nil, fmt.Errorf("loading ziplab.json: %w", err)
		}
		proc = ziplab.NewProcessor(zcfg, opts.ZipLabDir)
		sum.Scanning = true
		sum.VirusScan = zcfg.Steps.VirusScan.Enabled && zcfg.Steps.VirusScan.Command != ""
	}

	stage, err := os.MkdirTemp("", "axis3k-import-*")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(stage) }() // best-effort temp cleanup

	var newRecords []file.FileRecord
	for i, entry := range candidates {
		if ctx.Err() != nil {
			sum.Stopped = true
			break
		}
		name := entry.Name()
		prog := Progress{Index: i + 1, Total: len(candidates), Name: name, Counts: sum.Counts}
		step := func(s string) {
			if hooks.Progress != nil {
				prog.Step = s
				prog.Counts = sum.Counts
				hooks.Progress(prog)
			}
		}
		res := Result{Name: name}
		finish := func() {
			sum.Counts.add(res.Outcome)
			sum.Results = append(sum.Results, res)
			if hooks.Result != nil {
				hooks.Result(res)
			}
		}
		step("Checking")
		if existing[strings.ToUpper(name)] {
			res.Outcome, res.Reason = Skipped, "already in the area"
			finish()
			continue
		}
		info, err := entry.Info()
		if err != nil {
			res.Outcome, res.Reason = Failed, err.Error()
			finish()
			continue
		}
		res.Size = info.Size()
		src := filepath.Join(opts.SourceDir, name)
		res.Description = listed[strings.ToUpper(name)]

		step("Staging")
		dir, err := os.MkdirTemp(stage, "f-*")
		if err != nil {
			res.Outcome, res.Reason = Failed, err.Error()
			finish()
			continue
		}
		staged := filepath.Join(dir, name)
		if err := CopyFile(src, staged); err != nil {
			res.Outcome, res.Reason = Failed, "staging: "+err.Error()
			finish()
			continue
		}

		if proc != nil {
			res.Scanned = true
			out, reason, diz := scanStaged(proc, zcfg, staged, opts.DryRun, sum.VirusScan, step)
			if out != Imported {
				res.Outcome, res.Reason = out, reason
				_ = os.RemoveAll(dir) // best-effort: the refused copy goes
				finish()
				continue
			}
			if res.Description == "" && !opts.NoDIZ && diz != "" {
				res.Description = diz
			}
		}
		if res.Description == "" && !opts.NoDIZ && arcCfg.IsSupported(name) {
			step("FILE_ID.DIZ")
			if diz, err := ziplab.ExtractDIZFromArchive(staged, opts.ConfigDir); err == nil && diz != "" {
				res.Description = diz
			}
		}

		if opts.DryRun {
			res.Outcome = Imported
			_ = os.RemoveAll(dir) // best-effort temp cleanup
			finish()
			continue
		}

		step("Importing")
		dest := filepath.Join(sum.AreaDir, name)
		if _, err := os.Stat(dest); err == nil {
			res.Outcome, res.Reason = Skipped, "a file of that name is already in the area folder"
			_ = os.RemoveAll(dir) // best-effort temp cleanup
			finish()
			continue
		}
		if err := MoveFile(staged, dest); err != nil {
			res.Outcome, res.Reason = Failed, err.Error()
			_ = os.RemoveAll(dir) // best-effort temp cleanup
			finish()
			continue
		}
		if fi, err := os.Stat(dest); err == nil {
			res.Size = fi.Size() // ZipLab may have changed the archive
		}
		uploaded := time.Now()
		if opts.PreserveDates {
			uploaded = info.ModTime()
			_ = os.Chtimes(dest, uploaded, uploaded) // best-effort: keep the date on disk too
		}
		newRecords = append(newRecords, file.FileRecord{
			ID:          uuid.New(),
			AreaID:      area.ID,
			Filename:    name,
			Description: res.Description,
			Size:        res.Size,
			UploadedAt:  uploaded,
			UploadedBy:  opts.Uploader,
			// Imported by the sysop, so no caller owns it, whatever
			// Uploader names.
			UploadedByID: file.NoUploaderID,
		})
		existing[strings.ToUpper(name)] = true
		if opts.Move {
			if err := os.Remove(src); err != nil {
				res.Reason = "imported, but the source file could not be removed: " + err.Error()
			}
		}
		res.Outcome = Imported
		_ = os.RemoveAll(dir) // best-effort temp cleanup
		finish()
	}

	if !opts.DryRun && len(newRecords) > 0 {
		// Appended to the list as it is on disk now, under its lock: the BBS
		// or v3mail may have changed it since it was read above.
		err := file.UpdateAreaMetadata(sum.AreaDir, func(records []file.FileRecord) ([]file.FileRecord, error) {
			return append(records, newRecords...), nil
		})
		if err != nil {
			return sum, fmt.Errorf("saving the file list: %w", err)
		}
	}
	return sum, nil
}

// stepName names a ZipLab step for the progress line.
func stepName(s ziplab.StepNumber) string {
	switch s {
	case ziplab.StepIntegrity:
		return "Test Integrity"
	case ziplab.StepExtract:
		return "Extract"
	case ziplab.StepVirusScan:
		return "Virus Scan"
	case ziplab.StepRemoveAds:
		return "Strip Ads / DIZ"
	case ziplab.StepAddComment:
		return "Add Comment"
	case ziplab.StepInclude:
		return "Add Ad File"
	}
	return "ZipLab"
}

// scanStaged runs ZipLab on the staged copy. A real run of an archive gets
// the whole upload pipeline; a dry run, or a file that is not an archive,
// gets the read-only scan. It returns Imported when the file may go in, with
// any FILE_ID.DIZ the pipeline found.
func scanStaged(proc *ziplab.Processor, cfg ziplab.Config, staged string, dry, virus bool, step func(string)) (Outcome, string, string) {
	status := func(s ziplab.StepNumber, st ziplab.Status) {
		if st == ziplab.StatusDoing {
			step(stepName(s) + "...")
		}
	}
	_, isArchive := cfg.GetArchiveType(staged)
	if isArchive && !dry {
		pr := proc.RunPipeline(staged, status)
		if pr.Success {
			return Imported, "", pr.Description
		}
		return pipelineFailure(pr)
	}
	if !virus {
		if !isArchive {
			return Imported, "", "" // nothing ZipLab can check
		}
		// Dry run of an archive with the virus scan off: the integrity test
		// is what the real run would refuse it for.
		step(stepName(ziplab.StepIntegrity) + "...")
		if err := proc.StepTestIntegrity(staged); err != nil {
			return Damaged, "integrity test failed: " + firstLine(err.Error()), ""
		}
		return Imported, "", ""
	}
	sr := proc.ScanFile(staged, status)
	switch sr.Verdict {
	case ziplab.ScanClean:
		return Imported, "", ""
	case ziplab.ScanInfected:
		found := "virus found"
		if len(sr.Found) > 0 {
			found = strings.Join(sr.Found, "; ")
		}
		return Infected, found, ""
	case ziplab.ScanDamaged:
		return Damaged, errText(sr.Error, "damaged archive"), ""
	default:
		return Failed, "scan could not run: " + errText(sr.Error, "unknown error"), ""
	}
}

// pipelineFailure sorts a failed pipeline into damaged, infected or failed.
func pipelineFailure(pr ziplab.PipelineResult) (Outcome, string, string) {
	var last ziplab.StepResult
	for _, sr := range pr.StepResults {
		if sr.Error != nil {
			last = sr
		}
	}
	switch last.Step {
	case ziplab.StepIntegrity, ziplab.StepExtract:
		return Damaged, errText(pr.Error, "damaged archive"), ""
	case ziplab.StepVirusScan:
		var exitErr *exec.ExitError
		if errors.As(last.Error, &exitErr) && exitErr.ExitCode() == 1 {
			return Infected, foundLines(last.Error.Error()), ""
		}
		return Failed, "virus scan could not run: " + errText(last.Error, "unknown error"), ""
	}
	return Failed, errText(pr.Error, "ZipLab failed"), ""
}

// foundLines picks the scanner's "... FOUND" lines out of its output, each
// with the scanned path cut to its file name ("GAME.EXE: Eicar-Signature
// FOUND").
func foundLines(out string) string {
	if _, after, ok := strings.Cut(out, "(output: "); ok {
		out = after
	}
	var found []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasSuffix(line, "FOUND") {
			continue
		}
		if path, what, ok := strings.Cut(line, ": "); ok {
			line = filepath.Base(filepath.FromSlash(path)) + ": " + what
		}
		found = append(found, line)
	}
	if len(found) == 0 {
		return "virus found"
	}
	return strings.Join(found, "; ")
}

func errText(err error, fallback string) string {
	if err == nil {
		return fallback
	}
	return firstLine(err.Error())
}

func firstLine(s string) string {
	return strings.TrimSpace(strings.SplitN(s, "\n", 2)[0])
}

// ProgressLine is the one-line live progress display, cut to width columns
// (0 means no limit):
//
//	[ 12/48] GAME.ZIP | Step: Virus Scan... | OK:9 Skip:2 Inf:1 Bad:0 Err:0
func ProgressLine(p Progress, width int) string {
	digits := len(fmt.Sprint(p.Total))
	counts := fmt.Sprintf("OK:%d Skip:%d Inf:%d Bad:%d Err:%d", p.Counts.OK, p.Counts.Skip, p.Counts.Infected, p.Counts.Damaged, p.Counts.Errors)
	head := fmt.Sprintf("[%*d/%d] ", digits, p.Index, p.Total)
	mid := " | Step: " + p.Step + " | " + counts
	name := p.Name
	if width > 0 {
		room := width - len([]rune(head)) - len([]rune(mid))
		if room < 8 {
			room = 8
		}
		name = ansi.TruncateRunes(name, room, "~")
	}
	line := head + name + mid
	if width > 0 {
		line = ansi.TruncateRunes(line, width, "")
	}
	return line
}

// ResultLine is one finished file for a scrolling log, as
// "  OK    NAME   size  note".
func ResultLine(r Result) string {
	note := r.Reason
	if note == "" && r.Outcome == Imported && r.Description != "" {
		note = "+DIZ " + DIZPreview(r.Description, 30)
	}
	return strings.TrimRight(fmt.Sprintf("  %-5s %-28s %9s  %s", r.Outcome, ansi.TruncateRunes(r.Name, 28, "~"), FormatSize(r.Size), note), " ")
}

// SummaryLines is the end-of-run report: totals, then every file that was
// not imported, by outcome.
func SummaryLines(s *Summary) []string {
	verb := "Imported"
	if s.DryRun {
		verb = "Would import"
	}
	scan := "ZipLab: off"
	if s.Scanning {
		scan = "ZipLab: on"
		if s.VirusScan {
			scan += " (virus scan on)"
		} else {
			scan += " (virus scan off in ziplab.json)"
		}
	}
	lines := []string{
		fmt.Sprintf("Area: %s (%s)   Files: %d   %s", s.Area.Name, s.Area.Tag, s.Candidates, scan),
		fmt.Sprintf("%-13s %d", verb+":", s.Counts.OK),
		fmt.Sprintf("%-13s %d", "Skipped:", s.Counts.Skip),
		fmt.Sprintf("%-13s %d", "Infected:", s.Counts.Infected),
		fmt.Sprintf("%-13s %d", "Damaged:", s.Counts.Damaged),
		fmt.Sprintf("%-13s %d", "Errors:", s.Counts.Errors),
	}
	for _, o := range []Outcome{Infected, Damaged, Failed, Skipped} {
		var names []string
		for _, r := range s.Results {
			if r.Outcome == o {
				names = append(names, fmt.Sprintf("    %-28s %s", ansi.TruncateRunes(r.Name, 28, "~"), r.Reason))
			}
		}
		if len(names) == 0 {
			continue
		}
		lines = append(lines, fmt.Sprintf("  %s:", map[Outcome]string{Infected: "Infected (not imported)", Damaged: "Damaged (not imported)", Failed: "Errors (not imported)", Skipped: "Skipped"}[o]))
		lines = append(lines, names...)
	}
	if s.Stopped {
		lines = append(lines, "Stopped before every file was done.")
	}
	if s.DryRun {
		lines = append(lines, "(dry run - no files were changed)")
	}
	return lines
}

// ShouldSkipFile reports whether an import leaves name alone: hidden files,
// the board's own metadata, FILES.BBS and desktop clutter.
func ShouldSkipFile(name string) bool {
	lower := strings.ToLower(name)
	if strings.HasPrefix(name, ".") || file.IsMetadataFile(name) {
		return true
	}
	for _, skip := range []string{"files.bbs", "thumbs.db", ".ds_store", "desktop.ini"} {
		if lower == skip {
			return true
		}
	}
	return false
}

// FindAreaByTag finds the area with tag (any letter case), or nil.
func FindAreaByTag(areas []file.FileArea, tag string) *file.FileArea {
	upper := strings.ToUpper(tag)
	for i := range areas {
		if strings.ToUpper(areas[i].Tag) == upper {
			return &areas[i]
		}
	}
	return nil
}

// LoadFileAreas reads configDir/file_areas.json.
func LoadFileAreas(configDir string) ([]file.FileArea, error) {
	path := filepath.Join(configDir, "file_areas.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	var areas []file.FileArea
	if err := json.Unmarshal(data, &areas); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", path, err)
	}
	return areas, nil
}

// CopyFile copies src to dst.
func CopyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }() // read-only

	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }() // error path cleanup; success path closes explicitly

	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Close()
}

// MoveFile renames src to dst, copying across file systems.
func MoveFile(src, dst string) error {
	if err := os.Rename(src, dst); err != nil {
		if err := CopyFile(src, dst); err != nil {
			return err
		}
		return os.Remove(src)
	}
	return nil
}

// FormatSize is a byte count for people.
func FormatSize(bytes int64) string {
	switch {
	case bytes >= 1024*1024*1024:
		return fmt.Sprintf("%.1f GB", float64(bytes)/(1024*1024*1024))
	case bytes >= 1024*1024:
		return fmt.Sprintf("%.1f MB", float64(bytes)/(1024*1024))
	case bytes >= 1024:
		return fmt.Sprintf("%.1f KB", float64(bytes)/1024)
	default:
		return fmt.Sprintf("%d B", bytes)
	}
}

// DIZPreview returns the first line of a FILE_ID.DIZ description, cut to
// maxRunes characters with a trailing "..." when it is longer. The cut
// counts runes, so a multi-byte character is never split.
func DIZPreview(desc string, maxRunes int) string {
	firstLine := strings.SplitN(desc, "\n", 2)[0]
	return ansi.TruncateRunes(firstLine, maxRunes, "...")
}

// ReadFilesBBS reads the FILES.BBS list in dir (any letter case) into
// descriptions keyed by upper-case file name. A line is "NAME description";
// a line that starts with a space, tab, '|' or '+' continues the previous
// file's description. A missing list gives no descriptions.
func ReadFilesBBS(dir string) (map[string]string, error) {
	out := map[string]string{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	path := ""
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(e.Name(), "files.bbs") {
			path = filepath.Join(dir, e.Name())
			break
		}
	}
	if path == "" {
		return out, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	last := ""
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimRight(line, "\r \t")
		if line == "" {
			continue
		}
		if c := line[0]; c == ' ' || c == '\t' || c == '|' || c == '+' {
			if last != "" {
				if more := strings.TrimSpace(strings.TrimLeft(line, " \t|+")); more != "" {
					out[last] = strings.TrimSpace(out[last] + "\n" + more)
				}
			}
			continue
		}
		name, desc, _ := strings.Cut(line, " ")
		last = strings.ToUpper(name)
		out[last] = strings.TrimSpace(desc)
	}
	return out, nil
}
