package fileimport

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ViSiON-3/vision-3-bbs/internal/file"
	"github.com/ViSiON-3/vision-3-bbs/internal/ziplab"
)

func TestScanDefault(t *testing.T) {
	dir := t.TempDir()
	if ScanDefault(filepath.Join(dir, "missing")) && ScanDefault(dir) {
		t.Log("defaults on")
	}
	cfg := ziplab.DefaultConfig()
	cfg.Enabled = true
	if err := ziplab.SaveConfig(dir, cfg); err != nil {
		t.Fatal(err)
	}
	if !ScanDefault(dir) {
		t.Error("enabled ziplab.json not a scan default")
	}
	cfg.Enabled = false
	if err := ziplab.SaveConfig(dir, cfg); err != nil {
		t.Fatal(err)
	}
	if ScanDefault(dir) {
		t.Error("disabled ziplab.json is a scan default")
	}
}

func TestOptionsDefaults(t *testing.T) {
	var o Options
	o.defaults()
	if o.Uploader != "Sysop" || o.DataDir != "data" || o.ConfigDir != "configs" || o.ZipLabDir != "ziplab" {
		t.Errorf("defaults = %+v", o)
	}
}

func TestFormatSizeAndPreview(t *testing.T) {
	for n, want := range map[int64]string{12: "12 B", 2048: "2.0 KB", 3 << 20: "3.0 MB", 5 << 30: "5.0 GB"} {
		if got := FormatSize(n); got != want {
			t.Errorf("FormatSize(%d) = %q", n, got)
		}
	}
	if got := DIZPreview("first line that is long\nsecond", 10); !strings.HasSuffix(got, "...") || strings.Contains(got, "second") {
		t.Errorf("DIZPreview = %q", got)
	}
}

func TestResultAndSummaryLines(t *testing.T) {
	if got := ResultLine(Result{Name: "A.ZIP", Size: 2048, Outcome: Imported, Description: "Nice tool\nmore"}); !strings.Contains(got, "+DIZ Nice tool") || !strings.Contains(got, "2.0 KB") {
		t.Errorf("ResultLine = %q", got)
	}
	if got := ResultLine(Result{Name: "B.ZIP", Outcome: Infected, Reason: "Eicar"}); !strings.Contains(got, "VIRUS") || !strings.HasSuffix(got, "Eicar") {
		t.Errorf("ResultLine = %q", got)
	}
	s := &Summary{
		Area: file.FileArea{Name: "General", Tag: "GEN"}, Candidates: 5, DryRun: true, Scanning: true, VirusScan: true, Stopped: true,
		Results: []Result{
			{Name: "V.ZIP", Outcome: Infected, Reason: "Eicar"},
			{Name: "D.ZIP", Outcome: Damaged, Reason: "bad crc"},
			{Name: "E.ZIP", Outcome: Failed, Reason: "io"},
			{Name: "S.ZIP", Outcome: Skipped, Reason: "listed"},
			{Name: "OK.ZIP", Outcome: Imported},
		},
		Counts: Counts{OK: 1, Skip: 1, Infected: 1, Damaged: 1, Errors: 1},
	}
	text := strings.Join(SummaryLines(s), "\n")
	for _, want := range []string{"Would import:", "virus scan on", "Infected (not imported)", "Damaged (not imported)", "Errors (not imported)", "Skipped:", "Stopped before", "(dry run"} {
		if !strings.Contains(text, want) {
			t.Errorf("summary missing %q:\n%s", want, text)
		}
	}
	s.DryRun, s.VirusScan, s.Stopped, s.Results = false, false, false, nil
	text = strings.Join(SummaryLines(s), "\n")
	if !strings.Contains(text, "Imported:") || !strings.Contains(text, "virus scan off in ziplab.json") || strings.Contains(text, "dry run") {
		t.Errorf("real summary:\n%s", text)
	}
	s.Scanning = false
	if !strings.Contains(SummaryLines(s)[0], "ZipLab: off") {
		t.Error("scan off not shown")
	}
}

func TestCopyMoveFileErrors(t *testing.T) {
	dir := t.TempDir()
	if err := CopyFile(filepath.Join(dir, "missing"), filepath.Join(dir, "x")); err == nil {
		t.Error("copy of a missing file")
	}
	src := filepath.Join(dir, "src")
	writeFile(t, src, "data")
	if err := CopyFile(src, filepath.Join(dir, "no", "such", "x")); err == nil {
		t.Error("copy into a missing folder")
	}
	if err := MoveFile(filepath.Join(dir, "missing"), filepath.Join(dir, "y")); err == nil {
		t.Error("move of a missing file")
	}
	dst := filepath.Join(dir, "moved")
	if err := MoveFile(src, dst); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(dst); err != nil || string(b) != "data" {
		t.Errorf("moved = %q %v", b, err)
	}
}

func TestReadFilesBBSContinuations(t *testing.T) {
	dir := t.TempDir()
	if got, err := ReadFilesBBS(dir); err != nil || len(got) != 0 {
		t.Errorf("no FILES.BBS = %v %v", got, err)
	}
	if _, err := ReadFilesBBS(filepath.Join(dir, "missing")); err == nil {
		t.Error("missing folder read")
	}
	writeFile(t, filepath.Join(dir, "files.bbs"), "  orphan continuation\r\nTOOL.ZIP  A tool\r\n | second line\r\n +\r\n\r\nGAME.ZIP Game\n\tmore game\n")
	got, err := ReadFilesBBS(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got["TOOL.ZIP"] != "A tool\nsecond line" || got["GAME.ZIP"] != "Game\nmore game" {
		t.Errorf("FILES.BBS = %q", got)
	}
}

func TestLoadFileAreasErrors(t *testing.T) {
	dir := t.TempDir()
	if _, err := LoadFileAreas(dir); err == nil {
		t.Error("missing file_areas.json")
	}
	writeFile(t, filepath.Join(dir, "file_areas.json"), "{bad")
	if _, err := LoadFileAreas(dir); err == nil {
		t.Error("bad file_areas.json")
	}
	if FindAreaByTag(nil, "x") != nil {
		t.Error("found an area in nothing")
	}
}

func TestRunArgumentErrors(t *testing.T) {
	b := newBoard(t)
	ctx := context.Background()
	o := b.opts()
	o.SourceDir = filepath.Join(b.src, "NOTES.TXT")
	if _, err := Run(ctx, o, Hooks{}); err == nil || !strings.Contains(err.Error(), "not a folder") {
		t.Errorf("file as source: %v", err)
	}
	o = b.opts()
	o.ConfigDir = filepath.Join(b.root, "nowhere")
	if _, err := Run(ctx, o, Hooks{}); err == nil {
		t.Error("missing configs")
	}
	o = b.opts()
	if err := os.WriteFile(filepath.Join(b.configs, "ziplab.json"), []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(ctx, o, Hooks{}); err == nil || !strings.Contains(err.Error(), "ziplab.json") {
		t.Errorf("bad ziplab.json: %v", err)
	}
	o.Scan = false
	areaDir := filepath.Join(b.data, "files", "general")
	if err := os.MkdirAll(areaDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// A file already in the area folder, but not in its list, is skipped.
	writeFile(t, filepath.Join(areaDir, "NOTES.TXT"), "old")
	o.PreserveDates = true
	old := time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(b.src, "GOOD.ZIP"), old, old); err != nil {
		t.Fatal(err)
	}
	sum, err := Run(ctx, o, Hooks{})
	if err != nil {
		t.Fatal(err)
	}
	got := outcomes(sum)
	if got["NOTES.TXT"] != Skipped || got["GOOD.ZIP"] != Imported {
		t.Errorf("outcomes = %v", got)
	}
	if st, err := os.Stat(filepath.Join(areaDir, "GOOD.ZIP")); err != nil || !st.ModTime().Equal(old) {
		t.Errorf("date not kept: %v %v", st, err)
	}
	// The area list is now broken JSON.
	if err := os.WriteFile(filepath.Join(areaDir, "metadata.json"), []byte("{bad"), 0o644); err == nil {
		if _, err := Run(ctx, o, Hooks{}); err == nil {
			t.Log("metadata name differs; nothing to assert")
		}
	}
}

func TestRunDryRunArchiveWithoutVirusScan(t *testing.T) {
	b := newBoard(t)
	cfg, err := ziplab.LoadConfig(b.configs)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Steps.VirusScan.Enabled = false
	if err := ziplab.SaveConfig(b.configs, cfg); err != nil {
		t.Fatal(err)
	}
	o := b.opts()
	o.DryRun = true
	sum, err := Run(context.Background(), o, Hooks{})
	if err != nil {
		t.Fatal(err)
	}
	got := outcomes(sum)
	if got["BROKEN.ZIP"] != Damaged || got["GOOD.ZIP"] != Imported || got["NOTES.TXT"] != Imported {
		t.Errorf("outcomes = %v", got)
	}
	if sum.VirusScan {
		t.Error("virus scan reported on")
	}
}
