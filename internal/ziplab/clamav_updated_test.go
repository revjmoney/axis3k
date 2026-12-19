package ziplab

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"
)

func TestFillClamAVUpdated(t *testing.T) {
	dir := t.TempDir()
	old := clamAVDatabaseDir
	clamAVDatabaseDir = dir
	t.Cleanup(func() { clamAVDatabaseDir = old })

	art := []byte("Last ClamAV definition update: @CLAMAV_UPDATED@ |")
	if got := FillClamAVUpdated(art); !bytes.Equal(got, []byte("Last ClamAV definition update: unknown          |")) {
		t.Errorf("no database: %q", got)
	}

	write := func(name string, at time.Time) {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
	}
	write("main.cvd", time.Date(2026, 12, 1, 8, 0, 0, 0, time.Local))
	newest := time.Date(2026, 12, 18, 22, 15, 0, 0, time.Local)
	write("daily.cvd", newest)
	want := "Last ClamAV definition update: 12/18/26 10:15pm |"
	if got := FillClamAVUpdated(art); !bytes.Equal(got, []byte(want)) {
		t.Errorf("with database: %q, want %q", got, want)
	}

	plain := []byte("no token here")
	if got := FillClamAVUpdated(plain); !bytes.Equal(got, plain) {
		t.Errorf("art without the token changed: %q", got)
	}
	if got := FillClamAVUpdated(nil); got != nil {
		t.Errorf("nil art: %q", got)
	}
	if got := ClamAVUpdatedText(); !regexp.MustCompile(`^\d\d/\d\d/\d\d \d\d:\d\d[ap]m$`).MatchString(got) {
		t.Errorf("format: %q", got)
	}
}
