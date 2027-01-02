package context

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/oschina/mothx/internal/provider"
)

var ErrReadingBudget = errors.New("compaction reading budget exhausted")

const (
	pageBytesPerToken  = 6
	pageOverheadTokens = 64
)

type readingEntry struct {
	role, label, text string
	shown             int
}

type CompactionReader struct {
	entries []readingEntry
}

func NewCompactionReader(messages []provider.Message) *CompactionReader {
	reader := &CompactionReader{entries: make([]readingEntry, len(messages))}
	for index, message := range messages {
		text := message.Content
		if len(message.Contents) > 0 {
			var parts []string
			hasText := false
			for _, block := range message.Contents {
				switch block.Type {
				case "text":
					hasText = hasText || block.Text != ""
					parts = append(parts, block.Text)
				case "toolCall":
					if call := block.ToolCall; call != nil {
						parts = append(parts, fmt.Sprintf("[%s %s] %s", call.Name, call.ID, call.Arguments))
					}
				case "image", "audio", "video":
					parts = append(parts, mediaMarker(block))
				}
			}
			if len(parts) > 0 {
				if !hasText && text != "" && message.Role != "assistant" {
					parts = append([]string{text}, parts...)
				}
				text = strings.Join(parts, "\n")
			}
		}
		label := message.Role
		if message.ToolName != "" {
			label += " " + message.ToolName
		}
		if message.IsError {
			label += " error"
		}
		if message.ToolCallID != "" {
			label += " " + message.ToolCallID
		}
		reader.entries[index] = readingEntry{role: message.Role, label: label, text: text}
	}
	return reader
}

func textPrefix(text string, size int) string {
	size = min(size, len(text))
	for size > 0 && size < len(text) && !utf8.RuneStart(text[size]) {
		size--
	}
	return text[:size]
}

func pagePrefix(text string, tokens int) string {
	part := textPrefix(text, pageBytesPerToken*tokens)
	for EstimateTextTokens(part) > tokens {
		part = textPrefix(part, len(part)/2)
	}
	return part
}

// EstimatePages accounts for both limits on a full read. Highly repetitive
// text can reach the byte limit long before it fills the token budget.
func (reader *CompactionReader) EstimatePages(totalTokens, pageTokens int) int {
	bytes := 0
	for _, entry := range reader.entries {
		bytes += len(entry.text)
	}
	budget := max(1, pageTokens-pageOverheadTokens)
	units := max(totalTokens, (bytes+pageBytesPerToken-1)/pageBytesPerToken)
	return (units + budget - 1) / budget
}

func (reader *CompactionReader) Overview(tokens int) string {
	var overview strings.Builder
	fmt.Fprintf(&overview, "History 1..%d. User messages and checkpoint:\n", len(reader.entries))
	remaining := tokens / 2
	for index := range reader.entries {
		entry := &reader.entries[index]
		if entry.role != "user" || remaining < 32 {
			continue
		}
		part := pagePrefix(entry.text, remaining-16)
		entry.shown = len(part)
		line := fmt.Sprintf("[%d] %s\n", index+1, part)
		overview.WriteString(line)
		remaining -= EstimateTextTokens(line)
	}
	overview.WriteString("Timeline samples:\n")
	samples := min(len(reader.entries), max(1, tokens/128))
	for sample := 0; sample < samples; sample++ {
		index := sample * (len(reader.entries) - 1) / max(1, samples-1)
		entry := reader.entries[index]
		fmt.Fprintf(&overview, "[%d] %s (%d bytes) %s\n", index+1, textPrefix(entry.label, 40), len(entry.text), textPrefix(entry.text, 96))
	}
	return overview.String()
}

func (reader *CompactionReader) Pending() string {
	for index, entry := range reader.entries {
		if entry.role == "user" && entry.shown < len(entry.text) {
			return fmt.Sprintf("Read remaining user text with start=%d offset=%d detail=full before submitting.", index+1, entry.shown)
		}
	}
	return ""
}

func (reader *CompactionReader) Read(ctx context.Context, start, end, offset int, detail string, tokens int) (string, error) {
	if start < 1 || end < start || end > len(reader.entries) || offset < 0 {
		return "", fmt.Errorf("invalid range, use 1..%d and nonnegative byte offset", len(reader.entries))
	}
	var page strings.Builder
	for number := start; number <= end; number++ {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		entry := &reader.entries[number-1]
		if offset > len(entry.text) || (offset < len(entry.text) && !utf8.RuneStart(entry.text[offset])) {
			return "", errors.New("invalid byte offset")
		}
		if tokens < 96 {
			fmt.Fprintf(&page, "Continue start=%d offset=0", number)
			break
		}
		limit := tokens - pageOverheadTokens
		switch detail {
		case "overview":
			limit = min(limit, 48)
		case "compact":
			limit = min(limit, 512)
		case "full", "":
		default:
			return "", errors.New("unknown detail")
		}
		part := pagePrefix(entry.text[offset:], limit)
		line := fmt.Sprintf("[%d] %s %s\n", number, textPrefix(entry.label, 32), part)
		page.WriteString(line)
		tokens -= EstimateTextTokens(line)
		next := offset + len(part)
		if offset <= entry.shown {
			entry.shown = max(entry.shown, next)
		}
		if next < len(entry.text) {
			fmt.Fprintf(&page, "Continue start=%d offset=%d\n", number, next)
			tokens -= 20
			if detail == "full" || detail == "" {
				break
			}
		}
		offset = 0
	}
	return page.String(), nil
}

func (reader *CompactionReader) Search(ctx context.Context, query string, roles []string, limit, tokens int) (string, error) {
	if query == "" || limit < 1 {
		return "", errors.New("provide a nonempty query and positive max_results")
	}
	var hits strings.Builder
	for index, entry := range reader.entries {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if len(roles) > 0 && !slices.Contains(roles, entry.role) {
			continue
		}
		offset := strings.Index(entry.text, query)
		if offset < 0 {
			continue
		}
		line := fmt.Sprintf("[%d] %s offset=%d %s\n", index+1, entry.role, offset, textPrefix(entry.text[offset:], 160))
		hits.WriteString(line)
		tokens -= EstimateTextTokens(line)
		limit--
		if limit == 0 || tokens < 200 {
			break
		}
	}
	if hits.Len() == 0 {
		return "No matches.", nil
	}
	return hits.String(), nil
}
