package tui

import (
	"path/filepath"
	"testing"

	"github.com/startvibecoding/mothx-tui"

	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/config"
)

func TestMCPMgrCRUDAndEnablement(t *testing.T) {
	workDir := t.TempDir()
	app := &App{cwd: workDir, width: 100}
	app.openMCPMgr("project")
	if !app.mcpMgr.Open || app.mcpMgr.Scope != "project" {
		t.Fatalf("manager state = %#v", app.mcpMgr)
	}

	app.beginMCPMgrCreate()
	if !app.mcpMgr.ChoosingType {
		t.Fatal("create must begin with transport selection")
	}
	app.chooseMCPMgrType()
	app.beginMCPMgrFieldInput("name")
	app.mcpMgr.Input = app.mcpMgr.Input.SetValue("fixture")
	app.submitMCPMgrFieldInput()
	app.beginMCPMgrFieldInput("command")
	app.mcpMgr.Input = app.mcpMgr.Input.SetValue("fixture-mcp")
	app.submitMCPMgrFieldInput()
	app.saveMCPMgrDraft()
	if app.mcpMgr.Error != "" || len(app.mcpMgr.Servers) != 1 {
		t.Fatalf("add error=%q servers=%#v", app.mcpMgr.Error, app.mcpMgr.Servers)
	}

	_, _ = app.handleMCPMgrKey(mothxui.KeyMsg{Type: mothxui.KeySpace})
	cfg, err := config.LoadMCPConfig(filepath.Join(workDir, config.ProjectMCPPath()))
	if err != nil {
		t.Fatalf("load saved config: %v", err)
	}
	if len(cfg.MCPServers) != 1 || config.MCPServerEnabled(cfg.MCPServers[0]) {
		t.Fatalf("toggle did not persist disabled server: %#v", cfg.MCPServers)
	}

	app.beginMCPMgrEdit(0)
	app.mcpMgr.Draft.Name = "renamed"
	app.mcpMgr.Draft.Type = "http"
	app.mcpMgr.Draft.Command = ""
	app.mcpMgr.Draft.URL = "https://mcp.example.test"
	app.mcpMgr.Draft.Enabled = mcpMgrBoolPtr(true)
	app.saveMCPMgrDraft()
	if app.mcpMgr.Error != "" || app.mcpMgr.Servers[0].Name != "renamed" {
		t.Fatalf("edit error=%q servers=%#v", app.mcpMgr.Error, app.mcpMgr.Servers)
	}

	_, _ = app.handleMCPMgrKey(mothxui.KeyMsg{Type: mothxui.KeyRunes, Runes: []rune("d")})
	_, _ = app.handleMCPMgrKey(mothxui.KeyMsg{Type: mothxui.KeyRunes, Runes: []rune("y")})
	if len(app.mcpMgr.Servers) != 0 {
		t.Fatalf("delete left servers=%#v", app.mcpMgr.Servers)
	}
}

// TestMCPMgrHeadersEditorMirrorsProviderHeaders guards that MCP request
// headers are edited as a list of entries with add/edit/delete, matching the
// provider request-headers settings view instead of a free-form NAME=value box.
func TestMCPMgrHeadersEditorMirrorsProviderHeaders(t *testing.T) {
	workDir := t.TempDir()
	app := &App{cwd: workDir, width: 100}
	app.openMCPMgr("project")

	app.beginMCPMgrCreate()
	app.chooseMCPMgrType()
	app.beginMCPMgrFieldInput("name")
	app.mcpMgr.Input = app.mcpMgr.Input.SetValue("fixture")
	app.submitMCPMgrFieldInput()
	app.beginMCPMgrFieldInput("command")
	app.mcpMgr.Input = app.mcpMgr.Input.SetValue("fixture-mcp")
	app.submitMCPMgrFieldInput()

	// The Headers form field opens the nested header list editor.
	app.mcpMgr.FormCursor = 5
	_, _ = app.handleMCPMgrKey(mothxui.KeyMsg{Type: mothxui.KeyEnter})
	if !app.mcpMgr.HeadersEditing {
		t.Fatal("the headers field must open the header list editor")
	}
	opts := app.mcpMgrHeaderOptions()
	if len(opts) != 2 || opts[0].Key != "add" || opts[1].Key != "done" {
		t.Fatalf("empty header options = %#v", opts)
	}

	// Add a header: name first, then value.
	app.mcpMgr.HeadersCursor = 0
	_, _ = app.handleMCPMgrKey(mothxui.KeyMsg{Type: mothxui.KeyEnter})
	if app.mcpMgr.InputField != "headerKey" {
		t.Fatalf("add header input field = %q", app.mcpMgr.InputField)
	}
	app.mcpMgr.Input = app.mcpMgr.Input.SetValue("Authorization")
	app.submitMCPMgrFieldInput()
	if app.mcpMgr.InputField != "headerValue" {
		t.Fatalf("header value input field = %q", app.mcpMgr.InputField)
	}
	app.mcpMgr.Input = app.mcpMgr.Input.SetValue("Bearer token")
	app.submitMCPMgrFieldInput()
	if len(app.mcpMgr.Draft.Headers) != 1 || app.mcpMgr.Draft.Headers[0].Name != "Authorization" || app.mcpMgr.Draft.Headers[0].Value != "Bearer token" {
		t.Fatalf("added headers = %#v", app.mcpMgr.Draft.Headers)
	}

	// Editing an existing entry pre-fills its value.
	app.mcpMgr.HeadersCursor = 0
	_, _ = app.handleMCPMgrKey(mothxui.KeyMsg{Type: mothxui.KeyEnter})
	if app.mcpMgr.InputField != "headerValue" || app.mcpMgr.Input.Value() != "Bearer token" {
		t.Fatalf("edit prefill field=%q value=%q", app.mcpMgr.InputField, app.mcpMgr.Input.Value())
	}
	app.mcpMgr.Input = app.mcpMgr.Input.SetValue("Bearer updated")
	app.submitMCPMgrFieldInput()
	if app.mcpMgr.Draft.Headers[0].Value != "Bearer updated" {
		t.Fatalf("edited headers = %#v", app.mcpMgr.Draft.Headers)
	}

	// Backspace on a selected entry deletes it, like the provider header view.
	_, _ = app.handleMCPMgrKey(mothxui.KeyMsg{Type: mothxui.KeyBackspace})
	if len(app.mcpMgr.Draft.Headers) != 0 {
		t.Fatalf("delete left headers = %#v", app.mcpMgr.Draft.Headers)
	}

	// Done returns to the server form and the headers survive the save.
	app.mcpMgr.HeadersCursor = 1
	_, _ = app.handleMCPMgrKey(mothxui.KeyMsg{Type: mothxui.KeyEnter})
	if app.mcpMgr.HeadersEditing {
		t.Fatal("done must close the header list editor")
	}
	app.mcpMgr.Draft.Headers = append(app.mcpMgr.Draft.Headers, struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	}{Name: "X-Api-Key", Value: "secret"})
	app.saveMCPMgrDraft()
	cfg, err := config.LoadMCPConfig(filepath.Join(workDir, config.ProjectMCPPath()))
	if err != nil {
		t.Fatalf("load saved config: %v", err)
	}
	if len(cfg.MCPServers) != 1 || len(cfg.MCPServers[0].Headers) != 1 || cfg.MCPServers[0].Headers[0].Name != "X-Api-Key" {
		t.Fatalf("saved headers = %#v", cfg.MCPServers)
	}
}

// TestMCPMgrSaveSchedulesHotReload guards that saving the MCP configuration
// reconnects the servers in place instead of requiring a client restart. The
// reconnect command must be scheduled so the caller can run it off the
// update loop.
func TestMCPMgrSaveSchedulesHotReload(t *testing.T) {
	workDir := t.TempDir()
	app := &App{cwd: workDir, width: 100, runtime: &agentruntime.SessionRuntime{}}
	app.openMCPMgr("project")

	app.beginMCPMgrCreate()
	app.chooseMCPMgrType()
	app.beginMCPMgrFieldInput("name")
	app.mcpMgr.Input = app.mcpMgr.Input.SetValue("fixture")
	app.submitMCPMgrFieldInput()
	app.beginMCPMgrFieldInput("command")
	app.mcpMgr.Input = app.mcpMgr.Input.SetValue("fixture-mcp")
	app.submitMCPMgrFieldInput()

	cmd := app.saveMCPMgrDraft()
	if cmd == nil {
		t.Fatal("saving the MCP configuration must schedule a hot reload")
	}
}

// TestMCPMgrSaveWithoutRuntimeHasNoReloadCommand guards that a manager without
// a shared Runtime cannot schedule a reload: there is no Runtime-owned
// connection to replace.
func TestMCPMgrSaveWithoutRuntimeHasNoReloadCommand(t *testing.T) {
	workDir := t.TempDir()
	app := &App{cwd: workDir, width: 100}
	app.openMCPMgr("project")

	app.beginMCPMgrCreate()
	app.chooseMCPMgrType()
	app.beginMCPMgrFieldInput("name")
	app.mcpMgr.Input = app.mcpMgr.Input.SetValue("fixture")
	app.submitMCPMgrFieldInput()
	app.beginMCPMgrFieldInput("command")
	app.mcpMgr.Input = app.mcpMgr.Input.SetValue("fixture-mcp")
	app.submitMCPMgrFieldInput()

	if cmd := app.saveMCPMgrDraft(); cmd != nil {
		t.Fatal("a manager without a Runtime must not schedule a reload")
	}
}
