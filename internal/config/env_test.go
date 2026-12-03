package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadEnvWithErrorMissingFile(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	cfg, err := LoadEnvWithError()
	if err != nil {
		t.Fatalf("missing env.json must not be an error: %v", err)
	}
	if cfg == nil || len(cfg.Vars) != 0 {
		t.Fatalf("missing env.json = %#v, want empty config", cfg)
	}
}

func TestLoadEnvWithErrorValid(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	path := GlobalEnvPath()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"vars":{"FOO":"bar"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadEnvWithError()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Vars["FOO"] != "bar" {
		t.Fatalf("vars = %#v, want FOO=bar", cfg.Vars)
	}
}

// A corrupt env.json must surface an error instead of being replaced by an
// empty configuration on the next save.
func TestLoadEnvWithErrorCorruptJSON(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	path := GlobalEnvPath()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	original := []byte(`{"vars":`)
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}

	if _, err := LoadEnvWithError(); err == nil {
		t.Fatal("corrupt env.json must return an error")
	}
	// The compatibility loader still degrades to empty without overwriting.
	if cfg := LoadEnv(); len(cfg.Vars) != 0 {
		t.Fatalf("LoadEnv vars = %#v, want empty", cfg.Vars)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != string(original) {
		t.Fatalf("original file was modified: %v", err)
	}
}

func TestBackupEnvForRebuild(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	path := GlobalEnvPath()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	original := []byte(`{"vars":`)
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}

	backup, err := BackupEnvForRebuild()
	if err != nil {
		t.Fatalf("backup: %v", err)
	}
	if !strings.Contains(backup, ".corrupt-") {
		t.Fatalf("backup path = %q", backup)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("original file still present after backup: %v", err)
	}
	data, err := os.ReadFile(backup)
	if err != nil || string(data) != string(original) {
		t.Fatalf("backup content mismatch: %v", err)
	}
	// After the backup, a fresh load succeeds with an empty config.
	cfg, err := LoadEnvWithError()
	if err != nil || len(cfg.Vars) != 0 {
		t.Fatalf("load after backup = %#v, %v", cfg, err)
	}
}

func TestEnvSaveLoadRoundTrip(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	if err := (&EnvConfig{Vars: map[string]string{"A": "1", "B": "two"}}).Save(); err != nil {
		t.Fatalf("save: %v", err)
	}
	cfg, err := LoadEnvWithError()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if cfg.Vars["A"] != "1" || cfg.Vars["B"] != "two" {
		t.Fatalf("round trip vars = %#v", cfg.Vars)
	}
}
