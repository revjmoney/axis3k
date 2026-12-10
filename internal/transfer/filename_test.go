package transfer

import (
	"context"
	"strings"
	"testing"
)

func TestReceiveFileName(t *testing.T) {
	x := ProtocolConfig{Name: "Xmodem", RecvCmd: "rx", RecvArgs: []string{"-c", "{fileName}"}}
	z := ProtocolConfig{Name: "Zmodem", RecvCmd: "rz", RecvArgs: []string{"-b"}}
	if !x.NeedsFileName() || z.NeedsFileName() {
		t.Errorf("NeedsFileName: x=%v z=%v", x.NeedsFileName(), z.NeedsFileName())
	}
	for name, want := range map[string]bool{"GAME.ZIP": true, "my_file-2.txt": true, "": false, ".hidden": false,
		"../etc/passwd": false, "a/b": false, "a b": false, strings.Repeat("a", 65): false} {
		if ValidUploadName(name) != want {
			t.Errorf("ValidUploadName(%q) = %v", name, !want)
		}
	}
	// A bad name is refused before anything runs.
	if err := x.ExecuteReceiveNamed(context.Background(), nil, t.TempDir(), "../x"); err == nil || !strings.Contains(err.Error(), "valid file name") {
		t.Errorf("bad name: %v", err)
	}
}
