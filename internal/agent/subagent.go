package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"

	"time"

	agentpkg "github.com/oschina/mothx/agent"
	"github.com/oschina/mothx/internal/config"
	ctxpkg "github.com/oschina/mothx/internal/context"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/tools"
)

// SubAgentSpawnTool creates and starts a sub-agent.
type SubAgentSpawnTool struct {
	manager *AgentManager
}

// parseWorktreeRequest interprets the sub-agent worktree parameter. It accepts a
// boolean (true = create with a derived name) or a string ("true" = create, a
// name = create named, ""/"false"/"none"/"off" = inherit the parent workspace).
func parseWorktreeRequest(value any) *WorktreeSpec {
	switch v := value.(type) {
	case bool:
		if v {
			return &WorktreeSpec{}
		}
	case string:
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "", "false", "none", "off":
			return nil
		case "true":
			return &WorktreeSpec{}
		default:
			return &WorktreeSpec{Name: strings.TrimSpace(v)}
		}
	}
	return nil
}

// NewSubAgentSpawnTool creates a new subagent_spawn tool.
func NewSubAgentSpawnTool(m *AgentManager) *SubAgentSpawnTool {
	return &SubAgentSpawnTool{manager: m}
}

func recordLocalChildTerminal(manager *AgentManager, child agentpkg.Agent, parentRunID, status string) {
	if status == MemberStatusDone {
		status = string(agentpkg.TaskSuccess)
	}
	if err := manager.RecordLocalChildRun(child, parentRunID, status); err != nil {
		log.Printf("[agent] record local child %s history: %v", child.ID(), err)
	}
}

func stringSliceParam(value any) []string {
	items, ok := value.([]any)
	if !ok {
		if values, ok := value.([]string); ok {
			return append([]string(nil), values...)
		}
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if text, ok := item.(string); ok {
			out = append(out, text)
		}
	}
	return out
}

func nonEmptyStringParams(value any) []string {
	values := stringSliceParam(value)
	out := make([]string, 0, len(values))
	for _, item := range values {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func (t *SubAgentSpawnTool) Name() string { return "subagent_spawn" }
func (t *SubAgentSpawnTool) Description() string {
	return "Create and start a bounded local sub-agent task. Returns a handle for status/result polling."
}
func (t *SubAgentSpawnTool) PromptSnippet() string {
	return "Create a bounded sub-agent task for independent work"
}
func (t *SubAgentSpawnTool) PromptGuidelines() []string {
	return []string{
		"Use subagent_spawn only for independent subtasks with clear scope, expected output, and stop conditions",
		"Spawn multiple sub-agents in parallel for independent investigation or review work, then reconcile their results in the main agent",
		"Use subagent_status to poll results and verify important claims before acting on them",
		"Use subagent_destroy to clean up finished sub-agents",
		"When an expert team roster is present in the system prompt, dispatch members by their id via the member parameter instead of restating personas in the task",
	}
}

func (t *SubAgentSpawnTool) Parameters() json.RawMessage {
	return json.RawMessage(`{
		"type": "object",
		"properties": {
			"task": {"type": "string", "description": "Focused task for the sub-agent, including scope, relevant paths/context, expected artifact, and stop conditions"},
			"member": {"type": "string", "description": "Member definition id from the bound expert team roster (see system prompt roster). Resolves the member persona and capability overrides."},
			"mode": {"type": "string", "enum": ["plan", "agent", "yolo", "os"], "description": "Sub-agent execution mode. Defaults to the parent mode (fallback: agent). An agent request under yolo inherits yolo, subject to member capability limits."},
			"work_dir": {"type": "string", "description": "Working directory for the sub-agent (defaults to the parent workspace)"},
			"worktree": {"type": "string", "description": "Run this sub-agent in its own isolated git worktree. Pass \"true\" to create one, or a worktree name. Defaults to inheriting the parent workspace."},
			"tools": {"type": "array", "items": {"type": "string"}, "description": "Allowed tools (empty = all)"},
			"max_iterations": {"type": "integer", "default": 100, "description": "Maximum iterations"},
			"system_prompt_extra": {"type": "string", "description": "Extra context for the sub-agent"}
		},
		"required": ["task"]
	}`)
}

func (t *SubAgentSpawnTool) Execute(ctx context.Context, params map[string]any) (tools.ToolResult, error) {
	if t.manager == nil {
		return tools.ToolResult{}, fmt.Errorf("agent manager is not initialized")
	}
	task, _ := params["task"].(string)
	task = strings.TrimSpace(task)
	if task == "" {
		return tools.ToolResult{}, fmt.Errorf("task is required")
	}

	// Resolve the optional expert-team member. The roster registry is
	// installed by the runtime assembly layer; without a binding the member
	// parameter is a tool error rather than a silent fallback.
	memberID, _ := params["member"].(string)
	memberID = strings.TrimSpace(memberID)
	var memberDef *MemberDef
	if memberID != "" {
		if t.manager == nil || t.manager.Members == nil {
			return tools.ToolResult{}, fmt.Errorf("no expert team is bound to this session")
		}
		def, ok := t.manager.Members.Get(memberID)
		if !ok {
			return tools.ToolResult{}, fmt.Errorf("unknown member %q; known members: %v", memberID, t.manager.Members.IDs())
		}
		memberDef = def
	}

	// A named member's declaration is a capability ceiling, not a convenient
	// default a lead can replace. Resolve the requested mode against both the
	// parent/session mode and the member declaration before creating the child.
	// In particular, a plan parent must never obtain a yolo child through a
	// member declaration or an explicit tool argument.
	parentMode, _ := ParentModeFromContext(ctx)
	requestedMode, _ := params["mode"].(string)
	if parentMode == "yolo" && requestedMode == "agent" {
		requestedMode = ""
	}
	mode := requestedMode
	if memberDef != nil {
		var err error
		mode, err = resolveMemberMode(parentMode, requestedMode, memberDef)
		if err != nil {
			return tools.ToolResult{}, err
		}
	} else if mode == "" {
		// Preserve the pre-existing generic-subagent inheritance behavior.
		mode = parentMode
	}

	workDir, _ := params["work_dir"].(string)
	if memberDef != nil && memberDef.WorkDir != "" {
		if strings.TrimSpace(workDir) != "" && workDir != memberDef.WorkDir {
			return tools.ToolResult{}, fmt.Errorf("member %q work_dir is fixed to %q", memberID, memberDef.WorkDir)
		}
		workDir = memberDef.WorkDir
	} else if strings.TrimSpace(workDir) == "" {
		workDir, _ = WorkDirFromContext(ctx)
	}

	worktreeReq := parseWorktreeRequest(params["worktree"])
	if memberDef != nil && memberDef.Worktree {
		if memberDef.WorkDir != "" {
			return tools.ToolResult{}, fmt.Errorf("member %q declares both work_dir and worktree", memberID)
		}
		if worktreeReq == nil {
			worktreeReq = &WorktreeSpec{}
		}
	}

	maxIter := 0
	maxIterSet := false
	if v, ok := params["max_iterations"].(float64); ok && v > 0 {
		maxIter = int(v)
		maxIterSet = true
	}
	if memberDef != nil && memberDef.MaxIterations > 0 {
		if !maxIterSet || maxIter > memberDef.MaxIterations {
			maxIter = memberDef.MaxIterations
		}
		maxIterSet = true
	}
	if !maxIterSet {
		maxIter = 100
	}

	extra, _ := params["system_prompt_extra"].(string)
	if memberDef != nil && memberDef.Prompt != "" {
		if extra != "" {
			extra = memberDef.Prompt + "\n\n" + extra
		} else {
			extra = memberDef.Prompt
		}
	}

	var toolFilter []string
	if ts, ok := params["tools"].([]any); ok {
		for _, tt := range ts {
			if s, ok := tt.(string); ok {
				toolFilter = append(toolFilter, s)
			}
		}
	}
	if memberDef != nil && len(memberDef.Tools) > 0 {
		toolFilter = restrictMemberTools(toolFilter, memberDef.Tools)
		if len(toolFilter) == 0 {
			return tools.ToolResult{}, fmt.Errorf("requested tools are outside member %q's allowed tools", memberID)
		}
	}

	memberDisplayName, memberEmoji, memberRole := "", "", ""
	if memberDef != nil {
		memberDisplayName = memberDef.DisplayName
		memberEmoji = memberDef.Emoji
		memberRole = memberDef.Role
	}

	// Extract parent agent ID from context (injected by executeTool)
	parentID, _ := AgentIDFromContext(ctx)
	options := AgentOptions{
		ParentID:          parentID,
		MemberID:          memberID,
		ExpertID:          t.manager.ExpertID,
		MemberDisplayName: memberDisplayName,
		MemberEmoji:       memberEmoji,
		MemberRole:        memberRole,
		Mode:              mode,
		WorkDir:           workDir,
		Worktree:          worktreeReq,
		Tools:             toolFilter,
		SystemPromptExtra: extra,
		MaxIterations:     maxIter,
	}
	a, err := t.manager.Create(options)
	if err != nil {
		return tools.ToolResult{}, fmt.Errorf("create sub-agent: %w", err)
	}
	if err := t.manager.submitLocalTurn(ctx, a.ID(), buildSubAgentTask(task)); err != nil {
		_ = t.manager.Destroy(a.ID())
		return tools.ToolResult{}, err
	}

	result := map[string]any{
		"handle": string(a.ID()),
		"status": "running",
	}
	result["timeout"] = DefaultSubAgentPolicy().TimeoutPerAgent.String()
	data, _ := json.Marshal(result)
	return tools.NewTextToolResult(string(data)), nil
}

// resolveMemberMode intersects a named member's requested mode with the
// parent mode and its declared capability. The modes are deliberately not a
// simple numeric hierarchy: OS mode exposes only bash but grants yolo-style
// execution, so it must not be treated as a harmless restriction of agent or
// yolo. The table therefore permits only monotonic, well-defined reductions.
func resolveMemberMode(parentMode, requestedMode string, member *MemberDef) (string, error) {
	parentMode = strings.TrimSpace(parentMode)
	if parentMode == "" {
		parentMode = config.DefaultExecutionMode
	}
	mode := parentMode
	if member != nil && strings.TrimSpace(member.Mode) != "" {
		declared := strings.TrimSpace(member.Mode)
		if modeWithinCapability(declared, mode) {
			mode = declared
		}
	}
	requestedMode = strings.TrimSpace(requestedMode)
	if requestedMode == "" {
		return mode, nil
	}
	if !modeWithinCapability(requestedMode, mode) {
		return "", fmt.Errorf("requested mode %q exceeds member/session capability %q", requestedMode, mode)
	}
	return requestedMode, nil
}

// modeWithinCapability reports whether candidate can be run without granting
// more capability than cap. Keeping OS separate is intentional: bash-only OS
// mode can still execute arbitrary commands outside the sandbox.
func modeWithinCapability(candidate, cap string) bool {
	switch cap {
	case "plan":
		return candidate == "plan"
	case "agent":
		return candidate == "agent" || candidate == "plan"
	case "yolo":
		return candidate == "yolo" || candidate == "agent" || candidate == "plan"
	case "os":
		return candidate == "os" || candidate == "plan"
	default:
		return false
	}
}

// restrictMemberTools returns the requested subset of a member's declared
// tools. An empty request retains the declaration; unknown or broader tool
// names are simply excluded so an LLM cannot turn a restrictive persona into
// an all-tools child by supplying a different list.
func restrictMemberTools(requested, allowed []string) []string {
	if len(allowed) == 0 {
		return requested
	}
	if len(requested) == 0 {
		return append([]string(nil), allowed...)
	}
	allowedSet := make(map[string]struct{}, len(allowed))
	for _, name := range allowed {
		allowedSet[name] = struct{}{}
	}
	result := make([]string, 0, len(requested))
	seen := make(map[string]struct{}, len(requested))
	for _, name := range requested {
		if _, ok := allowedSet[name]; !ok {
			continue
		}
		if _, duplicate := seen[name]; duplicate {
			continue
		}
		seen[name] = struct{}{}
		result = append(result, name)
	}
	return result
}

// forwardMemberQuestion routes a member's question to the lead instead of the
// human. It projects the request on the parent stream (so adapters can render
// "member asks the lead") and queues it in the session mailbox, which is what
// actually wakes the lead. The member keeps waiting for subagent_answer.
func forwardMemberQuestion(ctx context.Context, manager *AgentManager, parentEventCh chan<- Event, childID agentpkg.AgentID, e agentpkg.Event, meta *ChildEventMeta) {
	if parentEventCh != nil {
		ev := Event{
			Type:            EventQuestionRequest,
			AgentID:         childID,
			QuestionID:      e.QuestionID,
			QuestionText:    e.QuestionText,
			QuestionOptions: append([]string(nil), e.QuestionOptions...),
			QuestionContext: e.QuestionContext,
		}
		if meta != nil {
			ev.MemberID = meta.MemberID
			ev.ExpertID = meta.ExpertID
			ev.MemberDisplayName = meta.MemberDisplayName
			ev.MemberEmoji = meta.MemberEmoji
			ev.MemberRole = meta.MemberRole
		}
		_ = sendParentEvent(ctx, parentEventCh, ev)
	}
	if manager == nil {
		return
	}
	if manager.Mailbox == nil {
		// No expert team is bound, so the manager has no lead mailbox: the question
		// is only projected on the parent stream and nobody can answer it. Report
		// the miss instead of letting the member block silently until its own
		// timeout. Binding a team (or installing the session mailbox) is the fix.
		log.Printf("[agent] member %s asked question %s but the session has no lead mailbox; the member cannot be answered", childID, e.QuestionID)
	}
	displayName := ""
	if meta != nil {
		displayName = meta.MemberDisplayName
	}
	manager.NotifyMemberQuestion(string(childID), displayName, e.QuestionID, e.QuestionText, e.QuestionOptions)
}

func sendParentEvent(ctx context.Context, ch chan<- Event, ev Event) (ok bool) {
	if sink, ok := eventSinkFromContext(ctx); ok {
		return sink.send(ctx, ev)
	}
	// Fallback (no sink in context): the recover catches the data-race
	// send-on-closed panic. Callers should not rely on this path for
	// correctness of terminal child events.
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[agent] sendParentEvent recovered from panic: %v (event type=%d)", r, ev.Type)
			ok = false
		}
	}()
	select {
	case ch <- ev:
		return true
	case <-ctx.Done():
		return false
	}
}

// ChildEventMeta carries optional expert-team metadata for forwarded child
// events. The zero value adds no metadata, keeping existing call sites
// behavior-identical.
type ChildEventMeta struct {
	MemberID          string
	ExpertID          string
	MemberDisplayName string
	MemberEmoji       string
	MemberRole        string
}

// ForwardChildAgentEvent forwards child-agent activity to the parent event
// stream so frontends can render background progress without mixing child
// output into the main transcript. The optional meta attaches expert-team
// member/expert identity to the projected event.
func ForwardChildAgentEvent(ctx context.Context, ch chan<- Event, childID agentpkg.AgentID, e agentpkg.Event, meta ...ChildEventMeta) bool {
	if ch == nil {
		return false
	}
	ev := Event{
		Type:          EventType(e.Type),
		AgentID:       childID,
		TextDelta:     e.TextDelta,
		ThinkDelta:    e.ThinkDelta,
		ToolCallID:    e.ToolCallID,
		ToolCall:      toolCallFromPublic(e.ToolCall),
		ToolName:      e.ToolName,
		ToolArgs:      e.ToolArgs,
		ToolResult:    e.ToolResult,
		ToolError:     e.ToolError,
		StatusMessage: e.StatusMessage,
		Done:          e.Done,
		StopReason:    e.StopReason,
		Error:         e.Error,
		Status:        TaskStatus(e.Status),
		// Plan/usage/approval projections are additive: existing consumers that
		// ignore them keep their behavior, while external-child streams keep the
		// canonical metadata the Runtime produced.
		Plan:           taskPlanFromPublic(e.Plan),
		Usage:          usageFromPublic(e.Usage),
		ContextUsage:   contextUsageFromPublic(e.ContextUsage),
		ApprovalID:     e.ApprovalID,
		ApprovalTool:   e.ApprovalTool,
		ApprovalArgs:   e.ApprovalArgs,
		ApprovalResult: e.ApprovalResult,
	}
	if len(meta) > 0 {
		ev.MemberID = meta[0].MemberID
		ev.ExpertID = meta[0].ExpertID
		ev.MemberDisplayName = meta[0].MemberDisplayName
		ev.MemberEmoji = meta[0].MemberEmoji
		ev.MemberRole = meta[0].MemberRole
	}
	// Tool result images ride along so adapters projecting child tool events
	// on the parent stream keep their image content blocks.
	for _, image := range e.ToolImages {
		ev.ToolImages = append(ev.ToolImages, ToolImage{MimeType: image.MimeType, Data: image.Data})
	}
	if ev.ToolCallID == "" && ev.ToolCall != nil {
		ev.ToolCallID = ev.ToolCall.ID
	}
	if ev.ToolName == "" && e.ToolCall != nil {
		ev.ToolName = e.ToolCall.Name
	}
	switch e.Type {
	case agentpkg.EventTextDelta,
		agentpkg.EventThinkDelta,
		agentpkg.EventToolCall,
		agentpkg.EventToolExecutionStart,
		agentpkg.EventToolExecutionEnd,
		agentpkg.EventToolResult,
		agentpkg.EventPlanUpdate,
		agentpkg.EventUsage,
		agentpkg.EventToolApprovalResponse,
		agentpkg.EventToolApprovalRequest,
		agentpkg.EventStatus,
		agentpkg.EventDone,
		agentpkg.EventError,
		agentpkg.EventRunFinished:
		return sendParentEvent(ctx, ch, ev)
	default:
		return false
	}
}

func taskPlanFromPublic(plan *agentpkg.TaskPlan) *tools.TaskPlan {
	if plan == nil {
		return nil
	}
	steps := make([]tools.PlanStep, 0, len(plan.Steps))
	for _, step := range plan.Steps {
		steps = append(steps, tools.PlanStep{Title: step.Title, Status: step.Status})
	}
	return &tools.TaskPlan{Title: plan.Title, Steps: steps, Note: plan.Note}
}

func usageFromPublic(usage *agentpkg.Usage) *provider.Usage {
	if usage == nil {
		return nil
	}
	return &provider.Usage{
		Input: usage.InputTokens, Output: usage.OutputTokens,
		CacheRead: usage.CacheRead, CacheWrite: usage.CacheWrite, TotalTokens: usage.TotalTokens,
	}
}

func contextUsageFromPublic(usage *agentpkg.ContextUsage) *ctxpkg.ContextUsage {
	if usage == nil {
		return nil
	}
	return &ctxpkg.ContextUsage{
		TotalTokens: usage.TotalTokens, Input: usage.Input,
		CacheRead: usage.CacheRead, CacheWrite: usage.CacheWrite,
		ContextWindow: usage.ContextWindow, Percent: usage.Percent,
	}
}

// SubAgentStatusTool queries sub-agent status and results.
type SubAgentStatusTool struct {
	manager *AgentManager
}

func NewSubAgentStatusTool(m *AgentManager) *SubAgentStatusTool {
	return &SubAgentStatusTool{manager: m}
}

func (t *SubAgentStatusTool) Name() string { return "subagent_status" }
func (t *SubAgentStatusTool) Description() string {
	return "Query the status and results of a sub-agent."
}
func (t *SubAgentStatusTool) PromptSnippet() string      { return "Check sub-agent status and get results" }
func (t *SubAgentStatusTool) PromptGuidelines() []string { return nil }

func (t *SubAgentStatusTool) Parameters() json.RawMessage {
	return json.RawMessage(`{
		"type": "object",
		"properties": {
			"handle": {"type": "string", "description": "The sub-agent handle ID"}
		},
		"required": ["handle"]
	}`)
}

func (t *SubAgentStatusTool) Execute(ctx context.Context, params map[string]any) (tools.ToolResult, error) {
	handle, _ := params["handle"].(string)
	if handle == "" {
		return tools.ToolResult{}, fmt.Errorf("handle is required")
	}

	st, statusOK := t.manager.Status(agentpkg.AgentID(handle))
	a, agentOK := t.manager.Get(agentpkg.AgentID(handle))
	if !statusOK && !agentOK {
		return tools.ToolResult{}, fmt.Errorf("sub-agent %q not found", handle)
	}

	status := st.State
	if status == "" {
		status = "unknown"
	}
	lastResponse := st.Result
	messageCount := 0
	if agentOK {
		messages := a.GetMessages()
		messageCount = len(messages)
	}
	if lastResponse == "" && agentOK {
		lastResponse = lastAssistantResponse(a)
	}

	result := map[string]any{
		"handle":        handle,
		"status":        status,
		"message_count": messageCount,
	}
	if lastResponse != "" {
		result["last_response"] = lastResponse
	}
	if st.StopReason != "" {
		result["stop_reason"] = st.StopReason
	}
	if st.Error != "" {
		result["error"] = st.Error
	}
	if !st.UpdatedAt.IsZero() {
		result["updated_at"] = st.UpdatedAt.Format(time.RFC3339)
	}

	data, _ := json.Marshal(result)
	return tools.NewTextToolResult(string(data)), nil
}

// SubAgentSendTool sends a follow-up message to a running sub-agent.
type SubAgentSendTool struct {
	manager *AgentManager
}

func NewSubAgentSendTool(m *AgentManager) *SubAgentSendTool {
	return &SubAgentSendTool{manager: m}
}

func (t *SubAgentSendTool) Name() string { return "subagent_send" }
func (t *SubAgentSendTool) Description() string {
	return "Queue a follow-up message for a sub-agent. Messages for one handle run in arrival order after its current turn finishes."
}
func (t *SubAgentSendTool) PromptSnippet() string {
	return "Send follow-up instructions to a sub-agent"
}
func (t *SubAgentSendTool) PromptGuidelines() []string { return nil }

func (t *SubAgentSendTool) Parameters() json.RawMessage {
	return json.RawMessage(`{
		"type": "object",
		"properties": {
			"handle": {"type": "string", "description": "The sub-agent handle ID"},
			"message": {"type": "string", "description": "The follow-up message"}
		},
		"required": ["handle", "message"]
	}`)
}

func (t *SubAgentSendTool) Execute(ctx context.Context, params map[string]any) (tools.ToolResult, error) {
	handle, _ := params["handle"].(string)
	message, _ := params["message"].(string)
	if handle == "" || message == "" {
		return tools.ToolResult{}, fmt.Errorf("handle and message are required")
	}

	if err := t.manager.submitLocalTurn(ctx, agentpkg.AgentID(handle), message); err != nil {
		return tools.ToolResult{}, err
	}

	return tools.NewTextToolResult(fmt.Sprintf(`{"handle":%q,"status":"message_sent"}`, handle)), nil
}

type localChildTurn struct {
	parent     context.Context
	events     chan<- Event
	runID      string
	message    string
	stopReason string
	pending    []*localChildTurn
}

func (m *AgentManager) submitLocalTurn(ctx context.Context, id agentpkg.AgentID, message string) error {
	parent, ok := ParentRunContextFromContext(ctx)
	if !ok || parent == nil {
		parent = context.Background()
	}
	if sink, ok := eventSinkFromContext(ctx); ok {
		parent = contextWithEventSink(parent, sink)
	}
	events, _ := EventChanFromContext(ctx)
	runID, _ := ParentRunIDFromContext(ctx)
	turn := &localChildTurn{parent: parent, events: events, runID: runID, message: message}
	m.mu.Lock()
	defer m.mu.Unlock()
	child, ok := m.agents[id]
	if !ok {
		return fmt.Errorf("sub-agent %q not found", id)
	}
	if err := parent.Err(); err != nil {
		return err
	}
	if active := m.turns[id]; active != nil {
		active.pending = append(active.pending, turn)
	} else {
		m.startLocalTurnLocked(child, turn)
	}
	return nil
}

func (m *AgentManager) startLocalTurnLocked(child agentpkg.Agent, turn *localChildTurn) {
	id := child.ID()
	ctx, cancel := context.WithTimeout(turn.parent, DefaultSubAgentPolicy().TimeoutPerAgent)
	m.turns[id] = turn
	m.cancels[id] = cancel
	m.beginLocalTurnLocked(id)
	st := m.statuses[id]
	go func() {
		defer cancel()
		state, err := m.runLocalTurn(ctx, child, turn, st)
		m.finishLocalTurn(ctx, child, turn, st, state, err)
	}()
}

func (m *AgentManager) runLocalTurn(ctx context.Context, child agentpkg.Agent, turn *localChildTurn, st ManagedAgentStatus) (string, error) {
	id := child.ID()
	meta := ChildEventMeta{MemberID: st.MemberID, ExpertID: st.ExpertID, MemberDisplayName: st.MemberDisplayName, MemberEmoji: st.MemberEmoji, MemberRole: st.MemberRole}
	state := MemberStatusIncomplete
	var err error
	terminal := false
	if ctx.Err() == nil {
		for event := range child.Run(ctx, turn.message) {
			ForwardChildAgentEvent(ctx, turn.events, id, event, meta)
			if event.Type == agentpkg.EventQuestionRequest {
				forwardMemberQuestion(ctx, m, turn.events, id, event, &meta)
			}
			if terminal {
				continue
			}
			switch event.Type {
			case agentpkg.EventRunFinished:
				turn.stopReason = event.StopReason
				state = string(event.Status)
				if state == string(agentpkg.TaskSuccess) || state == "" {
					state = MemberStatusDone
				}
			case agentpkg.EventDone:
				state = MemberStatusDone
			case agentpkg.EventError:
				state = MemberStatusError
			default:
				continue
			}
			terminal, err = true, event.Error
		}
	}
	if !terminal && ctx.Err() != nil {
		state, err = MemberStatusCanceled, ctx.Err()
	}
	return state, err
}

func (m *AgentManager) finishLocalTurn(ctx context.Context, child agentpkg.Agent, turn *localChildTurn, st ManagedAgentStatus, state string, err error) {
	id := child.ID()
	err = normalizeSubAgentRunError(id, ctx, err)
	payload := memberTerminalPayload(err, child)
	m.mu.Lock()
	if m.turns[id] != turn {
		m.mu.Unlock()
		recordLocalChildTerminal(m, child, turn.runID, MemberStatusCanceled)
		return
	}
	st.State, st.UpdatedAt = state, time.Now()
	st.StopReason = turn.stopReason
	if state == MemberStatusDone || (state == MemberStatusIncomplete && turn.stopReason == "max_iterations") {
		st.Result = payload
	} else if err != nil {
		st.Error = err.Error()
	}
	m.statuses[id] = st
	m.mu.Unlock()
	m.fireTerminalStatuses([]ManagedAgentStatus{st})
	recordLocalChildTerminal(m, child, turn.runID, state)
	m.Mailbox.Enqueue(MemberCompletion{Handle: string(id), MemberID: st.MemberID, DisplayName: st.MemberDisplayName, Status: state, StopReason: turn.stopReason, Payload: payload, Wake: true})
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.turns[id] != turn {
		return
	}
	delete(m.turns, id)
	delete(m.cancels, id)
	for index, next := range turn.pending {
		if next.parent.Err() == nil {
			next.pending = turn.pending[index+1:]
			m.startLocalTurnLocked(child, next)
			break
		}
	}
}

func normalizeSubAgentRunError(id agentpkg.AgentID, runCtx context.Context, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(runCtx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return fmt.Errorf("sub-agent %s timed out after 30 minutes; the parent agent will continue. Check subagent_status for partial results", id)
	}
	if errors.Is(runCtx.Err(), context.Canceled) || errors.Is(err, context.Canceled) {
		return fmt.Errorf("sub-agent %s stopped before completion; the parent agent will continue", id)
	}
	return err
}

func buildSubAgentTask(task string) string {
	task = strings.TrimSpace(task)
	return fmt.Sprintf(`Delegated task:
%s

Execute this task precisely. When done, structure your final response using this format:

Result: <the direct answer or completed change>
Evidence: <files inspected, commands run, test outputs — summarized>
Changes: <files modified with brief description, or "None">
Risks: <assumptions, uncertainty, follow-up needed, or "None">
`, task)
}

func lastAssistantResponse(a agentpkg.Agent) string {
	messages := a.GetMessages()
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == agentpkg.RoleUser && !messages[i].SystemInjected {
			break
		}
		if messages[i].Role == agentpkg.RoleAssistant {
			if messages[i].Content != "" {
				return messages[i].Content
			}
			var sb strings.Builder
			for _, block := range messages[i].Contents {
				if block.Type == "text" && block.Text != "" {
					sb.WriteString(block.Text)
				}
			}
			if sb.Len() > 0 {
				return sb.String()
			}
		}
	}
	return ""
}

// SubAgentAnswerTool answers a blocking question a running member asked the
// lead. The question is delivered as a [MEMBER_QUESTION] steering message (or a
// subagent_wait pending entry with status "question"); the member stays blocked
// until this tool resolves it.
type SubAgentAnswerTool struct {
	manager *AgentManager
}

func NewSubAgentAnswerTool(m *AgentManager) *SubAgentAnswerTool {
	return &SubAgentAnswerTool{manager: m}
}

func (t *SubAgentAnswerTool) Name() string { return "subagent_answer" }
func (t *SubAgentAnswerTool) Description() string {
	return "Answer a question a running sub-agent asked you (the lead). Use the member handle and question_id from the [MEMBER_QUESTION] message; the member unblocks and continues its task."
}
func (t *SubAgentAnswerTool) PromptSnippet() string {
	return "Answer a member's blocking question so it can continue"
}
func (t *SubAgentAnswerTool) PromptGuidelines() []string {
	return []string{
		"When a [MEMBER_QUESTION] message or a subagent_wait entry with status \"question\" appears, answer it with subagent_answer instead of ignoring it",
		"Pass the exact question_id from the message; use the member handle as the target",
	}
}

func (t *SubAgentAnswerTool) Parameters() json.RawMessage {
	return json.RawMessage(`{
		"type": "object",
		"properties": {
			"handle": {"type": "string", "description": "The sub-agent handle ID that asked the question"},
			"question_id": {"type": "string", "description": "The question_id from the [MEMBER_QUESTION] message"},
			"answer": {"type": "string", "description": "The answer for the member to continue with"}
		},
		"required": ["handle", "question_id", "answer"]
	}`)
}

func (t *SubAgentAnswerTool) Execute(ctx context.Context, params map[string]any) (tools.ToolResult, error) {
	handle, _ := params["handle"].(string)
	questionID, _ := params["question_id"].(string)
	answer, _ := params["answer"].(string)
	if strings.TrimSpace(handle) == "" || strings.TrimSpace(questionID) == "" || strings.TrimSpace(answer) == "" {
		return tools.ToolResult{}, fmt.Errorf("handle, question_id and answer are required")
	}
	if t.manager == nil {
		return tools.ToolResult{}, fmt.Errorf("sub-agent manager is not available")
	}
	target, ok := t.manager.Get(agentpkg.AgentID(handle))
	if !ok {
		return tools.ToolResult{}, fmt.Errorf("sub-agent %q not found", handle)
	}
	handler, ok := target.(agentpkg.QuestionHandler)
	if !ok {
		return tools.ToolResult{}, fmt.Errorf("sub-agent %q does not accept answers", handle)
	}
	// HandleQuestionResponse ignores unknown IDs, so report the miss instead of a
	// false success: a lead that believes a blocked member was unblocked may end
	// its run while the member keeps waiting for an answer that never arrives.
	if deliverer, ok := target.(interface{ DeliverQuestionAnswer(string, string) bool }); ok {
		if !deliverer.DeliverQuestionAnswer(questionID, answer) {
			return tools.ToolResult{}, fmt.Errorf("question %s is not pending on %s: it was already answered, expired, or never belonged to that member", questionID, handle)
		}
		return tools.NewTextToolResult(fmt.Sprintf("Answered %s's question %s.", handle, questionID)), nil
	}
	handler.HandleQuestionResponse(questionID, answer)
	return tools.NewTextToolResult(fmt.Sprintf("Answered %s's question %s.", handle, questionID)), nil
}

// memberTerminalPayload returns the error text for a failed/canceled/incomplete
// run, falling back to the partial assistant response when the run produced no
// error text.
func memberTerminalPayload(runErr error, a agentpkg.Agent) string {
	if runErr != nil {
		return runErr.Error()
	}
	return lastAssistantResponse(a)
}

// SubAgentDestroyTool destroys a sub-agent and releases resources.
type SubAgentDestroyTool struct {
	manager *AgentManager
}

func NewSubAgentDestroyTool(m *AgentManager) *SubAgentDestroyTool {
	return &SubAgentDestroyTool{manager: m}
}

func (t *SubAgentDestroyTool) Name() string { return "subagent_destroy" }
func (t *SubAgentDestroyTool) Description() string {
	return "Destroy a sub-agent and release resources."
}
func (t *SubAgentDestroyTool) PromptSnippet() string      { return "Destroy a finished sub-agent" }
func (t *SubAgentDestroyTool) PromptGuidelines() []string { return nil }

func (t *SubAgentDestroyTool) Parameters() json.RawMessage {
	return json.RawMessage(`{
		"type": "object",
		"properties": {
			"handle": {"type": "string", "description": "The sub-agent handle ID"}
		},
		"required": ["handle"]
	}`)
}

func (t *SubAgentDestroyTool) Execute(ctx context.Context, params map[string]any) (tools.ToolResult, error) {
	handle, _ := params["handle"].(string)
	if handle == "" {
		return tools.ToolResult{}, fmt.Errorf("handle is required")
	}

	if err := t.manager.Destroy(agentpkg.AgentID(handle)); err != nil {
		return tools.ToolResult{}, fmt.Errorf("destroy sub-agent: %w", err)
	}

	return tools.NewTextToolResult(fmt.Sprintf(`{"handle":%q,"status":"destroyed"}`, handle)), nil
}

// SubAgentPolicy defines security constraints for sub-agents.
type SubAgentPolicy struct {
	MaxChildren     int           // Maximum number of sub-agents (default 5)
	AllowedModes    []string      // Allowed modes for sub-agents (default ["plan", "agent", "yolo", "os"])
	InheritSandbox  bool          // Inherit parent's sandbox (default true)
	TimeoutPerAgent time.Duration // Per-agent timeout (default 30min)
	TotalTimeout    time.Duration // Total timeout for all sub-agents (default 30min)
}

// DefaultSubAgentPolicy returns the default policy.
func DefaultSubAgentPolicy() SubAgentPolicy {
	return SubAgentPolicy{
		MaxChildren:     5,
		AllowedModes:    []string{"plan", "agent", "yolo", "os"},
		InheritSandbox:  true,
		TimeoutPerAgent: 30 * time.Minute,
		TotalTimeout:    30 * time.Minute,
	}
}

// Validate checks if a sub-agent creation request is allowed.
func (p *SubAgentPolicy) Validate(parentID string, mode string, currentChildCount int) error {
	if parentID == "" {
		return nil
	}
	if currentChildCount >= p.MaxChildren {
		return fmt.Errorf("maximum %d sub-agents allowed", p.MaxChildren)
	}
	allowed := false
	for _, m := range p.AllowedModes {
		if m == mode {
			allowed = true
			break
		}
	}
	if !allowed {
		return fmt.Errorf("mode %q is not allowed for sub-agents; allowed: %v", mode, p.AllowedModes)
	}
	return nil
}
