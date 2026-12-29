package tools

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/sandbox"
)

func TestServiceSocketGrant(test *testing.T) {
	project := test.TempDir()
	backend := sandbox.NewManagerWithOptions(project, sandbox.Options{}).FilePolicy(sandbox.LevelStandard)
	for _, name := range []string{"docker.sock", "podman.sock"} {
		directory, err := os.MkdirTemp("", "service-")
		if err != nil {
			test.Fatal(err)
		}
		test.Cleanup(func() { os.RemoveAll(directory) })
		grant := ExternalPath{Path: project, Directory: true, WorkspaceCwd: true, Write: true, AdditionalWritablePaths: []string{directory}}
		path := filepath.Join(directory, name)
		if err := os.WriteFile(path, nil, 0600); err != nil {
			test.Fatal(err)
		}
		if err := grant.Bind(backend); err != nil {
			test.Fatal(err)
		}
		if err := os.Remove(path); err != nil {
			test.Fatal(err)
		}
		listener, err := net.Listen("unix", path)
		if err != nil {
			test.Fatal(err)
		}
		test.Cleanup(func() { listener.Close() })
		if err := grant.Validate(backend); err == nil || !strings.Contains(err.Error(), "service socket") {
			test.Fatalf("additional write grant after %s appeared: %v", name, err)
		}
		cwd := ExternalPath{Path: directory, Directory: true, Write: true}
		if err := cwd.Bind(backend); err == nil || !strings.Contains(err.Error(), "service socket") {
			test.Fatalf("external command root with %s: %v", name, err)
		}
		linked := test.TempDir()
		if err := os.Symlink(path, filepath.Join(linked, name)); err != nil {
			test.Fatal(err)
		}
		cwd.Path = linked
		if err := cwd.Bind(backend); err == nil || !strings.Contains(err.Error(), "service socket") {
			test.Fatalf("external command root with linked %s: %v", name, err)
		}
	}
}

func TestServiceSignalBash(test *testing.T) {
	test.Setenv("HOME", test.TempDir())
	test.Setenv("MOTHX_DIR", test.TempDir())
	test.Setenv("SHELL", "/bin/sh")
	project := test.TempDir()
	backend, err := sandbox.NewManager(project).GetForLevel(sandbox.LevelStandard)
	if err != nil {
		test.Skip(err)
	}
	bash := NewBashTool(NewRegistry(project, backend))
	ctx := sandbox.ContextWithRunTasks(test.Context(), "service")
	for _, params := range []map[string]any{
		{"command": "printf 'Cannot connect to Podman' >&2; exit 1"},
		{"command": "printf 'Cannot connect to Podman' >&2; exit 1", "yieldTimeMs": 5000},
	} {
		result, err := bash.Execute(ctx, params)
		if err != nil || result.Diagnostic == nil || result.Diagnostic.Service != "podman" || result.Diagnostic.ServiceSignal != "unreachable" || !strings.Contains(result.Text, "[service_hint]") {
			test.Fatalf("unexpected service result: %s %v", result.Text, err)
		}
	}
	result, err := bash.Execute(ctx, map[string]any{"command": "printf 'Cannot connect to Podman'; exit 1"})
	if err != nil || result.Diagnostic == nil || result.Diagnostic.Service != "" || strings.Contains(result.Text, "[service_hint]") {
		test.Fatalf("stdout treated as service failure: %s %v", result.Text, err)
	}
	const command = "printf 'database graph driver overlay does not match our graph driver vfs' >&2; exit 1"
	for _, params := range []map[string]any{
		{"command": command},
		{"command": command, "yieldTimeMs": 5000},
	} {
		result, err := bash.Execute(ctx, params)
		if err != nil || result.Diagnostic == nil || result.Diagnostic.ContainerSignal != "driver-mismatch" || !strings.Contains(result.Text, "[container_hint]") {
			test.Fatalf("missing container diagnostic: %s %v", result.Text, err)
		}
	}
}
