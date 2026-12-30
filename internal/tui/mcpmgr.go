package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/startvibecoding/mothx-tui"
	"github.com/startvibecoding/mothx-tui/ansi"
	"github.com/startvibecoding/mothx-tui/editor"
	"github.com/startvibecoding/mothx-tui/style"

	"github.com/oschina/mothx/internal/config"
)

// mcpMgrState is a UI projection of one mcp.json scope. Configuration remains
// owned by internal/config; this panel never alters Runtime-held MCP clients.
type mcpMgrState struct {
	Open          bool
	Scope         string
	Path          string
	Servers       []config.MCPServer
	Cursor        int
	ChoosingType  bool
	TypeCursor    int
	Editing       bool
	EditingIndex  int
	Draft         config.MCPServer
	FormCursor    int
	InputField    string
	Input         editor.Model
	ConfirmDelete bool
	Error         string
	Message       string

	// HeadersEditing is the nested request-header editor. It mirrors the
	// provider headers settings view: a list of entries plus add/done, rather
	// than one free-form NAME=value text box.
	HeadersEditing bool
	HeadersCursor  int
	HeaderIndex    int
	HeaderKey      string
}

var mcpMgrTransportOptions = []struct {
	Type        string
	Title       string
	Description string
}{
	{"stdio", "Local stdio", "Start a local command and communicate over stdin/stdout"},
	{"http", "Streamable HTTP", "Connect to a current MCP remote endpoint"},
	{"sse", "Legacy SSE", "Connect using a legacy stream URL plus message URL"},
}

func mcpMgrBoolPtr(v bool) *bool { return &v }

func (a *App) openMCPMgr(scope string) {
	if scope == "" {
		scope = "project"
	}
	if scope != "project" && scope != "global" {
		a.addCommandError("Usage: /mcpmgr [project|global]")
		return
	}
	a.input = a.input.Blur()
	a.mcpMgr = mcpMgrState{Open: true, Scope: scope, EditingIndex: -1, HeaderIndex: -1}
	a.loadMCPMgrScope(scope)
	a.scheduleRender()
}

func (a *App) closeMCPMgr() {
	a.mcpMgr = mcpMgrState{}
	a.input = a.input.Focus()
	a.scheduleRender()
}

func (a *App) mcpMgrPath(scope string) string {
	if scope == "global" {
		return config.GlobalMCPPath()
	}
	return filepath.Join(a.currentCwd(), config.ProjectMCPPath())
}

func (a *App) loadMCPMgrScope(scope string) {
	path := a.mcpMgrPath(scope)
	cfg, err := config.LoadMCPConfig(path)
	if err != nil {
		if !os.IsNotExist(err) {
			a.mcpMgr.Error = "Load MCP config: " + err.Error()
			return
		}
		cfg = &config.MCPConfig{}
	}
	config.NormalizeMCPConfig(cfg)
	a.mcpMgr.Scope = scope
	a.mcpMgr.Path = path
	a.mcpMgr.Servers = append([]config.MCPServer(nil), cfg.MCPServers...)
	if a.mcpMgr.Cursor >= len(a.mcpMgr.Servers) {
		a.mcpMgr.Cursor = max(0, len(a.mcpMgr.Servers)-1)
	}
	a.mcpMgr.Error = ""
	a.mcpMgr.Message = ""
}

// saveMCPMgr persists the edited MCP configuration and returns the command
// that reconnects the configured servers. Reconnecting in place means the
// change takes effect for this session without restarting the client.
func (a *App) saveMCPMgr() (mothxui.Cmd, error) {
	cfg := &config.MCPConfig{MCPServers: append([]config.MCPServer(nil), a.mcpMgr.Servers...)}
	config.NormalizeMCPConfig(cfg)
	if err := config.SaveMCPConfig(a.mcpMgr.Path, cfg); err != nil {
		return nil, err
	}
	a.mcpMgr.Servers = cfg.MCPServers
	a.mcpMgr.Message = "Saved. Reconnecting MCP servers..."
	return a.mcpReloadCmd(), nil
}

func (a *App) beginMCPMgrCreate() {
	a.mcpMgr.ChoosingType = true
	a.mcpMgr.TypeCursor = 0
	a.mcpMgr.Error = ""
	a.mcpMgr.ConfirmDelete = false
}

func (a *App) chooseMCPMgrType() {
	if a.mcpMgr.TypeCursor < 0 || a.mcpMgr.TypeCursor >= len(mcpMgrTransportOptions) {
		return
	}
	typeName := mcpMgrTransportOptions[a.mcpMgr.TypeCursor].Type
	a.mcpMgr.ChoosingType = false
	if a.mcpMgr.Editing && a.mcpMgr.EditingIndex >= 0 {
		a.mcpMgr.Draft.Type = typeName
		a.mcpMgr.FormCursor = 0
		return
	}
	a.mcpMgr.Editing = true
	a.mcpMgr.EditingIndex = -1
	a.mcpMgr.HeadersEditing = false
	a.mcpMgr.HeaderIndex = -1
	a.mcpMgr.Draft = config.MCPServer{Type: typeName, Enabled: mcpMgrBoolPtr(true)}
	a.mcpMgr.FormCursor = 0
	a.mcpMgr.Error = ""
}

func (a *App) beginMCPMgrEdit(index int) {
	if index < 0 || index >= len(a.mcpMgr.Servers) {
		return
	}
	a.mcpMgr.Editing = true
	a.mcpMgr.EditingIndex = index
	a.mcpMgr.HeadersEditing = false
	a.mcpMgr.HeaderIndex = -1
	draft := a.mcpMgr.Servers[index]
	draft.Args = append([]string(nil), draft.Args...)
	draft.Headers = append([]struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	}(nil), draft.Headers...)
	draft.Env = append([]struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	}(nil), draft.Env...)
	a.mcpMgr.Draft = draft
	a.mcpMgr.FormCursor = 0
	a.mcpMgr.InputField = ""
	a.mcpMgr.Error = ""
}

func (a *App) closeMCPMgrForm() {
	a.mcpMgr.ChoosingType = false
	a.mcpMgr.Editing = false
	a.mcpMgr.EditingIndex = -1
	a.mcpMgr.Draft = config.MCPServer{}
	a.mcpMgr.FormCursor = 0
	a.mcpMgr.InputField = ""
	a.mcpMgr.Input = editor.Model{}
	a.mcpMgr.Error = ""
	a.mcpMgr.HeadersEditing = false
	a.mcpMgr.HeadersCursor = 0
	a.mcpMgr.HeaderIndex = -1
	a.mcpMgr.HeaderKey = ""
}

type mcpMgrField struct {
	Key         string
	Title       string
	Description string
}

func (a *App) mcpMgrFormFields() []mcpMgrField {
	draft := a.mcpMgr.Draft
	fields := []mcpMgrField{
		{Key: "name", Title: "Name", Description: valueOrDefault(draft.Name, "required")},
		{Key: "type", Title: "Transport", Description: draft.Type},
	}
	switch draft.Type {
	case "stdio":
		fields = append(fields, mcpMgrField{Key: "command", Title: "Command", Description: valueOrDefault(draft.Command, "required")})
	default:
		fields = append(fields, mcpMgrField{Key: "url", Title: "URL", Description: valueOrDefault(draft.URL, "required")})
		if draft.Type == "sse" {
			fields = append(fields, mcpMgrField{Key: "messageUrl", Title: "Message URL", Description: valueOrDefault(draft.MessageURL, "required for legacy SSE")})
		}
	}
	fields = append(fields,
		mcpMgrField{Key: "args", Title: "Arguments", Description: strings.Join(draft.Args, " ")},
		mcpMgrField{Key: "env", Title: "Environment", Description: mcpMgrPairsSummary(draft.Env)},
		mcpMgrField{Key: "headers", Title: "Headers", Description: mcpMgrPairsSummary(draft.Headers)},
		mcpMgrField{Key: "enabled", Title: "Enabled", Description: fmt.Sprintf("%t", config.MCPServerEnabled(draft))},
		mcpMgrField{Key: "save", Title: "Save server", Description: "Write this MCP server to mcp.json"},
		mcpMgrField{Key: "cancel", Title: "Cancel", Description: "Discard changes"},
	)
	return fields
}

func mcpMgrPairsSummary(pairs []struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}) string {
	if len(pairs) == 0 {
		return "none"
	}
	return fmt.Sprintf("%d configured", len(pairs))
}

// --- Header list editor (mirrors the provider request-headers view) ---

func (a *App) mcpMgrHeaderOptions() []mcpMgrField {
	headers := a.mcpMgr.Draft.Headers
	opts := make([]mcpMgrField, 0, len(headers)+2)
	for i, header := range headers {
		opts = append(opts, mcpMgrField{
			Key:         fmt.Sprintf("edit:%d", i),
			Title:       header.Name,
			Description: valueOrDefault(header.Value, "(empty)"),
		})
	}
	opts = append(opts,
		mcpMgrField{Key: "add", Title: "+ Add Header", Description: "Add a request header"},
		mcpMgrField{Key: "done", Title: "Done", Description: "Return to server settings"},
	)
	return opts
}

func (a *App) beginMCPMgrHeaderEdit(name string) {
	a.mcpMgr.HeaderKey = name
	a.mcpMgr.HeaderIndex = a.mcpMgrHeaderIndex(name)
	a.beginMCPMgrFieldInput("headerValue")
}

func (a *App) mcpMgrHeaderIndex(name string) int {
	for i, header := range a.mcpMgr.Draft.Headers {
		if header.Name == name {
			return i
		}
	}
	return -1
}

func (a *App) deleteSelectedMCPMgrHeader() bool {
	opts := a.mcpMgrHeaderOptions()
	if a.mcpMgr.HeadersCursor < 0 || a.mcpMgr.HeadersCursor >= len(opts) {
		return false
	}
	if !strings.HasPrefix(opts[a.mcpMgr.HeadersCursor].Key, "edit:") {
		return false
	}
	headers := a.mcpMgr.Draft.Headers
	a.mcpMgr.Draft.Headers = append(headers[:a.mcpMgr.HeadersCursor], headers[a.mcpMgr.HeadersCursor+1:]...)
	a.mcpMgr.HeadersCursor = max(0, len(a.mcpMgr.Draft.Headers)-1)
	return true
}

func (a *App) selectMCPMgrHeaderOption(key string) {
	switch key {
	case "done":
		a.mcpMgr.HeadersEditing = false
		a.mcpMgr.HeadersCursor = 0
	case "add":
		a.mcpMgr.HeaderKey = ""
		a.mcpMgr.HeaderIndex = -1
		a.beginMCPMgrFieldInput("headerKey")
	default:
		if name := strings.TrimPrefix(key, "edit:"); name != key {
			index := a.mcpMgr.HeadersCursor
			if index >= 0 && index < len(a.mcpMgr.Draft.Headers) {
				a.beginMCPMgrHeaderEdit(a.mcpMgr.Draft.Headers[index].Name)
			}
		}
	}
}

func (a *App) beginMCPMgrFieldInput(field string) {
	a.mcpMgr.InputField = field
	a.mcpMgr.Error = ""
	a.mcpMgr.Input = editor.New(max(28, a.width-8)).SetMaxLines(1).SetPlaceholder(a.mcpMgrFieldPlaceholder(field)).SetValue(a.mcpMgrFieldValue(field)).Focus()
}

func (a *App) mcpMgrFieldPlaceholder(field string) string {
	switch field {
	case "args":
		return "space-separated command arguments"
	case "env":
		return "NAME=value, one entry per line"
	case "headerKey":
		return "header name"
	case "headerValue":
		return "header value"
	default:
		return field
	}
}

func (a *App) mcpMgrFieldValue(field string) string {
	draft := a.mcpMgr.Draft
	switch field {
	case "name":
		return draft.Name
	case "command":
		return draft.Command
	case "url":
		return draft.URL
	case "messageUrl":
		return draft.MessageURL
	case "args":
		return strings.Join(draft.Args, " ")
	case "env":
		return mcpMgrPairsValue(draft.Env)
	case "headerValue":
		if a.mcpMgr.HeaderIndex >= 0 && a.mcpMgr.HeaderIndex < len(draft.Headers) {
			return draft.Headers[a.mcpMgr.HeaderIndex].Value
		}
		if index := a.mcpMgrHeaderIndex(a.mcpMgr.HeaderKey); index >= 0 {
			return draft.Headers[index].Value
		}
	}
	return ""
}

func mcpMgrPairsValue(pairs []struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}) string {
	lines := make([]string, 0, len(pairs))
	for _, pair := range pairs {
		lines = append(lines, pair.Name+"="+pair.Value)
	}
	return strings.Join(lines, "\n")
}

func (a *App) submitMCPMgrFieldInput() {
	field := a.mcpMgr.InputField
	value := strings.TrimSpace(a.mcpMgr.Input.Value())
	draft := &a.mcpMgr.Draft
	switch field {
	case "name":
		draft.Name = value
	case "command":
		draft.Command = value
	case "url":
		draft.URL = value
	case "messageUrl":
		draft.MessageURL = value
	case "args":
		if value == "" {
			draft.Args = nil
		} else {
			draft.Args = strings.Fields(value)
		}
	case "env":
		pairs, err := parseMCPMgrPairs(value)
		if err != nil {
			a.mcpMgr.Error = "Environment: " + err.Error()
			return
		}
		draft.Env = pairs
	case "headerKey":
		if value == "" {
			a.mcpMgr.Error = "Header name is required"
			return
		}
		a.beginMCPMgrHeaderEdit(value)
		return
	case "headerValue":
		index := a.mcpMgr.HeaderIndex
		if index < 0 || index >= len(draft.Headers) {
			if existing := a.mcpMgrHeaderIndex(a.mcpMgr.HeaderKey); existing >= 0 {
				index = existing
			}
		}
		if index >= 0 && index < len(draft.Headers) {
			draft.Headers[index].Value = value
		} else if a.mcpMgr.HeaderKey != "" {
			draft.Headers = append(draft.Headers, struct {
				Name  string `json:"name"`
				Value string `json:"value"`
			}{Name: a.mcpMgr.HeaderKey, Value: value})
		}
		a.mcpMgr.HeaderIndex = -1
		a.mcpMgr.HeaderKey = ""
	}
	a.mcpMgr.InputField = ""
	a.mcpMgr.Input = editor.Model{}
}

func parseMCPMgrPairs(value string) ([]struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}, error) {
	var pairs []struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	}
	for _, line := range strings.Split(value, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		name, val, ok := strings.Cut(line, "=")
		name = strings.TrimSpace(name)
		if !ok || name == "" {
			return nil, fmt.Errorf("each entry must use NAME=value")
		}
		pairs = append(pairs, struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		}{Name: name, Value: val})
	}
	return pairs, nil
}

func (a *App) saveMCPMgrDraft() mothxui.Cmd {
	draft := a.mcpMgr.Draft
	if err := validateMCPMgrServer(draft, a.mcpMgr.Servers, a.mcpMgr.EditingIndex); err != nil {
		a.mcpMgr.Error = err.Error()
		return nil
	}
	draft.Name = strings.TrimSpace(draft.Name)
	draft.Type = strings.TrimSpace(draft.Type)
	draft.Command = strings.TrimSpace(draft.Command)
	draft.URL = strings.TrimSpace(draft.URL)
	draft.MessageURL = strings.TrimSpace(draft.MessageURL)
	if a.mcpMgr.EditingIndex < 0 {
		a.mcpMgr.Servers = append(a.mcpMgr.Servers, draft)
		a.mcpMgr.Cursor = len(a.mcpMgr.Servers) - 1
	} else {
		a.mcpMgr.Servers[a.mcpMgr.EditingIndex] = draft
	}
	cmd, err := a.saveMCPMgr()
	if err != nil {
		a.mcpMgr.Error = "Save MCP config: " + err.Error()
		return nil
	}
	a.closeMCPMgrForm()
	a.scheduleRender()
	return cmd
}

func validateMCPMgrServer(server config.MCPServer, existing []config.MCPServer, editingIndex int) error {
	server.Name = strings.TrimSpace(server.Name)
	server.Type = strings.TrimSpace(server.Type)
	if server.Name == "" {
		return fmt.Errorf("MCP server name is required")
	}
	for i, current := range existing {
		if i != editingIndex && current.Name == server.Name {
			return fmt.Errorf("MCP server name %q already exists", server.Name)
		}
	}
	switch server.Type {
	case "stdio":
		if strings.TrimSpace(server.Command) == "" {
			return fmt.Errorf("stdio MCP server requires command")
		}
	case "http":
		if strings.TrimSpace(server.URL) == "" {
			return fmt.Errorf("http MCP server requires url")
		}
	case "sse":
		if strings.TrimSpace(server.URL) == "" || strings.TrimSpace(server.MessageURL) == "" {
			return fmt.Errorf("legacy sse MCP server requires url and messageUrl")
		}
	default:
		return fmt.Errorf("MCP transport must be stdio, http, or sse")
	}
	return nil
}

func (a *App) handleMCPMgrKey(msg mothxui.KeyMsg) (bool, mothxui.Cmd) {
	if !a.mcpMgr.Open {
		return false, nil
	}
	if a.mcpMgr.InputField != "" {
		switch msg.Type {
		case mothxui.KeyEsc:
			a.mcpMgr.InputField = ""
			a.mcpMgr.Input = editor.Model{}
		case mothxui.KeyEnter:
			a.submitMCPMgrFieldInput()
		default:
			var cmd mothxui.Cmd
			a.mcpMgr.Input, cmd = a.mcpMgr.Input.Update(msg)
			a.scheduleRender()
			return true, cmd
		}
		a.scheduleRender()
		return true, nil
	}
	if a.mcpMgr.ChoosingType {
		switch {
		case msg.Type == mothxui.KeyEsc:
			a.mcpMgr.ChoosingType = false
		case msg.Type == mothxui.KeyUp || (msg.Type == mothxui.KeyRunes && string(msg.Runes) == "k"):
			a.mcpMgr.TypeCursor = max(0, a.mcpMgr.TypeCursor-1)
		case msg.Type == mothxui.KeyDown || (msg.Type == mothxui.KeyRunes && string(msg.Runes) == "j"):
			a.mcpMgr.TypeCursor = min(len(mcpMgrTransportOptions)-1, a.mcpMgr.TypeCursor+1)
		case msg.Type == mothxui.KeyEnter:
			a.chooseMCPMgrType()
		}
		a.scheduleRender()
		return true, nil
	}
	if a.mcpMgr.HeadersEditing {
		opts := a.mcpMgrHeaderOptions()
		switch {
		case msg.Type == mothxui.KeyEsc:
			a.mcpMgr.HeadersEditing = false
			a.mcpMgr.HeadersCursor = 0
		case msg.Type == mothxui.KeyUp || (msg.Type == mothxui.KeyRunes && string(msg.Runes) == "k"):
			a.mcpMgr.HeadersCursor = max(0, a.mcpMgr.HeadersCursor-1)
		case msg.Type == mothxui.KeyDown || (msg.Type == mothxui.KeyRunes && string(msg.Runes) == "j"):
			a.mcpMgr.HeadersCursor = min(len(opts)-1, a.mcpMgr.HeadersCursor+1)
		case msg.Type == mothxui.KeyBackspace:
			if a.deleteSelectedMCPMgrHeader() {
				a.mcpMgr.Error = ""
			}
		case msg.Type == mothxui.KeyEnter || (msg.Type == mothxui.KeyRunes && string(msg.Runes) == "e"):
			if a.mcpMgr.HeadersCursor >= 0 && a.mcpMgr.HeadersCursor < len(opts) {
				a.selectMCPMgrHeaderOption(opts[a.mcpMgr.HeadersCursor].Key)
			}
		}
		a.scheduleRender()
		return true, nil
	}
	if a.mcpMgr.Editing {
		fields := a.mcpMgrFormFields()
		switch {
		case msg.Type == mothxui.KeyEsc:
			a.closeMCPMgrForm()
		case msg.Type == mothxui.KeyUp || (msg.Type == mothxui.KeyRunes && string(msg.Runes) == "k"):
			a.mcpMgr.FormCursor = max(0, a.mcpMgr.FormCursor-1)
		case msg.Type == mothxui.KeyDown || (msg.Type == mothxui.KeyRunes && string(msg.Runes) == "j"):
			a.mcpMgr.FormCursor = min(len(fields)-1, a.mcpMgr.FormCursor+1)
		case msg.Type == mothxui.KeyEnter || (msg.Type == mothxui.KeyRunes && string(msg.Runes) == "e"):
			if a.mcpMgr.FormCursor < 0 || a.mcpMgr.FormCursor >= len(fields) {
				break
			}
			switch fields[a.mcpMgr.FormCursor].Key {
			case "type":
				a.mcpMgr.ChoosingType = true
				for i, option := range mcpMgrTransportOptions {
					if option.Type == a.mcpMgr.Draft.Type {
						a.mcpMgr.TypeCursor = i
					}
				}
			case "headers":
				a.mcpMgr.HeadersEditing = true
				a.mcpMgr.HeadersCursor = 0
				a.mcpMgr.Error = ""
			case "enabled":
				a.mcpMgr.Draft.Enabled = mcpMgrBoolPtr(!config.MCPServerEnabled(a.mcpMgr.Draft))
			case "save":
				return true, a.saveMCPMgrDraft()
			case "cancel":
				a.closeMCPMgrForm()
			default:
				a.beginMCPMgrFieldInput(fields[a.mcpMgr.FormCursor].Key)
			}
		}
		a.scheduleRender()
		return true, nil
	}
	if a.mcpMgr.ConfirmDelete {
		var reloadCmd mothxui.Cmd
		switch {
		case msg.Type == mothxui.KeyEsc || (msg.Type == mothxui.KeyRunes && strings.EqualFold(string(msg.Runes), "n")):
			a.mcpMgr.ConfirmDelete = false
		case msg.Type == mothxui.KeyRunes && strings.EqualFold(string(msg.Runes), "y"):
			if a.mcpMgr.Cursor < len(a.mcpMgr.Servers) {
				a.mcpMgr.Servers = append(a.mcpMgr.Servers[:a.mcpMgr.Cursor], a.mcpMgr.Servers[a.mcpMgr.Cursor+1:]...)
				if a.mcpMgr.Cursor >= len(a.mcpMgr.Servers) {
					a.mcpMgr.Cursor = max(0, len(a.mcpMgr.Servers)-1)
				}
				cmd, err := a.saveMCPMgr()
				if err != nil {
					a.mcpMgr.Error = "Save MCP config: " + err.Error()
				}
				reloadCmd = cmd
			}
			a.mcpMgr.ConfirmDelete = false
		}
		a.scheduleRender()
		return true, reloadCmd
	}
	switch {
	case msg.Type == mothxui.KeyCtrlC:
		return true, a.quit()
	case msg.Type == mothxui.KeyEsc || (msg.Type == mothxui.KeyRunes && string(msg.Runes) == "q"):
		a.closeMCPMgr()
	case msg.Type == mothxui.KeyUp || (msg.Type == mothxui.KeyRunes && string(msg.Runes) == "k"):
		a.mcpMgr.Cursor = max(0, a.mcpMgr.Cursor-1)
	case msg.Type == mothxui.KeyDown || (msg.Type == mothxui.KeyRunes && string(msg.Runes) == "j"):
		a.mcpMgr.Cursor = min(len(a.mcpMgr.Servers)-1, a.mcpMgr.Cursor+1)
	case msg.Type == mothxui.KeySpace:
		if a.mcpMgr.Cursor < len(a.mcpMgr.Servers) {
			server := &a.mcpMgr.Servers[a.mcpMgr.Cursor]
			server.Enabled = mcpMgrBoolPtr(!config.MCPServerEnabled(*server))
			cmd, err := a.saveMCPMgr()
			if err != nil {
				a.mcpMgr.Error = "Save MCP config: " + err.Error()
			}
			a.scheduleRender()
			return true, cmd
		}
	case msg.Type == mothxui.KeyEnter || (msg.Type == mothxui.KeyRunes && string(msg.Runes) == "e"):
		a.beginMCPMgrEdit(a.mcpMgr.Cursor)
	case msg.Type == mothxui.KeyRunes && string(msg.Runes) == "a":
		a.beginMCPMgrCreate()
	case msg.Type == mothxui.KeyRunes && string(msg.Runes) == "d":
		if a.mcpMgr.Cursor < len(a.mcpMgr.Servers) {
			a.mcpMgr.ConfirmDelete = true
		}
	case msg.Type == mothxui.KeyRunes && string(msg.Runes) == "r":
		a.loadMCPMgrScope(a.mcpMgr.Scope)
	case msg.Type == mothxui.KeyRunes && string(msg.Runes) == "g":
		a.loadMCPMgrScope("global")
	case msg.Type == mothxui.KeyRunes && string(msg.Runes) == "p":
		a.loadMCPMgrScope("project")
	}
	a.scheduleRender()
	return true, nil
}

func (a *App) mcpMgrInputPrompt() string {
	switch a.mcpMgr.InputField {
	case "headerKey":
		return "Header name:"
	case "headerValue":
		return "Header value for " + a.mcpMgr.HeaderKey + ":"
	default:
		return "Set " + a.mcpMgr.InputField + ":"
	}
}

func (a *App) renderMCPMgr() string {
	width := max(42, a.width-4)
	height := max(8, a.height-style.Height(a.renderFooter())-5)
	lines := []string{"MCP Manager", strings.Repeat("-", width)}
	switch {
	case a.mcpMgr.InputField != "":
		lines = append(lines, a.mcpMgrInputPrompt(), a.mcpMgr.Input.View(), "", "Enter: confirm  Esc: back")
	case a.mcpMgr.HeadersEditing:
		lines = append(lines, "Configure headers:")
		for i, field := range a.mcpMgrHeaderOptions() {
			cursor := " "
			if i == a.mcpMgr.HeadersCursor {
				cursor = ">"
			}
			lines = append(lines, ansi.Truncate(fmt.Sprintf("%s %-24s %s", cursor, field.Title, field.Description), width, "..."))
		}
		lines = append(lines, "", "Up/Down: choose  Enter: edit/add  Backspace: delete  Esc: back")
	case a.mcpMgr.ChoosingType:
		lines = append(lines, "Choose a transport:")
		for i, option := range mcpMgrTransportOptions {
			cursor := " "
			if i == a.mcpMgr.TypeCursor {
				cursor = ">"
			}
			lines = append(lines, fmt.Sprintf("%s %s - %s", cursor, option.Title, option.Description))
		}
		lines = append(lines, "", "Up/Down: choose  Enter: next  Esc: cancel")
	case a.mcpMgr.Editing:
		lines = append(lines, "Configure MCP server:")
		for i, field := range a.mcpMgrFormFields() {
			cursor := " "
			if i == a.mcpMgr.FormCursor {
				cursor = ">"
			}
			lines = append(lines, ansi.Truncate(fmt.Sprintf("%s %-14s %s", cursor, field.Title, field.Description), width, "..."))
		}
		lines = append(lines, "", "Up/Down: choose  Enter: set/toggle  Esc: cancel")
	case a.mcpMgr.ConfirmDelete:
		name := a.mcpMgr.Servers[a.mcpMgr.Cursor].Name
		lines = append(lines, fmt.Sprintf("Delete %q? y/n", name))
	default:
		lines = append(lines, "g/p: global/project  a:add  enter/e:edit  space:enable  d:delete  r:reload  esc:close", fmt.Sprintf("Scope: %s  Path: %s", a.mcpMgr.Scope, a.mcpMgr.Path))
		if len(a.mcpMgr.Servers) == 0 {
			lines = append(lines, "(no MCP servers; press a to add one)")
		}
		for i, server := range a.mcpMgr.Servers {
			cursor := " "
			if i == a.mcpMgr.Cursor {
				cursor = ">"
			}
			state := "off"
			if config.MCPServerEnabled(server) {
				state = "on"
			}
			target := server.Command
			if target == "" {
				target = server.URL
			}
			lines = append(lines, ansi.Truncate(fmt.Sprintf("%s [%s] %-18s %-5s %s", cursor, state, server.Name, server.Type, target), width, "..."))
		}
	}
	if a.mcpMgr.Message != "" {
		lines = append(lines, "", a.mcpMgr.Message)
	}
	if a.mcpMgr.Error != "" {
		lines = append(lines, "", errorStyle.Render(a.mcpMgr.Error))
	}
	if len(lines) > height {
		lines = append(lines[:height-1], "...")
	}
	return toolModalStyle.Width(width).Height(height + 2).Render(strings.Join(lines, "\n"))
}
