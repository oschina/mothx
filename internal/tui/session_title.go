package tui

import (
	"context"
	"time"

	"github.com/startvibecoding/mothx-tui"

	"github.com/oschina/mothx/internal/agentruntime"
)

const sessionTitleGenerationTimeout = 20 * time.Second

// generateSessionTitleCommand starts the Runtime-owned best-effort title
// request when the first user message is admitted. It runs alongside the Run
// instead of waiting for its terminal event, never delays the next queued
// prompt, and only projects a redraw after the Runtime has persisted the title.
func (a *App) generateSessionTitleCommand(sub *tuiSubmission) mothxui.Cmd {
	if a == nil || sub == nil || sub.runtime == nil {
		return nil
	}
	runtime := sub.runtime
	titleProvider := sub.provider
	model := sub.model
	thinkingLevel := sub.thinkingLevel
	maxTokens := sub.maxTokens
	maxTokensSet := sub.maxTokensSet
	conversation := sub.conversation
	return func() mothxui.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), sessionTitleGenerationTimeout)
		defer cancel()
		name, err := runtime.GenerateSessionTitle(ctx, agentruntime.SessionTitleOptions{
			Provider:      titleProvider,
			Model:         model,
			ThinkingLevel: thinkingLevel,
			MaxTokens:     maxTokens,
			MaxTokensSet:  maxTokensSet,
			Conversation:  conversation,
		})
		if err != nil {
			// Title generation is optional and must not turn a successful Run
			// into a visible failure. The TUI owns the terminal, so this path
			// deliberately emits no log line that could corrupt the managed UI.
			return nil
		}
		if name == "" {
			return nil
		}
		return renderRequestMsg{}
	}
}
