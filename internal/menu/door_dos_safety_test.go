//go:build !windows

package menu

import (
	"bytes"
	"testing"
)

func TestDOSBatchSafeDropsBatchSyntax(t *testing.T) {
	got := dosBatchSafe("Rev & del *.*|x>y<z ^%PATH%\"\r\nexitemu")
	if got != "Rev  del *.*xyz PATHexitemu" {
		t.Fatalf("got %q", got)
	}
	if dosBatchSafe("Rev. J. Money") != "Rev. J. Money" {
		t.Fatal("plain handle changed")
	}
}

func TestDOSKeyFilterDropsBreakKeys(t *testing.T) {
	var out bytes.Buffer
	n, err := dosKeyFilter{&out}.Write([]byte("a\x03b\x1ec\r"))
	if err != nil || n != 6 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if out.String() != "abc\r" {
		t.Fatalf("got %q", out.String())
	}
}
