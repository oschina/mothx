package util

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestReadFileWithinRejectsEscapingSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation requires privileges on Windows")
	}
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link.txt")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ReadFileWithin(root, link); err == nil {
		t.Fatal("expected escaping symlink to be rejected")
	}
	inside := filepath.Join(root, "inside.txt")
	if err := os.WriteFile(inside, []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	data, _, err := ReadFileWithin(root, inside)
	if err != nil || string(data) != "ok" {
		t.Fatalf("inside read = %q, %v", data, err)
	}
}
