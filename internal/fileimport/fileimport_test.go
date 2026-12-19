package fileimport

import (
	"archive/zip"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ViSiON-3/vision-3-bbs/internal/file"
	"github.com/ViSiON-3/vision-3-bbs/internal/ziplab"
)

type board struct {
	root, configs, data, ziplab, src string
}

func writeZip(t *testing.T, path string, files map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for name, body := range files {
		fw, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func writeFile(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// newBoard makes a board with one file area (GENERAL) and ZipLab turned on.
// The virus scanner is a shell script that reports any file named EVIL.TXT
// as infected, the way clamscan does (exit 1, "... FOUND").
func newBoard(t *testing.T) board {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake virus scanner is a shell script")
	}
	root := t.TempDir()
	b := board{
		root:    root,
		configs: filepath.Join(root, "configs"),
		data:    filepath.Join(root, "data"),
		ziplab:  filepath.Join(root, "ziplab"),
		src:     filepath.Join(root, "incoming"),
	}
	for _, d := range []string{b.configs, b.data, b.ziplab, b.src} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	areas, _ := json.Marshal([]file.FileArea{{ID: 1, Tag: "GENERAL", Name: "General Files", Path: "general"}})
	writeFile(t, filepath.Join(b.configs, "file_areas.json"), string(areas))

	cfg := ziplab.DefaultConfig()
	cfg.Enabled = true
	cfg.Steps.VirusScan.Enabled = true
	cfg.Steps.VirusScan.Command = "sh"
	cfg.Steps.VirusScan.Args = []string{"-c", `if [ -e "$1/EVIL.TXT" ]; then echo "$1/EVIL.TXT: Eicar-Signature FOUND"; exit 1; fi; exit 0`, "scan", "{WORKDIR}"}
	if err := ziplab.SaveConfig(b.configs, cfg); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"AXIS3K.BBS", "ZCOMMENT.TXT", "REMOVE.TXT"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "ziplab", name))
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(b.ziplab, name), string(data))
	}

	writeZip(t, filepath.Join(b.src, "GOOD.ZIP"), map[string]string{"README.TXT": "hi", "FILE_ID.DIZ": "A good little util", "BBS.AD": "old ad"})
	writeZip(t, filepath.Join(b.src, "VIRUS.ZIP"), map[string]string{"EVIL.TXT": "X5O!"})
	writeFile(t, filepath.Join(b.src, "BROKEN.ZIP"), "this is not a zip archive")
	writeFile(t, filepath.Join(b.src, "NOTES.TXT"), "plain notes")
	writeFile(t, filepath.Join(b.src, "FILES.BBS"), "NOTES.TXT  Some plain notes\r\n")
	return b
}

func (b board) opts() Options {
	return Options{SourceDir: b.src, AreaTag: "general", DataDir: b.data, ConfigDir: b.configs, ZipLabDir: b.ziplab, Scan: true, FilesBBS: true}
}

func outcomes(s *Summary) map[string]Outcome {
	m := map[string]Outcome{}
	for _, r := range s.Results {
		m[r.Name] = r.Outcome
	}
	return m
}

func TestRunDryRunChangesNothing(t *testing.T) {
	b := newBoard(t)
	o := b.opts()
	o.DryRun = true
	o.Move = true
	var steps []string
	sum, err := Run(context.Background(), o, Hooks{Progress: func(p Progress) { steps = append(steps, p.Step) }})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Outcome{"BROKEN.ZIP": Damaged, "GOOD.ZIP": Imported, "NOTES.TXT": Imported, "VIRUS.ZIP": Infected}
	if got := outcomes(sum); len(got) != len(want) {
		t.Fatalf("results = %v", got)
	} else {
		for k, v := range want {
			if got[k] != v {
				t.Errorf("%s = %v, want %v", k, got[k], v)
			}
		}
	}
	if sum.Counts != (Counts{OK: 2, Infected: 1, Damaged: 1}) {
		t.Errorf("counts = %+v", sum.Counts)
	}
	if !strings.Contains(strings.Join(steps, ","), "Virus Scan...") {
		t.Errorf("no virus scan step reported: %v", steps)
	}
	if _, err := os.Stat(filepath.Join(b.data, "files")); !os.IsNotExist(err) {
		t.Error("a dry run made the area folder")
	}
	for _, n := range []string{"GOOD.ZIP", "VIRUS.ZIP", "BROKEN.ZIP", "NOTES.TXT"} {
		if _, err := os.Stat(filepath.Join(b.src, n)); err != nil {
			t.Errorf("dry run removed %s", n)
		}
	}
}

func TestRunRealImportMove(t *testing.T) {
	b := newBoard(t)
	o := b.opts()
	o.Move = true
	var results []string
	sum, err := Run(context.Background(), o, Hooks{Result: func(r Result) { results = append(results, r.Name) }})
	if err != nil {
		t.Fatal(err)
	}
	if sum.Counts != (Counts{OK: 2, Infected: 1, Damaged: 1}) {
		t.Fatalf("counts = %+v (%+v)", sum.Counts, sum.Results)
	}
	if len(results) != 4 {
		t.Errorf("result hook calls = %v", results)
	}
	area := filepath.Join(b.data, "files", "general")
	recs, err := file.ReadAreaMetadata(area)
	if err != nil {
		t.Fatal(err)
	}
	desc := map[string]string{}
	for _, r := range recs {
		desc[r.Filename] = r.Description
	}
	if len(recs) != 2 || desc["GOOD.ZIP"] != "A good little util" || desc["NOTES.TXT"] != "Some plain notes" {
		t.Errorf("records = %+v", recs)
	}
	// Imported files left the source; refused ones are still there, whatever
	// ZipLab's scanFailBehavior says.
	for name, want := range map[string]bool{"GOOD.ZIP": false, "NOTES.TXT": false, "VIRUS.ZIP": true, "BROKEN.ZIP": true} {
		_, err := os.Stat(filepath.Join(b.src, name))
		if (err == nil) != want {
			t.Errorf("source %s present = %v, want %v", name, err == nil, want)
		}
	}
	if _, err := os.Stat(filepath.Join(area, "VIRUS.ZIP")); err == nil {
		t.Error("the infected file reached the area")
	}
	zr, err := zip.OpenReader(filepath.Join(area, "GOOD.ZIP"))
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
	}
	if !names["AXIS3K.BBS"] || names["BBS.AD"] {
		t.Errorf("archive entries after ZipLab = %v", names)
	}
	if !strings.Contains(zr.Comment, "AXiS/3K") {
		t.Errorf("zip comment = %q", zr.Comment)
	}
}

func TestRunSkipsFilesAlreadyListed(t *testing.T) {
	b := newBoard(t)
	o := b.opts()
	o.Scan = false
	if _, err := Run(context.Background(), o, Hooks{}); err != nil {
		t.Fatal(err)
	}
	sum, err := Run(context.Background(), o, Hooks{})
	if err != nil {
		t.Fatal(err)
	}
	if sum.Counts.Skip != 4 || sum.Counts.OK != 0 {
		t.Errorf("second run counts = %+v", sum.Counts)
	}
	recs, _ := file.ReadAreaMetadata(filepath.Join(b.data, "files", "general"))
	if len(recs) != 4 {
		t.Errorf("%d records after two runs, want 4", len(recs))
	}
}

func TestRunStopsWhenCancelled(t *testing.T) {
	b := newBoard(t)
	ctx, cancel := context.WithCancel(context.Background())
	o := b.opts()
	o.Scan = false
	n := 0
	sum, err := Run(ctx, o, Hooks{Result: func(Result) {
		n++
		if n == 1 {
			cancel()
		}
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !sum.Stopped || len(sum.Results) != 1 {
		t.Errorf("stopped = %v after %d files", sum.Stopped, len(sum.Results))
	}
}

func TestRunErrors(t *testing.T) {
	b := newBoard(t)
	o := b.opts()
	o.AreaTag = "NOPE"
	if _, err := Run(context.Background(), o, Hooks{}); err == nil {
		t.Error("unknown area accepted")
	}
	o = b.opts()
	o.SourceDir = filepath.Join(b.root, "missing")
	if _, err := Run(context.Background(), o, Hooks{}); err == nil {
		t.Error("missing folder accepted")
	}
}

func TestProgressLine(t *testing.T) {
	p := Progress{Index: 12, Total: 48, Name: "GAME.ZIP", Step: "Virus Scan...", Counts: Counts{OK: 9, Skip: 2, Infected: 1}}
	want := "[12/48] GAME.ZIP | Step: Virus Scan... | OK:9 Skip:2 Inf:1 Bad:0 Err:0"
	if got := ProgressLine(p, 0); got != want {
		t.Errorf("ProgressLine = %q\nwant %q", got, want)
	}
	p.Index, p.Total = 3, 120
	if got := ProgressLine(p, 0); !strings.HasPrefix(got, "[  3/120] ") {
		t.Errorf("padding: %q", got)
	}
	p.Name = strings.Repeat("LONGNAME", 10) + ".ZIP"
	if got := ProgressLine(p, 79); len([]rune(got)) > 79 || !strings.Contains(got, "OK:9") {
		t.Errorf("cut to 79: %q (%d)", got, len([]rune(got)))
	}
}

func TestOutcomeString(t *testing.T) {
	for o, want := range map[Outcome]string{Imported: "OK", Skipped: "SKIP", Infected: "VIRUS", Damaged: "BAD", Failed: "ERR"} {
		if o.String() != want {
			t.Errorf("%d = %q, want %q", o, o.String(), want)
		}
	}
}
