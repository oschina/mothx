package agentruntime

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/session"
)

func LatestPlanVersion(manager *session.Manager, execution *ExecutionRuntime) string {
	return latestPlanMessage(manager, execution).PlanVersion
}

func latestPlanMessage(manager *session.Manager, execution *ExecutionRuntime) provider.Message {
	if manager == nil {
		return provider.Message{}
	}
	recent := manager.RecentMessagesUntil(func(provider.Message) bool { return true })
	if execution != nil {
		header := manager.GetHeader()
		execution.mu.Lock()
		defer execution.mu.Unlock()
		run := execution.durable
		if run != nil && header != nil && run.SessionID == header.ID && execution.finished &&
			execution.state == RunStateCompleted && run.AssistantMessage != nil &&
			(len(recent) == 0 || recent[0].Timestamp.Before(run.AssistantMessage.Timestamp)) {
			return *run.AssistantMessage
		}
	}
	if len(recent) == 0 || recent[0].Role != "assistant" {
		return provider.Message{}
	}
	return recent[0]
}

func planningText(message provider.Message) string {
	parts := []string{message.Content}
	for _, block := range message.Contents {
		if block.Type == "text" {
			parts = append(parts, block.Text)
		}
	}
	return strings.TrimSpace(strings.Join(parts, "\n"))
}

func planPolicy(cfg agent.Config, backend sandbox.Sandbox) string {
	values := []any{cfg.Mode, cfg.MultiAgent, cfg.Workflows, cfg.Allow.Snapshot()}
	if cfg.Session != nil {
		if header := cfg.Session.GetHeader(); header != nil {
			values = append(values, header.ID, header.Cwd, header.ChannelType, header.ExpertID)
		}
		if dirs, ok := cfg.Session.GetLatestAdditionalDirectories(); ok {
			values = append(values, dirs.Directories)
		}
	}
	if backend != nil {
		values = append(values, backend.Name(), backend.Level())
	}
	if cfg.Settings != nil {
		values = append(values, cfg.Settings.Sandbox, cfg.Settings.Approval)
	}
	data, err := json.Marshal(values)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func planningHistory(messages []provider.Message, manager *session.Manager, background bool) []provider.Message {
	stop := func(message provider.Message) bool {
		return message.Role == "assistant" && message.PlanVersion != "" ||
			message.Role == "user" && IsPlanningRequest(planningText(message))
	}
	if manager != nil && !background {
		return manager.RecentMessagesUntil(func(message provider.Message) bool {
			return stop(message) && (message.Role != "user" || !strings.HasPrefix(planningText(message), "/plan execute"))
		})
	}
	var recent []provider.Message
	for index := len(messages) - 1; index >= 0; index-- {
		message := messages[index]
		if message.SystemInjected || message.Role == "toolResult" {
			continue
		}
		recent = append(recent, message)
		if stop(message) && !strings.HasPrefix(planningText(message), "/plan execute") {
			break
		}
	}
	return recent
}

func (opts *PolicySnapshotOptions) submissionPlan(mode string) (agent.PlanningTurn, string) {
	submission := opts.Submission
	if submission == nil {
		return agent.PlanningTurn{}, opts.PlanningVersion
	}
	cfg := agent.Config{Mode: mode, Allow: submission.Allow, Settings: opts.Settings, MultiAgent: submission.MultiAgent, Workflows: submission.Workflows}
	if runtime := submission.Runtime; runtime != nil {
		runtime.mu.RLock()
		cfg.Session = runtime.Manager
		cfg.MultiAgent = cfg.MultiAgent || runtime.Expert != nil && runtime.Expert.Team
		manager, enabled := runtime.SandboxMgr, runtime.SandboxEnabled
		if opts.Registry != nil {
			opts.Backend = opts.Registry.GetSandbox()
		}
		runtime.mu.RUnlock()
		if submission.Agent != nil {
			opts.Backend, opts.SandboxErr = submission.Agent.RunSandbox()
		} else if opts.Registry != nil && opts.Settings != nil {
			directory := opts.Registry.GetWorkDir()
			opts.Backend, opts.SandboxErr = runtime.resolveRunSandbox(mode, directory, opts.Settings, manager, opts.Backend, enabled)
			if submission.RunID != "" && !submission.Background {
				opts.admission = &admittedPolicy{
					runtime: runtime, session: cfg.Session, registry: opts.Registry, runID: submission.RunID, directory: directory, mode: mode,
					settings: *opts.Settings, allow: submission.Allow, backend: opts.Backend, failure: opts.SandboxErr,
				}
			}
		}
	}
	previous := latestPlanMessage(cfg.Session, submission.Execution)
	recent := []provider.Message{previous}
	if previous.PlanVersion == "" {
		recent = planningHistory(nil, cfg.Session, false)
	}
	turn := resolvePlanningTurn(strings.TrimSpace(submission.Text), recent, cfg, opts.Backend, !submission.Background, previous.PlanVersion)
	return turn, previous.PlanVersion
}

func planningRequest(messages []provider.Message, cfg agent.Config, backend sandbox.Sandbox, background bool) agent.PlanningTurn {
	var current provider.Message
	for index := len(messages) - 1; index >= 0; index-- {
		if messages[index].Role == "user" && !messages[index].SystemInjected {
			current = messages[index]
			break
		}
	}
	input := planningText(current)
	recent := planningHistory(messages, cfg.Session, background)
	latest := len(recent) > 0 && recent[0].Role == "user" && planningText(recent[0]) == input
	if latest {
		recent = recent[1:]
	}
	var precedingVersion string
	if len(messages) >= 2 {
		precedingVersion = messages[len(messages)-2].PlanVersion
	}
	canConfirm := latest && !background && len(messages) > 0 && !messages[len(messages)-1].SystemInjected
	turn := resolvePlanningTurn(input, recent, cfg, backend, canConfirm, precedingVersion)
	if background || turn.Policy == "" {
		return turn
	}
	if cfg.Mode == ModeOS {
		turn.Prompt += "\n\nNo read-only shell is available. Use only existing context and disclose this limitation."
	}
	turn.Version = session.GenerateID()
	label := "Read-only plan · Execute `%s` · Discuss `/plan continue` · Exit `/plan end`"
	if strings.IndexFunc(input, func(char rune) bool { return unicode.Is(unicode.Han, char) }) >= 0 {
		label = "只读规划 · 执行 `%s` · 继续讨论 `/plan continue` · 结束 `/plan end`"
	}
	turn.Footer = fmt.Sprintf("\n\n"+label, "/plan execute "+turn.Version)
	return turn
}

func resolvePlanningTurn(input string, recent []provider.Message, cfg agent.Config, backend sandbox.Sandbox, canConfirm bool, precedingVersion string) agent.PlanningTurn {
	var previous provider.Message
	active := false
	for index, message := range recent {
		if message.Role == "assistant" && message.PlanVersion != "" {
			previous = message
			active = true
			break
		}
		if message.Role == "user" {
			text := planningText(message)
			if text == "/plan end" {
				break
			}
			if strings.HasPrefix(text, "/plan execute") {
				if index+1 < len(recent) && recent[index+1].PlanVersion != "" && text == "/plan execute "+recent[index+1].PlanVersion {
					break
				}
				continue
			}
			if IsPlanningRequest(text) {
				active = true
				break
			}
		}
	}
	if !active && !IsPlanningRequest(input) {
		return agent.PlanningTurn{}
	}
	turn := agent.PlanningTurn{ReadOnly: true}
	if input == "/plan end" {
		turn.Prompt = "\n\nPlanning has ended. Only acknowledge the exit. Do not perform any work."
		return turn
	}
	policy := planPolicy(cfg, backend)
	if fields := strings.Fields(input); len(fields) >= 2 && fields[0] == "/plan" && fields[1] == "execute" {
		if !active || previous.PlanVersion == "" || len(recent) == 0 || recent[0].PlanVersion != previous.PlanVersion ||
			input != "/plan execute "+previous.PlanVersion || !canConfirm || cfg.Mode == ModePlan {
			turn.Prompt = "\n\nThis plan confirmation is stale or unavailable. Explain that nothing was executed. Ask the user to review a fresh plan."
			return turn
		}
		if precedingVersion == previous.PlanVersion && policy != "" && previous.PlanPolicy == policy {
			return agent.PlanningTurn{Confirmed: true, Prompt: "\n\nThe user confirmed the latest plan for implementation. Execute only that plan under the current tool and approval policy."}
		}
		turn.Prompt = fmt.Sprintf("\n\nExecution permissions or available plan context changed (previous mode %s, current mode %s). Nothing was executed. Explain the change, restate the plan and require fresh confirmation.", previous.PlanMode, cfg.Mode)
	}
	turn.Policy = policy
	return turn
}
