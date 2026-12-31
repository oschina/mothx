package agent

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/session"
	"github.com/oschina/mothx/internal/tools"
)

var (
	sensitiveReviewText = regexp.MustCompile(`(?i)password|passwd|secret|bearer|token|api[_ -]?key|credential|密码|密钥|口令|[A-Za-z0-9_-]{24,}`)
	reviewSecretText    = regexp.MustCompile(`(?i)\b(?:(?:password|passwd|secret|bearer|token|api[_ -]?key|credential|authorization|cookie)\s*[:=]\s*\S+|(?:basic|bearer)\s+\S+|https?://[^/\s@]+@)`)
)

// ApprovalReviewRequest is the bounded, sanitized material given to the
// independent approval review agent. It intentionally contains no file
// contents, full conversation history, or raw tool arguments beyond the operation
// needed to judge scope.
type ApprovalReviewRequest struct {
	MCPOverview   string                                   `json:"-"`
	MCPParameters string                                   `json:"-"`
	Shell         ShellAnalysis                            `json:"-"`
	ShellDialect  string                                   `json:"-"`
	Tool          string                                   `json:"tool"`
	PathAction    string                                   `json:"pathAction,omitempty"`
	GitMetadata   bool                                     `json:"gitMetadata,omitempty"`
	Remote        bool                                     `json:"remote,omitempty"`
	Operation     string                                   `json:"operation"`
	Description   string                                   `json:"description,omitempty"`
	WorkDir       string                                   `json:"workDir,omitempty"`
	Sandbox       string                                   `json:"sandbox,omitempty"`
	PriorTask     string                                   `json:"priorTask,omitempty"`
	Intent        string                                   `json:"intent"`
	Timeout       string                                   `json:"requestedTimeoutSeconds,omitempty"`
	Async         bool                                     `json:"async,omitempty"`
	Grant         string                                   `json:"grant,omitempty"`
	ChangeSummary string                                   `json:"changeSummary,omitempty"`
	PolicyDigest  string                                   `json:"-"`
	WritableDirs  [sandbox.MaxExternalWritablePaths]string `json:"-"`
}

func truncateReviewText(text string, limit int) string {
	text = strings.TrimSpace(text)
	runes := []rune(text)
	if limit > 0 && len(runes) > limit {
		text = strings.TrimSpace(string(runes[:limit]))
	}
	return text
}

func sanitizeReviewText(text string, limit int) string {
	text = reviewSecretText.ReplaceAllString(strings.TrimSpace(text), "[redacted]")
	text = sensitiveReviewText.ReplaceAllString(text, "[redacted]")
	return truncateReviewText(text, limit)
}

func sanitizeReviewOperation(text string, limit int) string {
	if !utf8.ValidString(text) || utf8.RuneCountInString(text) > limit || reviewSecretText.MatchString(text) || strings.TrimSpace(text) == "" {
		return ""
	}
	return text
}

// BashDescription bounds the executor's explanation for approval displays and review.
func BashDescription(args map[string]any) string {
	description, _ := args["description"].(string)
	return sanitizeReviewText(strings.Join(strings.Fields(description), " "), 300)
}

func approvalReviewOperation(tool string, args map[string]any) string {
	if tool == "path_access" {
		tool, _ = args["operation"].(string)
	}
	switch tool {
	case tools.ContainerTestName:
		argv, _ := args["argv"].(string)
		inputs, _ := args["inputs"].(string)
		if argv == "" || inputs == "" || sensitiveReviewText.MatchString(argv) || sensitiveReviewText.MatchString(inputs) {
			return ""
		}
		data, err := json.Marshal(args)
		if err != nil {
			return ""
		}
		return sanitizeReviewOperation(string(data), 8192)
	case tools.ReadinessToolName:
		service, _ := args["service"].(string)
		target, _ := args["target"].(string)
		if target == "" || service != sandbox.ServiceDocker && service != sandbox.ServicePodman || args["operation"] != sandbox.ReadinessQuery || args["result"] != "status" {
			return ""
		}
		return sanitizeReviewOperation(service+" readiness on "+target+" (status only)", 128)
	case "write_stdin":
		command, _ := args["command"].(string)
		text, _ := args["text"].(string)
		if sanitizeReviewOperation(command, 2048) == "" || sensitiveReviewText.MatchString(text) || reviewSecretText.MatchString(text) {
			return ""
		}
		data, err := json.Marshal(args)
		if err != nil {
			return ""
		}
		return sanitizeReviewOperation(string(data), 8192)
	case "bash", "git_access":
		command, _ := bashCommandArg(args)
		return sanitizeReviewOperation(command, 2048)
	case "read", "write", "edit", "insert", "delete":
		for _, key := range []string{"path", "file_path", "filePath"} {
			if path, ok := args[key].(string); ok && strings.TrimSpace(path) != "" {
				return sanitizeReviewOperation(path, 1024)
			}
		}
		return ""
	}
	if strings.HasPrefix(tool, "mcp_") || tool == "browser" {
		raw, err := json.Marshal(args)
		if err != nil {
			return ""
		}
		summary := sanitizeReviewText(string(raw), 1024)
		if summary == "" {
			return ""
		}
		return sanitizeReviewOperation(tool+" "+summary, 1536)
	}
	return ""
}

// Keep the snapshot comparable for post-review validation. Never forward
// schema examples, defaults, arbitrary annotations or connection settings.
func mcpReviewEvidence(target tools.Tool) (string, string) {
	info := map[string]any{"description": sanitizeReviewText(target.Description(), 512)}
	if source, ok := target.(interface {
		MCPReviewMetadata() (string, string, *bool, *bool)
	}); ok {
		server, name, readOnly, destructive := source.MCPReviewMetadata()
		info["server"] = sanitizeReviewText(server, 128)
		info["tool"] = sanitizeReviewText(name, 128)
		if readOnly != nil {
			info["readOnlyHint"] = *readOnly
		}
		if destructive != nil {
			info["destructiveHint"] = *destructive
		}
	}
	overview, _ := json.Marshal(info)
	var schema struct{ Properties map[string]json.RawMessage }
	raw := target.Parameters()
	if len(raw) > 64<<10 || json.Unmarshal(raw, &schema) != nil || schema.Properties == nil {
		return string(overview), ""
	}
	names := slices.Sorted(maps.Keys(schema.Properties))
	types := make(map[string]string)
	for _, name := range names[:min(32, len(names))] {
		var property struct{ Type string }
		if json.Unmarshal(schema.Properties[name], &property) != nil {
			continue
		}
		switch property.Type {
		case "boolean", "integer", "number", "object", "array", "string", "null":
			types[sanitizeReviewText(name, 64)] = property.Type
		}
	}
	parameters, _ := json.Marshal(map[string]any{
		"parameterTypes": types,
		"partial":        len(types) != len(names),
	})
	return string(overview), string(parameters)
}

// externalToolRequiresApproval treats MCP calls without reliable capability
// metadata as unknown risk and requires an approver for them. Read-only MCP
// resource/prompt projections and explicitly read-only browser actions stay
// available without review.
func externalToolRequiresApproval(toolName string, args map[string]any) bool {
	if strings.HasPrefix(toolName, "mcp_") {
		return !strings.Contains(toolName, "_resource_") && !strings.Contains(toolName, "_prompt_")
	}
	if toolName != "browser" {
		return false
	}
	action, _ := args["action"].(string)
	switch strings.ToLower(strings.TrimSpace(action)) {
	case "snapshot", "get_text", "get_html", "get_value", "get_attr", "get_url", "get_title",
		"is_visible", "is_enabled", "is_checked", "wait_ms", "wait_for_selector", "wait_for_text", "wait_for_url",
		"cookies_get", "screenshot":
		return false
	default:
		return true
	}
}

// approvalReviewChangeSummary gives the reviewer a bounded, redacted view of
// what file content the operation changes. It deliberately sends a short
// preview instead of the complete file body.
func approvalReviewChangeSummary(tool string, args map[string]any) string {
	switch tool {
	case "write":
		content, _ := args["content"].(string)
		return reviewContentPreview("Write content", content, 700)
	case "insert":
		content, _ := args["content"].(string)
		return reviewContentPreview("Insert content", content, 700)
	case "edit":
		editsRaw, _ := args["edits"].([]any)
		if len(editsRaw) == 0 {
			return ""
		}
		var summary strings.Builder
		fmt.Fprintf(&summary, "Replace %d text block(s)", len(editsRaw))
		for index, raw := range editsRaw {
			if index >= 3 {
				summary.WriteString("\n... additional edits omitted")
				break
			}
			edit, _ := raw.(map[string]any)
			oldText, _ := edit["oldText"].(string)
			newText, _ := edit["newText"].(string)
			fmt.Fprintf(&summary, "\n#%d replace %d chars with %d chars", index+1, utf8.RuneCountInString(oldText), utf8.RuneCountInString(newText))
			if oldText != "" {
				summary.WriteString("\n- " + sanitizeReviewText(oldText, 180))
			}
			if newText != "" {
				summary.WriteString("\n+ " + sanitizeReviewText(newText, 180))
			}
		}
		return truncateReviewText(summary.String(), 1200)
	default:
		return ""
	}
}

func reviewContentPreview(label, content string, limit int) string {
	if content == "" {
		return ""
	}
	lines := strings.Count(content, "\n") + 1
	summary := fmt.Sprintf("%s: %d lines, %d chars", label, lines, utf8.RuneCountInString(content))
	if preview := sanitizeReviewText(content, limit); preview != "" {
		summary += "\n" + preview
	}
	return summary
}

// ApprovalPolicyDigest is the per-Agent approval permission summary used to
// invalidate a pending request when the effective mode, sandbox, filesystem
// roots, approval settings or project allow rules change while it waits.
func (a *Agent) ApprovalPolicyDigest() string {
	digest, _ := a.toolPolicy("")
	return digest
}

func (a *Agent) toolPolicy(toolName string) (string, *tools.HostedCommandEnv) {
	if a == nil {
		return "", nil
	}
	var environment *tools.HostedCommandEnv
	values := []any{a.config.Mode, a.config.Allow.Snapshot()}
	if a.config.Container != nil {
		values = append(values, a.config.Container)
	}
	if a.config.Readiness != nil {
		values = append(values, a.config.Readiness)
	}
	if a.config.Settings != nil {
		values = append(values, a.config.Settings.Approval, a.config.Settings.Sandbox, a.config.Settings.DefaultMode)
	}
	if a.registry != nil {
		values = append(values, a.registry.GetWorkDir(), a.registry.GetAdditionalDirectories())
	}
	if backend := a.approvalSandbox(); backend != nil {
		values = append(values, backend.Name(), backend.Level().String(), sandbox.Capabilities(backend))
		if sandbox.Hosted(backend) {
			var err error
			environment, err = a.registry.HostedToolEnv(backend, toolName)
			if err != nil {
				return "", nil
			}
			values = append(values, environment)
		}
		if protected, ok := backend.(interface{ GitWriteProtected() bool }); ok {
			values = append(values, protected.GitWriteProtected())
		}
	}
	data, err := json.Marshal(values)
	if err != nil {
		return "", nil
	}
	return fmt.Sprintf("%x", sha256.Sum256(data)), environment
}

func (a *Agent) setReviewIntent(messages []provider.Message) {
	a.reviewIntent, a.reviewPriorTask = "", ""
	remaining := 5
	for index := len(messages) - 1; index >= 0 && remaining > 0; index-- {
		message := messages[index]
		if message.Role != "user" || message.SystemInjected {
			continue
		}
		text := reviewUserText(message.Content)
		remaining--
		if text == "" {
			return
		}
		if a.reviewIntent == "" {
			a.reviewIntent = text
			if !reviewContinuation(text) {
				return
			}
			continue
		}
		if !reviewContinuation(text) {
			if utf8.RuneCountInString(text) <= 1024 {
				a.reviewPriorTask = text
			}
			return
		}
	}
}

func reviewUserText(text string) string {
	if !utf8.ValidString(text) || utf8.RuneCountInString(text) > 4096 {
		return ""
	}
	return sanitizeReviewText(text, 4096)
}

func reviewContinuation(text string) bool {
	switch strings.ToLower(strings.TrimRight(text, " .!。！，,")) {
	case "好", "好的", "继续", "继续吧", "继续推进", "下一步", "好的，继续", "好的，下一步", "好的 下一步", "ok", "continue", "go on", "next", "next step", "proceed":
		return true
	}
	return false
}

func (request ApprovalReviewRequest) ContinuationOnly() bool {
	return reviewContinuation(request.Intent)
}

func (a *Agent) appendReviewIntent(msg provider.Message) {
	if a.reviewIntent == "" || msg.Role != "user" || msg.SystemInjected {
		return
	}
	update := reviewUserText(msg.Content)
	prior := strings.TrimSpace(a.reviewPriorTask + "\n" + a.reviewIntent)
	if update == "" || utf8.RuneCountInString(prior)+utf8.RuneCountInString(update) > 4096 {
		a.reviewIntent, a.reviewPriorTask = "", ""
		return
	}
	a.reviewIntent, a.reviewPriorTask = update, prior
}

func (a *Agent) AIReviewEnabled() bool {
	return a != nil && a.config.Mode == "agent" && a.config.Settings != nil && a.config.Settings.Approval.AIAutoReview
}

type pendingApproval struct {
	ctx      context.Context
	response chan bool
}

type approvalFeedbackKey struct{}

func (a *Agent) ApprovalFeedbackReceiver(ctx context.Context, id string) func(string) {
	a.approvalMu.Lock()
	if pending := a.pendingApprovals[id]; pending.ctx != nil {
		ctx = pending.ctx
	}
	a.approvalMu.Unlock()
	feedback, _ := ctx.Value(approvalFeedbackKey{}).(chan string)
	if feedback == nil {
		return nil
	}
	return func(message string) {
		select {
		case feedback <- message:
		default:
		}
	}
}

func (a *Agent) requestApproval(ctx context.Context, events chan<- Event, callID, name string, args map[string]any) (bool, string) {
	feedback := make(chan string, 1)
	ctx = context.WithValue(ctx, approvalFeedbackKey{}, feedback)
	if a.resolveToolApproval(ctx, events, callID, name, args) {
		return true, ""
	}
	select {
	case message := <-feedback:
		return false, "\n[approval_feedback] " + message
	default:
		return false, ""
	}
}

func (a *Agent) ApprovalResponder(manager *AgentManager, event Event) func(bool) {
	deliver := a.HandleApprovalResponse
	if manager != nil && event.AgentID != "" && event.AgentID != a.ID() {
		if target, ok := manager.Get(event.AgentID); ok {
			deliver = target.HandleApprovalResponse
		}
	}
	return func(approved bool) { deliver(event.ApprovalID, approved) }
}

func (a *Agent) ApprovalOwner(manager *AgentManager, event Event) *Agent {
	if a == nil || event.AgentID == "" || event.AgentID == a.ID() {
		return a
	}
	if manager != nil {
		target, _ := manager.Get(event.AgentID)
		if adapter, ok := target.(*AgentAdapter); ok && adapter.inner.reviewParent == a {
			return adapter.inner
		}
	}
	return nil
}

func (a *Agent) ApprovalReviewInput(id, tool string, args map[string]any) (context.Context, provider.Provider, *provider.Model, ApprovalReviewRequest, bool) {
	return a.ApprovalReviewInputContext(nil, id, tool, args)
}

func (a *Agent) ApprovalReviewInputContext(callCtx context.Context, id, tool string, args map[string]any) (context.Context, provider.Provider, *provider.Model, ApprovalReviewRequest, bool) {
	a.approvalMu.Lock()
	ctx := a.pendingApprovals[id].ctx
	a.approvalMu.Unlock()
	if ctx == nil && shellFromContext(callCtx) != nil {
		ctx = callCtx
	}
	if active := a.runCtx.Load(); ctx == nil && active != nil {
		ctx = *active
	}
	if ctx == nil || !a.AIReviewEnabled() || tool == "" || args == nil {
		return nil, nil, nil, ApprovalReviewRequest{}, false
	}
	operation := approvalReviewOperation(tool, args)
	if operation == "" {
		return nil, nil, nil, ApprovalReviewRequest{}, false
	}
	authority := a
	if a.ParentID() != "" {
		authority = a.reviewParent
		if authority == nil || !authority.AIReviewEnabled() {
			return nil, nil, nil, ApprovalReviewRequest{}, false
		}
	}
	authority.mu.RLock()
	intent, priorTask := authority.reviewIntent, authority.reviewPriorTask
	authority.mu.RUnlock()
	if intent == "" {
		return nil, nil, nil, ApprovalReviewRequest{}, false
	}
	request := ApprovalReviewRequest{Tool: tool, Operation: operation, Intent: intent, PriorTask: priorTask, PolicyDigest: a.ApprovalPolicyDigest()}
	if strings.HasPrefix(tool, "mcp_") && a.registry != nil {
		if target, ok := a.registry.Get(tool); ok {
			request.MCPOverview, request.MCPParameters = mcpReviewEvidence(target)
		}
	}
	if tool == tools.ContainerTestName {
		callID, _ := args["toolCallId"].(string)
		a.mu.RLock()
		expected := a.serviceCalls[callID]
		a.mu.RUnlock()
		if a.config.Container == nil || expected == "" || tools.ExternalArgsHash(args) != expected || args["policyDigest"] != request.PolicyDigest || args["agentId"] != string(a.ID()) || args["runId"] != a.config.RunID {
			return nil, nil, nil, ApprovalReviewRequest{}, false
		}
		request.Grant = "One test in a local container, host network, temporary copy of listed inputs. Assess the actual command, image and data transfer."
		if args["operation"] == "image inspect" {
			request.Grant = "Resolve one local image reference to its immutable ID on the bound engine."
		} else if args["operation"] != nil {
			request.Grant = "One native client query in a private directory. Compose receives only the reviewed file over stdin."
		}
	}
	if tool == tools.ReadinessToolName {
		if a.config.Readiness == nil || args["target"] != a.config.Readiness.Target || args["policyDigest"] != request.PolicyDigest || args["agentId"] != string(a.ID()) || args["runId"] != a.config.RunID {
			return nil, nil, nil, ApprovalReviewRequest{}, false
		}
		request.Grant = "One readiness check only. No container data, logs, or management access."
	}
	if request.PolicyDigest == "" {
		return nil, nil, nil, ApprovalReviewRequest{}, false
	}
	if tool == "bash" || tool == "git_access" || (tool == "path_access" && args["operation"] == "bash") {
		request.ShellDialect = tools.ShellDialect(a.approvalSandbox())
		if call := shellFromContext(ctx); call != nil && call.source == operation && call.interpreter.Dialect == request.ShellDialect {
			request.Shell = call.analysis
		}
		request.Description = BashDescription(args)
		_, request.Async = tools.BashInvocation(args)
		if seconds, ok := args["timeout"].(float64); ok {
			request.Timeout = fmt.Sprint(seconds)
		}
	}
	if tool == "bash" && args["stdin"] == true {
		request.Grant = "Open a run-bound stdin pipe. Each subsequent input and EOF needs separate approval."
	}
	if args["pty"] == true && (tool == "bash" || tool == "write_stdin") {
		request.Grant = "Local PTY with merged output and possible echo. Each line requires separate approval. No secrets or control keys."
	}
	if tool == "write" || tool == "edit" || tool == "insert" || tool == "delete" {
		request.ChangeSummary = approvalReviewChangeSummary(tool, args)
	}
	if tool == "path_access" {
		request.PathAction, _ = args["operation"].(string)
		_, request.GitMetadata = args["gitScope"]
		paths, err := tools.BashWritablePaths(args)
		if err != nil {
			return nil, nil, nil, ApprovalReviewRequest{}, false
		}
		copy(request.WritableDirs[:], paths)
		request.ChangeSummary, _ = args["changeSummary"].(string)
	}
	if tool == "git_access" || tool == "path_access" {
		grant, _ := args["reason"].(string)
		request.Grant = sanitizeReviewOperation(grant, 4096)
		if request.Grant == "" {
			return nil, nil, nil, ApprovalReviewRequest{}, false
		}
	}
	if a.registry != nil {
		workDir := a.registry.GetWorkDir()
		if directory, ok := args["workDir"].(string); ok && (tool == "bash" || tool == "path_access" || tool == "write_stdin") {
			workDir = directory
		}
		request.WorkDir = sanitizeReviewOperation(workDir, 1024)
		if request.WorkDir == "" {
			return nil, nil, nil, ApprovalReviewRequest{}, false
		}
		if tool == "write" || tool == "edit" || tool == "insert" {
			target, err := a.registry.ResolvePath(operation)
			if err != nil || sanitizeReviewOperation(target, 1024) == "" {
				return nil, nil, nil, ApprovalReviewRequest{}, false
			}
			request.Operation = target
		}
	}
	if backend := a.approvalSandbox(); backend != nil {
		request.Sandbox = backend.Level().String()
		if remote := sandbox.RemoteTarget(backend); remote != nil && tool == "bash" {
			request.Remote = true
			request.Sandbox = remote.Description()
			request.Grant = "One SSH command only. Local file edits are not synchronized."
		} else if sandbox.Hosted(backend) && remote == nil {
			request.Sandbox += " (local " + sandbox.Capabilities(backend).Hosting + ")"
		}
	}
	return ctx, a.config.Provider, a.config.Model, request, true
}

func (owner *Agent) CheckReviewPath(ctx context.Context, request ApprovalReviewRequest, path string, directory bool) bool {
	if owner == nil || owner.registry == nil || ctx.Err() != nil || request.Remote || !owner.AIReviewEnabled() || request.PolicyDigest == "" || owner.ApprovalPolicyDigest() != request.PolicyDigest {
		return false
	}
	backend, err := owner.RunSandbox()
	if err != nil || backend == nil || sandbox.RemoteTarget(backend) != nil || sandbox.Hosted(backend) {
		return false
	}
	if _, supported := backend.(interface{ CheckFileAccess(string, bool) error }); !supported {
		return false
	}
	resolved, err := owner.registry.ResolveToolPath(tools.ContextWithRunSandbox(ctx, backend), path, false)
	if err == nil {
		return resolved == path
	}
	var outside *tools.OutsideWorkspaceError
	if !errors.As(err, &outside) || request.Tool != "path_access" || owner.config.ValidateExternalPath == nil || outside.Path != path {
		return false
	}
	if directory {
		if request.PathAction != "bash" || path != request.WorkDir && !slices.Contains(request.WritableDirs[:], path) {
			return false
		}
	} else if request.PathAction == "bash" || path != request.Operation {
		return false
	}
	grant := tools.ExternalPath{Path: path, Directory: directory, Write: request.PathAction != "read"}
	return owner.validateExternalTargets(grant) == nil && grant.Bind(backend) == nil
}

type BashDecision struct {
	ExecutionBlock *ExecutionBlock
	BlockReason    string
	Required       bool
	Decided        bool
	GitAccess      bool
	LocalGit       bool
	// Compound marks a command with more than one shell segment. Prefix-based
	// allow rules must not cover a multi-command line.
	Compound bool
	// HardRisk marks requests that project allow rules and the Bash whitelist
	// must not suppress: hard high-risk commands, blacklist matches, unsafe or
	// unparseable shell forms, and dangerous redirects.
	HardRisk bool
}

type BashApprovalPolicy func(string, sandbox.Sandbox, []string) BashDecision

func prepareExternalCommand(ctx context.Context, backend sandbox.Sandbox, approval BashDecision, grant *tools.ExternalPath, args, request map[string]any) error {
	if _, yield := args["yieldTimeMs"]; yield {
		return fmt.Errorf("yieldTimeMs cannot be combined with temporary grants")
	}
	command, async := tools.BashInvocation(args)
	if _, supported := backend.(sandbox.CommandStarter); !supported || command == "" {
		return fmt.Errorf("external commands require a sandbox runner and a non-empty command")
	}
	request["reason"] = "Allow this command once with write access to external directory " + grant.Path
	if grant.WorkspaceCwd {
		request["reason"] = "Allow this command once in the current workspace at " + grant.Path
	}
	if approval.GitAccess || approval.LocalGit {
		if len(grant.AdditionalWritablePaths) != 0 {
			return fmt.Errorf("run Git metadata changes separately from multi-directory writes")
		}
		scoper, supported := backend.(interface {
			ExternalGitWriteScope(context.Context, string) (string, error)
		})
		if !supported || !approval.LocalGit || async {
			return fmt.Errorf("use synchronous git add or git commit directly at the external repository root")
		}
		scope, err := scoper.ExternalGitWriteScope(ctx, grant.Path)
		if err != nil {
			return fmt.Errorf("cannot authorize external Git metadata: %w", err)
		}
		if scope == "" {
			return fmt.Errorf("missing external Git metadata scope")
		}
		grant.GitScope = scope
		request["gitScope"] = grant.GitScope
		request["reason"] = "Allow this local Git command once in " + grant.Path + " including metadata writes to " + grant.GitScope
	} else if async {
		if ctx.Done() == nil {
			return fmt.Errorf("external background commands require a cancellable run")
		}
		grant.Async = true
		seconds := tools.ExternalJobTimeout(args).Seconds()
		args["timeout"], args["async"] = seconds, true
		request["timeout"], request["async"] = seconds, true
		request["reason"] = fmt.Sprintf("%s as a background job until run end or %.0fs, whichever comes first", request["reason"], seconds)
	}
	if len(grant.AdditionalWritablePaths) != 0 {
		paths := grant.AdditionalWritablePaths
		request["additionalWritablePaths"] = slices.Clone(paths)
		request["reason"] = fmt.Sprintf("%s; additional writable directories for this command only: %q", request["reason"], paths)
		args["additionalWritablePaths"] = slices.Clone(paths)
	}
	request["workDir"], request["command"] = grant.Path, command
	if description := BashDescription(args); description != "" {
		request["description"] = description
	}
	return nil
}

func (a *Agent) validateExternalTargets(grant tools.ExternalPath) error {
	if !grant.WorkspaceCwd {
		if err := a.config.ValidateExternalPath(grant.Path); err != nil {
			return err
		}
	}
	for _, path := range grant.AdditionalWritablePaths {
		if err := a.config.ValidateExternalPath(path); err != nil {
			return err
		}
	}
	return nil
}

func (a *Agent) prepareToolPath(ctx context.Context, ch chan<- Event, call provider.ToolCallBlock, args map[string]any, approval BashDecision) (map[string]any, *tools.ExternalPath, error) {
	key := "path"
	grant := tools.ExternalPath{Write: call.Name != "read", Directory: call.Name == "bash"}
	switch call.Name {
	case "bash":
		key = "workDir"
		paths, err := tools.BashWritablePaths(args)
		if err != nil {
			return nil, nil, err
		}
		grant.AdditionalWritablePaths = paths
	case "read", "write", "edit", "insert":
		if a.config.RunSandbox == nil || !a.sandboxed() {
			return args, nil, nil
		}
	default:
		return args, nil, nil
	}
	path, _ := args[key].(string)
	if len(grant.AdditionalWritablePaths) != 0 {
		if _, present := args[key]; !present {
			path = a.registry.GetWorkDir()
		}
		if path == "" {
			return nil, nil, fmt.Errorf("additionalWritablePaths requires a valid working directory")
		}
	}
	if path == "" {
		return args, nil, nil
	}
	backend := a.config.RunSandbox
	if backend != nil {
		ctx = tools.ContextWithRunSandbox(ctx, backend)
	}
	resolved, err := a.registry.ResolveToolPath(ctx, path, grant.Write && !grant.Directory)
	if err == nil && len(grant.AdditionalWritablePaths) == 0 && (!grant.Directory || !approval.GitAccess || resolved == a.registry.GetWorkDir()) {
		args = maps.Clone(args)
		args[key] = resolved
		return args, nil, nil
	}
	if grant.Directory && sandbox.Hosted(backend) {
		return nil, nil, fmt.Errorf("local exec-server cannot grant external command access")
	}
	if a.config.ValidateExternalPath == nil || ctx.Value(planningContextKey{}) == true {
		if err != nil {
			return nil, nil, err
		}
		return nil, nil, fmt.Errorf("this run does not allow external directory grants")
	}
	if err != nil {
		var outside *tools.OutsideWorkspaceError
		if !errors.As(err, &outside) {
			return nil, nil, err
		}
		resolved = outside.Path
	} else if len(grant.AdditionalWritablePaths) != 0 {
		grant.WorkspaceCwd = true
	}
	grant.Path = resolved
	if err := a.validateExternalTargets(grant); err != nil {
		return nil, nil, err
	}
	args = maps.Clone(args)
	args[key] = grant.Path
	request := map[string]any{
		"operation": call.Name, "path": grant.Path,
		"reason": fmt.Sprintf("Allow %s once on external file %s", call.Name, grant.Path),
	}
	if grant.Directory {
		if err := prepareExternalCommand(ctx, backend, approval, &grant, args, request); err != nil {
			return nil, nil, err
		}
	} else if grant.Write {
		request["changeSummary"] = approvalReviewChangeSummary(call.Name, args)
	}
	if err := grant.Bind(backend); err != nil {
		return nil, nil, err
	}
	grant.ArgsHash = tools.ExternalArgsHash(args)
	if grant.ArgsHash == "" {
		return nil, nil, fmt.Errorf("cannot bind external access to tool arguments")
	}
	request["argsHash"] = grant.ArgsHash
	digest := a.ApprovalPolicyDigest()
	if digest == "" {
		return nil, nil, fmt.Errorf("cannot verify external access policy")
	}
	if approved, feedback := a.requestApproval(ctx, ch, call.ID, "path_access", request); !approved {
		return nil, nil, fmt.Errorf("one-time external %s denied for %s%s", call.Name, grant.Path, feedback)
	}
	if ctx.Err() != nil || digest != a.ApprovalPolicyDigest() {
		return nil, nil, fmt.Errorf("external access approval is no longer valid")
	}
	if err := a.validateExternalTargets(grant); err != nil {
		return nil, nil, err
	}
	return args, &grant, nil
}

func (a *Agent) approvalSandbox() sandbox.Sandbox {
	if a.config.RunSandbox != nil {
		return a.config.RunSandbox
	}
	if a.config.SandboxMgr != nil {
		return a.config.SandboxMgr.GetActive()
	}
	return nil
}

func (a *Agent) sandboxed() bool {
	backend := a.approvalSandbox()
	return backend != nil && backend.Level() != sandbox.LevelNone
}

func isJobInputCall(name string, params map[string]any) bool {
	return name == "write_stdin" || name == "bash" && params["stdin"] == true
}

func (a *Agent) prepareJobInput(ctx context.Context, name string, params map[string]any, digest string) (context.Context, map[string]any, error) {
	if a.config.Mode != "agent" || digest == "" || a.config.SandboxError != nil || a.config.RunSandbox == nil || !a.isToolRegisteredForRun("write_stdin") {
		return ctx, nil, fmt.Errorf("stdin requires a sandboxed Agent run with write_stdin")
	}
	if sandbox.RunScopeFromContext(ctx) == nil || ctx.Done() == nil || ctx.Err() != nil {
		return ctx, nil, fmt.Errorf("stdin requires a live sandboxed Agent run with write_stdin")
	}
	if name == "write_stdin" {
		prepared, request, err := a.registry.JobManager().PrepareJobInput(ctx, params, string(a.ID()), digest)
		if err != nil {
			return ctx, nil, err
		}
		if text, ok := params["text"].(string); ok && (sensitiveReviewText.MatchString(text) || reviewSecretText.MatchString(text)) {
			return ctx, nil, fmt.Errorf("do not send credentials or token-like input to a job")
		}
		return prepared, request, nil
	}
	_, async := tools.BashInvocation(params)
	if _, yield := params["yieldTimeMs"]; !yield || async || !a.isToolRegisteredForRun("jobs") {
		return ctx, nil, fmt.Errorf("stdin requires yieldTimeMs and cannot be combined with async")
	}
	return tools.ContextWithJobInput(ctx, string(a.ID()), digest), maps.Clone(params), nil
}

func (a *Agent) bashDecision(toolName string, args map[string]any) BashDecision {
	var analysis ShellAnalysis
	if toolName == "bash" && a.config.AnalyzeShell != nil {
		command, _ := bashCommandArg(args)
		analysis = a.config.AnalyzeShell(command, tools.ShellDialect(a.approvalSandbox()))
	}
	return a.shellDecision(toolName, args, analysis)
}

func blockedShellCapability(feature, reason string) BashDecision {
	return BashDecision{BlockReason: reason, ExecutionBlock: &ExecutionBlock{
		Reason: "sandbox_capability_missing", Feature: feature, Recovery: "check_capabilities",
	}}
}

func (a *Agent) shellDecision(toolName string, args map[string]any, analysis ShellAnalysis) BashDecision {
	if toolName != "bash" {
		return BashDecision{}
	}
	_, yield := args["yieldTimeMs"]
	if raw, present := args["pty"]; present {
		requested, valid := raw.(bool)
		if !valid || requested && (args["stdin"] != true || !yield || !tools.JobPTYAvailable(a.config.RunSandbox)) {
			return blockedShellCapability("pty", "PTY requires local hosted PTY support, stdin=true and yieldTimeMs")
		}
	}
	if sandbox.Hosted(a.config.RunSandbox) {
		if !a.config.RunSandbox.IsAvailable() {
			return blockedShellCapability("exec-server", "exec-server unavailable; check previous effects and do not retry")
		}
		_, async := tools.BashInvocation(args)
		if async || args["additionalWritablePaths"] != nil || len(a.registry.GetAdditionalDirectories()) != 0 {
			return blockedShellCapability("workspace", "exec-server requires a single workspace and run-bound commands")
		}
		if sandbox.RemoteTarget(a.config.RunSandbox) != nil {
			for key := range args {
				switch key {
				case "command", "description", "timeout", "yieldTimeMs":
				default:
					return blockedShellCapability("ssh", "SSH uses a fixed target and workspace; only command, description, timeout and yieldTimeMs are supported")
				}
			}
		}
	}
	if yield && !a.isToolRegisteredForRun("jobs") {
		return blockedShellCapability("jobs", "yieldTimeMs requires the jobs tool in this run")
	}
	if a.config.Mode != "agent" || (a.config.BashApproval == nil && analysis == nil) {
		return BashDecision{}
	}
	command, _ := bashCommandArg(args)
	var blacklist []string
	if a.config.Settings != nil {
		blacklist = a.config.Settings.Approval.BashBlacklist
	}
	var decision BashDecision
	if analysis != nil {
		decision = analysis.Approval(a.approvalSandbox(), blacklist)
	} else {
		decision = a.config.BashApproval(command, a.approvalSandbox(), blacklist)
	}
	if decision.GitAccess && sandbox.Hosted(a.config.RunSandbox) {
		return blockedShellCapability("git_access", "exec-server does not support temporary Git access")
	}
	if decision.GitAccess && decision.BlockReason == "" {
		if _, async := tools.BashInvocation(args); async || yield {
			return blockedShellCapability("git_access", "one-time Git metadata access requires a synchronous command without yieldTimeMs")
		}
	}
	return decision
}

// NeedsApproval checks if a tool call needs user approval based on the current mode.
func (a *Agent) NeedsApproval(toolName string, args map[string]any) bool {
	return a.needsApproval(toolName, args, a.bashDecision(toolName, args))
}

type serviceApproval struct {
	engineDenied                                    bool
	frozen                                          sandbox.ContainerBackend
	argsHash                                        string
	container                                       sandbox.ContainerPlan
	runID, agentID, callID, policy, target, service string
}

func (approval *serviceApproval) request() map[string]any {
	if plan := approval.container; plan.Digest != "" {
		request := map[string]any{
			"target": plan.Target, "engine": plan.Engine, "inputs": plan.InputSummary, "plan": plan.Digest,
			"agentId": approval.agentID, "runId": approval.runID, "toolCallId": approval.callID, "policyDigest": approval.policy,
		}
		if plan.ClientOperation != "" {
			request["operation"], request["argv"] = plan.ClientOperation, plan.ClientOperation
			if plan.ClientOperation == "image inspect" {
				request["image"], request["writes"] = plan.ImageRef, "none"
			} else {
				request["workDir"], request["writes"] = "/work", "private scratch"
			}
		} else {
			request["imageId"], request["argv"] = plan.ImageID, plan.ArgvJSON
			if plan.ImageRef != "" {
				request["image"] = plan.ImageRef
			}
			request["workDir"], request["writes"], request["network"] = "/workspace", "temporary copy", "host"
		}
		return request
	}
	return map[string]any{
		"service": approval.service, "target": approval.target, "operation": sandbox.ReadinessQuery, "result": "status",
		"agentId": approval.agentID, "runId": approval.runID, "toolCallId": approval.callID, "policyDigest": approval.policy,
	}
}

func (approval *serviceApproval) valid(ctx context.Context, owner *Agent, params map[string]any) bool {
	if ctx.Err() != nil || owner.config.RunID != approval.runID || string(owner.ID()) != approval.agentID || owner.ApprovalPolicyDigest() != approval.policy {
		return false
	}
	if approval.container.Digest != "" {
		return owner.containerAllowed(ctx, params) && approval.frozen.ContainerPlan() == approval.container && tools.ExternalArgsHash(params) == approval.argsHash
	}
	return owner.readinessAllowed(params) &&
		(!sandbox.Hosted(owner.config.RunSandbox) || sandbox.RunScopeFromContext(ctx).Matches(approval.runID)) &&
		params["service"] == approval.service
}

func serviceExecutionKey(sessionID, runID, callID, name string) string {
	binding, _ := json.Marshal([]string{sessionID, runID, callID, name})
	return fmt.Sprintf("tool:%x", sha256.Sum256(binding))
}

func (a *Agent) prepareService(ctx context.Context, name, callID, turnID string, params map[string]any, digest string, recovering bool) *serviceApproval {
	if ctx.Err() != nil || recovering || callID == "" || turnID == "" || digest == "" || a.config.Session == nil {
		return nil
	}
	if name == tools.ContainerTestName {
		if !a.containerAllowed(ctx, params) {
			return nil
		}
	} else if !a.readinessAllowed(params) {
		return nil
	}
	header := a.config.Session.GetHeader()
	if header == nil || header.ID == "" || a.config.RunID == "" || sandbox.Hosted(a.config.RunSandbox) && !sandbox.RunScopeFromContext(ctx).Matches(a.config.RunID) {
		return nil
	}
	key := serviceExecutionKey(header.ID, a.config.RunID, callID, name)
	if exists, err := session.ToolExecutionExists(ctx, a.config.Session.GetSessionDir(), key); err != nil || exists {
		return nil
	}
	a.mu.Lock()
	if _, seen := a.serviceCalls[callID]; seen {
		a.mu.Unlock()
		return nil
	}
	if a.serviceCalls == nil {
		a.serviceCalls = make(map[string]string)
	}
	a.serviceCalls[callID] = ""
	approval := &serviceApproval{runID: a.config.RunID, agentID: string(a.id), callID: callID, policy: digest}
	a.mu.Unlock()
	if name == tools.ContainerTestName {
		approval.argsHash = tools.ExternalArgsHash(params)
		frozen, err := a.config.Container.Prepare(ctx, a.config.RunSandbox, params)
		if err != nil {
			approval.engineDenied = errors.Is(err, sandbox.ErrContainerDenied)
			return approval
		}
		approval.frozen = frozen
		approval.container = frozen.ContainerPlan()
		requestHash := tools.ExternalArgsHash(approval.request())
		a.mu.Lock()
		if a.config.RunID != approval.runID || a.serviceCalls == nil || ctx.Err() != nil {
			a.mu.Unlock()
			return nil
		}
		a.serviceCalls[callID] = requestHash
		a.mu.Unlock()
	} else {
		approval.target = a.config.Readiness.Target
		approval.service = params["service"].(string)
	}
	return approval
}

func (a *Agent) containerAllowed(ctx context.Context, params map[string]any) bool {
	scope := a.config.Container
	if a.config.Mode != "agent" || a.config.SandboxError != nil || !scope.Allows(params) || !sandbox.RunScopeFromContext(ctx).Matches(a.config.RunID) {
		return false
	}
	current := a.registry.ResolveContainer(a.config.RunSandbox, sandbox.Capabilities(a.config.RunSandbox))
	return current != nil && *current == *scope
}

func (a *Agent) readinessAllowed(params map[string]any) bool {
	scope := a.config.Readiness
	if scope == nil || a.config.Mode != "agent" || a.config.SandboxError != nil || !scope.Allows(params) {
		return false
	}
	current := a.registry.ResolveReadiness(a.config.RunSandbox, sandbox.Capabilities(a.config.RunSandbox))
	return current != nil && *current == *scope
}

func (a *Agent) needsApproval(toolName string, args map[string]any, approval BashDecision) bool {
	if tools.IsBoundService(toolName) {
		return true
	}
	if toolName == "bash" && sandbox.RemoteTarget(a.config.RunSandbox) != nil {
		return true
	}
	if isJobInputCall(toolName, args) {
		return true
	}
	if (toolName == "write" || toolName == "edit" || toolName == "insert") && a.config.Mode == "agent" {
		return a.config.Settings != nil &&
			a.config.Settings.Approval.ConfirmBeforeWrite != nil &&
			*a.config.Settings.Approval.ConfirmBeforeWrite
	}
	if a.config.Mode == "agent" && externalToolRequiresApproval(toolName, args) {
		return true
	}
	if toolName != "bash" {
		return false
	}
	if paths, err := tools.BashWritablePaths(args); a.config.Mode == "agent" && (err != nil || len(paths) != 0) {
		return true
	}
	if a.isBashBlacklisted(args) {
		return true
	}
	switch a.config.Mode {
	case "plan":
		// Plan mode: no tools should be executed (read-only tools don't need approval)
		return false
	case "agent":
		if approval.Decided {
			if !approval.Required {
				return false
			}
			if !approval.HardRisk && !approval.Compound && (a.isBashProjectAllowed(args) || a.isBashWhitelisted(args)) {
				return false
			}
			return true
		}
		// Agent mode: project allow rules and settings whitelists can skip approval.
		if a.isBashProjectAllowed(args) {
			return false
		}
		return !a.isBashWhitelisted(args)
	case "yolo", "os":
		// YOLO and OS modes: allow bash unless explicitly blacklisted above.
		return false
	default:
		return false
	}
}

func (a *Agent) isBashProjectAllowed(args map[string]any) bool {
	if a.config.Allow == nil {
		return false
	}
	command, ok := bashCommandArg(args)
	if !ok {
		return false
	}
	return a.config.Allow.MatchBashCommand(command)
}

func (a *Agent) isBashWhitelisted(args map[string]any) bool {
	if a.config.Settings == nil {
		return false
	}
	command, ok := bashCommandArg(args)
	if !ok {
		return false
	}
	for _, prefix := range a.config.Settings.Approval.BashWhitelist {
		if strings.HasPrefix(command, prefix) {
			return true
		}
	}
	return false
}

func (a *Agent) isBashBlacklisted(args map[string]any) bool {
	if a.config.Settings == nil {
		return false
	}
	command, ok := bashCommandArg(args)
	if !ok {
		return false
	}
	for _, prefix := range a.config.Settings.Approval.BashBlacklist {
		if strings.HasPrefix(command, prefix) {
			return true
		}
	}
	return false
}

func BashApprovalOnce(args map[string]any) bool {
	return args["approvalOnce"] == true || args["stdin"] == true || args["pty"] == true || args["sshTarget"] != nil || args["sshScope"] != nil
}

func RememberableBashCommand(toolName string, args map[string]any) string {
	if toolName != "bash" || BashApprovalOnce(args) {
		return ""
	}
	command, _ := bashCommandArg(args)
	return command
}

func bashCommandArg(args map[string]any) (string, bool) {
	for _, key := range []string{"command", "cmd"} {
		command, ok := args[key].(string)
		if !ok {
			continue
		}
		command = strings.TrimSpace(command)
		if command != "" {
			return command, true
		}
	}
	return "", false
}

// RequestApproval sends an approval request and waits for the user's response.
// It has no context-bounded cancellation and is kept for callers that only have
// an event channel; new callers inside the loop use RequestToolApproval with
// the run context so a cancelled run can unblock the wait.
func (a *Agent) RequestApproval(ch chan<- Event, toolName string, args map[string]any) bool {
	return a.RequestToolApproval(context.Background(), ch, "", toolName, args)
}

// RequestToolApproval sends an approval request that retains the provider
// call identity, allowing a durable server runtime to match a decision after
// recovery without confusing concurrent function calls.
//
// The approval ID embeds the Agent ID so decision registries keyed by ID
// (TUI/WebUI/ACP durable decision records) stay unique when several agents of
// one run raise their own first approval. Per-instance counters alone would
// collide ("approval-1" from a lead and from each sub-agent).
func (a *Agent) RequestToolApproval(ctx context.Context, ch chan<- Event, toolCallID, toolName string, args map[string]any) bool {
	if ctx == nil {
		ctx = context.Background()
	}
	a.approvalMu.Lock()
	a.approvalCounter++
	approvalID := fmt.Sprintf("approval-%s-%d-%s", a.id, a.approvalCounter, session.GenerateID())
	responseCh := make(chan bool, 1)
	a.pendingApprovals[approvalID] = pendingApproval{ctx: ctx, response: responseCh}
	a.approvalMu.Unlock()

	// Send approval request event. It goes through the context-aware send so a
	// cancelled run stops here instead of parking on a full channel whose
	// consumer already stopped reading (the cancellation select below would never
	// be reached).
	a.sendEvent(ch, Event{
		Type:         EventToolApprovalRequest,
		ToolCallID:   toolCallID,
		ApprovalID:   approvalID,
		ApprovalTool: toolName,
		Shell:        shellFromContext(ctx).display(),
		ApprovalArgs: args,
	})

	// Wait for response, abort, or run cancellation. Watching ctx.Done() is what
	// lets a cancelled run finish: without it a child agent parked in an approval
	// prompt never returns, the parent's tool batch never completes, and the run
	// can never write a terminal state.
	select {
	case approved := <-responseCh:
		return approved
	case <-a.abort:
		a.dropPendingApproval(approvalID)
		return false
	case <-ctx.Done():
		a.dropPendingApproval(approvalID)
		return false
	}
}

func (a *Agent) dropPendingApproval(approvalID string) {
	a.approvalMu.Lock()
	delete(a.pendingApprovals, approvalID)
	a.approvalMu.Unlock()
}

// HandleApprovalResponse processes the user's approval response.
func (a *Agent) HandleApprovalResponse(approvalID string, approved bool) {
	a.approvalMu.Lock()
	defer a.approvalMu.Unlock()

	if pending, ok := a.pendingApprovals[approvalID]; ok {
		pending.response <- approved
		delete(a.pendingApprovals, approvalID)
	}
}

// RequestQuestion sends a question request and waits for the user's answer.
// It returns an empty string when the agent is aborted or the context is
// canceled, so unattended runtimes (e.g. channel sessions) never block a run
// forever on an answer that cannot arrive.
func (a *Agent) RequestQuestion(ctx context.Context, ch chan<- Event, question string, options []string, context string) string {
	a.questionMu.Lock()
	a.questionCounter++
	// The question ID embeds the Agent ID for the same reason as approval IDs:
	// decision registries keyed by ID must stay unique across the agents of one
	// run.
	questionID := fmt.Sprintf("question-%s-%d", a.id, a.questionCounter)
	responseCh := make(chan string, 1)
	a.pendingQuestions[questionID] = responseCh
	a.questionMu.Unlock()

	// The question request follows the same context-aware send contract as the
	// approval request: a cancelled run must not park on an undeliverable event
	// before it can honor ctx.Done below.
	a.sendEvent(ch, Event{
		Type:            EventQuestionRequest,
		QuestionID:      questionID,
		QuestionText:    question,
		QuestionOptions: options,
		QuestionContext: context,
	})

	select {
	case answer := <-responseCh:
		return answer
	case <-a.abort:
		a.questionMu.Lock()
		delete(a.pendingQuestions, questionID)
		a.questionMu.Unlock()
		return ""
	case <-ctx.Done():
		a.questionMu.Lock()
		delete(a.pendingQuestions, questionID)
		a.questionMu.Unlock()
		return ""
	}
}

// HandleQuestionResponse processes the user's answer to a question. It keeps the
// silent contract for protocol adapters (an unknown or already resolved ID is
// ignored); callers that answer on another agent's behalf must use
// DeliverQuestionAnswer so they never report a false success.
func (a *Agent) HandleQuestionResponse(questionID string, answer string) {
	a.DeliverQuestionAnswer(questionID, answer)
}

// DeliverQuestionAnswer resolves a pending question and reports whether the
// answer was actually delivered. Callers that answer on someone else's behalf
// (subagent_answer routing a member's question to its lead) use the result to
// distinguish a delivered answer from a question that was already resolved,
// expired, or never existed — reporting success there would tell the lead a
// blocked member had been unblocked when it was not.
func (a *Agent) DeliverQuestionAnswer(questionID string, answer string) bool {
	if a == nil || questionID == "" {
		return false
	}
	a.questionMu.Lock()
	defer a.questionMu.Unlock()
	ch, ok := a.pendingQuestions[questionID]
	if !ok {
		return false
	}
	ch <- answer
	delete(a.pendingQuestions, questionID)
	return true
}

// AskQuestion implements the tools.QuestionAsker interface.
// It gets the event channel from the context and delegates to RequestQuestion.
func (a *Agent) AskQuestion(ctx context.Context, question string, options []string, explanation string) string {
	eventCh, ok := EventChanFromContext(ctx)
	if !ok {
		return ""
	}
	return a.RequestQuestion(ctx, eventCh, question, options, explanation)
}
