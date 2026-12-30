package agentruntime

import (
	"context"
	"errors"
	"fmt"
	"strings"

	agentpkg "github.com/oschina/mothx/agent"
	"github.com/oschina/mothx/internal/agent"
	titlepkg "github.com/oschina/mothx/internal/ai/title"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/session"
	"github.com/oschina/mothx/internal/tools"
)

const (
	sessionTitleAgentID            = agentpkg.AgentID("session-title")
	sessionTitleAgentMaxIterations = 6
)

// SessionTitleOptions supplies the resources captured for the user turn that
// starts the title request. The Runtime owns the transient title subagent,
// durable persistence, and the no-overwrite rule; adapters only decide when a
// newly received user message makes the best-effort request and project the
// result.
type SessionTitleOptions struct {
	Provider provider.Provider
	Model    *provider.Model
	// ThinkingLevel and MaxTokens are copied from the main Agent. MaxTokensSet
	// must be true when MaxTokens is the main Agent's resolved effective value
	// (including an explicit zero), so the title subagent uses it verbatim.
	ThinkingLevel provider.ThinkingLevel
	MaxTokens     int
	MaxTokensSet  bool
	// Conversation optionally supplies the canonical conversation snapshot for
	// a title request started when the first user message is admitted, before
	// the Run's own admission has refreshed the Manager transcript. Empty uses
	// the Manager's current messages.
	Conversation []provider.Message
	// OnTitle runs after the generated title is durable. It is a projection
	// hook only and must not persist or normalize the title itself.
	OnTitle func(string)
}

// GenerateSessionTitle creates and persists one automatic title for a titleless
// session. It is safe to call when every new user message is admitted: an
// existing title is never overwritten, and only one title subagent may be in
// flight per SessionRuntime. Native-title providers are skipped because Agent
// Core requests their title in-band on the first model request.
//
// Generation runs in a transient Agent with no session manager, so its
// messages, reasoning, and tool results are never persisted. Its registry is
// restricted to read, ls, and the in-memory set_title tool. A title is accepted
// only when the subagent calls set_title; assistant text is not a title output
// channel. Thinking level and max tokens come from the main Agent.
//
// A cancelled context never performs the durable write, so Runtime shutdown
// cannot leave a late title entry behind. A failed or tool-less attempt leaves
// the session untitled for a later retry instead of storing the first user
// message as if it were AI-generated.
func (r *SessionRuntime) GenerateSessionTitle(ctx context.Context, opts SessionTitleOptions) (string, error) {
	if r == nil {
		return "", fmt.Errorf("agent runtime is nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	r.mu.RLock()
	closed := r.closed
	manager := r.Manager
	registry := r.Registry
	runtimeProvider := r.Provider
	runtimeProviderName := r.ProviderName
	runtimeModel := r.Model
	runtimeThinking := r.ThinkingLevel
	settings := r.resourceSettings
	r.mu.RUnlock()
	if closed {
		return "", fmt.Errorf("agent runtime is closed")
	}
	if manager == nil {
		return "", fmt.Errorf("session manager is unavailable")
	}
	if registry == nil {
		return "", fmt.Errorf("session tool registry is unavailable")
	}

	titleProvider := opts.Provider
	if titleProvider == nil {
		titleProvider = runtimeProvider
	}
	model := opts.Model
	if model == nil {
		model = runtimeModel
	}
	if titleProvider == nil {
		return "", fmt.Errorf("title provider is unavailable")
	}
	if model == nil {
		return "", fmt.Errorf("title model is unavailable")
	}
	if native, ok := titleProvider.(provider.NativeTitleProvider); ok && native.SupportsNativeTitle() {
		// Native-title endpoints answer the title in-band during the first model
		// request. The independent generator must not duplicate that path.
		return "", nil
	}
	thinkingLevel := opts.ThinkingLevel
	if thinkingLevel == "" {
		thinkingLevel = runtimeThinking
	}
	conversation := opts.Conversation
	if len(conversation) == 0 {
		conversation = manager.GetMessages()
	}

	if existing, err := currentSessionTitle(manager); err != nil {
		return "", err
	} else if existing != "" {
		return "", nil
	}

	r.titleMu.Lock()
	if r.titleGenerating {
		r.titleMu.Unlock()
		return "", nil
	}
	generationCtx, cancel := context.WithCancel(ctx)
	r.titleGenerating = true
	r.titleCancel = cancel
	r.titleMu.Unlock()
	defer func() {
		cancel()
		r.titleMu.Lock()
		r.titleGenerating = false
		r.titleCancel = nil
		r.titleMu.Unlock()
	}()

	// Close may cancel the attempt while the provider request is in flight.
	if err := generationCtx.Err(); err != nil {
		return "", err
	}
	name, err := r.runSessionTitleAgent(generationCtx, sessionTitleAgentInput{
		provider:      titleProvider,
		providerName:  runtimeProviderName,
		model:         model,
		settings:      settings,
		registry:      registry,
		thinkingLevel: thinkingLevel,
		maxTokens:     opts.MaxTokens,
		maxTokensSet:  opts.MaxTokensSet,
		conversation:  conversation,
	})
	if err != nil {
		return "", fmt.Errorf("generate session title: %w", err)
	}
	if err := generationCtx.Err(); err != nil {
		return "", err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return "", fmt.Errorf("title subagent did not set a title")
	}

	if err := r.ensureOpen(); err != nil {
		return "", err
	}
	written, err := PersistGeneratedSessionTitle(generationCtx, manager, name)
	if err != nil || !written {
		return "", err
	}
	if opts.OnTitle != nil {
		opts.OnTitle(name)
	}
	return name, nil
}

// PersistGeneratedSessionTitle performs the final no-overwrite check and write
// for an automatic title. A title requested when the first user message arrives
// may finish while the session's own Run is still active: that write travels
// under the execution lease this process already holds for the Run, which is
// the same fenced transcript write the Run's own entries use. It never borrows
// an admission, mutation or other process's reservation. An idle session still
// takes the short mutation reservation so its check and write stay atomic
// against concurrent manual renames. If another owner is running the session,
// a later admitted user message can try again.
func PersistGeneratedSessionTitle(ctx context.Context, manager *session.Manager, name string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if manager == nil {
		return false, fmt.Errorf("session manager is unavailable")
	}
	header := manager.GetHeader()
	if header == nil || header.ID == "" {
		return false, fmt.Errorf("session ID is unavailable")
	}
	sessionDir := manager.GetSessionDir()
	if !heldExecutionLeaseForTitleWrite(sessionDir, header.ID) {
		guard, err := session.AcquireMutation(sessionDir, header.ID)
		if errors.Is(err, session.ErrRuntimeLeaseBusy) || errors.Is(err, session.ErrSessionRunActive) {
			// The session may have become this process's active Run between the
			// lease probe and the reservation attempt.
			if !heldExecutionLeaseForTitleWrite(sessionDir, header.ID) {
				return false, nil
			}
		} else if err != nil {
			return false, fmt.Errorf("reserve session for title: %w", err)
		} else {
			defer guard.Release()
		}
	}
	if existing, err := currentSessionTitle(manager); err != nil || existing != "" {
		return false, err
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	if _, err := manager.AppendSessionTitle(name, "auto"); err != nil {
		return false, fmt.Errorf("persist session title: %w", err)
	}
	return true, nil
}

// heldExecutionLeaseForTitleWrite reports whether this process already holds
// the execution lease for the session's active Run. Only execution authority
// carries the title write through; admission, mutation, fork and recovery
// reservations do not authorize a detached title write.
func heldExecutionLeaseForTitleWrite(sessionDir, sessionID string) bool {
	if sessionDir == "" || sessionID == "" {
		return false
	}
	binding, lostCh, holding := session.HeldRuntimeLeaseBinding(sessionDir, sessionID)
	if !holding || titleLeaseLost(lostCh) {
		return false
	}
	switch binding.Purpose {
	case session.RuntimeLeasePurposeExecution, session.RuntimeLeasePurposeLegacyRun:
		return true
	default:
		return false
	}
}

func titleLeaseLost(lostCh <-chan struct{}) bool {
	if lostCh == nil {
		return false
	}
	select {
	case <-lostCh:
		return true
	default:
		return false
	}
}

type sessionTitleAgentInput struct {
	provider      provider.Provider
	providerName  string
	model         *provider.Model
	settings      *config.Settings
	registry      *tools.Registry
	thinkingLevel provider.ThinkingLevel
	maxTokens     int
	maxTokensSet  bool
	conversation  []provider.Message
}

func (r *SessionRuntime) runSessionTitleAgent(ctx context.Context, input sessionTitleAgentInput) (string, error) {
	titleTool := newSessionTitleTool()
	registry := tools.NewRegistry(input.registry.GetWorkDir(), input.registry.GetSandbox())
	registry.Register(tools.NewReadTool(registry))
	registry.Register(tools.NewLsTool(registry))
	registry.Register(titleTool)

	titleAgent, err := r.BuildTransientAgent(registry, AgentBuildOptions{
		ID:             sessionTitleAgentID,
		Provider:       input.provider,
		ProviderName:   input.providerName,
		Model:          input.model,
		Settings:       input.settings,
		Mode:           ModeYolo,
		ThinkingLevel:  input.thinkingLevel,
		MaxTokens:      input.maxTokens,
		MaxTokensSet:   input.maxTokensSet,
		ExtraContext:   sessionTitleAgentInstructions,
		MaxIterations:  sessionTitleAgentMaxIterations,
		AuxiliaryRole:  true,
		MinimalContext: true,
	})
	if err != nil {
		return "", fmt.Errorf("build title subagent: %w", err)
	}

	messages := titlepkg.Conversation(input.conversation)
	if len(messages) == 0 {
		return "", fmt.Errorf("conversation has no titleable messages")
	}
	messages = append(messages, provider.NewUserMessage(sessionTitleAgentPrompt))

	terminal := false
	var runErr error
	for event := range titleAgent.RunWithMessages(ctx, messages) {
		switch event.Type {
		case agent.EventError:
			if runErr == nil {
				runErr = event.Error
			}
		case agent.EventRunFinished:
			terminal = true
			if !event.Status.IsSuccessful() {
				if event.Error != nil {
					return "", event.Error
				}
				return "", fmt.Errorf("title subagent finished with status %s", event.Status)
			}
		}
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if !terminal {
		return "", fmt.Errorf("title subagent event stream closed without a terminal result")
	}
	if runErr != nil {
		return "", runErr
	}
	name, ok := titleTool.value()
	if !ok {
		return "", fmt.Errorf("title subagent did not call %s", sessionTitleToolName)
	}
	return name, nil
}

const sessionTitleAgentInstructions = `You are a small, transient session-title subagent.

Your only objective is to name the conversation. The conversation is already provided in your message history. You may use read and ls only when a referenced project file or directory is necessary to understand the topic. You cannot edit files, run commands, or persist conversation content.

The title must be concise, plain text, in the user's language, and at most 50 characters. Decide the title, then call set_title exactly once. The tool call is the only accepted title output: do not answer with the title as plain text, and do not explain your choice.`

const sessionTitleAgentPrompt = `Create the session title now. Use read or ls only if the conversation cannot be named accurately without inspecting a referenced path. Call set_title exactly once with the final title, then stop.`

// currentSessionTitle reads both the Manager projection and the durable
// session title. A read failure fails closed: an optional title request must
// not risk overwriting a title whose state cannot be established.
func currentSessionTitle(manager *session.Manager) (string, error) {
	if manager == nil {
		return "", fmt.Errorf("session manager is unavailable")
	}
	if info, ok := manager.GetLatestSessionInfo(); ok && strings.TrimSpace(info.Name) != "" {
		return strings.TrimSpace(info.Name), nil
	}
	header := manager.GetHeader()
	if header == nil || strings.TrimSpace(header.ID) == "" {
		return "", nil
	}
	name, _, err := session.LatestSessionTitle(manager.GetSessionDir(), header.ID)
	if err != nil {
		return "", fmt.Errorf("read session title: %w", err)
	}
	return strings.TrimSpace(name), nil
}
