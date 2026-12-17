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
	if manager == nil {
		return ""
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
			return run.AssistantMessage.PlanVersion
		}
	}
	if len(recent) == 0 || recent[0].Role != "assistant" {
		return ""
	}
	return recent[0].PlanVersion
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
			input != "/plan execute "+previous.PlanVersion || !latest || background || cfg.Mode == ModePlan ||
			len(messages) == 0 || messages[len(messages)-1].SystemInjected {
			turn.Prompt = "\n\nThis plan confirmation is stale or unavailable. Explain that nothing was executed. Ask the user to review a fresh plan."
			return turn
		}
		if policy != "" && previous.PlanPolicy == policy && len(messages) >= 2 && messages[len(messages)-2].PlanVersion == previous.PlanVersion {
			return agent.PlanningTurn{Confirmed: true, Prompt: "\n\nThe user confirmed the latest plan for implementation. Execute only that plan under the current tool and approval policy."}
		}
		turn.Prompt = fmt.Sprintf("\n\nExecution permissions or available plan context changed (previous mode %s, current mode %s). Nothing was executed. Explain the change, restate the plan and require fresh confirmation.", previous.PlanMode, cfg.Mode)
	}
	if background {
		return turn
	}
	if cfg.Mode == ModeOS {
		turn.Prompt += "\n\nNo read-only shell is available. Use only existing context and disclose this limitation."
	}
	turn.Policy = policy
	turn.Version = session.GenerateID()
	label := "Read-only plan · Execute `%s` · Discuss `/plan continue` · Exit `/plan end`"
	if strings.IndexFunc(input, func(char rune) bool { return unicode.Is(unicode.Han, char) }) >= 0 {
		label = "只读规划 · 执行 `%s` · 继续讨论 `/plan continue` · 结束 `/plan end`"
	}
	turn.Footer = fmt.Sprintf("\n\n"+label, "/plan execute "+turn.Version)
	return turn
}
