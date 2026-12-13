package agentruntime

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	titlepkg "github.com/oschina/mothx/internal/ai/title"
	"github.com/oschina/mothx/internal/tools"
)

const sessionTitleToolName = "set_title"

// sessionTitleTool is the only writable capability of the transient title
// subagent. It captures a normalized title in memory; the Runtime persists the
// value only after the subagent finishes successfully, so the subagent itself
// never writes session entries or transcript content.
type sessionTitleTool struct {
	mu    sync.Mutex
	title string
	set   bool
}

func newSessionTitleTool() *sessionTitleTool { return &sessionTitleTool{} }

func (t *sessionTitleTool) Name() string { return sessionTitleToolName }

func (t *sessionTitleTool) Description() string {
	return "Set the concise display title for the current conversation. Call this exactly once with the final title."
}

func (t *sessionTitleTool) PromptSnippet() string {
	return "Set the final conversation title"
}

func (t *sessionTitleTool) PromptGuidelines() []string {
	return []string{
		"Use set_title exactly once after deciding the final concise title.",
		"Do not return the title only as assistant text; set_title is the required output channel.",
	}
}

func (t *sessionTitleTool) Parameters() json.RawMessage {
	return json.RawMessage(`{
		"type": "object",
		"properties": {
			"title": {
				"type": "string",
				"description": "Concise plain-text conversation title in the user's language"
			}
		},
		"required": ["title"]
	}`)
}

func (t *sessionTitleTool) Execute(_ context.Context, params map[string]any) (tools.ToolResult, error) {
	raw, _ := params["title"].(string)
	name := titlepkg.Normalize(raw)
	if name == "" {
		return tools.ToolResult{}, fmt.Errorf("title is required")
	}

	t.mu.Lock()
	defer t.mu.Unlock()
	if t.set {
		return tools.NewTextToolResult("Title already set."), nil
	}
	t.title = strings.TrimSpace(name)
	t.set = true
	return tools.NewTextToolResult("Title set."), nil
}

func (t *sessionTitleTool) value() (string, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.title, t.set
}
