package acp

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// schemaDoc is a minimal JSON Schema reader for the vendored ACP schema
// fixtures. It is test-only: production wire code never parses the schema.
type schemaDoc struct {
	root map[string]any
	defs map[string]any
}

func loadSchemaFixture(t *testing.T, name string) *schemaDoc {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "schema", name))
	if err != nil {
		t.Fatalf("read schema fixture %s: %v", name, err)
	}
	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		t.Fatalf("parse schema fixture %s: %v", name, err)
	}
	defs, _ := root["$defs"].(map[string]any)
	if defs == nil {
		t.Fatalf("schema fixture %s has no $defs", name)
	}
	return &schemaDoc{root: root, defs: defs}
}

func (d *schemaDoc) def(t *testing.T, name string) map[string]any {
	t.Helper()
	sch, ok := d.defs[name].(map[string]any)
	if !ok {
		t.Fatalf("schema def %s not found", name)
	}
	return sch
}

func (d *schemaDoc) resolve(sch map[string]any) map[string]any {
	seen := 0
	for {
		ref, _ := sch["$ref"].(string)
		if ref == "" || seen > 16 {
			return sch
		}
		name := ref
		for i := len(ref) - 1; i >= 0; i-- {
			if ref[i] == '/' {
				name = ref[i+1:]
				break
			}
		}
		next, ok := d.defs[name].(map[string]any)
		if !ok {
			return sch
		}
		sch = next
		seen++
	}
}

func jsonType(value any) string {
	switch value.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case string:
		return "string"
	case float64:
		return "number"
	case map[string]any:
		return "object"
	case []any:
		return "array"
	default:
		return "unknown"
	}
}

func typeMatches(schemaType string, value any) bool {
	switch schemaType {
	case "integer":
		number, ok := value.(float64)
		return ok && number == float64(int64(number))
	case "number":
		_, ok := value.(float64)
		return ok
	default:
		return jsonType(value) == schemaType
	}
}

// pickBranch selects the union branch whose discriminator const matches the
// payload, falling back to the explicit "other"/catch-all branch. This keeps
// validation deterministic without reimplementing JSON Schema evaluation.
func (d *schemaDoc) pickBranch(sch map[string]any, value any) (map[string]any, bool) {
	variations := "anyOf"
	list, ok := sch[variations].([]any)
	if !ok {
		list, ok = sch["oneOf"].([]any)
	}
	if !ok {
		return sch, false
	}
	object, isObject := value.(map[string]any)
	var fallback map[string]any
	for _, raw := range list {
		branch, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if title, _ := branch["title"].(string); title == "other" {
			fallback = branch
			continue
		}
		if isObject && branchMatchesConst(branch, object) {
			return branch, true
		}
	}
	if fallback != nil {
		return fallback, true
	}
	return sch, false
}

func branchMatchesConst(branch map[string]any, value map[string]any) bool {
	properties, _ := branch["properties"].(map[string]any)
	if properties == nil {
		return true
	}
	matched := false
	for field, raw := range properties {
		prop, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if expected, ok := prop["const"]; ok {
			matched = true
			if value[field] != expected {
				return false
			}
		}
	}
	return !matched
}

func (d *schemaDoc) check(t *testing.T, value any, sch map[string]any, path string) {
	t.Helper()
	sch = d.resolve(sch)

	if allOf, ok := sch["allOf"].([]any); ok {
		for _, raw := range allOf {
			sub, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			d.check(t, value, sub, path)
		}
	}
	if anyOf, ok := sch["anyOf"].([]any); ok && len(anyOf) > 0 {
		if branch, found := d.pickBranch(sch, value); found {
			d.check(t, value, branch, path)
			return
		}
	}
	if oneOf, ok := sch["oneOf"].([]any); ok && len(oneOf) > 0 {
		if branch, found := d.pickBranch(sch, value); found {
			d.check(t, value, branch, path)
			return
		}
	}

	if expected, ok := sch["const"]; ok && value != expected {
		t.Fatalf("%s: expected const %v, got %v", path, expected, value)
	}
	if enum, ok := sch["enum"].([]any); ok {
		found := false
		for _, candidate := range enum {
			if candidate == value {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("%s: value %v not in enum %v", path, value, enum)
		}
	}
	if typeValue, ok := sch["type"]; ok {
		switch typed := typeValue.(type) {
		case string:
			if !typeMatches(typed, value) {
				t.Fatalf("%s: expected type %s, got %s", path, typed, jsonType(value))
			}
		case []any:
			matched := false
			for _, raw := range typed {
				name, _ := raw.(string)
				if typeMatches(name, value) {
					matched = true
					break
				}
			}
			if !matched {
				t.Fatalf("%s: value type %s not in %v", path, jsonType(value), typed)
			}
		}
	}

	object, isObject := value.(map[string]any)
	if isObject {
		required, _ := sch["required"].([]any)
		for _, raw := range required {
			field, _ := raw.(string)
			if field == "" {
				continue
			}
			if _, present := object[field]; !present {
				t.Fatalf("%s: missing required field %q", path, field)
			}
		}
		properties, _ := sch["properties"].(map[string]any)
		for field, raw := range object {
			prop, ok := properties[field].(map[string]any)
			if !ok {
				continue
			}
			d.check(t, raw, prop, path+"."+field)
		}
	}

	if array, isArray := value.([]any); isArray {
		if minItems, ok := sch["minItems"].(float64); ok && float64(len(array)) < minItems {
			t.Fatalf("%s: %d items < minItems %v", path, len(array), minItems)
		}
		if itemSchema, ok := sch["items"].(map[string]any); ok {
			for i, item := range array {
				d.check(t, item, itemSchema, fmt.Sprintf("%s[%d]", path, i))
			}
		}
	}
}

// TestSchemaFixtureIntegrity pins the vendored schema surface to the upstream
// contract. A fixture refresh that changes these facts must be reviewed.
func TestSchemaFixtureIntegrity(t *testing.T) {
	v1 := loadSchemaFixture(t, "v1.schema.json")
	v2 := loadSchemaFixture(t, "v2.schema.json")

	for _, name := range []string{"InitializeRequest", "InitializeResponse", "PromptRequest", "PromptResponse", "SessionUpdate", "RequestPermissionRequest"} {
		v1.def(t, name)
		v2.def(t, name)
	}

	// v2 prompt is an accepted-message acknowledgment, not a turn result.
	promptResponse := v2.def(t, "PromptResponse")
	v2.check(t, map[string]any{"messageId": "msg_user_1"}, promptResponse, "PromptResponse")

	// v2 removed the v1 tool_call creation variant and the legacy plan variant.
	var v2Variants []string
	sessionUpdate := v2.def(t, "SessionUpdate")
	if variants, ok := sessionUpdate["anyOf"].([]any); ok {
		for _, raw := range variants {
			branch, _ := raw.(map[string]any)
			props, _ := branch["properties"].(map[string]any)
			update, _ := props["sessionUpdate"].(map[string]any)
			if name, ok := update["const"].(string); ok {
				v2Variants = append(v2Variants, name)
			}
		}
	}
	for _, banned := range []string{"tool_call", "plan"} {
		for _, variant := range v2Variants {
			if variant == banned {
				t.Fatalf("v2 SessionUpdate must not define %q", banned)
			}
		}
	}
	// v1 still defines them, which is why the two schemas must stay separate.
	foundToolCall := false
	v1Update := v1.def(t, "SessionUpdate")
	if variants, ok := v1Update["oneOf"].([]any); ok {
		for _, raw := range variants {
			branch, _ := raw.(map[string]any)
			props, _ := branch["properties"].(map[string]any)
			update, _ := props["sessionUpdate"].(map[string]any)
			if name, _ := update["const"].(string); name == "tool_call" {
				foundToolCall = true
			}
		}
	}
	if !foundToolCall {
		t.Fatalf("v1 SessionUpdate should still define tool_call")
	}
}

// v1WireFixtures are the payload shapes MothX emits today. They pin current
// behavior so a v2 port cannot silently change the v1 connection contract.
func TestWireConformanceV1(t *testing.T) {
	doc := loadSchemaFixture(t, "v1.schema.json")

	doc.check(t, map[string]any{
		"protocolVersion": float64(1),
		"clientCapabilities": map[string]any{
			"fs":          map[string]any{"readTextFile": true, "writeTextFile": true},
			"terminal":    true,
			"elicitation": map[string]any{"form": map[string]any{}},
		},
		"clientInfo": map[string]any{"name": "native", "version": "1.0.0"},
	}, doc.def(t, "InitializeRequest"), "InitializeRequest")

	doc.check(t, map[string]any{
		"protocolVersion": float64(1),
		"agentCapabilities": map[string]any{
			"loadSession":        true,
			"promptCapabilities": map[string]any{"image": true, "audio": true, "embeddedContext": true},
			"sessionCapabilities": map[string]any{
				"list":                  map[string]any{},
				"resume":                map[string]any{},
				"close":                 map[string]any{},
				"delete":                map[string]any{},
				"additionalDirectories": map[string]any{},
			},
			"mcpCapabilities": map[string]any{"http": true, "sse": true},
		},
		"authMethods": []any{},
		"agentInfo":   map[string]any{"name": "mothx", "version": "1.0.0"},
	}, doc.def(t, "InitializeResponse"), "InitializeResponse")

	doc.check(t, map[string]any{"stopReason": "end_turn"}, doc.def(t, "PromptResponse"), "PromptResponse")

	doc.check(t, map[string]any{
		"sessionId": "sess_1",
		"toolCall": map[string]any{
			"toolCallId": "call_1",
			"title":      "bash: ls",
			"kind":       "execute",
			"status":     "pending",
		},
		"options": []any{
			map[string]any{"optionId": "allow-once", "name": "Allow once", "kind": "allow_once"},
			map[string]any{"optionId": "reject-once", "name": "Reject", "kind": "reject_once"},
		},
	}, doc.def(t, "RequestPermissionRequest"), "RequestPermissionRequest")

	doc.check(t, map[string]any{
		"sessionUpdate": "tool_call_update",
		"toolCallId":    "call_1",
		"status":        "completed",
		"content": []any{
			map[string]any{"type": "content", "content": map[string]any{"type": "text", "text": "ok"}},
		},
	}, doc.def(t, "SessionUpdate"), "SessionUpdate")
}

// v2WireFixtures document the payload shapes the dual-stack ACP adapter must
// emit on a v2 connection. They are the executable version of the gap matrix.
func TestWireConformanceV2(t *testing.T) {
	doc := loadSchemaFixture(t, "v2.schema.json")

	doc.check(t, map[string]any{
		"protocolVersion": float64(2),
		"capabilities": map[string]any{
			"auth":        map[string]any{"terminal": map[string]any{}},
			"elicitation": map[string]any{"form": map[string]any{}},
		},
		"info": map[string]any{"name": "native", "version": "1.0.0"},
	}, doc.def(t, "InitializeRequest"), "InitializeRequest")

	doc.check(t, map[string]any{
		"protocolVersion": float64(2),
		"capabilities": map[string]any{
			"session": map[string]any{
				"prompt": map[string]any{
					"image":           map[string]any{},
					"audio":           map[string]any{},
					"embeddedContext": map[string]any{},
				},
				"mcp":                   map[string]any{"stdio": map[string]any{}, "http": map[string]any{}},
				"delete":                map[string]any{},
				"additionalDirectories": map[string]any{},
			},
		},
		"info":        map[string]any{"name": "mothx", "version": "1.0.0"},
		"authMethods": []any{},
	}, doc.def(t, "InitializeResponse"), "InitializeResponse")

	doc.check(t, map[string]any{
		"sessionId": "sess_1",
		"messageId": "msg_user_1",
		"configOptions": []any{
			map[string]any{
				"configId":     "mode",
				"name":         "Mode",
				"category":     "mode",
				"type":         "select",
				"currentValue": "agent",
				"options": []any{
					map[string]any{"value": "agent", "name": "Agent"},
					map[string]any{"value": "plan", "name": "Plan"},
				},
			},
		},
		"availableCommands": []any{
			map[string]any{
				"type":        "command",
				"name":        "systeminit",
				"description": "Initialize project context",
				"input":       map[string]any{"type": "text", "hint": "extra instructions"},
			},
		},
	}, doc.def(t, "NewSessionResponse"), "NewSessionResponse")

	doc.check(t, map[string]any{"sessionId": "sess_1", "idempotencyKey": "key-1", "prompt": []any{
		map[string]any{"type": "text", "text": "hello"},
	}}, doc.def(t, "PromptRequest"), "PromptRequest")

	doc.check(t, map[string]any{"messageId": "msg_user_1"}, doc.def(t, "PromptResponse"), "PromptResponse")

	doc.check(t, map[string]any{"sessionUpdate": "state_update", "state": "running"}, doc.def(t, "SessionUpdate"), "SessionUpdate")
	doc.check(t, map[string]any{"sessionUpdate": "state_update", "state": "idle", "stopReason": "end_turn"}, doc.def(t, "SessionUpdate"), "SessionUpdate")
	doc.check(t, map[string]any{"sessionUpdate": "state_update", "state": "requires_action"}, doc.def(t, "SessionUpdate"), "SessionUpdate")

	doc.check(t, map[string]any{
		"sessionUpdate": "tool_call_update",
		"toolCallId":    "call_1",
		"name":          "bash",
		"title":         "bash: ls",
		"kind":          "execute",
		"status":        "in_progress",
		"capabilities":  map[string]any{"cancel": map[string]any{}},
	}, doc.def(t, "SessionUpdate"), "SessionUpdate")

	doc.check(t, map[string]any{
		"sessionUpdate": "tool_call_update",
		"toolCallId":    "call_1",
		"status":        "completed",
		"content": []any{
			map[string]any{
				"type": "diff",
				"changes": []any{
					map[string]any{"operation": "modify", "path": "/work/main.go", "fileType": "text"},
				},
				"patch": map[string]any{"format": "git_patch", "text": "diff --git /work/main.go /work/main.go\n"},
			},
		},
	}, doc.def(t, "SessionUpdate"), "SessionUpdate")

	doc.check(t, map[string]any{
		"sessionId": "sess_1",
		"title":     "Run this script?",
		"subject": map[string]any{
			"type": "tool_call",
			"toolCall": map[string]any{
				"toolCallId": "call_1",
				"title":      "bash: ./setup.sh",
				"kind":       "execute",
				"status":     "pending",
			},
		},
		"options": []any{
			map[string]any{"optionId": "allow-once", "name": "Allow once", "kind": "allow_once"},
		},
	}, doc.def(t, "RequestPermissionRequest"), "RequestPermissionRequest")

	doc.check(t, map[string]any{"outcome": map[string]any{"outcome": "selected", "optionId": "allow-once"}}, doc.def(t, "RequestPermissionResponse"), "RequestPermissionResponse")

	// Streamed tool-call content chunk.
	doc.check(t, map[string]any{
		"sessionUpdate": "tool_call_content_chunk",
		"toolCallId":    "call_1",
		"content":       map[string]any{"type": "content", "content": map[string]any{"type": "text", "text": "part"}},
	}, doc.def(t, "SessionUpdate"), "SessionUpdate")

	// Agent-owned display terminal.
	doc.check(t, map[string]any{
		"sessionUpdate": "terminal_update",
		"terminalId":    "term_call_1",
		"command":       "ls",
		"cwd":           "/work",
		"output":        map[string]any{"data": ""},
	}, doc.def(t, "SessionUpdate"), "SessionUpdate")
	doc.check(t, map[string]any{
		"sessionUpdate": "terminal_output_chunk",
		"terminalId":    "term_call_1",
		"data":          "bGluZTEK",
	}, doc.def(t, "SessionUpdate"), "SessionUpdate")

	// Foreground state with a background-work list.
	doc.check(t, map[string]any{
		"sessionUpdate": "state_update",
		"state":         "idle",
		"stopReason":    "end_turn",
		"background":    []any{map[string]any{"type": "subagent", "sessionId": "child_1"}},
	}, doc.def(t, "SessionUpdate"), "SessionUpdate")

	// Standard subagent association.
	doc.check(t, map[string]any{
		"sessionUpdate": "subagent_update",
		"sessionId":     "child_1",
		"title":         "Investigator",
		"state":         map[string]any{"state": "running"},
	}, doc.def(t, "SessionUpdate"), "SessionUpdate")
	doc.check(t, map[string]any{
		"sessionUpdate": "subagent_update",
		"sessionId":     "child_1",
		"state":         map[string]any{"state": "idle", "stopReason": "end_turn"},
	}, doc.def(t, "SessionUpdate"), "SessionUpdate")
}
