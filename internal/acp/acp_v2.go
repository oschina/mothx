package acp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/esm"
	"github.com/oschina/mothx/internal/mcp"
	"github.com/oschina/mothx/internal/session"
)

// connectionProtocolVersion returns the negotiated ACP wire version for this
// connection. It is 1 until initialize selects v2.
func (s *server) connectionProtocolVersion() int {
	if s == nil {
		return 1
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.protocolVersion
}

func (s *server) setConnectionProtocolVersion(version int) {
	s.mu.Lock()
	s.protocolVersion = version
	s.mu.Unlock()
}

func (s *server) isV2() bool {
	return s.connectionProtocolVersion() >= 2
}

// selectProtocolVersion picks the highest ACP wire version this endpoint
// supports that is not newer than the client's request. It returns 0 when no
// supported version is <= requested.
func selectProtocolVersion(requested int) int {
	switch {
	case requested >= 2:
		return 2
	case requested == 1:
		return 1
	default:
		return 0
	}
}

// sessionNotFoundError reports an unknown or inactive session with the code the
// negotiated protocol version requires: v2 uses -32002 with `data.sessionId`,
// while v1 keeps the historical -32000.
func (s *server) sessionNotFoundError(sessionID string) *mcp.RPCError {
	if s.isV2() {
		return &mcp.RPCError{Code: -32002, Message: "session not found", Data: map[string]any{"sessionId": sessionID}}
	}
	return &mcp.RPCError{Code: -32000, Message: "unknown session"}
}

// v2SessionUpdate translates one canonical session update into the ACP v2
// wire shape. Updates that do not exist in v2 are dropped; v2-only updates are
// emitted through dedicated helpers instead.
func (s *server) v2SessionUpdate(update sessionUpdate) map[string]any {
	payload := map[string]any{"sessionUpdate": update.SessionUpdate}
	if len(update.Meta) > 0 {
		payload["_meta"] = update.Meta
	}
	switch update.SessionUpdate {
	case "user_message_chunk", "agent_message_chunk", "agent_thought_chunk":
		payload["messageId"] = update.MessageID
		if block, ok := update.Content.(*contentBlock); ok && block != nil {
			payload["content"] = v2ContentBlock(block)
		}
		return payload
	case "tool_call":
		// v2 creates a tool call with the first tool_call_update.
		payload["sessionUpdate"] = "tool_call_update"
		payload["toolCallId"] = update.ToolCallID
		if update.Title != "" {
			payload["title"] = update.Title
		}
		if update.Kind != "" {
			payload["kind"] = update.Kind
		}
		payload["status"] = toolCallStatusOrPending(update.Status)
		if len(update.RawInput) > 0 {
			payload["rawInput"] = update.RawInput
		}
		return payload
	case "tool_call_update":
		payload["toolCallId"] = update.ToolCallID
		if update.Title != "" {
			payload["title"] = update.Title
		}
		if update.Kind != "" {
			payload["kind"] = update.Kind
		}
		if update.Status != "" {
			payload["status"] = update.Status
		}
		if len(update.RawInput) > 0 {
			payload["rawInput"] = update.RawInput
		}
		if len(update.RawOutput) > 0 {
			payload["rawOutput"] = update.RawOutput
		}
		if len(update.Locations) > 0 {
			locations := make([]any, 0, len(update.Locations))
			for _, location := range update.Locations {
				locations = append(locations, map[string]any{"path": location.Path})
			}
			payload["locations"] = locations
		}
		if contents := v2ToolCallContents(update.Content); len(contents) > 0 {
			payload["content"] = contents
		}
		return payload
	case "plan":
		// v2 replaced the legacy checklist with plan_update + planId.
		payload["sessionUpdate"] = "plan_update"
		entries := make([]any, 0, len(update.Entries))
		for _, entry := range update.Entries {
			entries = append(entries, map[string]any{
				"content":  entry.Content,
				"priority": entry.Priority,
				"status":   entry.Status,
			})
		}
		payload["plan"] = map[string]any{
			"type":    "items",
			"planId":  "plan",
			"entries": entries,
		}
		return payload
	case "config_option_update":
		payload["configOptions"] = v2ConfigOptions(update.ConfigOptions)
		return payload
	case "available_commands_update":
		payload["availableCommands"] = v2AvailableCommands(update.AvailableCommands)
		return payload
	case "session_info_update":
		if update.Title != "" {
			payload["title"] = update.Title
		}
		if update.UpdatedAt != "" {
			payload["updatedAt"] = update.UpdatedAt
		}
		return payload
	case "usage_update":
		if update.Used != nil {
			payload["used"] = *update.Used
		}
		if update.Size != nil {
			payload["size"] = *update.Size
		}
		if update.Cost != nil {
			payload["cost"] = map[string]any{"amount": update.Cost.Amount, "currency": update.Cost.Currency}
		}
		return payload
	case "artifact":
		// Artifacts have no stable v2 variant; keep the MothX extension.
		payload["sessionUpdate"] = "_mothx_artifact"
		payload["artifactId"] = update.ArtifactID
		payload["filename"] = update.Filename
		payload["mediaType"] = update.MediaType
		if update.Size != nil {
			payload["size"] = *update.Size
		}
		payload["runId"] = update.RunID
		payload["status"] = update.Status
		return payload
	case "current_mode_update":
		// v2 folds session modes into config options.
		return nil
	default:
		return payload
	}
}

func toolCallStatusOrPending(status string) string {
	if status == "" {
		return "pending"
	}
	return status
}

// notifyV2StateUpdate emits the v2 foreground-state snapshot. It is only valid
// on a v2 connection. Once a session reports background work it carries the
// list on every snapshot; MothX lists child agents still running while the
// session foreground is idle (during active foreground work children are part
// of that work, not background).
func (s *server) notifyV2StateUpdate(sessionID, state, stopReason string, errorPayload map[string]any) error {
	update := map[string]any{"sessionUpdate": "state_update", "state": state}
	if stopReason != "" {
		update["stopReason"] = stopReason
	}
	if len(errorPayload) > 0 {
		update["error"] = errorPayload
	}
	update["background"] = s.reconcileV2Background(sessionID, state)
	return s.writeMessage(map[string]any{
		"jsonrpc": "2.0",
		"method":  "session/update",
		"params":  map[string]any{"sessionId": sessionID, "update": update},
	})
}

// reconcileV2Background returns the v2 background-work list for a session and
// reconciles Agent-owned terminal state for async bash jobs as a side effect:
// a live job's terminal is announced before it is listed, and a finished job's
// exitStatus is reported before it leaves the list.
func (s *server) reconcileV2Background(sessionID, state string) []any {
	items := []any{}
	// Async bash jobs run independently of foreground work, so they are
	// background regardless of the session's foreground state.
	items = append(items, s.backgroundTerminals(sessionID)...)
	// A child agent or a pending supervised (ESM) objective is background only
	// while the session foreground is idle; during active foreground work the
	// children and continuations are part of that work.
	if state == string(agentruntime.ForegroundIdle) {
		items = append(items, s.activeSubagentBackground(sessionID)...)
		items = append(items, s.esmBackgroundToolCall(sessionID)...)
	}
	return items
}

// esmBackgroundToolCall projects an unfinished supervised (ESM) objective as a
// synthetic background tool call. The Agent may start a tool call of its own
// for background work that has no process of its own; a runnable objective is
// scheduled work the next continuation will pick up, and a paused or blocked
// one is suspended work.
func (s *server) esmBackgroundToolCall(sessionID string) []any {
	if s == nil || s.currentSettings() == nil {
		return nil
	}
	obj, err := esm.NewStore(s.currentSettings().GetSessionDir()).Get(context.Background(), sessionID)
	if err != nil || !obj.HasObjective() || !esm.IsUnfinishedStatus(obj.Status) {
		return nil
	}
	status := "pending"
	if !obj.CanAutoRun() {
		status = "paused"
	}
	toolCallID := "esm_" + obj.ESMID
	title := "Supervised objective"
	if text := strings.TrimSpace(obj.Objective); text != "" {
		title = truncateTitle(text)
	}
	// Announce the synthetic tool call before it is listed as background work.
	_ = s.notify(sessionID, sessionUpdate{
		SessionUpdate: "tool_call_update",
		ToolCallID:    toolCallID,
		Title:         title,
		Kind:          "think",
		Status:        status,
	})
	return []any{map[string]any{"type": "tool_call", "toolCallId": toolCallID}}
}

// backgroundTerminals projects each async bash job as an Agent-owned display
// terminal and returns background items for the ones still running.
func (s *server) backgroundTerminals(sessionID string) []any {
	rt := s.sessionRuntime(sessionID)
	if rt == nil || rt.registry == nil {
		return nil
	}
	jobs := rt.registry.JobManager().ListJobs()
	items := []any{}
	prefix := sessionID + "\x00"
	cwd := s.terminalWorkDir(sessionID)
	for _, job := range jobs {
		if job == nil {
			continue
		}
		terminalID := fmt.Sprintf("term_job_%d", job.ID)
		key := prefix + terminalID
		running := !job.IsDone()
		s.mu.Lock()
		if s.jobTerminals == nil {
			s.jobTerminals = make(map[string]string)
		}
		previous := s.jobTerminals[key]
		s.mu.Unlock()
		if running {
			if previous != "running" {
				_ = s.notifyV2TerminalUpdate(sessionID, terminalID, map[string]any{
					"command": job.Command,
					"cwd":     cwd,
				})
				s.mu.Lock()
				s.jobTerminals[key] = "running"
				s.mu.Unlock()
			}
			items = append(items, map[string]any{"type": "terminal", "terminalId": terminalID})
			continue
		}
		if previous != "exited" {
			_ = s.notifyV2TerminalUpdate(sessionID, terminalID, map[string]any{
				"exitStatus": map[string]any{},
			})
			s.mu.Lock()
			s.jobTerminals[key] = "exited"
			s.mu.Unlock()
		}
	}
	return items
}

// terminalWorkDir returns the working directory projected for terminals.
func (s *server) terminalWorkDir(sessionID string) string {
	if rt := s.sessionRuntime(sessionID); rt != nil && rt.runtime != nil && rt.runtime.WorkDir != "" {
		return rt.runtime.WorkDir
	}
	return s.cwd
}

// notifyV2ReplayComplete marks the end of a requested history replay.
func (s *server) notifyV2ReplayComplete(sessionID string) error {
	return s.writeMessage(map[string]any{
		"jsonrpc": "2.0",
		"method":  "session/update",
		"params":  map[string]any{"sessionId": sessionID, "update": map[string]any{"sessionUpdate": "replay_complete"}},
	})
}

// notifyV2ToolCallContentChunk appends one streamed tool-call content item.
// Unlike a tool_call_update carrying `content` (which replaces), chunks append
// to the tool call's accumulated content in receive order.
func (s *server) notifyV2ToolCallContentChunk(sessionID, toolCallID string, item toolCallContent) error {
	contents := v2ToolCallContents([]toolCallContent{item})
	if len(contents) == 0 {
		return nil
	}
	return s.writeMessage(map[string]any{
		"jsonrpc": "2.0",
		"method":  "session/update",
		"params": map[string]any{
			"sessionId": sessionID,
			"update": map[string]any{
				"sessionUpdate": "tool_call_content_chunk",
				"toolCallId":    toolCallID,
				"content":       contents[0],
			},
		},
	})
}

// notifyV2TerminalUpdate upserts an Agent-owned display terminal. The payload
// is a partial patch keyed by terminalId.
func (s *server) notifyV2TerminalUpdate(sessionID, terminalID string, fields map[string]any) error {
	update := map[string]any{"sessionUpdate": "terminal_update", "terminalId": terminalID}
	for key, value := range fields {
		update[key] = value
	}
	return s.writeMessage(map[string]any{
		"jsonrpc": "2.0",
		"method":  "session/update",
		"params":  map[string]any{"sessionId": sessionID, "update": update},
	})
}

// notifyV2TerminalOutputChunk appends raw terminal bytes. Each chunk's data is
// independently base64-encoded and decoded separately by the Client.
func (s *server) notifyV2TerminalOutputChunk(sessionID, terminalID string, data []byte) error {
	return s.writeMessage(map[string]any{
		"jsonrpc": "2.0",
		"method":  "session/update",
		"params": map[string]any{
			"sessionId": sessionID,
			"update": map[string]any{
				"sessionUpdate": "terminal_output_chunk",
				"terminalId":    terminalID,
				"data":          base64.StdEncoding.EncodeToString(data),
			},
		},
	})
}

// notifyV2SubagentUpdate upserts a child-session association on the parent
// session. The first update for a child sessionId announces it.
func (s *server) notifyV2SubagentUpdate(parentSessionID, childSessionID string, fields map[string]any) error {
	update := map[string]any{"sessionUpdate": "subagent_update", "sessionId": childSessionID}
	for key, value := range fields {
		update[key] = value
	}
	return s.writeMessage(map[string]any{
		"jsonrpc": "2.0",
		"method":  "session/update",
		"params":  map[string]any{"sessionId": parentSessionID, "update": update},
	})
}

// projectV2Terminal maps an execute-kind tool call to an Agent-owned display
// terminal: it announces the command, streams its output, and reports the exit
// status. The terminal is display-only; the tool still runs on the Agent.
func (s *server) projectV2Terminal(sessionID, toolCallID string, args map[string]any, output string, failed bool) string {
	terminalID := "term_" + toolCallID
	command := ""
	if value, ok := args["command"].(string); ok {
		command = value
	}
	cwd := s.cwd
	if rt := s.sessionRuntime(sessionID); rt != nil && rt.runtime != nil && rt.runtime.WorkDir != "" {
		cwd = rt.runtime.WorkDir
	}
	_ = s.notifyV2TerminalUpdate(sessionID, terminalID, map[string]any{
		"command": command,
		"cwd":     cwd,
		"output":  map[string]any{"data": ""},
	})
	if output != "" {
		_ = s.notifyV2TerminalOutputChunk(sessionID, terminalID, []byte(output))
	}
	exitCode := 0
	if failed {
		exitCode = 1
	}
	_ = s.notifyV2TerminalUpdate(sessionID, terminalID, map[string]any{
		"exitStatus": map[string]any{"exitCode": exitCode},
	})
	return terminalID
}

// cancelPendingDecisions makes the Agent stop waiting for every pending
// decision of a session, as required by session/cancel and session/close.
// The client answers each request with a cancelled outcome.
func (s *server) cancelPendingDecisions(sessionID string) {
	rt := s.sessionRuntime(sessionID)
	if rt == nil || rt.decisions == nil {
		return
	}
	for _, request := range rt.decisions.Pending() {
		if request.ID == "" {
			continue
		}
		_ = s.notifyRequest(request.ID, "$/cancel_request", map[string]any{"requestId": request.ID})
	}
}

// v2PermissionRequest projects a v1-shaped permission request into the v2
// title/subject model.
func v2PermissionRequest(request requestPermissionRequest) map[string]any {
	payload := map[string]any{
		"sessionId": request.SessionID,
		"title":     request.ToolCall.Title,
		"subject": map[string]any{
			"type": "tool_call",
			"toolCall": map[string]any{
				"toolCallId": request.ToolCall.ToolCallID,
				"title":      request.ToolCall.Title,
				"status":     toolCallStatusOrPending(request.ToolCall.Status),
			},
		},
	}
	if request.ToolCall.Kind != "" {
		payload["subject"].(map[string]any)["toolCall"].(map[string]any)["kind"] = request.ToolCall.Kind
	}
	if len(request.ToolCall.RawInput) > 0 {
		payload["subject"].(map[string]any)["toolCall"].(map[string]any)["rawInput"] = request.ToolCall.RawInput
	}
	options := make([]any, 0, len(request.Options))
	for _, option := range request.Options {
		options = append(options, map[string]any{"optionId": option.OptionID, "name": option.Name, "kind": option.Kind})
	}
	payload["options"] = options
	return payload
}

// v2ConfigOptions projects the Runtime-owned config catalog into the v2
// `configId` shape.
func v2ConfigOptions(options []agentruntime.SessionConfigOption) []any {
	result := make([]any, 0, len(options))
	for _, option := range options {
		entry := map[string]any{
			"configId":     option.ID,
			"name":         option.Name,
			"type":         option.Type,
			"currentValue": option.CurrentValue,
		}
		if option.Description != "" {
			entry["description"] = option.Description
		}
		if category := v2ConfigCategory(option.Category); category != "" {
			entry["category"] = category
		}
		if len(option.Options) > 0 {
			choices := make([]any, 0, len(option.Options))
			for _, choice := range option.Options {
				choices = append(choices, map[string]any{"value": choice.Value, "name": choice.Name, "description": choice.Description})
			}
			entry["options"] = choices
		}
		result = append(result, entry)
	}
	return result
}

// v2ConfigCategory keeps custom categories compliant with the v2 naming rule
// that non-reserved categories must be underscore-prefixed.
func v2ConfigCategory(category string) string {
	switch category {
	case "mode", "model", "model_config", "thought_level", "speed":
		return category
	case "":
		return ""
	default:
		if strings.HasPrefix(category, "_") {
			return category
		}
		return "_" + category
	}
}

func v2AvailableCommands(commands []availableCommand) []any {
	result := make([]any, 0, len(commands))
	for _, command := range commands {
		entry := map[string]any{
			"type":        "command",
			"name":        strings.TrimPrefix(command.Name, "/"),
			"description": command.Description,
		}
		if hint := commandInputHint(command.Input); hint != "" {
			entry["input"] = map[string]any{"type": "text", "hint": hint}
		}
		result = append(result, entry)
	}
	return result
}

func commandInputHint(input any) string {
	object, ok := input.(map[string]any)
	if !ok {
		return ""
	}
	hint, _ := object["hint"].(string)
	return hint
}

func v2ContentBlock(block *contentBlock) map[string]any {
	if block == nil {
		return map[string]any{"type": "text", "text": ""}
	}
	switch block.Type {
	case "image", "audio":
		payload := map[string]any{"type": block.Type, "data": block.Data, "mimeType": block.MimeType}
		if block.URI != "" {
			payload["uri"] = block.URI
		}
		return payload
	case "resource_link":
		payload := map[string]any{"type": "resource_link", "name": block.Name, "uri": block.URI}
		if block.Title != "" {
			payload["title"] = block.Title
		}
		if block.Description != "" {
			payload["description"] = block.Description
		}
		if block.MimeType != "" {
			payload["mimeType"] = block.MimeType
		}
		if block.Size != nil {
			payload["size"] = *block.Size
		}
		return payload
	case "resource":
		resource := map[string]any{}
		if block.URI != "" {
			resource["uri"] = block.URI
		}
		if block.MimeType != "" {
			resource["mimeType"] = block.MimeType
		}
		if block.Data != "" {
			resource["blob"] = block.Data
		} else {
			resource["text"] = block.Text
		}
		return map[string]any{"type": "resource", "resource": resource}
	default:
		return map[string]any{"type": "text", "text": block.Text}
	}
}

func v2ToolCallContents(content any) []any {
	contents, ok := content.([]toolCallContent)
	if !ok {
		return nil
	}
	result := make([]any, 0, len(contents))
	for _, item := range contents {
		switch item.Type {
		case "diff":
			operation := "modify"
			if item.OldText == nil {
				operation = "add"
			}
			result = append(result, map[string]any{
				"type": "diff",
				"changes": []any{
					map[string]any{"operation": operation, "path": item.Path},
				},
			})
		case "terminal":
			result = append(result, map[string]any{"type": "terminal", "terminalId": item.TerminalID})
		case "content":
			if item.Content != nil {
				result = append(result, map[string]any{"type": "content", "content": v2ContentBlock(item.Content)})
			}
		default:
			result = append(result, map[string]any{"type": item.Type})
		}
	}
	return result
}

// v2PromptAcceptedResult is the v2 session/prompt response: acceptance means
// the user message was inserted, not that the turn finished.
func v2PromptAcceptedResult(messageID string) map[string]any {
	return map[string]any{"messageId": messageID}
}

// v2ErrorPayload converts a Runtime error classification into the JSON-RPC
// error object carried by an idle stopReason=error update.
func v2ErrorPayload(info agentruntime.ErrorInfo) map[string]any {
	payload := map[string]any{
		"code":    -32000,
		"message": info.Message,
	}
	if info.Message == "" {
		payload["message"] = "run failed"
	}
	if info.Code != "" {
		payload["data"] = map[string]any{
			"code":         info.Code,
			"type":         info.Type,
			"failureClass": info.FailureClass,
			"phase":        info.Phase,
		}
	}
	return payload
}

// v2IdleStopReason maps the canonical ACP v1 stop reason to the v2 vocabulary.
func v2IdleStopReason(stopReason string) string {
	switch stopReason {
	case "end_turn", "max_tokens", "max_turn_requests", "refusal", "cancelled":
		return stopReason
	default:
		return "end_turn"
	}
}

// v2SessionSetupResult builds the session/new and session/resume response for
// a v2 connection. Setup responses replace the client's option and command
// lists, so both are always included when the session has any.
func (s *server) v2SessionSetupResult(sessionID string) map[string]any {
	result := map[string]any{"sessionId": sessionID}
	if options := s.sessionConfigOptions(sessionID); len(options) > 0 {
		result["configOptions"] = v2ConfigOptions(options)
	}
	if commands := s.availableCommands(); len(commands) > 0 {
		result["availableCommands"] = v2AvailableCommands(commands)
	}
	return result
}

// sessionSetupResult selects the connection's session setup response shape.
// v1 keeps the additive modes/history/execution fields; v2 returns only the
// standard sessionId/configOptions/availableCommands payload.
func (s *server) sessionSetupResult(sessionID string, legacy newSessionResult) any {
	if !s.isV2() {
		if legacy.Execution != nil && legacy.Execution.ActiveRun != nil {
			legacy.RunPermissions = s.runPermissions(sessionID, legacy.Execution.ActiveRun.ID)
		}
		return legacy
	}
	return s.v2SessionSetupResult(sessionID)
}

// v2ResumeRequest describes the v2-only replay cursor.
type v2ResumeRequest struct {
	ReplayFrom *struct {
		Type string `json:"type"`
	} `json:"replayFrom,omitempty"`
}

// acpIdempotencyScope namespaces ACP prompt idempotency keys so they cannot
// collide with channel or API submission keys in the same session.
const acpIdempotencyScope = "acp"

// notifyDecisionBlockedState projects the v2 requires_action state when a
// decision blocks the foreground workflow.
func (s *server) notifyDecisionBlockedState(sessionID string) {
	if !s.isV2() {
		return
	}
	_ = s.notifyV2StateUpdate(sessionID, "requires_action", "", nil)
}

// notifyDecisionResolvedState returns the session to running after a decision
// resolves, but only while other work is still active and no other decision
// remains pending.
func (s *server) notifyDecisionResolvedState(sessionID string) {
	if !s.isV2() {
		return
	}
	rt := s.sessionRuntime(sessionID)
	if rt == nil || s.sessionRunID(sessionID) == "" {
		return
	}
	if rt.decisions != nil && len(rt.decisions.Pending()) > 0 {
		return
	}
	_ = s.notifyV2StateUpdate(sessionID, "running", "", nil)
}

// notifyV2CurrentState sends the resume/current-state snapshot required before
// a successful session/resume response.
func (s *server) notifyV2CurrentState(sessionID string) {
	if !s.isV2() {
		return
	}
	snapshot := s.sessionExecutionProjection(sessionID)
	if snapshot == nil {
		_ = s.notifyV2StateUpdate(sessionID, string(agentruntime.ForegroundIdle), "", nil)
		return
	}
	foreground := agentruntime.ProjectForegroundState(*snapshot, false)
	_ = s.notifyV2StateUpdate(sessionID, string(foreground.State), "", nil)
}

// replaySessionHistoryV2 replays retained conversation history as ordinary
// session/update notifications and marks the end with replay_complete.
func (s *server) replaySessionHistoryV2(sessionID string, mgr *session.Manager) error {
	if mgr == nil {
		return fmt.Errorf("session is unavailable")
	}
	state := mgr.GetReplayState()
	for index, msg := range state.Messages {
		entryID := ""
		if index < len(state.EntryIDs) {
			entryID = state.EntryIDs[index]
		}
		for _, update := range s.messageUpdates(sessionID, msg, entryID) {
			_ = s.notify(sessionID, update)
		}
	}
	return s.notifyV2ReplayComplete(sessionID)
}

// prepareV2Resume replays history when requested and sends the required
// current-state snapshot before a successful session/resume response.
func (s *server) prepareV2Resume(in resumeSessionRequest, mgr *session.Manager) *mcp.RPCError {
	if !s.isV2() {
		return nil
	}
	if in.ReplayFrom != nil && in.ReplayFrom.Type != "start" {
		return &mcp.RPCError{Code: -32602, Message: "unsupported replayFrom cursor"}
	}
	if in.ReplayFrom != nil {
		if err := s.replaySessionHistoryV2(in.SessionID, mgr); err != nil {
			return acpFailureRPCError(err, nil, agentruntime.PhasePersistence)
		}
	}
	s.notifyV2CurrentState(in.SessionID)
	return nil
}

func (r v2ResumeRequest) replayFromStart() bool {
	return r.ReplayFrom != nil && r.ReplayFrom.Type == "start"
}

func (r v2ResumeRequest) hasUnsupportedCursor() bool {
	return r.ReplayFrom != nil && r.ReplayFrom.Type != "start"
}

// v2SetConfigValue unwraps the v2 `{type,value}` payload. v1 keeps sending a
// bare string or boolean, so both shapes are accepted.
func v2SetConfigValue(raw json.RawMessage) (json.RawMessage, error) {
	trimmed := strings.TrimSpace(string(raw))
	if !strings.HasPrefix(trimmed, "{") {
		return raw, nil
	}
	var envelope struct {
		Type  string          `json:"type"`
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return nil, err
	}
	if len(envelope.Value) == 0 {
		return nil, fmt.Errorf("config value must not be empty")
	}
	return envelope.Value, nil
}

// parseV2ClientCapabilities maps the v2 `capabilities` object onto the typed
// capability model the Runtime already understands.
func parseV2ClientCapabilities(raw json.RawMessage) clientCapabilities {
	var caps clientCapabilities
	if len(raw) == 0 {
		return caps
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil {
		return caps
	}
	if authRaw, ok := object["auth"]; ok {
		var auth struct {
			Terminal *struct{} `json:"terminal"`
		}
		if json.Unmarshal(authRaw, &auth) == nil && auth.Terminal != nil {
			caps.Auth = &clientAuthCapabilities{Terminal: true}
		}
	}
	if elicitationRaw, ok := object["elicitation"]; ok {
		var elicitation struct {
			Form *struct{} `json:"form"`
			URL  *struct{} `json:"url"`
		}
		if json.Unmarshal(elicitationRaw, &elicitation) == nil && (elicitation.Form != nil || elicitation.URL != nil) {
			caps.Elicitation = &clientElicitationCapabilities{Form: elicitation.Form, URL: elicitation.URL}
		}
	}
	return caps
}

// v2AgentCapabilities builds the v2 capability tree from the same resolved
// facts the v1 projection advertises. Boolean v1 markers become presence
// objects; removed v1 fields (loadSession, list/resume/close) are omitted
// because v2 makes them baseline.
func (s *server) v2AgentCapabilities() map[string]any {
	return map[string]any{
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
	}
}

// v2InitializeResult is the v2 initialize response: role-agnostic `info` and
// `capabilities`, plus the same MothX extension bag under `_meta`.
func (s *server) v2InitializeResult(meta map[string]any, info clientInfo) map[string]any {
	return map[string]any{
		"protocolVersion": float64(2),
		"capabilities":    s.v2AgentCapabilities(),
		"info": map[string]any{
			"name":    info.Name,
			"title":   info.Title,
			"version": info.Version,
		},
		"authMethods": []any{},
		"_meta":       meta,
	}
}

// flattenV2Capabilities walks a nested v2 capability object into dotted keys.
func flattenV2Capabilities(caps map[string]any) map[string]bool {
	out := map[string]bool{}
	var walk func(prefix string, m map[string]any)
	walk = func(prefix string, m map[string]any) {
		for key, value := range m {
			path := key
			if prefix != "" {
				path = prefix + "." + key
			}
			out[path] = true
			if child, ok := value.(map[string]any); ok {
				walk(path, child)
			}
		}
	}
	walk("", caps)
	return out
}

// setAdvertisedV2Capabilities records the flattened v2 capability tree the
// Agent advertised at initialize.
func (s *server) setAdvertisedV2Capabilities(caps map[string]any) {
	flat := flattenV2Capabilities(caps)
	s.mu.Lock()
	s.advertisedV2Caps = flat
	s.mu.Unlock()
}

// v2Advertises reports whether the Agent advertised a capability path.
func (s *server) v2Advertises(path string) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.advertisedV2Caps[path]
}

// requireV2Capability rejects a capability-gated method with -32601 when the
// Agent did not advertise the capability it depends on. v1 connections are
// unaffected (their capability rules live in the v1 projection).
func (s *server) requireV2Capability(req rpcRequest, path string) bool {
	if !s.isV2() || s.v2Advertises(path) {
		return true
	}
	s.writeResponse(req.ID, nil, &mcp.RPCError{Code: -32601, Message: fmt.Sprintf("method requires the %q capability", path)})
	return false
}
