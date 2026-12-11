package main

import (
	"os"
	"path/filepath"
	"testing"
)

// AXiS/3K: --files-bbs takes descriptions from the area's FILES.BBS.
func TestReadFilesBBS(t *testing.T) {
	dir := t.TempDir()
	list := "SEVENCRS.MP3 Rev. J. Money - Seven Crosses Deep\r\n" +
		"tool.zip A CNC tool\r\n" +
		"  | second line\r\n" +
		"\r\n" +
		"BARE.TXT\r\n"
	if err := os.WriteFile(filepath.Join(dir, "files.bbs"), []byte(list), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := readFilesBBS(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"SEVENCRS.MP3": "Rev. J. Money - Seven Crosses Deep",
		"TOOL.ZIP":     "A CNC tool\nsecond line",
		"BARE.TXT":     "",
	}
	if len(got) != len(want) {
		t.Fatalf("got %d entries %q, want %d", len(got), got, len(want))
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, want %q", k, got[k], v)
		}
	}
	empty, err := readFilesBBS(t.TempDir())
	if err != nil || len(empty) != 0 {
		t.Errorf("no list: got %q, %v", empty, err)
	}
}
