package acp

import (
	"context"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"testing"

	agentpkg "github.com/oschina/mothx/agent"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/esm"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/session"
	"github.com/oschina/mothx/internal/tools"
)

func TestSelectProtocolVersion(t *testing.T) {
	cases := map[int]int{
		0:  0,
		1:  1,
		2:  2,
		3:  2,
		99: 2,
	}
	for requested, want := range cases {
		if got := selectProtocolVersion(requested); got != want {
			t.Fatalf("selectProtocolVersion(%d) = %d, want %d", requested, got, want)
		}
	}
}

func TestHandleInitializeV2Negotiation(t *testing.T) {
	output := &syncedBuffer{}
	s := newPhase1FixtureServer(output)
	s.handleInitialize(rpcRequest{
		JSONRPC: "2.0",
		ID:      json.RawMessage(`1`),
		Method:  "initialize",
		Params:  json.RawMessage(`{"protocolVersion":2,"capabilities":{"elicitation":{"form":{}}},"info":{"name":"client","version":"1.0.0"}}`),
	})
	messages := parseACPMessages(t, output.String())
	if len(messages) != 1 {
		t.Fatalf("messages = %#v", messages)
	}
	result, _ := messages[0]["result"].(map[string]any)
	if result["protocolVersion"] != float64(2) {
		t.Fatalf("protocolVersion = %#v", result["protocolVersion"])
	}
	if result["info"] == nil {
		t.Fatalf("missing info: %#v", result)
	}
	capabilities, _ := result["capabilities"].(map[string]any)
	sessionCaps, _ := capabilities["session"].(map[string]any)
	if sessionCaps == nil {
		t.Fatalf("missing session capabilities: %#v", capabilities)
	}
	if !s.isV2() {
		t.Fatalf("connection should negotiate v2")
	}
}

func TestHandleInitializeVersionMismatch(t *testing.T) {
	output := &syncedBuffer{}
	s := newPhase1FixtureServer(output)
	s.handleInitialize(rpcRequest{
		JSONRPC: "2.0",
		ID:      json.RawMessage(`1`),
		Method:  "initialize",
		Params:  json.RawMessage(`{"protocolVersion":0}`),
	})
	messages := parseACPMessages(t, output.String())
	if len(messages) != 1 {
		t.Fatalf("messages = %#v", messages)
	}
	errObj, _ := messages[0]["error"].(map[string]any)
	if errObj == nil || errObj["code"] != float64(-32022) {
		t.Fatalf("error = %#v", errObj)
	}
}

func TestHandleInitializeV1StillWorks(t *testing.T) {
	output := &syncedBuffer{}
	s := newPhase1FixtureServer(output)
	s.handleInitialize(rpcRequest{
		JSONRPC: "2.0",
		ID:      json.RawMessage(`1`),
		Method:  "initialize",
		Params:  json.RawMessage(`{"protocolVersion":1,"clientCapabilities":{"fs":{"readTextFile":true}},"clientInfo":{"name":"client","version":"1.0.0"}}`),
	})
	messages := parseACPMessages(t, output.String())
	result, _ := messages[0]["result"].(map[string]any)
	if result["protocolVersion"] != float64(1) {
		t.Fatalf("protocolVersion = %#v", result["protocolVersion"])
	}
	if result["agentCapabilities"] == nil {
		t.Fatalf("missing agentCapabilities: %#v", result)
	}
	if s.isV2() {
		t.Fatalf("v1 connection must not negotiate v2")
	}
}

func TestV2SessionUpdateTranslation(t *testing.T) {
	s := newPhase1FixtureServer(&syncedBuffer{})

	toolCall := s.v2SessionUpdate(sessionUpdate{
		SessionUpdate: "tool_call",
		ToolCallID:    "call_1",
		Title:         "bash: ls",
		Kind:          "execute",
		RawInput:      map[string]any{"command": "ls"},
	})
	if toolCall["sessionUpdate"] != "tool_call_update" {
		t.Fatalf("tool_call translation = %#v", toolCall)
	}
	if toolCall["status"] != "pending" {
		t.Fatalf("tool_call status = %#v", toolCall["status"])
	}

	plan := s.v2SessionUpdate(sessionUpdate{
		SessionUpdate: "plan",
		Entries:       []planEntry{{Content: "step", Priority: "high", Status: "pending"}},
	})
	if plan["sessionUpdate"] != "plan_update" {
		t.Fatalf("plan translation = %#v", plan)
	}
	planPayload, _ := plan["plan"].(map[string]any)
	if planPayload["planId"] != "plan" || planPayload["type"] != "items" {
		t.Fatalf("plan payload = %#v", planPayload)
	}

	if got := s.v2SessionUpdate(sessionUpdate{SessionUpdate: "current_mode_update", CurrentModeID: "agent"}); got != nil {
		t.Fatalf("current_mode_update should be dropped on v2, got %#v", got)
	}

	artifact := s.v2SessionUpdate(sessionUpdate{
		SessionUpdate: "artifact",
		ArtifactID:    "att_1",
		Filename:      "report.txt",
		MediaType:     "text/plain",
		RunID:         "run_1",
		Status:        "generated",
	})
	if artifact["sessionUpdate"] != "_mothx_artifact" {
		t.Fatalf("artifact translation = %#v", artifact)
	}
}

func TestV2ToolCallContentTranslation(t *testing.T) {
	s := newPhase1FixtureServer(&syncedBuffer{})
	update := s.v2SessionUpdate(sessionUpdate{
		SessionUpdate: "tool_call_update",
		ToolCallID:    "call_1",
		Status:        "completed",
		Content: []toolCallContent{
			{Type: "content", Content: &contentBlock{Type: "text", Text: "ok"}},
			{Type: "diff", Path: "/work/main.go"},
		},
	})
	contents, _ := update["content"].([]any)
	if len(contents) != 2 {
		t.Fatalf("contents = %#v", update["content"])
	}
	diff, _ := contents[1].(map[string]any)
	if diff["type"] != "diff" {
		t.Fatalf("diff content = %#v", diff)
	}
	changes, _ := diff["changes"].([]any)
	if len(changes) != 1 {
		t.Fatalf("diff changes = %#v", diff["changes"])
	}
	change, _ := changes[0].(map[string]any)
	if change["operation"] != "add" {
		t.Fatalf("diff operation = %#v", change)
	}
}

func TestV2ConfigCategorySanitized(t *testing.T) {
	if got := v2ConfigCategory("provider"); got != "_provider" {
		t.Fatalf("provider category = %q", got)
	}
	if got := v2ConfigCategory("mode"); got != "mode" {
		t.Fatalf("mode category = %q", got)
	}
	if got := v2ConfigCategory("_custom"); got != "_custom" {
		t.Fatalf("custom category = %q", got)
	}
}

func TestV2NotifyUsesTranslatedUpdate(t *testing.T) {
	output := &syncedBuffer{}
	s := newPhase1FixtureServer(output)
	s.setConnectionProtocolVersion(2)

	if err := s.notify("sess", sessionUpdate{SessionUpdate: "tool_call", ToolCallID: "call_1", Title: "bash"}); err != nil {
		t.Fatalf("notify: %v", err)
	}
	messages := parseACPMessages(t, output.String())
	if len(messages) != 1 {
		t.Fatalf("messages = %#v", messages)
	}
	params, _ := messages[0]["params"].(map[string]any)
	update, _ := params["update"].(map[string]any)
	if update["sessionUpdate"] != "tool_call_update" {
		t.Fatalf("update = %#v", update)
	}
}

func TestV2StateUpdateShape(t *testing.T) {
	output := &syncedBuffer{}
	s := newPhase1FixtureServer(output)
	s.setConnectionProtocolVersion(2)

	if err := s.notifyV2StateUpdate("sess", "idle", "error", map[string]any{"code": -32000, "message": "boom"}); err != nil {
		t.Fatalf("state update: %v", err)
	}
	messages := parseACPMessages(t, output.String())
	params, _ := messages[0]["params"].(map[string]any)
	update, _ := params["update"].(map[string]any)
	if update["sessionUpdate"] != "state_update" || update["state"] != "idle" || update["stopReason"] != "error" {
		t.Fatalf("state update = %#v", update)
	}
	if update["error"] == nil {
		t.Fatalf("missing error payload: %#v", update)
	}
}

func TestV2PermissionRequestShape(t *testing.T) {
	payload := v2PermissionRequest(requestPermissionRequest{
		SessionID: "sess",
		ToolCall:  permissionToolCall{ToolCallID: "call_1", Title: "bash: rm", Kind: "execute", Status: "pending"},
		Options:   []permissionOption{{OptionID: "allow", Name: "Allow", Kind: "allow_once"}},
	})
	subject, _ := payload["subject"].(map[string]any)
	if subject["type"] != "tool_call" {
		t.Fatalf("subject = %#v", subject)
	}
	if payload["title"] != "bash: rm" {
		t.Fatalf("title = %#v", payload["title"])
	}
}

func TestV2ToolCallContentChunk(t *testing.T) {
	output := &syncedBuffer{}
	s := newPhase1FixtureServer(output)
	s.setConnectionProtocolVersion(2)

	if err := s.notifyV2ToolCallContentChunk("sess", "call_1", toolCallContent{Type: "content", Content: &contentBlock{Type: "text", Text: "part"}}); err != nil {
		t.Fatalf("chunk: %v", err)
	}
	messages := parseACPMessages(t, output.String())
	params, _ := messages[0]["params"].(map[string]any)
	update, _ := params["update"].(map[string]any)
	if update["sessionUpdate"] != "tool_call_content_chunk" {
		t.Fatalf("update = %#v", update)
	}
	if update["toolCallId"] != "call_1" {
		t.Fatalf("toolCallId = %#v", update["toolCallId"])
	}
	content, _ := update["content"].(map[string]any)
	if content["type"] != "content" {
		t.Fatalf("content = %#v", content)
	}
}

func TestV2TerminalProjection(t *testing.T) {
	output := &syncedBuffer{}
	s := newPhase1FixtureServer(output)
	s.setConnectionProtocolVersion(2)

	terminalID := s.projectV2Terminal("sess", "call_1", map[string]any{"command": "ls"}, "line1\nline2", false)
	if terminalID != "term_call_1" {
		t.Fatalf("terminalId = %q", terminalID)
	}
	messages := parseACPMessages(t, output.String())
	if len(messages) != 3 {
		t.Fatalf("messages = %#v", messages)
	}
	first, _ := messages[0]["params"].(map[string]any)
	firstUpdate, _ := first["update"].(map[string]any)
	if firstUpdate["sessionUpdate"] != "terminal_update" || firstUpdate["terminalId"] != terminalID {
		t.Fatalf("first update = %#v", firstUpdate)
	}
	if firstUpdate["command"] != "ls" {
		t.Fatalf("command = %#v", firstUpdate["command"])
	}
	middle, _ := messages[1]["params"].(map[string]any)
	middleUpdate, _ := middle["update"].(map[string]any)
	if middleUpdate["sessionUpdate"] != "terminal_output_chunk" {
		t.Fatalf("middle update = %#v", middleUpdate)
	}
	last, _ := messages[2]["params"].(map[string]any)
	lastUpdate, _ := last["update"].(map[string]any)
	exitStatus, _ := lastUpdate["exitStatus"].(map[string]any)
	if exitStatus["exitCode"] != float64(0) {
		t.Fatalf("exitStatus = %#v", exitStatus)
	}
}

func TestV2SubagentUpdate(t *testing.T) {
	output := &syncedBuffer{}
	s := newPhase1FixtureServer(output)
	s.setConnectionProtocolVersion(2)

	s.emitSubagentEvent("parent", "child-1", "", "started", subagentEventMeta{memberDisplayName: "Investigator", memberRole: "probes"})
	messages := parseACPMessages(t, output.String())
	var update map[string]any
	for _, message := range messages {
		if message["method"] != "session/update" {
			continue
		}
		params, _ := message["params"].(map[string]any)
		candidate, _ := params["update"].(map[string]any)
		if candidate["sessionUpdate"] == "subagent_update" {
			update = candidate
		}
	}
	if update == nil {
		t.Fatalf("no subagent_update in %#v", messages)
	}
	if update["sessionId"] != "child-1" {
		t.Fatalf("child sessionId = %#v", update["sessionId"])
	}
	if update["title"] != "Investigator" {
		t.Fatalf("title = %#v", update["title"])
	}
	state, _ := update["state"].(map[string]any)
	if state["state"] != "running" {
		t.Fatalf("state = %#v", state)
	}
}

func TestV2SubagentTerminalState(t *testing.T) {
	output := &syncedBuffer{}
	s := newPhase1FixtureServer(output)
	s.setConnectionProtocolVersion(2)

	s.emitSubagentEvent("parent", "child-1", "", "failed", subagentEventMeta{})
	messages := parseACPMessages(t, output.String())
	var state map[string]any
	for _, message := range messages {
		if message["method"] != "session/update" {
			continue
		}
		params, _ := message["params"].(map[string]any)
		candidate, _ := params["update"].(map[string]any)
		if candidate["sessionUpdate"] == "subagent_update" {
			state, _ = candidate["state"].(map[string]any)
		}
	}
	if state == nil || state["state"] != "idle" || state["stopReason"] != "error" {
		t.Fatalf("terminal state = %#v", state)
	}
}

func TestCloseDropsHeldPrompt(t *testing.T) {
	output := &syncedBuffer{}
	s := newPhase1FixtureServer(output)
	s.setConnectionProtocolVersion(2)

	cancelled := false
	_, cancel := context.WithCancel(context.Background())
	s.trackPromptInflight("req-1", "sess-1", func() { cancelled = true; cancel() })

	s.dispatchRequest(rpcRequest{
		JSONRPC: "2.0",
		ID:      json.RawMessage(`9`),
		Method:  "session/close",
		Params:  json.RawMessage(`{"sessionId":"sess-1"}`),
	})

	if !cancelled {
		t.Fatal("session/close did not drop the held prompt admission")
	}
}

func TestCancelRequestDropsHeldPrompt(t *testing.T) {
	output := &syncedBuffer{}
	s := newPhase1FixtureServer(output)
	s.setConnectionProtocolVersion(2)

	cancelled := false
	_, cancel := context.WithCancel(context.Background())
	s.trackPromptInflight("req-2", "sess-2", func() { cancelled = true; cancel() })

	s.handleCancelRequest(rpcRequest{
		JSONRPC: "2.0",
		Method:  "$/cancel_request",
		Params:  json.RawMessage(`{"requestId":"req-2"}`),
	})

	if !cancelled {
		t.Fatal("$/cancel_request did not drop the held prompt admission")
	}
}

func TestSessionNotFoundErrorUsesVersionCode(t *testing.T) {
	s := newPhase1FixtureServer(&syncedBuffer{})
	s.setConnectionProtocolVersion(2)
	v2Err := s.sessionNotFoundError("sess-1")
	if v2Err.Code != -32002 {
		t.Fatalf("v2 code = %d", v2Err.Code)
	}
	data, _ := v2Err.Data.(map[string]any)
	if data["sessionId"] != "sess-1" {
		t.Fatalf("v2 data = %#v", v2Err.Data)
	}

	s.setConnectionProtocolVersion(1)
	v1Err := s.sessionNotFoundError("sess-1")
	if v1Err.Code != -32000 {
		t.Fatalf("v1 code = %d", v1Err.Code)
	}
}

func TestV2ReplayUserMessageKeepsPromptID(t *testing.T) {
	s := newPhase1FixtureServer(&syncedBuffer{})
	s.setConnectionProtocolVersion(2)

	msg := provider.Message{Role: "user", Content: "hello"}
	updates := s.messageUpdates("sess", msg, "run-user-run1")
	if len(updates) == 0 {
		t.Fatal("no updates for user message")
	}
	if updates[0].SessionUpdate != "user_message_chunk" {
		t.Fatalf("update = %q", updates[0].SessionUpdate)
	}
	if updates[0].MessageID != "run-user-run1" {
		t.Fatalf("messageId = %q, want canonical user entry ID", updates[0].MessageID)
	}

	// v1 keeps its historical derived IDs.
	s.setConnectionProtocolVersion(1)
	v1Updates := s.messageUpdates("sess", msg, "run-user-run1")
	if v1Updates[0].MessageID == "run-user-run1" {
		t.Fatalf("v1 should not reuse the entry ID, got %q", v1Updates[0].MessageID)
	}
}

func TestV2ChildEventsRouteToChildSession(t *testing.T) {
	output := &syncedBuffer{}
	s := newPhase1FixtureServer(output)
	s.setConnectionProtocolVersion(2)

	s.handleAgentEvent("parent", agentpkg.Event{
		Type:      agentpkg.EventTextDelta,
		AgentID:   agentpkg.AgentID("child-1"),
		TextDelta: "hello from child",
	})

	var childUpdate map[string]any
	for _, message := range parseACPMessages(t, output.String()) {
		if message["method"] != "session/update" {
			continue
		}
		params, _ := message["params"].(map[string]any)
		if params["sessionId"] == "child-1" {
			childUpdate, _ = params["update"].(map[string]any)
		}
	}
	if childUpdate == nil {
		t.Fatalf("child text was not routed to the child sessionId: %#v", output.String())
	}
	if childUpdate["sessionUpdate"] != "agent_message_chunk" {
		t.Fatalf("child update = %#v", childUpdate)
	}
}

func TestV1ChildEventsStayOnParentStream(t *testing.T) {
	output := &syncedBuffer{}
	s := newPhase1FixtureServer(output)
	s.setConnectionProtocolVersion(1)

	s.handleAgentEvent("parent", agentpkg.Event{
		Type:      agentpkg.EventTextDelta,
		AgentID:   agentpkg.AgentID("child-1"),
		TextDelta: "hello from child",
	})

	for _, message := range parseACPMessages(t, output.String()) {
		if message["method"] != "session/update" {
			continue
		}
		params, _ := message["params"].(map[string]any)
		if params["sessionId"] == "child-1" {
			t.Fatalf("v1 must keep child events on the parent stream: %#v", message)
		}
	}
}

func TestV2StateUpdateBackgroundListsActiveChildren(t *testing.T) {
	output := &syncedBuffer{}
	s := newPhase1FixtureServer(output)
	s.setConnectionProtocolVersion(2)

	// First child event announces the child as started/running.
	s.observeSubagentEvent("parent", agentpkg.Event{Type: agentpkg.EventStatus, AgentID: agentpkg.AgentID("child-1")})

	s.notifyV2StateUpdate("parent", "idle", "end_turn", nil)
	s.notifyV2StateUpdate("parent", "running", "", nil)

	var idleBackground, runningBackground []any
	for _, message := range parseACPMessages(t, output.String()) {
		if message["method"] != "session/update" {
			continue
		}
		params, _ := message["params"].(map[string]any)
		update, _ := params["update"].(map[string]any)
		if update["sessionUpdate"] != "state_update" {
			continue
		}
		background, _ := update["background"].([]any)
		if update["state"] == "idle" {
			idleBackground = background
		}
		if update["state"] == "running" {
			runningBackground = background
		}
	}
	if len(idleBackground) != 1 {
		t.Fatalf("idle background = %#v, want the running child", idleBackground)
	}
	item, _ := idleBackground[0].(map[string]any)
	if item["type"] != "subagent" || item["sessionId"] != "child-1" {
		t.Fatalf("background item = %#v", item)
	}
	if len(runningBackground) != 0 {
		t.Fatalf("running background = %#v, want empty (children are foreground work)", runningBackground)
	}
}

func TestV2BackgroundListsAsyncBashJob(t *testing.T) {
	output := &syncedBuffer{}
	s := newPhase1FixtureServer(output)
	s.setConnectionProtocolVersion(2)

	registry := tools.NewRegistry(t.TempDir(), nil)
	rt := &sessionRuntime{id: "sess", registry: registry}
	s.mu.Lock()
	s.sessions["sess"] = rt
	s.mu.Unlock()

	cmd := exec.Command("sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Skipf("cannot start background process: %v", err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	job := registry.JobManager().AddJob(cmd, "sleep 30", func() { _ = cmd.Process.Kill() })

	// A running async bash job is background work regardless of foreground state.
	items := s.reconcileV2Background("sess", "running")
	if len(items) != 1 {
		t.Fatalf("background items = %#v", items)
	}
	item, _ := items[0].(map[string]any)
	if item["type"] != "terminal" {
		t.Fatalf("item = %#v", item)
	}

	// When the job finishes it reports exitStatus and drops out of the list.
	job.MarkDone(nil, nil, nil)
	output.Reset()
	items = s.reconcileV2Background("sess", "running")
	if len(items) != 0 {
		t.Fatalf("finished job still listed: %#v", items)
	}
	foundExit := false
	for _, message := range parseACPMessages(t, output.String()) {
		params, _ := message["params"].(map[string]any)
		update, _ := params["update"].(map[string]any)
		if update["sessionUpdate"] == "terminal_update" && update["exitStatus"] != nil {
			foundExit = true
		}
	}
	if !foundExit {
		t.Fatalf("no exitStatus terminal_update: %#v", output.String())
	}
}

func TestV2SessionNotFoundUses32002(t *testing.T) {
	output := &syncedBuffer{}
	s := newPhase1FixtureServer(output)
	s.setConnectionProtocolVersion(2)

	s.handleSessionHistory(rpcRequest{
		JSONRPC: "2.0",
		ID:      json.RawMessage(`1`),
		Method:  "mothx/session/history",
		Params:  json.RawMessage(`{"sessionId":"missing"}`),
	})
	messages := parseACPMessages(t, output.String())
	if len(messages) != 1 {
		t.Fatalf("messages = %#v", messages)
	}
	errObj, _ := messages[0]["error"].(map[string]any)
	if errObj == nil || errObj["code"] != float64(-32002) {
		t.Fatalf("error = %#v", errObj)
	}
	data, _ := errObj["data"].(map[string]any)
	if data["sessionId"] != "missing" {
		t.Fatalf("data = %#v", errObj["data"])
	}
}

func TestV2CapabilityGateRejectsUnadvertisedMethod(t *testing.T) {
	output := &syncedBuffer{}
	s := newPhase1FixtureServer(output)
	s.setConnectionProtocolVersion(2)

	// No `session.delete` capability advertised.
	s.setAdvertisedV2Capabilities(map[string]any{"session": map[string]any{}})
	s.handleDeleteSession(rpcRequest{JSONRPC: "2.0", ID: json.RawMessage(`1`), Method: "session/delete", Params: json.RawMessage(`{"sessionId":"x"}`)})
	messages := parseACPMessages(t, output.String())
	errObj, _ := messages[0]["error"].(map[string]any)
	if errObj == nil || errObj["code"] != float64(-32601) {
		t.Fatalf("unadvertised method error = %#v", errObj)
	}

	// With the capability advertised the gate passes (a later error is fine).
	output.Reset()
	s.setAdvertisedV2Capabilities(map[string]any{"session": map[string]any{"delete": map[string]any{}}})
	s.handleDeleteSession(rpcRequest{JSONRPC: "2.0", ID: json.RawMessage(`1`), Method: "session/delete", Params: json.RawMessage(`{"sessionId":"x"}`)})
	for _, message := range parseACPMessages(t, output.String()) {
		if errObj, ok := message["error"].(map[string]any); ok && errObj["code"] == float64(-32601) {
			t.Fatalf("unexpected -32601 with capability advertised: %#v", message)
		}
	}
}

func TestV2BackgroundListsESMObjective(t *testing.T) {
	output := &syncedBuffer{}
	s := newPhase1FixtureServer(output)
	s.setConnectionProtocolVersion(2)

	sessionDir := filepath.Join(t.TempDir(), "sessions")
	mgr := session.New(t.TempDir(), sessionDir)
	if err := mgr.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.CloseDatabases() })
	sessionID := mgr.GetHeader().ID
	if _, err := esm.NewStore(sessionDir).Create(context.Background(), sessionID, "ship the feature"); err != nil {
		t.Fatal(err)
	}
	settings := config.DefaultSettings()
	settings.SessionDir = sessionDir
	s.mu.Lock()
	s.settings = settings
	s.mu.Unlock()

	// A pending supervised objective is background work while the session is idle.
	items := s.reconcileV2Background(sessionID, "idle")
	if len(items) != 1 {
		t.Fatalf("background items = %#v", items)
	}
	item, _ := items[0].(map[string]any)
	if item["type"] != "tool_call" {
		t.Fatalf("item = %#v", item)
	}
	foundAnnounce := false
	for _, message := range parseACPMessages(t, output.String()) {
		params, _ := message["params"].(map[string]any)
		update, _ := params["update"].(map[string]any)
		if update["sessionUpdate"] == "tool_call_update" {
			foundAnnounce = true
		}
	}
	if !foundAnnounce {
		t.Fatalf("synthetic tool call not announced: %#v", output.String())
	}
}
