package context

import (
	"strings"

	"github.com/oschina/mothx/internal/provider"
)

type CompactionPlan struct {
	FirstKept  int
	PinnedUser int
}

func recentBudget(settings CompactionSettings, model *provider.Model) int {
	if settings.KeepRecentTokens > 0 {
		return settings.KeepRecentTokens
	}
	if model == nil || model.ContextWindow <= 0 {
		return 20000
	}
	return min(65536, max(4096, model.ContextWindow/5))
}

func PlanCompaction(messages []provider.Message, model *provider.Model, settings CompactionSettings, previous string, fixed int, recovery bool) *CompactionPlan {
	if model == nil || len(messages) == 0 {
		return nil
	}
	settings = NormalizeCompactionSettings(settings)
	estimator := ResolveTokenEstimator(settings, model)
	target := int(float64(model.ContextWindow)*settings.TargetRatio) - fixed - compactionSummaryMaxTokens(settings, model)
	keep := min(recentBudget(settings, model), max(1, target))
	if recovery {
		keep = 1
	}
	start := len(messages) - len(stripLeadingPreviousSummary(messages, previous))
	user := -1
	for index := len(messages) - 1; index >= start; index-- {
		if messages[index].Role == "user" && !messages[index].SystemInjected {
			user = index
			break
		}
	}
	if user < 0 {
		return nil
	}
	boundaries := completeBoundaries(messages)
	suffix := 0
	var plan *CompactionPlan
	for index := len(messages) - 1; index > start; index-- {
		msg := messages[index]
		suffix += estimator.EstimateTokens(msg)
		if !boundaries[index] {
			continue
		}
		if plan != nil && suffix > keep {
			break
		}
		if index <= user && msg.Role == "user" && !msg.SystemInjected {
			plan = &CompactionPlan{FirstKept: index, PinnedUser: -1}
		} else if index > user+1 && msg.Role == "assistant" && messages[index-1].Role == "toolResult" {
			plan = &CompactionPlan{FirstKept: index, PinnedUser: user}
		}
		if plan != nil && suffix >= keep {
			break
		}
	}
	return plan
}

func completeBoundaries(messages []provider.Message) []bool {
	safe := make([]bool, len(messages))
	pending := make(map[string]bool)
	for index, msg := range messages {
		safe[index] = len(pending) == 0 && (msg.Role == "user" || msg.Role == "assistant")
		if msg.Role == "assistant" {
			for _, block := range msg.Contents {
				if block.ToolCall != nil {
					pending[block.ToolCall.ID] = true
				}
			}
		}
		if msg.Role == "toolResult" {
			delete(pending, msg.ToolCallID)
		}
	}
	return safe
}

func scenarioTemplate(name string, messages []provider.Message) CompressionTemplate {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" || name == "auto" {
		name = detectScenario(messages)
	}
	focus := map[string]string{
		"review":       "Keep findings with severity, file and line, reproduction, evidence and unverified risks.",
		"debug":        "Keep exact errors, reproduction steps, failed hypotheses, root cause and verification results.",
		"architecture": "Keep boundaries, invariants, alternatives, decisions and trade-offs.",
		"task":         "Keep objectives, acceptance criteria, milestones, evidence, blockers and pending checks.",
		"team":         "Keep task owners, dependencies, completed child results and pending work.",
		"research":     "Keep citations, source identifiers, supporting evidence and uncertainty.",
	}[name]
	template := ResolveCompressionTemplate(name)
	if focus != "" {
		template.Name = name
		focus = "\n" + focus
		template.Instruction += focus
		template.UpdateInstruction += focus
	}
	return template
}

func detectScenario(messages []provider.Message) string {
	code, failed, tools := false, false, false
	for index := len(messages) - 1; index >= max(0, len(messages)-32); index-- {
		msg := messages[index]
		if msg.Role == "user" && !msg.SystemInjected {
			text := strings.ToLower(msg.Content)
			if text == "" {
				text = strings.ToLower(serializeTextBlocks(msg.Contents))
			}
			for _, rule := range []struct {
				name  string
				terms []string
			}{
				{"review", []string{"review", "审查", "评审"}},
				{"debug", []string{"debug", "报错", "排查", "调试"}},
				{"architecture", []string{"architecture", "架构"}},
				{"team", []string{"multi-agent", "多智能体"}},
				{"task", []string{"长任务", "验收标准"}},
				{"research", []string{"检索", "research", "引用来源"}},
				{"code", []string{"代码", "修复", "实现", "refactor", "implement"}},
			} {
				for _, term := range rule.terms {
					if strings.Contains(text, term) {
						return rule.name
					}
				}
			}
			break
		}
		if msg.Role == "toolResult" {
			tools = true
			failed = failed || msg.IsError
			switch msg.ToolName {
			case "edit", "write", "bash", "read", "grep":
				code = true
			case "search_knowledge_base":
				return "research"
			}
		}
	}
	if failed {
		return "debug"
	}
	if code {
		return "code"
	}
	if !tools {
		return "conversation"
	}
	return "default"
}
