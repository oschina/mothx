// Package title provides provider-neutral conversation title generation.
package title

import (
	"context"
	"errors"
	"strings"
	"unicode"

	"github.com/oschina/mothx/internal/provider"
)

const (
	maxTitleRunes           = 50
	maxTitleContextMessages = 12
	maxTitleMessageRunes    = 2000
	maxTitleOutputTokens    = 64
	titlePrompt             = "Based on this conversation, give it a concise display title. Reply with only the title, without quotes, markdown, or explanation. Use the user's language. Keep it under 50 characters."
	titleSystem             = "You create short conversation titles. Return only one plain-text title."
)

var ErrEmptyTitle = errors.New("title model returned an empty title")

// Generator generates short display titles through the common provider
// interface. Provider-specific request and response handling stays inside the
// provider adapters.
type Generator struct {
	Provider provider.Provider
	Model    *provider.Model
}

// Generate creates a normalized title from the supplied conversation. When the
// title model cannot produce text it returns the local first-user-message
// fallback for callers that explicitly prefer a usable display name over an
// AI-generated one.
func (g Generator) Generate(ctx context.Context, messages []provider.Message) (string, error) {
	if g.Provider == nil {
		return "", errors.New("title provider is nil")
	}
	if g.Model == nil {
		return "", errors.New("title model is nil")
	}
	if len(messages) == 0 {
		return "", ErrEmptyTitle
	}
	name, err := g.GenerateModel(ctx, messages)
	if err == nil {
		return name, nil
	}
	if fallback := Fallback(messages); fallback != "" {
		return fallback, nil
	}
	return "", err
}

// GenerateModel creates a normalized title strictly from visible model output.
// It never substitutes the first user message: callers that require an
// AI-generated title can leave the session untitled and retry on a later Run
// instead of persisting a misleading local fallback.
func (g Generator) GenerateModel(ctx context.Context, messages []provider.Message) (string, error) {
	if g.Provider == nil {
		return "", errors.New("title provider is nil")
	}
	if g.Model == nil {
		return "", errors.New("title model is nil")
	}
	if len(messages) == 0 {
		return "", ErrEmptyTitle
	}

	input := titleConversation(messages)
	if len(input) == 0 {
		return "", ErrEmptyTitle
	}
	input = append(input, provider.NewUserMessage(titlePrompt))
	var raw strings.Builder
	for event := range g.Provider.Chat(ctx, provider.ChatParams{
		Messages: input,
		// A title is a short labeling task, not a reasoning task. Leaving the
		// level empty makes reasoning models default to medium effort, which
		// can consume the entire output budget before any visible title text.
		SystemPrompt:  titleSystem,
		ModelID:       g.Model.ID,
		MaxTokens:     maxTitleOutputTokens,
		ThinkingLevel: provider.ThinkingOff,
	}) {
		switch event.Type {
		case provider.StreamTextDelta:
			raw.WriteString(event.TextDelta)
		case provider.StreamError:
			if event.Error != nil {
				return "", event.Error
			}
			return "", errors.New("title provider returned an error")
		}
	}

	name := Normalize(raw.String())
	if name == "" {
		return "", ErrEmptyTitle
	}
	return name, nil
}

// Fallback creates a useful local title from the first user message when the
// title model is unavailable or returns no text.
func Fallback(messages []provider.Message) string {
	for _, message := range messages {
		if message.Role != "user" || message.SystemInjected {
			continue
		}
		if name := Normalize(messageText(message)); name != "" {
			return name
		}
	}
	return ""
}

func messageText(message provider.Message) string {
	if strings.TrimSpace(message.Content) != "" {
		return message.Content
	}
	var parts []string
	for _, block := range message.Contents {
		if strings.TrimSpace(block.Text) != "" {
			parts = append(parts, block.Text)
		}
	}
	return strings.Join(parts, " ")
}

// Conversation returns the bounded, text-only message view used by title
// generation. Callers may hand it to a transient title agent without exposing
// provider tool calls, media, attachments, or injected session context.
func Conversation(messages []provider.Message) []provider.Message {
	return titleConversation(messages)
}

// titleConversation builds a bounded, text-only view of the conversation for
// the detached title request. Keeping the first real user message preserves the
// original topic while the recent tail reflects how it evolved. Provider tool
// calls, media, attachments, and injected context are deliberately omitted so
// a long session cannot turn an optional title into an expensive or malformed
// provider request.
func titleConversation(messages []provider.Message) []provider.Message {
	var firstUser *provider.Message
	recent := make([]provider.Message, 0, maxTitleContextMessages)
	for _, message := range messages {
		if message.SystemInjected || (message.Role != "user" && message.Role != "assistant") {
			continue
		}
		text := strings.TrimSpace(messageText(message))
		if text == "" {
			continue
		}
		if runes := []rune(text); len(runes) > maxTitleMessageRunes {
			text = string(runes[:maxTitleMessageRunes]) + "…"
		}
		plain := provider.Message{Role: message.Role, Content: text, Timestamp: message.Timestamp}
		if message.Role == "user" && firstUser == nil {
			first := plain
			firstUser = &first
		}
		recent = append(recent, plain)
	}

	tailLimit := maxTitleContextMessages
	if firstUser != nil {
		tailLimit--
	}
	if len(recent) > tailLimit {
		recent = append([]provider.Message(nil), recent[len(recent)-tailLimit:]...)
	}
	if firstUser != nil && !containsTitleMessage(recent, *firstUser) {
		recent = append([]provider.Message{*firstUser}, recent...)
	}
	return recent
}

func containsTitleMessage(messages []provider.Message, want provider.Message) bool {
	for _, message := range messages {
		if message.Role == want.Role && message.Content == want.Content {
			return true
		}
	}
	return false
}

// Normalize removes common model formatting and limits a title by Unicode code
// points so multibyte languages are not cut by byte length.
func Normalize(raw string) string {
	// Flatten control characters (including newlines and tabs) before trimming
	// wrapping characters. Use an explicit quote/markdown cutset here: a
	// malformed escape sequence would otherwise trim ordinary title letters such
	// as a leading or trailing "t".
	name := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, raw)
	name = strings.Join(strings.Fields(name), " ")
	for {
		trimmed := strings.TrimSpace(strings.Trim(name, "\"'`#"))
		if trimmed == name {
			break
		}
		name = trimmed
	}
	if runes := []rune(name); len(runes) > maxTitleRunes {
		name = string(runes[:maxTitleRunes])
	}
	return name
}
