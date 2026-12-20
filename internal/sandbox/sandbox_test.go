package sandbox

import (
	"context"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func TestLevelString(t *testing.T) {
	tests := []struct {
		level    Level
		expected string
	}{
		{LevelStrict, "strict"},
		{LevelStandard, "standard"},
		{LevelNone, "none"},
		{Level(99), "unknown"},
	}

	for _, tt := range tests {
		result := tt.level.String()
		if result != tt.expected {
			t.Errorf("expected '%s', got '%s'", tt.expected, result)
		}
	}
}

func TestParseLevel(t *testing.T) {
	tests := []struct {
		input    string
		expected Level
		hasError bool
	}{
		{"strict", LevelStrict, false},
		{"standard", LevelStandard, false},
		{"none", LevelNone, false},
		{"invalid", LevelNone, true},
	}

	for _, tt := range tests {
		result, err := ParseLevel(tt.input)
		if tt.hasError {
			if err == nil {
				t.Errorf("expected error for input '%s'", tt.input)
			}
		} else {
			if err != nil {
				t.Errorf("unexpected error for input '%s': %v", tt.input, err)
			}
			if result != tt.expected {
				t.Errorf("expected %d, got %d", tt.expected, result)
			}
		}
	}
}

func TestNewNoneSandbox(t *testing.T) {
	sb := NewNoneSandbox()

	if sb == nil {
		t.Fatal("expected non-nil sandbox")
	}

	if sb.Name() != "none" {
		t.Errorf("expected name 'none', got '%s'", sb.Name())
	}

	if sb.Level() != LevelNone {
		t.Errorf("expected level %d, got %d", LevelNone, sb.Level())
	}

	if !sb.IsAvailable() {
		t.Error("expected none sandbox to be available")
	}
}

func TestNoneSandboxWrapCommand(t *testing.T) {
	sb := NewNoneSandbox()

	cmd := sb.WrapCommand(context.Background(), "/bin/bash", "echo hello", ExecOpts{
		WorkDir: "/tmp",
	})

	if cmd == nil {
		t.Fatal("expected non-nil command")
	}
}

func TestNoneSandboxWrapCommandUsesPlatformShellArgs(t *testing.T) {
	sb := NewNoneSandbox()

	cmd := sb.WrapCommand(context.Background(), "cmd.exe", "echo hello", ExecOpts{})
	if cmd == nil {
		t.Fatal("expected non-nil command")
	}
	if len(cmd.Args) != 3 || cmd.Args[1] != "/c" || cmd.Args[2] != "echo hello" {
		t.Fatalf("expected cmd.exe arguments to use /c, got %#v", cmd.Args)
	}

	cmd = sb.WrapCommand(context.Background(), "PowerShell.exe", "echo hello", ExecOpts{})
	if cmd == nil {
		t.Fatal("expected non-nil command")
	}
	if len(cmd.Args) != 5 ||
		cmd.Args[1] != "-NoProfile" ||
		cmd.Args[2] != "-NonInteractive" ||
		cmd.Args[3] != "-Command" ||
		cmd.Args[4] != "echo hello" {
		t.Fatalf("expected PowerShell arguments, got %#v", cmd.Args)
	}
}

func TestNewManager(t *testing.T) {
	m := NewManager("/tmp")

	if m == nil {
		t.Fatal("expected non-nil manager")
	}

	// Should have 3 sandboxes
	if len(m.sandboxes) != 3 {
		t.Errorf("expected 3 sandboxes, got %d", len(m.sandboxes))
	}
}

func TestManagerProjectDirAndOptionsAreIsolated(t *testing.T) {
	projectDir := t.TempDir()
	otherDir := t.TempDir()
	opts := Options{
		BwrapPath:    "custom-bwrap",
		AllowedRead:  []string{filepath.Join(otherDir, "read")},
		AllowedWrite: []string{filepath.Join(otherDir, "write")},
		DeniedPaths:  []string{filepath.Join(otherDir, "deny")},
		PassEnv:      []string{"KEEP_ME"},
		TmpSize:      "128M",
		ProtectGit:   true,
	}
	m := NewManagerWithOptions(projectDir, opts)
	if got := m.ProjectDir(); got != projectDir {
		t.Fatalf("ProjectDir() = %q, want %q", got, projectDir)
	}

	before := m.Options()
	opts.AllowedRead[0] = "caller-mutated"
	opts.AllowedWrite[0] = "caller-mutated"
	opts.DeniedPaths[0] = "caller-mutated"
	opts.PassEnv[0] = "caller-mutated"
	if got := m.Options(); !reflect.DeepEqual(got, before) {
		t.Fatalf("constructor retained caller option slices: got %#v, want %#v", got, before)
	}

	got := m.Options()
	got.AllowedRead[0] = "caller-mutated"
	got.AllowedWrite[0] = "caller-mutated"
	got.DeniedPaths[0] = "caller-mutated"
	got.PassEnv[0] = "caller-mutated"
	if after := m.Options(); !reflect.DeepEqual(after, before) {
		t.Fatalf("Options() exposed internal slices: got %#v, want %#v", after, before)
	}

	var nilManager *Manager
	if got := nilManager.ProjectDir(); got != "" {
		t.Fatalf("nil Manager.ProjectDir() = %q", got)
	}
	if got := nilManager.Options(); !reflect.DeepEqual(got, Options{}) {
		t.Fatalf("nil Manager.Options() = %#v, want zero options", got)
	}
}

func TestManagerSetLevel(t *testing.T) {
	m := NewManager("/tmp")

	// Set to none (should always work)
	err := m.SetLevel(LevelNone)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	sb := m.GetActive()
	if sb.Level() != LevelNone {
		t.Errorf("expected level %d, got %d", LevelNone, sb.Level())
	}
}

func TestManagerGetActive(t *testing.T) {
	m := NewManager("/tmp")

	// Default should be none
	sb := m.GetActive()
	if sb == nil {
		t.Fatal("expected non-nil sandbox")
	}

	if sb.Level() != LevelNone {
		t.Errorf("expected level %d, got %d", LevelNone, sb.Level())
	}
}

func TestManagerGetForLevel(t *testing.T) {
	m := NewManager("/tmp")

	// Get none sandbox
	sb, err := m.GetForLevel(LevelNone)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if sb == nil {
		t.Fatal("expected non-nil sandbox")
	}

	if sb.Level() != LevelNone {
		t.Errorf("expected level %d, got %d", LevelNone, sb.Level())
	}
}

func TestFormatSandboxInfo(t *testing.T) {
	sb := NewNoneSandbox()
	info := FormatSandboxInfo(sb)

	if info == "" {
		t.Error("expected non-empty info")
	}

	if !contains(info, "No sandbox") {
		t.Error("expected info to contain 'No sandbox'")
	}
}

func TestFormatSandboxInfoNil(t *testing.T) {
	info := FormatSandboxInfo(nil)

	if info == "" {
		t.Error("expected non-empty info")
	}

	if !contains(info, "No sandbox") {
		t.Error("expected info to contain 'No sandbox'")
	}
}

func TestManagerSetLevelNone(t *testing.T) {
	m := NewManager("/tmp")

	// Set to none should always work
	err := m.SetLevel(LevelNone)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	sb := m.GetActive()
	if sb.Level() != LevelNone {
		t.Errorf("expected level %d, got %d", LevelNone, sb.Level())
	}
}

func TestManagerGetForLevelInvalid(t *testing.T) {
	m := NewManager("/tmp")

	_, err := m.GetForLevel(Level(99))
	if err == nil {
		t.Error("expected error for invalid level")
	}
}

type unavailableSandbox struct{ level Level }

func (s unavailableSandbox) WrapCommand(ctx context.Context, shell, command string, opts ExecOpts) *exec.Cmd {
	return exec.CommandContext(ctx, shell, command)
}
func (s unavailableSandbox) IsAvailable() bool { return false }
func (s unavailableSandbox) Name() string      { return "unavailable" }
func (s unavailableSandbox) Level() Level      { return s.level }

func TestManagerStandardKeepsFilePolicy(test *testing.T) {
	root := test.TempDir()
	manager := NewManagerWithOptions(root, Options{ProtectGit: true})
	manager.sandboxes[LevelStandard] = unavailableSandbox{level: LevelStandard}
	if err := manager.SetLevel(LevelStandard); err != nil {
		test.Fatal(err)
	}
	active := manager.GetActive()
	if active.Level() != LevelStandard || active.IsAvailable() || manager.FallbackError() == nil {
		test.Fatalf("expected unavailable standard sandbox, got %T, %v", active, manager.FallbackError())
	}
	policy, ok := active.(interface{ CheckFileAccess(string, bool) error })
	if !ok || policy.CheckFileAccess(filepath.Join(root, ".git", "config"), true) == nil || policy.CheckFileAccess(filepath.Join(root, "code.go"), true) != nil {
		test.Fatal("standard file policy was lost")
	}
	if err := manager.SetLevel(LevelNone); err != nil || manager.GetActive().Level() != LevelNone || manager.FallbackError() != nil {
		test.Fatalf("explicit none failed: %v", err)
	}
}

func TestManagerStrictDoesNotFallBack(t *testing.T) {
	m := NewManager(t.TempDir())
	m.sandboxes[LevelStrict] = unavailableSandbox{level: LevelStrict}
	if err := m.SetLevel(LevelStrict); err == nil {
		t.Fatal("strict sandbox unexpectedly fell back")
	}
}

func TestExecOpts(t *testing.T) {
	opts := ExecOpts{
		WritablePaths: []string{"/tmp"},
		ReadOnlyPaths: []string{"/usr"},
		NetworkAccess: true,
		EnvVars:       map[string]string{"FOO": "bar"},
		WorkDir:       "/tmp",
		Timeout:       30,
	}

	if len(opts.WritablePaths) != 1 {
		t.Errorf("expected 1 writable path, got %d", len(opts.WritablePaths))
	}

	if !opts.NetworkAccess {
		t.Error("expected network access to be true")
	}

	if opts.EnvVars["FOO"] != "bar" {
		t.Errorf("expected 'bar', got '%s'", opts.EnvVars["FOO"])
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > 0 && containsSubstring(s, substr))
}

func containsSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
