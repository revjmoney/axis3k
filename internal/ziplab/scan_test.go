package ziplab

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// scanTestProcessor scans with a stand-in scanner: sh running script with
// the work folder as $1.
func scanTestProcessor(t *testing.T, script string) *Processor {
	t.Helper()
	cfg := DefaultConfig()
	cfg.Steps.VirusScan.Enabled = true
	cfg.Steps.VirusScan.Command = "sh"
	cfg.Steps.VirusScan.Args = []string{"-c", script, "scan", "{WORKDIR}"}
	return NewProcessor(cfg, t.TempDir())
}

func TestScanFileVerdicts(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "good.zip")
	createTestZip(t, zipPath, map[string]string{"hello.txt": "hello world"})
	before, _ := os.ReadFile(zipPath)
	plain := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(plain, []byte("plain text"), 0o644); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(dir, "bad.zip")
	if err := os.WriteFile(bad, []byte("not a zip at all"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Lists what the scanner was given, so a test can see it got the files.
	listing := `ls "$1"`
	infected := `echo "$1/hello.txt: Eicar-Signature FOUND"; exit 1`

	var steps []string
	record := func(step StepNumber, status Status) { steps = append(steps, string(rune('0'+step))+string(status)) }
	res := scanTestProcessor(t, listing).ScanFile(zipPath, record)
	if res.Verdict != ScanClean || res.Error != nil {
		t.Fatalf("clean zip = %v, %v", res.Verdict, res.Error)
	}
	if got := bytes.Join([][]byte{[]byte(steps[0]), []byte(steps[len(steps)-1])}, []byte(",")); string(got) != "1D,3P" || len(steps) != 6 {
		t.Errorf("steps = %v", steps)
	}

	res = scanTestProcessor(t, infected).ScanFile(zipPath, nil)
	if res.Verdict != ScanInfected || len(res.Found) != 1 || res.Found[0] != "hello.txt: Eicar-Signature FOUND" {
		t.Errorf("infected = %v %q %v", res.Verdict, res.Found, res.Error)
	}
	if after, _ := os.ReadFile(zipPath); !bytes.Equal(before, after) {
		t.Error("the scanned file was changed")
	}

	if res = scanTestProcessor(t, `test -f "$1/notes.txt"`).ScanFile(plain, nil); res.Verdict != ScanClean {
		t.Errorf("plain file = %v, %v", res.Verdict, res.Error)
	}
	if res = scanTestProcessor(t, "exit 0").ScanFile(bad, nil); res.Verdict != ScanDamaged {
		t.Errorf("bad zip = %v, %v", res.Verdict, res.Error)
	}
	if res = scanTestProcessor(t, "exit 2").ScanFile(plain, nil); res.Verdict != ScanFailed {
		t.Errorf("scanner error = %v", res.Verdict)
	}
	off := NewProcessor(DefaultConfig(), t.TempDir())
	off.config.Steps.VirusScan.Enabled = false
	if res = off.ScanFile(plain, nil); res.Verdict != ScanFailed {
		t.Errorf("scanning off = %v", res.Verdict)
	}
	for _, p := range []string{zipPath, plain, bad} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
}
