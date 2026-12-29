package sandbox

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestContainerProjectInputs(t *testing.T) {
	dir := t.TempDir()
	path := func(name string) string { return filepath.Join(dir, name) }
	if err := os.Mkdir(path("src"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"src/test.sh", "blocked", ".env", "client.pem", "id_rsa", "shared"} {
		if err := os.WriteFile(path(name), []byte("test"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("src", path("link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(path("shared"), path("copy")); err != nil {
		t.Fatal(err)
	}
	if err := unix.Mkfifo(path("pipe"), 0600); err != nil {
		t.Fatal(err)
	}
	root, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	policy := newFilePolicy(dir, LevelStandard, Options{DeniedPaths: []string{path("blocked")}})
	data, exec, err := policy.containerInput(t.Context(), root, "src/test.sh", 4)
	if err != nil || !exec || string(data) != "test" {
		t.Fatalf("valid input: %v", err)
	}
	for _, name := range []string{"../test.sh", path("src/test.sh"), "src", "blocked", ".env", "client.pem", "id_rsa", "link/test.sh", "copy", "pipe"} {
		if _, _, err := policy.containerInput(t.Context(), root, name, 4); err == nil {
			t.Errorf("accepted %q", name)
		}
	}
	if _, _, err := policy.containerInput(t.Context(), root, "src/test.sh", 3); err == nil {
		t.Error("accepted oversized file")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := policy.containerInput(ctx, root, "src/test.sh", 4); err == nil {
		t.Error("accepted cancelled read")
	}
}
