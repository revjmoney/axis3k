package sysoptools

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func utilityByKey(t *testing.T, b *Board, key rune) Utility {
	t.Helper()
	for _, u := range b.Utilities() {
		if u.Key == key {
			return u.U
		}
	}
	t.Fatalf("no utility with key %c", key)
	return Utility{}
}

func argsOf(t *testing.T, u Utility, vals map[string]string, dry bool) (string, []string) {
	t.Helper()
	prog, args, err := u.Args(vals, dry)
	if err != nil {
		t.Fatal(err)
	}
	return prog, args
}

func TestUtilityKeysAndOrder(t *testing.T) {
	b, _ := Open(testBoard(t))
	var keys []rune
	for _, u := range b.Utilities() {
		keys = append(keys, u.Key)
	}
	if want := []rune("IRAGXK"); !reflect.DeepEqual(keys, want) {
		t.Errorf("keys = %q, want %q", string(keys), string(want))
	}
}

func TestFileImportArgs(t *testing.T) {
	b, _ := Open(testBoard(t))
	u := utilityByKey(t, b, 'I')
	if !u.DryRunFirst {
		t.Error("file import should dry-run first")
	}
	areas, err := u.Fields[0].Choices()
	if err != nil || len(areas) == 0 {
		t.Fatalf("area choices = %v, %v", areas, err)
	}
	vals := map[string]string{"area": "GENERAL", "dir": "/tmp/in", "filesbbs": "yes", "move": "no", "dates": "yes"}
	prog, args := argsOf(t, u, vals, true)
	if prog != "helper" {
		t.Errorf("prog = %q", prog)
	}
	want := []string{"files", "import", "--dir", "/tmp/in", "--area", "GENERAL", "--files-bbs", "--preserve-dates", "--dry-run"}
	if !reflect.DeepEqual(args, want) {
		t.Errorf("args = %q\nwant  %q", args, want)
	}
	_, args = argsOf(t, u, map[string]string{"area": "GENERAL", "dir": "/tmp/in", "filesbbs": "no", "move": "yes", "dates": "no"}, false)
	want = []string{"files", "import", "--dir", "/tmp/in", "--area", "GENERAL", "--move"}
	if !reflect.DeepEqual(args, want) {
		t.Errorf("args = %q\nwant  %q", args, want)
	}
	if _, _, err := u.Args(map[string]string{"area": "GENERAL", "dir": ""}, true); err == nil {
		t.Error("empty folder accepted")
	}
}

func TestRadnetArgsFromEvent(t *testing.T) {
	root := testBoard(t)
	events := `{"enabled": true, "max_concurrent_events": 2, "events": [
	 {"id": "radnet_exchange", "name": "RadNet", "command": "{BBS_ROOT}/helper",
	  "args": ["radnet", "exchange", "--dir", "{BBS_ROOT}/data/radnet", "--server", "http://x/y"], "enabled": true}]}`
	if err := os.WriteFile(filepath.Join(root, "configs", "events.json"), []byte(events), 0o644); err != nil {
		t.Fatal(err)
	}
	b, _ := Open(root)
	u := utilityByKey(t, b, 'R')
	if len(u.Fields) != 0 {
		t.Errorf("with the event there should be no questions, got %d", len(u.Fields))
	}
	prog, args := argsOf(t, u, map[string]string{}, false)
	if prog != filepath.Join(b.Root, "helper") {
		t.Errorf("prog = %q", prog)
	}
	want := []string{"radnet", "exchange", "--dir", filepath.Join(b.Root, "data", "radnet"), "--server", "http://x/y"}
	if !reflect.DeepEqual(args, want) {
		t.Errorf("args = %q\nwant  %q", args, want)
	}
}

func TestRadnetFallbackFields(t *testing.T) {
	root := testBoard(t)
	if err := os.WriteFile(filepath.Join(root, "configs", "events.json"), []byte(`{"enabled": true, "events": []}`), 0o644); err != nil {
		t.Fatal(err)
	}
	b, _ := Open(root)
	u := utilityByKey(t, b, 'R')
	if len(u.Fields) != 2 {
		t.Fatalf("fields = %d, want folder and server", len(u.Fields))
	}
	_, args := argsOf(t, u, map[string]string{"dir": "data/radnet", "server": ""}, false)
	if want := []string{"radnet", "exchange", "--dir", "data/radnet"}; !reflect.DeepEqual(args, want) {
		t.Errorf("args = %q", args)
	}
	_, args = argsOf(t, u, map[string]string{"dir": "data/radnet", "server": "http://a/b"}, false)
	if want := []string{"radnet", "exchange", "--dir", "data/radnet", "--server", "http://a/b"}; !reflect.DeepEqual(args, want) {
		t.Errorf("args = %q", args)
	}
}

func TestAxisUsersArgs(t *testing.T) {
	b, _ := Open(testBoard(t))
	u := utilityByKey(t, b, 'A')
	prog, args := argsOf(t, u, map[string]string{"dat": "/tmp/users.dat"}, false)
	if prog != "axisimport" {
		t.Errorf("prog = %q", prog)
	}
	if want := []string{"-dat", "/tmp/users.dat", "-data", "data/users"}; !reflect.DeepEqual(args, want) {
		t.Errorf("args = %q", args)
	}
}

func TestAxisMsgsArgs(t *testing.T) {
	b, _ := Open(testBoard(t))
	u := utilityByKey(t, b, 'G')
	if !u.DryRunFirst {
		t.Error("message import should dry-run first")
	}
	vals := map[string]string{"dir": "/tmp/msgs", "ini": "/tmp/axis.ini", "force": "no"}
	_, args := argsOf(t, u, vals, true)
	if want := []string{"msgs", "-dir", "/tmp/msgs", "-ini", "/tmp/axis.ini", "-config", "configs", "-data", "data", "-dry-run"}; !reflect.DeepEqual(args, want) {
		t.Errorf("args = %q", args)
	}
	vals["force"] = "yes"
	_, args = argsOf(t, u, vals, false)
	if want := []string{"msgs", "-dir", "/tmp/msgs", "-ini", "/tmp/axis.ini", "-config", "configs", "-data", "data", "-force"}; !reflect.DeepEqual(args, want) {
		t.Errorf("args = %q", args)
	}
}

func TestMsgFixArgs(t *testing.T) {
	b, _ := Open(testBoard(t))
	u := utilityByKey(t, b, 'X')
	if !u.DryRunFirst {
		t.Error("message base check should check before repairing")
	}
	prog, args := argsOf(t, u, nil, true)
	if prog != "v3mail" || !reflect.DeepEqual(args, []string{"fix", "--all"}) {
		t.Errorf("dry: %q %q", prog, args)
	}
	_, args = argsOf(t, u, nil, false)
	if !reflect.DeepEqual(args, []string{"fix", "--all", "--repair"}) {
		t.Errorf("real: %q", args)
	}
}

func TestSSHKeysArgs(t *testing.T) {
	b, _ := Open(testBoard(t))
	u := utilityByKey(t, b, 'K')
	for _, c := range []struct {
		vals map[string]string
		want []string
	}{
		{map[string]string{"handle": "Rev", "action": "list", "key": ""}, []string{"users", "listkeys", "Rev"}},
		{map[string]string{"handle": "Rev", "action": "add", "key": "/tmp/k.pub"}, []string{"users", "addkey", "Rev", "/tmp/k.pub"}},
		{map[string]string{"handle": "Rev", "action": "delete", "key": "2"}, []string{"users", "delkey", "Rev", "2"}},
	} {
		_, args := argsOf(t, u, c.vals, false)
		if !reflect.DeepEqual(args, c.want) {
			t.Errorf("%v: args = %q, want %q", c.vals, args, c.want)
		}
	}
	if _, _, err := u.Args(map[string]string{"handle": "Rev", "action": "add", "key": ""}, false); err == nil {
		t.Error("add with no key file accepted")
	}
}
