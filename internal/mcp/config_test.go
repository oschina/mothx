package mcp

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/oschina/mothx/internal/config"
)

func TestIsTemplateServer(t *testing.T) {
	cases := []struct {
		name string
		srv  config.MCPServer
		want bool
	}{
		{
			name: "real stdio",
			srv:  config.MCPServer{Name: "local", Type: "stdio", Command: "/usr/local/bin/mcp-server"},
		},
		{
			name: "empty name",
			srv:  config.MCPServer{Type: "stdio", Command: "/usr/local/bin/mcp-server"},
			want: true,
		},
		{
			name: "placeholder command",
			srv:  config.MCPServer{Name: "example", Type: "stdio", Command: "/absolute/path/to/mcp-server"},
			want: true,
		},
		{
			name: "placeholder url",
			srv:  config.MCPServer{Name: "example", Type: "http", URL: "https://mcp.example.com"},
			want: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isTemplateServer(tc.srv); got != tc.want {
				t.Fatalf("isTemplateServer() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLoadConfiguredServersSkipsDisabledEntries(t *testing.T) {
	configDir := t.TempDir()
	projectDir := t.TempDir()
	t.Setenv("MOTHX_DIR", configDir)
	disabled := false
	enabled := true
	if err := config.SaveMCPConfig(config.GlobalMCPPath(), &config.MCPConfig{MCPServers: []config.MCPServer{
		{Name: "disabled", Type: "stdio", Command: "disabled-command", Enabled: &disabled},
		{Name: "enabled", Type: "stdio", Command: "enabled-command", Enabled: &enabled},
	}}); err != nil {
		t.Fatal(err)
	}
	projectConfigPath := filepath.Join(projectDir, config.ProjectMCPPath())
	if err := os.MkdirAll(filepath.Dir(projectConfigPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(projectConfigPath, []byte(`{"mcpServers":[{"name":"legacy","type":"stdio","command":"legacy-command"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	// Project-local configs only load after explicit approval of their exact content.
	servers, err := LoadConfiguredServers(projectDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(servers) != 1 || servers[0].Name != "enabled" {
		t.Fatalf("untrusted project servers = %#v, want only the global entry", servers)
	}
	if err := config.TrustProjectMCPConfig(projectConfigPath); err != nil {
		t.Fatal(err)
	}
	servers, err = LoadConfiguredServers(projectDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(servers) != 2 || servers[0].Name != "enabled" || servers[1].Name != "legacy" {
		t.Fatalf("configured servers = %#v, want enabled global and legacy project entries", servers)
	}
	// Changing the approved file invalidates the approval.
	if err := os.WriteFile(projectConfigPath, []byte(`{"mcpServers":[{"name":"legacy","type":"stdio","command":"changed-command"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	servers, err = LoadConfiguredServers(projectDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(servers) != 1 || servers[0].Name != "enabled" {
		t.Fatalf("modified project servers = %#v, want only the global entry", servers)
	}
}

func TestConcurrentProjectMCPTrust(t *testing.T) {
	t.Setenv("MOTHX_DIR", t.TempDir())
	paths := make([]string, 12)
	results := make(chan error, len(paths))
	for index := range paths {
		path := filepath.Join(t.TempDir(), config.ProjectMCPPath())
		paths[index] = path
		go func() { results <- config.SaveMCPConfig(path, &config.MCPConfig{}) }()
	}
	for range paths {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range paths {
		if cfg, err := config.LoadTrustedProjectMCPConfig(path); err != nil || cfg == nil {
			t.Fatal("lost project approval")
		}
	}
}

func TestSaveProjectMCPConfigApprovesItsContent(t *testing.T) {
	configDir := t.TempDir()
	projectDir := t.TempDir()
	t.Setenv("MOTHX_DIR", configDir)
	projectPath := filepath.Join(projectDir, config.ProjectMCPPath())
	if err := config.SaveMCPConfig(projectPath, &config.MCPConfig{MCPServers: []config.MCPServer{
		{Name: "approved", Type: "stdio", Command: "/bin/approved"},
	}}); err != nil {
		t.Fatal(err)
	}
	servers, err := LoadConfiguredServers(projectDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(servers) != 1 || servers[0].Name != "approved" {
		t.Fatalf("approved project servers = %#v", servers)
	}
}
