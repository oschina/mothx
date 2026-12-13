package desktop

import (
	"os"
	"path/filepath"
	"testing"
)

func TestQuickStartScratchIsReusedOnlyWhileEmpty(t *testing.T) {
	parent := t.TempDir()
	if got := reusableQuickStartDirectory(parent); got != "" {
		t.Fatalf("empty parent must not yield a scratch: %q", got)
	}

	scratch := filepath.Join(parent, quickStartDirectoryPrefix+"20260101_000000_a")
	if err := os.MkdirAll(scratch, 0o755); err != nil {
		t.Fatal(err)
	}
	if got := reusableQuickStartDirectory(parent); got != scratch {
		t.Fatalf("empty scratch = %q, want %q", got, scratch)
	}

	if err := os.WriteFile(filepath.Join(scratch, "work.txt"), []byte("notes"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := reusableQuickStartDirectory(parent); got != "" {
		t.Fatalf("a used scratch must not be reused: %q", got)
	}
}

func TestQuickStartScratchIgnoresOtherDirectories(t *testing.T) {
	parent := t.TempDir()
	if err := os.MkdirAll(filepath.Join(parent, "unrelated"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := reusableQuickStartDirectory(parent); got != "" {
		t.Fatalf("unrelated directory was reused: %q", got)
	}
}
