package sysoptools

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// repoRoot is the checkout this test runs in (two levels above this file).
func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("no caller info")
	}
	return filepath.Dir(filepath.Dir(filepath.Dir(file)))
}

// copyTree copies src into dst.
func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		out := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(out, 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(out, b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// testBoard builds a small board folder from the shipped templates and the
// axis3k menu set, with an empty user list.
func testBoard(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	repo := repoRoot(t)
	copyTree(t, filepath.Join(repo, "templates", "configs"), filepath.Join(root, "configs"))
	copyTree(t, filepath.Join(repo, "menus", "axis3k"), filepath.Join(root, "menus", "axis3k"))
	if err := os.MkdirAll(filepath.Join(root, "data", "users"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "data", "users", "users.json"), []byte("[]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestOpenRejectsMissingConfig(t *testing.T) {
	if _, err := Open(t.TempDir()); err == nil {
		t.Fatal("Open on an empty folder: want an error, got nil")
	}
}

func TestEditorsConstruct(t *testing.T) {
	b, err := Open(testBoard(t))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	for name, open := range map[string]func() (any, error){
		"config":  func() (any, error) { return b.ConfigEditor() },
		"users":   func() (any, error) { return b.UserEditor() },
		"strings": func() (any, error) { return b.StringEditor() },
		"menus":   func() (any, error) { return b.MenuEditor() },
	} {
		m, err := open()
		if err != nil {
			t.Errorf("%s editor: %v", name, err)
			continue
		}
		if m == nil {
			t.Errorf("%s editor: nil model", name)
		}
	}
}
