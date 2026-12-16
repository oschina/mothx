//go:build darwin

package sandbox

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/oschina/mothx/internal/platform"
)

// macSandbox implements sandbox using macOS sandbox-exec (Seatbelt).
type macSandbox struct {
	level      Level
	projectDir string
	options    Options
	availMu    sync.Mutex
	available  *bool
	profileMu  sync.Mutex
	profiles   map[*exec.Cmd]string
}

// newMacSandbox creates a new macOS sandbox.
func newMacSandbox(projectDir string, level Level) *macSandbox {
	return newMacSandboxWithOptions(projectDir, level, Options{})
}

func newMacSandboxWithOptions(projectDir string, level Level, opts Options) *macSandbox {
	absDir, _ := filepath.Abs(projectDir)

	return &macSandbox{
		level:      level,
		projectDir: absDir,
		options:    opts,
		profiles:   make(map[*exec.Cmd]string),
	}
}

// IsAvailable checks if sandbox-exec is available on this system.
func (s *macSandbox) IsAvailable() bool {
	s.availMu.Lock()
	defer s.availMu.Unlock()

	if s.available != nil {
		return *s.available
	}

	path, err := exec.LookPath("sandbox-exec")
	if err != nil {
		f := false
		s.available = &f
		return false
	}
	// Verify that the host accepts a real profile, rather than only checking
	// that the legacy executable exists.
	probe := exec.Command(path, "-p", `(version 1) (allow default)`, "/usr/bin/true")
	if err := probe.Run(); err != nil {
		f := false
		s.available = &f
		return false
	}

	t := true
	s.available = &t
	return true
}

// Name returns "sandbox-exec".
func (s *macSandbox) Name() string {
	return "sandbox-exec"
}

// Level returns the sandbox level.
func (s *macSandbox) Level() Level {
	return s.level
}

// WrapCommand wraps a command for execution inside macOS sandbox.
func (s *macSandbox) WrapCommand(ctx context.Context, shell, cmd string, opts ExecOpts) *exec.Cmd {
	// Generate sandbox profile
	profile := s.buildProfile(opts)

	// Create a temporary profile file with a unique name to avoid races
	f, err := os.CreateTemp(os.TempDir(), "vibecoding-sandbox-*.sb")
	if err != nil {
		// Fallback: if we can't create a temp file, return a command that will fail
		return exec.CommandContext(ctx, "false")
	}
	if _, err := f.WriteString(profile); err != nil {
		f.Close()
		os.Remove(f.Name())
		return exec.CommandContext(ctx, "false")
	}
	if err := f.Chmod(0600); err != nil {
		f.Close()
		os.Remove(f.Name())
		return exec.CommandContext(ctx, "false")
	}
	if err := f.Close(); err != nil {
		os.Remove(f.Name())
		return exec.CommandContext(ctx, "false")
	}

	profilePath := f.Name()

	// sandbox-exec -f profile.sb command
	args := append([]string{"-f", profilePath, shell}, platform.ShellArgs(shell, cmd)...)
	c := exec.CommandContext(ctx, "sandbox-exec", args...)
	c.Dir = opts.WorkDir

	// Set environment variables
	c.Env = os.Environ()
	for k, v := range opts.EnvVars {
		c.Env = append(c.Env, k+"="+v)
	}
	s.profileMu.Lock()
	s.profiles[c] = profilePath
	s.profileMu.Unlock()

	return c
}

// CleanupCommand removes the temporary Seatbelt profile after its command has
// stopped. It is safe to call more than once.
func (s *macSandbox) CleanupCommand(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	s.profileMu.Lock()
	path := s.profiles[cmd]
	delete(s.profiles, cmd)
	s.profileMu.Unlock()
	if path != "" {
		_ = os.Remove(path)
	}
}

// buildProfile generates a sandbox profile based on the level.
func (s *macSandbox) buildProfile(opts ExecOpts) string {
	var b strings.Builder

	// Build sandbox profile with default-deny policy.
	// Only explicitly allowed operations are permitted.
	b.WriteString("(version 1)\n(deny default)\n")

	// Allow process execution for common shells and tools
	allowedBins := []string{
		"/bin", "/usr/bin", "/usr/local/bin", "/opt/homebrew/bin",
	}
	b.WriteString("(allow process-exec\n")
	for _, bin := range allowedBins {
		b.WriteString(fmt.Sprintf("    (subpath \"%s\")\n", bin))
	}
	b.WriteString(")\n")

	// Allow file system access for allowed paths. Read-only rules must stay
	// read-only, and the private config directory (~/.mothx) is never exposed:
	// it holds provider credentials and environment secrets.
	var readPaths []string
	var writePaths []string
	if s.projectDir != "" {
		if s.level == LevelStrict {
			readPaths = append(readPaths, s.projectDir)
		} else {
			writePaths = append(writePaths, s.projectDir)
		}
	}
	writePaths = append(writePaths, os.TempDir())

	homeDir, _ := os.UserHomeDir()
	if homeDir != "" {
		readPaths = append(readPaths,
			filepath.Join(homeDir, ".config"),
			filepath.Join(homeDir, ".cache"),
		)
	}
	for _, p := range s.options.AllowedWrite {
		writePaths = append(writePaths, p)
	}
	for _, p := range s.options.AllowedRead {
		readPaths = append(readPaths, p)
	}
	for _, p := range opts.WritablePaths {
		writePaths = append(writePaths, p)
	}
	for _, p := range opts.ReadOnlyPaths {
		readPaths = append(readPaths, p)
	}

	for _, p := range readPaths {
		p = seatbeltQuotePath(p)
		if p == "" {
			continue
		}
		b.WriteString(fmt.Sprintf("(allow file-read* (subpath \"%s\"))\n", p))
	}
	for _, p := range writePaths {
		p = seatbeltQuotePath(p)
		if p == "" {
			continue
		}
		b.WriteString(fmt.Sprintf("(allow file-read* file-write* (subpath \"%s\"))\n", p))
	}
	for _, p := range s.options.DeniedPaths {
		p = seatbeltQuotePath(p)
		if p != "" {
			b.WriteString(fmt.Sprintf("(deny file-read* file-write* (subpath \"%s\"))\n", p))
		}
	}

	if !s.options.AllowNetwork {
		b.WriteString("(deny network*)\n")
	}

	return b.String()
}

func seatbeltQuotePath(path string) string {
	path = filepath.Clean(path)
	if path == "." || path == "" {
		return ""
	}
	return strings.ReplaceAll(strings.ReplaceAll(path, `\`, `\\`), `"`, `\"`)
}
