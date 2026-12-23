package platform

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalStorageSavePathDelete(t *testing.T) {
	dir := t.TempDir()
	ls, err := NewLocalStorage(dir)
	if err != nil {
		t.Fatal(err)
	}
	key := "apps/app-1/file.pdf"
	if err := ls.Save(key, strings.NewReader("hello")); err != nil {
		t.Fatalf("save: %v", err)
	}
	p, err := ls.Path(key)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(p)
	if err != nil || string(b) != "hello" {
		t.Fatalf("stored content mismatch: %q %v", b, err)
	}
	if err := ls.Delete(key); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("file should be gone, stat err=%v", err)
	}
	// deleting again is a no-op
	if err := ls.Delete(key); err != nil {
		t.Fatalf("delete missing: %v", err)
	}
	// traversal keys are rejected
	if err := ls.Delete("../outside.txt"); err == nil {
		t.Fatal("expected traversal key to be rejected")
	}
	if _, err := ls.Path("a/../../etc/passwd"); err == nil {
		t.Fatal("expected traversal path to be rejected")
	}
	// unrelated files outside key dirs are untouched
	keep := filepath.Join(dir, "keep.txt")
	if err := os.WriteFile(keep, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := ls.Delete("x.txt"); err != nil {
		t.Fatalf("delete top-level file: %v", err)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatalf("unrelated file should remain: %v", err)
	}
}
