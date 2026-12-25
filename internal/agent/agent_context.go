package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	ctxpkg "github.com/oschina/mothx/internal/context"
	"github.com/oschina/mothx/internal/provider"
)

// supportsImages checks if the model supports image input.
func (a *Agent) supportsImages() bool {
	return a.supportsInput("image")
}

// supportsInput reports whether the selected model declares support for one
// input modality ("image", "audio", "video"). Modality resolution goes through
// provider.Model.SupportsInput so Agent Core and the Runtime input pipeline
// share one capability resolver.
func (a *Agent) supportsInput(kind string) bool {
	if a.config.Model == nil {
		return false
	}
	return a.config.Model.SupportsInput(kind)
}

// mediaBlockKind returns the input modality of a media content block and
// an empty string for every other block type.
func mediaBlockKind(block provider.ContentBlock) string {
	switch {
	case block.Type == "image" || block.Image != nil:
		return "image"
	case block.Type == "audio" || block.Audio != nil:
		return "audio"
	case block.Type == "video" || block.Video != nil:
		return "video"
	}
	return ""
}

const unsupportedMediaTemplate = "[%s unavailable: the selected model does not support %s input; the original file remains available in the project workspace]"

func inlineMediaSize(block provider.ContentBlock) int64 {
	var data string
	switch {
	case block.Audio != nil:
		data = block.Audio.Data
	case block.Video != nil:
		data = block.Video.Data
	}
	return int64(len(strings.TrimRight(data, "="))) * 3 / 4
}

// stripUnsupportedMedia rewrites media content blocks the selected model
// cannot accept into explicit placeholder text before the request crosses the
// provider boundary, for example after a mid-session model switch. The rewrite
// is request-local: persisted history keeps the original blocks so a capable
// model restores them. Nothing is silently dropped — the placeholder names the
// modality and the reason.
func (a *Agent) stripUnsupportedMedia(messages []provider.Message) []provider.Message {
	firstChanged := len(messages)
	out := make([]provider.Message, len(messages))
	limits := a.config.Model.MediaLimits()
	for i := len(messages) - 1; i >= 0; i-- {
		msg := messages[i]
		out[i] = msg
		if len(msg.Contents) == 0 {
			continue
		}
		blocks := make([]provider.ContentBlock, 0, len(msg.Contents))
		changed := false
		for _, block := range msg.Contents {
			kind := mediaBlockKind(block)
			supported := kind == "" || a.supportsInput(kind)
			if supported && ((kind != "audio" && kind != "video") || limits.Reserve(inlineMediaSize(block))) {
				blocks = append(blocks, block)
				continue
			}
			text := fmt.Sprintf(unsupportedMediaTemplate, kind, kind)
			if supported {
				text = fmt.Sprintf("[%s unavailable: inline media limit reached for this request]", kind)
			} else if kind == "image" {
				text = "[image unavailable: the selected model does not support image input]"
			}
			blocks = append(blocks, provider.ContentBlock{Type: "text", Text: text})
			if msg.Role == "toolResult" && msg.Content != "" {
				out[i].Content += "\n" + text
			}
			changed = true
		}
		if changed {
			out[i].Contents = blocks
			firstChanged = i
		}
	}
	if firstChanged == len(messages) {
		return messages
	}
	clearProjectedUsage(out[firstChanged+1:])
	return out
}

func clearProjectedUsage(messages []provider.Message) {
	for index := range messages {
		messages[index].Usage = nil
	}
}

const unsupportedImageToolResultMessage = "tool result contains image content, but the selected model does not support image input; select a vision-capable model to continue"

func containsImageContent(contents []provider.ContentBlock) bool {
	for _, content := range contents {
		if content.Type == "image" || content.Image != nil {
			return true
		}
	}
	return false
}

// gateToolResultImages converts an image-bearing tool result into an explicit
// tool error when the selected model cannot accept image input. This gate is
// applied at the Agent Core boundary, before the result is persisted or sent
// to the provider, so unsupported images are never silently discarded.
func (a *Agent) gateToolResultImages(content string, contents []provider.ContentBlock, isError bool) (string, []provider.ContentBlock, bool, error) {
	if a.supportsImages() || !containsImageContent(contents) {
		return content, contents, isError, nil
	}
	return unsupportedImageToolResultMessage, nil, true, errors.New(unsupportedImageToolResultMessage)
}

// toolResultImages extracts the image payloads of a rich tool result so event
// consumers can project them (for example ACP tool_call_update image content)
// without re-parsing provider messages. The extracted data is the exact
// base64 payload the tool produced; no re-encoding happens here.
func toolResultImages(contents []provider.ContentBlock) []ToolImage {
	var images []ToolImage
	for _, content := range contents {
		if content.Type != "image" || content.Image == nil || content.Image.Data == "" {
			continue
		}
		images = append(images, ToolImage{MimeType: content.Image.MimeType, Data: content.Image.Data})
	}
	return images
}

type imageRequestBudget struct {
	maxImages      int
	maxSingleBytes int64
	maxTotalBytes  int64
}

func providerImageRequestBudget(p provider.Provider, vendor string) imageRequestBudget {
	// These limits describe the encoded image payload accepted by the common
	// provider wire formats. Keep the conservative limits here so raw mode
	// cannot bypass the final Agent Core request admission check.
	budget := imageRequestBudget{maxSingleBytes: 20 << 20}
	if p == nil {
		return budget
	}
	providerKey := strings.ToLower(strings.Join([]string{vendor, p.Name(), p.API()}, " "))
	switch {
	case strings.Contains(providerKey, "groq"):
		budget.maxImages = 5
		budget.maxSingleBytes = 4 << 20
		budget.maxTotalBytes = 4 << 20
	case strings.Contains(providerKey, "bedrock"):
		budget.maxSingleBytes = 5 << 20
	case strings.Contains(providerKey, "anthropic"):
		budget.maxSingleBytes = 10 << 20
	}
	return budget
}

func encodedImagePayloadBytes(image *provider.ImageContent) int64 {
	if image == nil {
		return 0
	}
	// ImageContent.Data already contains base64, so its string length is the
	// encoded payload that crosses JSON provider APIs.
	return int64(len(image.Data) + len(image.MimeType) + len("data:;base64,") + 128)
}

// validateImageRequestBudget checks the final canonical messages before they
// cross the provider boundary. Provider adapters still serialize the request,
// but no known single-image or total encoded-payload limit is left to a remote
// 4xx response, especially when a caller explicitly requested raw mode.
func (a *Agent) validateImageRequestBudget(messages []provider.Message) error {
	budget := providerImageRequestBudget(a.config.Provider, a.config.Vendor)
	if budget.maxSingleBytes <= 0 {
		return nil
	}
	var imageCount int
	var totalBytes int64
	for _, message := range messages {
		for _, block := range message.Contents {
			if block.Type != "image" || block.Image == nil {
				continue
			}
			imageCount++
			payloadBytes := encodedImagePayloadBytes(block.Image)
			if payloadBytes > budget.maxSingleBytes {
				return fmt.Errorf("image request exceeds %d-byte provider limit: image %d is %d bytes (detail=%s)", budget.maxSingleBytes, imageCount, payloadBytes, block.Image.Detail)
			}
			totalBytes += payloadBytes
		}
	}
	if imageCount == 0 {
		return nil
	}
	if budget.maxImages > 0 && imageCount > budget.maxImages {
		return fmt.Errorf("image request contains %d images, but provider limit is %d", imageCount, budget.maxImages)
	}
	if budget.maxTotalBytes > 0 && totalBytes > budget.maxTotalBytes {
		return fmt.Errorf("image request payload exceeds %d-byte provider limit: %d bytes", budget.maxTotalBytes, totalBytes)
	}
	return nil
}

func estimateTextTokens(s string) int {
	return ctxpkg.EstimateTextTokens(s)
}

func estimateToolDefinitionTokens(tools []provider.ToolDefinition) int {
	if len(tools) == 0 {
		return 0
	}
	data, err := json.Marshal(tools)
	if err != nil {
		return 0
	}
	return estimateTextTokens(string(data))
}

func estimateGuardToolResultTokens(msg provider.Message, estimator ctxpkg.TokenEstimator) int {
	return ctxpkg.EstimateGuardTokens(msg, estimator)
}

func estimateProviderUsage(frozenTokens int, messages []provider.Message, assistant provider.Message, estimator ctxpkg.TokenEstimator) *provider.Usage {
	input := frozenTokens + estimator.EstimateMessagesTokens(messages)
	output := estimator.EstimateTokens(assistant)
	return &provider.Usage{
		Input:       input,
		Output:      output,
		TotalTokens: input + output,
	}
}

func completeProviderUsage(usage, estimated *provider.Usage) *provider.Usage {
	if usage == nil {
		return estimated
	}
	if usage.Input <= 0 {
		if usage.TotalTokens > 0 && usage.Output > 0 {
			usage.Input = usage.TotalTokens - usage.Output
		}
		if usage.Input <= 0 {
			usage.Input = estimated.Input
		}
	}
	if usage.Output <= 0 {
		usage.Output = estimated.Output
	}
	if usage.TotalTokens <= 0 {
		usage.TotalTokens = usage.Input + usage.CacheRead + usage.CacheWrite + usage.Output
	}
	return usage
}

// buildSessionContextMessage builds the [session context] message with dynamic information.
// This implements Rule R2.3 from LLM_Agent_Cache.md: dynamic info goes into a separate message.
// The message is marked as SystemInjected so cache markers skip it.
func (a *Agent) buildSessionContextMessage() provider.Message {
	modelID := "unknown"
	modelName := "unknown"
	if a.config.Model != nil {
		modelID = a.config.Model.ID
		modelName = a.config.Model.Name
	}

	context := fmt.Sprintf(`[session context]
- Current date: %s
- Model: %s (%s)
- Working directory: %s
- Mode: %s
`,
		time.Now().Format("2006-01-02"),
		modelName,
		modelID,
		workDirForAgent(a),
		a.config.Mode,
	)

	return provider.NewSystemInjectedUserMessage(context)
}

func (a *Agent) outputReserveTokens() int {
	reserve := a.config.MaxTokens
	if reserve <= 0 {
		reserve = 16384
	}
	if a.config.Model != nil && a.config.Model.ContextWindow > 0 && reserve >= a.config.Model.ContextWindow {
		return a.config.Model.ContextWindow / 2
	}
	return reserve
}

func (a *Agent) requestTokenBudget() (budget int, reserve int, contextWindow int, ok bool) {
	if a.config.Model == nil || a.config.Model.ContextWindow <= 0 {
		return 0, 0, 0, false
	}
	contextWindow = a.config.Model.ContextWindow
	reserve = a.outputReserveTokens()
	budget = contextWindow - reserve
	if budget <= 0 {
		budget = contextWindow / 2
	}
	return budget, reserve, contextWindow, true
}

func (a *Agent) buildRequestMessages(sessionContextMsg provider.Message) []provider.Message {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.buildRequestMessagesLocked(sessionContextMsg)
}

func (a *Agent) buildRequestMessagesLocked(sessionContextMsg provider.Message) []provider.Message {
	allMessages := make([]provider.Message, 0, len(a.messages)+1)
	if a.config.isolated == nil {
		allMessages = append(allMessages, sessionContextMsg)
	}
	allMessages = append(allMessages, a.messages...)
	allMessages = repairDanglingToolCalls(allMessages)
	return a.fitReadMedia(a.stripUnsupportedMedia(allMessages))
}

// repairDanglingToolCalls returns a copy of messages where every assistant
// toolCall is directly followed by a matching toolResult. Results that were
// recorded later in history (e.g. an aborted run appended them after newer
// messages) are moved next to their assistant message; tool calls that never
// produced a result (e.g. the run was interrupted before completion) get a
// synthesized error result. Strict tool APIs (Kimi/OpenAI) reject requests
// where an assistant tool_call has no adjacent tool response, so this keeps
// the request valid even when the persisted history was left inconsistent by
// an interrupted run. The input slice is never mutated.
func repairDanglingToolCalls(messages []provider.Message) []provider.Message {
	hasToolCall := false
	for _, msg := range messages {
		for _, c := range msg.Contents {
			if c.Type == "toolCall" && c.ToolCall != nil {
				hasToolCall = true
				break
			}
		}
		if hasToolCall {
			break
		}
	}
	if !hasToolCall {
		return messages
	}

	// Positions of toolResult messages by tool call ID.
	resultIndex := make(map[string][]int)
	for i, msg := range messages {
		if msg.Role == "toolResult" && msg.ToolCallID != "" {
			resultIndex[msg.ToolCallID] = append(resultIndex[msg.ToolCallID], i)
		}
	}

	consumed := make(map[int]bool) // toolResult indices already placed after their assistant message
	out := make([]provider.Message, 0, len(messages))
	for i, msg := range messages {
		if msg.Role == "toolResult" && consumed[i] {
			continue
		}
		out = append(out, msg)
		if msg.Role != "assistant" {
			continue
		}
		var ids []string
		for _, c := range msg.Contents {
			if c.Type == "toolCall" && c.ToolCall != nil && c.ToolCall.ID != "" {
				ids = append(ids, c.ToolCall.ID)
			}
		}
		if len(ids) == 0 {
			continue
		}
		pending := make(map[string]bool, len(ids))
		for _, id := range ids {
			pending[id] = true
		}
		// Consume toolResults that already directly follow this assistant message.
		for j := i + 1; j < len(messages); j++ {
			next := messages[j]
			if next.Role != "toolResult" || !pending[next.ToolCallID] || consumed[j] {
				break
			}
			out = append(out, next)
			consumed[j] = true
			delete(pending, next.ToolCallID)
		}
		// Pull matching results recorded later in history (e.g. appended by an
		// aborted run after newer messages) up next to the assistant message.
		for _, id := range ids {
			if !pending[id] {
				continue
			}
			for _, j := range resultIndex[id] {
				if j > i && !consumed[j] {
					out = append(out, messages[j])
					consumed[j] = true
					delete(pending, id)
					break
				}
			}
		}
		// Synthesize error results for tool calls that never produced a result.
		for _, id := range ids {
			if !pending[id] {
				continue
			}
			name := ""
			for _, c := range msg.Contents {
				if c.Type == "toolCall" && c.ToolCall != nil && c.ToolCall.ID == id {
					name = c.ToolCall.Name
					break
				}
			}
			out = append(out, provider.NewToolResultMessage(id, name, "[Interrupted] Tool execution was aborted before a result was recorded.", true))
			delete(pending, id)
		}
	}
	return out
}

func isContextGuardToolResult(msg provider.Message) bool {
	return msg.Role == "toolResult" && strings.HasPrefix(msg.Content, "[Context guard]")
}

// contextGuardSpillDir is the workdir-relative staging area where the context
// guard preserves oversized tool outputs. It mirrors the .mothx/tmp/inputs
// convention used by the Runtime input materializer so the read/grep tools can
// resolve the spilled file through normal workspace path resolution.
const contextGuardSpillDir = ".mothx/tmp/context-guard"

// contextGuardSpillMaxFiles bounds how many spilled outputs are kept per
// workdir. Older spills are pruned best-effort when a new one is written.
const contextGuardSpillMaxFiles = 50

// contextGuardSpill records where an omitted tool output was preserved.
type contextGuardSpill struct {
	path  string
	lines int
	bytes int
}

// spillOversizedToolResult writes the full content of an omitted tool result
// into the context-guard staging area so the model can page through it with
// read offset/limit instead of losing data from non-idempotent commands (for
// example a bash run whose output cannot be reproduced). It returns ok=false
// when there is no workdir or the write fails; the guard message then falls
// back to the omit-only wording.
func (a *Agent) spillOversizedToolResult(msg provider.Message) (contextGuardSpill, bool) {
	if a.registry == nil {
		return contextGuardSpill{}, false
	}
	workDir := a.registry.GetWorkDir()
	if workDir == "" {
		return contextGuardSpill{}, false
	}
	content := msg.Content
	if content == "" {
		var sb strings.Builder
		for _, block := range msg.Contents {
			if block.Type == "text" && block.Text != "" {
				sb.WriteString(block.Text)
			}
		}
		content = sb.String()
	}
	if content == "" {
		return contextGuardSpill{}, false
	}
	dir := filepath.Join(workDir, filepath.FromSlash(contextGuardSpillDir))
	// Same 0700/0600 permissions as the Runtime input materializer's
	// .mothx/tmp staging: spilled output may contain secrets from command
	// output and must stay private to the owning user.
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return contextGuardSpill{}, false
	}
	name := fmt.Sprintf("%s-%s-%d.txt", contextGuardSpillToken(msg.ToolName, "tool"), contextGuardSpillToken(msg.ToolCallID, "call"), time.Now().UnixNano())
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		return contextGuardSpill{}, false
	}
	pruneContextGuardSpills(dir)
	return contextGuardSpill{path: path, lines: strings.Count(content, "\n") + 1, bytes: len(content)}, true
}

// contextGuardSpillToken sanitizes one filename component of a spill file.
func contextGuardSpillToken(value, fallback string) string {
	var sb strings.Builder
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			sb.WriteRune(r)
		default:
			sb.WriteRune('-')
		}
		if sb.Len() >= 40 {
			break
		}
	}
	if sb.Len() == 0 {
		return fallback
	}
	return sb.String()
}

// pruneContextGuardSpills best-effort keeps only the newest
// contextGuardSpillMaxFiles spill files in dir.
func pruneContextGuardSpills(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) <= contextGuardSpillMaxFiles {
		return
	}
	type timed struct {
		name string
		mod  time.Time
	}
	files := make([]timed, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		files = append(files, timed{name: entry.Name(), mod: info.ModTime()})
	}
	if len(files) <= contextGuardSpillMaxFiles {
		return
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.After(files[j].mod) })
	for _, file := range files[contextGuardSpillMaxFiles:] {
		_ = os.Remove(filepath.Join(dir, file.name))
	}
}

func contextGuardToolResult(msg provider.Message, estimatedTokens, budgetTokens, contextWindow, reserveTokens int, spill contextGuardSpill, spilled bool) provider.Message {
	toolName := msg.ToolName
	if toolName == "" {
		toolName = "tool"
	}
	content := fmt.Sprintf("[Context guard] The %q tool output was omitted because sending it would exceed the model context window (estimated request: %d tokens; input budget: %d tokens; context window: %d; reserved for output: %d).", toolName, estimatedTokens, budgetTokens, contextWindow, reserveTokens)
	if spilled {
		content += fmt.Sprintf(" The full output (%d lines, %d bytes) was preserved at %s. Do not re-run the command to reproduce it: page through the saved file with read using offset/limit (for example offset=1 limit=200, then continue from the next offset), or search it with grep path=%s. Extract only what the task needs and summarize incrementally.", spill.lines, spill.bytes, spill.path, spill.path)
	} else {
		content += " Retry with a narrower scope: use read with offset/limit, grep/find with path/include/maxResults, or request smaller chunks and summarize incrementally."
	}
	return provider.Message{
		Role:       "toolResult",
		Content:    content,
		ToolCallID: msg.ToolCallID,
		ToolName:   msg.ToolName,
		IsError:    true,
		Timestamp:  msg.Timestamp,
	}
}

func (a *Agent) replaceLargestToolResultForContext(estimatedTokens, budgetTokens, contextWindow, reserveTokens int) (string, string, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()

	estimator := ctxpkg.ResolveTokenEstimator(a.config.CompactionSettings, a.config.Model)
	bestIndex := -1
	bestTokens := 0
	lastAssistant := lastAssistantIndex(a.messages)
	for i, msg := range a.messages {
		if msg.Role != "toolResult" || isContextGuardToolResult(msg) {
			continue
		}
		if i < lastAssistant && msg.ToolName == "read" && measureReadMedia(msg, imageRequestBudget{}).hasMedia() {
			continue
		}
		replacement := contextGuardToolResult(msg, estimatedTokens, budgetTokens, contextWindow, reserveTokens, contextGuardSpill{}, false)
		tokens := estimateGuardToolResultTokens(msg, estimator) - estimateGuardToolResultTokens(replacement, estimator)
		if tokens > bestTokens {
			bestIndex = i
			bestTokens = tokens
		}
	}
	if bestIndex < 0 {
		return "", "", false
	}

	original := a.messages[bestIndex]
	spill, spilled := a.spillOversizedToolResult(original)
	replacement := contextGuardToolResult(original, estimatedTokens, budgetTokens, contextWindow, reserveTokens, spill, spilled)
	if estimateGuardToolResultTokens(replacement, estimator) >= estimateGuardToolResultTokens(original, estimator) {
		return "", "", false
	}
	a.messages[bestIndex] = replacement
	for index := bestIndex + 1; index < len(a.messages); index++ {
		a.messages[index].Usage = nil
	}
	if a.context != nil {
		if len(a.context.Messages) == len(a.messages) {
			a.context.Messages[bestIndex] = a.messages[bestIndex]
		} else {
			a.context.Messages = a.messages
		}
	}
	spillPath := ""
	if spilled {
		spillPath = spill.path
	}
	return original.ToolName, spillPath, true
}

func (a *Agent) prepareRequestMessages(sessionContextMsg provider.Message, ch chan<- Event) ([]provider.Message, error) {
	budgetTokens, reserveTokens, contextWindow, ok := a.requestTokenBudget()
	if !ok {
		return a.buildRequestMessages(sessionContextMsg), nil
	}

	for attempts := 0; attempts <= 16; attempts++ {
		messages := a.buildRequestMessages(sessionContextMsg)
		estimatedTokens := a.measureRequest(messages).GuardTokens
		if estimatedTokens <= budgetTokens {
			return messages, nil
		}
		if attempts == 16 {
			break
		}
		toolName, spillPath, replaced := a.replaceLargestToolResultForContext(estimatedTokens, budgetTokens, contextWindow, reserveTokens)
		if !replaced {
			if a.config.CompactionSettings.Enabled && a.config.MaxTokens > 0 && estimatedTokens+contextTokenSafetyMargin(contextWindow) < contextWindow {
				return messages, nil
			}
			return nil, fmt.Errorf("estimated request tokens %d exceed input budget %d for context window %d (reserved output: %d). Narrow the request or reduce context before retrying", estimatedTokens, budgetTokens, contextWindow, reserveTokens)
		}
		if toolName == "" {
			toolName = "tool"
		}
		statusMessage := fmt.Sprintf("Context guard omitted oversized %s output; asking model to retry with a narrower scope.", toolName)
		if spillPath != "" {
			statusMessage = fmt.Sprintf("Context guard omitted oversized %s output (full output saved to %s); asking model to retry with a narrower scope.", toolName, spillPath)
		}
		a.sendEvent(ch, Event{Type: EventStatus, StatusMessage: statusMessage})
	}

	return nil, fmt.Errorf("estimated request still exceeds context after omitting oversized tool outputs")
}

func contextTokenSafetyMargin(window int) int {
	return min(512, window/16)
}

func clampMaxTokensToContext(maxTokens, contextWindow, estimatedInputTokens int) int {
	if maxTokens <= 0 || contextWindow <= 0 || estimatedInputTokens <= 0 {
		return maxTokens
	}
	available := contextWindow - estimatedInputTokens - contextTokenSafetyMargin(contextWindow)
	if available < 1 {
		available = 1
	}
	if maxTokens > available {
		return available
	}
	return maxTokens
}

func (a *Agent) maxTokensForRequest(messages []provider.Message) int {
	maxTokens := a.config.MaxTokens
	if a.config.Model == nil || a.config.Model.ContextWindow <= 0 || maxTokens <= 0 {
		return maxTokens
	}
	estimatedTokens := a.measureRequest(messages).GuardTokens
	return clampMaxTokensToContext(maxTokens, a.config.Model.ContextWindow, estimatedTokens)
}

func selectCacheMarkers(messages []provider.Message) [2]int {
	var markers [2]int
	markers[0] = -1
	markers[1] = -1

	count := 0
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].SystemInjected {
			continue
		}
		if count == 0 {
			markers[1] = i // newest marker
		} else if count == 1 {
			markers[0] = i // second newest marker
			break
		}
		count++
	}
	return markers
}

func applyCacheMarkers(messages []provider.Message, markers [2]int) []provider.Message {
	if markers[0] == -1 && markers[1] == -1 {
		return messages
	}

	// Create a deep copy to avoid modifying the original messages
	result := make([]provider.Message, len(messages))
	for i, msg := range messages {
		result[i] = msg
		// Deep copy Contents slice and pointer fields
		if len(msg.Contents) > 0 {
			result[i].Contents = make([]provider.ContentBlock, len(msg.Contents))
			for j, cb := range msg.Contents {
				result[i].Contents[j] = cb
				if cb.Image != nil {
					imgCopy := *cb.Image
					result[i].Contents[j].Image = &imgCopy
				}
				if cb.ToolCall != nil {
					tcCopy := *cb.ToolCall
					result[i].Contents[j].ToolCall = &tcCopy
				}
				if cb.CacheControl != nil {
					ccCopy := *cb.CacheControl
					result[i].Contents[j].CacheControl = &ccCopy
				}
			}
		}
	}

	for _, idx := range markers {
		if idx < 0 || idx >= len(result) {
			continue
		}
		msg := &result[idx]
		if len(msg.Contents) > 0 {
			// Add cache_control to the last content block
			lastIdx := len(msg.Contents) - 1
			msg.Contents[lastIdx].CacheControl = &provider.CacheControl{Type: "ephemeral"}
		} else if msg.Content != "" {
			// Convert simple text to content blocks with cache_control
			msg.Contents = []provider.ContentBlock{
				{
					Type:         "text",
					Text:         msg.Content,
					CacheControl: &provider.CacheControl{Type: "ephemeral"},
				},
			}
			msg.Content = ""
		}
	}

	return result
}

// GetMessages returns a copy of the current message history.
func (a *Agent) GetMessages() []provider.Message {
	a.mu.RLock()
	defer a.mu.RUnlock()
	result := make([]provider.Message, len(a.messages))
	copy(result, a.messages)
	return result
}

// GetHistoryState returns a copy of message history plus aligned session entry IDs.
func (a *Agent) GetHistoryState() ([]provider.Message, []string) {
	a.mu.RLock()
	defer a.mu.RUnlock()

	msgs := make([]provider.Message, len(a.messages))
	copy(msgs, a.messages)
	ids := append([]string(nil), a.messageIDs...)
	return msgs, ids
}

// SetMessages replaces the message history.
func (a *Agent) SetMessages(msgs []provider.Message) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.messages = msgs
	a.messageIDs = make([]string, len(msgs))
	a.context.Messages = msgs
}

// GetContext returns a copy of the current agent context.
func (a *Agent) GetContext() *AgentContext {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.context == nil {
		return nil
	}
	ctx := *a.context
	ctx.Messages = make([]provider.Message, len(a.context.Messages))
	copy(ctx.Messages, a.context.Messages)
	ctx.Tools = make([]provider.ToolDefinition, len(a.context.Tools))
	copy(ctx.Tools, a.context.Tools)
	return &ctx
}

// SetContext replaces the agent context.
func (a *Agent) SetContext(ctx *AgentContext) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.context = ctx
}

// GetContextUsage calculates and returns the current context usage.
func (a *Agent) GetContextUsage() *ctxpkg.ContextUsage {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.config.Model == nil {
		return nil
	}
	contextWindow := a.config.Model.ContextWindow
	if contextWindow <= 0 {
		return nil
	}

	usage := a.measureRequest(a.buildRequestMessagesLocked(a.buildSessionContextMessage())).ContextUsage
	return &usage
}

func (a *Agent) measureRequest(messages []provider.Message) ctxpkg.RequestBudget {
	estimator := ctxpkg.ResolveTokenEstimator(a.config.CompactionSettings, a.config.Model)
	return ctxpkg.MeasureRequest(messages, estimator, a.frozenTokens, a.config.Model.ContextWindow)
}

// SetForceCompact marks the agent for forced compaction on the next turn.
func (a *Agent) SetForceCompact() {
	atomic.StoreInt32(&a.forceCompact, 1)
}

func (a *Agent) previousCompactionSummary(messages []provider.Message) string {
	if a.config.Session != nil {
		if compaction, ok := a.config.Session.GetLatestCompaction(); ok {
			return compaction.Summary
		}
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	if len(messages) > 0 && messages[0].SystemInjected && messages[0].Role == "user" && (messages[0].Content == a.checkpointSummary || strings.HasPrefix(messages[0].Content, "## Goal")) {
		return messages[0].Content
	}
	return ""
}

// CanCompact reports whether the current conversation has older messages that
// can be summarized while preserving the configured recent context.
func (a *Agent) CanCompact() bool {
	a.mu.RLock()
	model := a.config.Model
	settings := a.config.CompactionSettings
	msgs := make([]provider.Message, len(a.messages))
	copy(msgs, a.messages)
	a.mu.RUnlock()

	if model == nil {
		return false
	}
	return ctxpkg.HasCompactableMessages(msgs, model, settings, a.previousCompactionSummary(msgs))
}

func (a *Agent) canForceCompact() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.config.Model != nil && len(a.messages) > 0
}

func (a *Agent) autoCompactionPlan(recovery bool) *ctxpkg.CompactionPlan {
	if !recovery && !a.config.CompactionSettings.Enabled {
		return nil
	}
	if a.config.Model == nil || a.config.Model.ContextWindow <= 0 {
		return nil
	}
	sessionContextMsg := a.buildSessionContextMessage()
	settings := ctxpkg.NormalizeCompactionSettings(a.config.CompactionSettings)
	if !recovery {
		budget := a.measureRequest(a.buildRequestMessages(sessionContextMsg))
		limit, _, window, _ := a.requestTokenBudget()
		if !ctxpkg.ShouldCompactPercent(budget.TotalTokens, window, settings.Threshold) && budget.GuardTokens+contextTokenSafetyMargin(window) <= limit {
			return nil
		}
	}
	msgs := a.GetMessages()
	return ctxpkg.PlanCompaction(msgs, a.config.Model, settings, a.previousCompactionSummary(msgs), a.frozenTokens+ctxpkg.EstimateTokens(sessionContextMsg), recovery)
}

// ShouldCompact checks if compaction should trigger.
// Returns true if context exceeds the threshold OR if forced via SetForceCompact.
func (a *Agent) ShouldCompact() bool {
	if atomic.CompareAndSwapInt32(&a.forceCompact, 1, 0) {
		return a.canForceCompact()
	}
	return a.autoCompactionPlan(false) != nil
}

func (a *Agent) compactIfNeeded(ctx context.Context, ch chan<- Event) bool {
	if atomic.CompareAndSwapInt32(&a.forceCompact, 1, 0) {
		if plan := a.autoCompactionPlan(true); plan != nil {
			return a.compact(ctx, ch, false, plan) == nil
		}
		return false
	}
	if plan := a.autoCompactionPlan(false); plan != nil {
		return a.compact(ctx, ch, false, plan) == nil
	}
	return false
}

// Compact performs context compaction using Insert-then-Compress pattern (R4.1-R4.4).
func (a *Agent) Compact(ctx context.Context, ch chan<- Event) error {
	return a.compact(ctx, ch, false, nil)
}

// CompactForced performs explicit user-requested compaction. It skips
// preflight compactability checks and allows summary-only checkpoints.
func (a *Agent) CompactForced(ctx context.Context, ch chan<- Event) error {
	return a.compact(ctx, ch, true, nil)
}

func (a *Agent) compact(ctx context.Context, ch chan<- Event, force bool, plan *ctxpkg.CompactionPlan) error {
	if a.config.Model == nil {
		return fmt.Errorf("no model set for compaction")
	}

	// Do not impose a separate wall-clock deadline here. The provider owns
	// streaming/SSE idle-timeout behavior; this context only propagates caller
	// cancellation and Agent.Abort().
	compactCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		select {
		case <-a.abort:
			cancel()
		case <-compactCtx.Done():
		}
	}()

	a.sendEvent(ch, Event{Type: EventCompactionStart})

	// Snapshot messages under lock
	a.mu.RLock()
	msgs := make([]provider.Message, len(a.messages))
	copy(msgs, a.messages)
	msgIDs := append([]string(nil), a.messageIDs...)
	a.mu.RUnlock()

	previousSummary := a.previousCompactionSummary(msgs)

	result, err := ctxpkg.CompactWithOptions(compactCtx, msgs, a.config.Provider, a.config.Model,
		"", nil, a.config.CompactionSettings, previousSummary,
		ctxpkg.CompactOptions{
			Plan:        plan,
			Force:       force,
			Summarize:   a.summarizeMessagesWithSubAgent,
			NeedsReader: a.needsCompactionReader,
		})
	if cancelErr := compactCtx.Err(); cancelErr != nil {
		err = cancelErr
	}
	if err == nil {
		err = a.commitCompaction(msgs, msgIDs, result, plan)
	}
	if err != nil {
		if errors.Is(err, context.Canceled) {
			a.sendEvent(ch, Event{Type: EventCompactionEnd, StatusMessage: "Context compaction canceled", StopReason: "canceled"})
			return err
		}
		a.sendEvent(ch, Event{Type: EventCompactionEnd, Error: err})
		return fmt.Errorf("compaction failed: %w", err)
	}

	a.sendEvent(ch, Event{
		Type:          EventCompactionEnd,
		StatusMessage: fmt.Sprintf("Context compacted: %d tokens", result.TokensBefore),
		ContextUsage:  a.GetContextUsage(),
	})
	return nil
}

func (a *Agent) commitCompaction(msgs []provider.Message, msgIDs []string, result *ctxpkg.CompactionResult, plan *ctxpkg.CompactionPlan) error {
	if len(msgIDs) != len(msgs) || strings.TrimSpace(result.Summary) == "" {
		return fmt.Errorf("invalid compaction checkpoint")
	}
	firstKeptEntryID := ""
	for _, id := range msgIDs[result.FirstKeptIndex:] {
		if id != "" {
			firstKeptEntryID = id
			break
		}
	}
	summaryMsg := provider.NewSystemInjectedUserMessage(result.Summary)
	keptMessages := cloneMessagesWithoutUsage(msgs[result.FirstKeptIndex:])
	newMessages := []provider.Message{summaryMsg}
	newIDs := []string{""}
	pinnedID := ""
	if plan != nil && plan.PinnedUser >= 0 {
		pinnedID = msgIDs[plan.PinnedUser]
		if a.config.Session != nil && (pinnedID == "" || firstKeptEntryID == "") {
			return fmt.Errorf("missing durable tool-turn boundary")
		}
		newMessages = append(newMessages, msgs[plan.PinnedUser])
		newIDs = append(newIDs, pinnedID)
	}
	newMessages = append(newMessages, keptMessages...)
	newIDs = append(newIDs, msgIDs[result.FirstKeptIndex:]...)
	if plan != nil {
		estimator := ctxpkg.ResolveTokenEstimator(a.config.CompactionSettings, a.config.Model)
		if estimator.EstimateMessagesTokens(newMessages) >= result.TokensBefore {
			return fmt.Errorf("summary would not reduce context")
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !reflect.DeepEqual(msgs, a.messages) || !reflect.DeepEqual(msgIDs, a.messageIDs) {
		return fmt.Errorf("history changed during compaction")
	}
	if a.config.Session != nil {
		if _, err := a.config.Session.AppendCompactionWithUser(result.Summary, firstKeptEntryID, pinnedID, result.TokensBefore); err != nil {
			return fmt.Errorf("persist compaction: %w", err)
		}
	}
	a.checkpointSummary = result.Summary
	a.messages = newMessages
	a.context.Messages = newMessages
	a.messageIDs = newIDs
	return nil
}

// tryRecoverContextOverflow attempts a one-shot recovery when a request
// cannot be sent because it exceeds the model context window: first LLM
// compaction, then deterministic truncation of the oldest messages when the
// summarization request itself no longer fits. Returns true when the caller
// should retry the turn.
func (a *Agent) tryRecoverContextOverflow(ctx context.Context, ch chan<- Event, retried *bool, cause error) bool {
	if *retried || !a.config.CompactionSettings.Enabled || !a.canForceCompact() {
		return false
	}
	*retried = true
	a.sendEvent(ch, Event{Type: EventStatus, StatusMessage: fmt.Sprintf("Context too large (%v); compacting context and retrying...", cause)})
	plan := a.autoCompactionPlan(true)
	if plan == nil {
		return a.truncateHistoryForOverflow(ch)
	}
	if err := a.compact(ctx, ch, false, plan); err != nil {
		if ctx.Err() != nil || a.Aborted() {
			return true
		}
		if !provider.IsContextOverflowError(err) {
			return false
		}
		// The summarization request itself no longer fits the context window;
		// fall back to deterministic truncation so the session can recover
		// instead of failing on every subsequent message.
		a.sendEvent(ch, Event{Type: EventStatus, StatusMessage: fmt.Sprintf("Summary request exceeded the context window (%v); reducing history while preserving the current user request...", err)})
		return a.truncateHistoryForOverflow(ch)
	}
	return true
}

// maxContentRejectionStages bounds the content-rejection recovery. Stage 1
// strips images introduced since the last real user turn (the current turn's
// user message and tool results); stage 2 strips every remaining image in the
// conversation. Two stages guarantee recovery without an unbounded re-send loop.
const maxContentRejectionStages = 2

// contentRejectionPlaceholder is the model-visible replacement for an image the
// provider permanently refused. It names what happened and why so the model
// does not hallucinate about an image whose pixels are no longer available.
func contentRejectionPlaceholder(images int, detail string) string {
	reason := "the provider's content filter rejected it"
	if strings.TrimSpace(detail) != "" {
		reason = fmt.Sprintf("the provider's content filter rejected it (%s)", strings.TrimSpace(detail))
	}
	return fmt.Sprintf("[image unavailable] %d image(s) could not be sent to the model: %s. The image data has been removed from the conversation so it can continue, and you can no longer see it. If the task depends on this image, tell the user the image was blocked by the provider's content inspection and ask them to describe the content or provide a different image.", images, reason)
}

// stripImagesFromMessage removes every image content block from a message and
// records a single model-visible placeholder explaining the removal. It returns
// the rewritten message and the number of images removed.
func stripImagesFromMessage(msg provider.Message, detail string) (provider.Message, int) {
	if !containsImageContent(msg.Contents) {
		return msg, 0
	}
	kept := make([]provider.ContentBlock, 0, len(msg.Contents))
	removed := 0
	for _, block := range msg.Contents {
		if block.Type == "image" || block.Image != nil {
			removed++
			continue
		}
		kept = append(kept, block)
	}
	if removed == 0 {
		return msg, 0
	}
	if len(kept) == 0 {
		msg.Contents = nil
	} else {
		msg.Contents = kept
	}
	placeholder := contentRejectionPlaceholder(removed, detail)
	if len(msg.Contents) > 0 {
		msg.Contents = append(msg.Contents, provider.ContentBlock{Type: "text", Text: placeholder})
	}
	if strings.TrimSpace(msg.Content) == "" {
		if len(msg.Contents) == 0 {
			msg.Content = placeholder
		}
	} else {
		msg.Content = msg.Content + "\n\n" + placeholder
	}
	return msg, removed
}

// lastUserTurnIndex returns the index of the newest real (non system-injected)
// user message, or 0 when the conversation has none.
func lastUserTurnIndex(messages []provider.Message) int {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == "user" && !messages[i].SystemInjected {
			return i
		}
	}
	return 0
}

// contentOverride is one stripped message and the persisted entry it replaces.
type contentOverride struct {
	entryID string
	message provider.Message
}

// stripRefusedImages removes image blocks from the in-memory conversation (and
// mirrors the change into the request context). When stripAll is false it only
// touches messages from the newest real user turn onward; otherwise it strips
// every image in the conversation. It returns the number of images removed and
// the durable overrides to persist.
func (a *Agent) stripRefusedImages(detail string, stripAll bool) (int, []contentOverride) {
	a.mu.Lock()
	defer a.mu.Unlock()

	start := 0
	if !stripAll {
		start = lastUserTurnIndex(a.messages)
	}
	var overrides []contentOverride
	removed := 0
	for i := start; i < len(a.messages); i++ {
		stripped, count := stripImagesFromMessage(a.messages[i], detail)
		if count == 0 {
			continue
		}
		a.messages[i] = stripped
		removed += count
		if i < len(a.messageIDs) && a.messageIDs[i] != "" {
			overrides = append(overrides, contentOverride{entryID: a.messageIDs[i], message: stripped})
		}
	}
	if removed > 0 && a.context != nil {
		if len(a.context.Messages) == len(a.messages) {
			copy(a.context.Messages, a.messages)
		} else {
			a.context.Messages = append([]provider.Message(nil), a.messages...)
		}
	}
	return removed, overrides
}

// tryRecoverContentRejection recovers a turn whose provider permanently refused
// content (typically an image flagged by content inspection). It strips the
// refused images from the affected messages, records a durable override so
// replay never re-sends them, and tells the model — through the placeholder —
// that the image is unavailable and why. It returns true when the caller should
// retry the turn.
//
// Recovery is two-staged: stage 1 strips images introduced since the newest user
// turn (the common case), stage 2 strips every remaining image so the session
// always recovers. When visible output was already streamed (hasVisibleOutput),
// the session is still healed but the turn is not re-run, so no output is
// duplicated; the caller fails the turn instead.
func (a *Agent) tryRecoverContentRejection(ch chan<- Event, stage *int, hasVisibleOutput bool, cause error) bool {
	if stage == nil || cause == nil || !provider.IsContentRejectionError(cause) {
		return false
	}
	detail := provider.RetryErrorDetail(cause)

	for *stage < maxContentRejectionStages {
		*stage++
		stripAll := *stage >= maxContentRejectionStages || hasVisibleOutput

		removed, overrides := a.stripRefusedImages(detail, stripAll)
		if removed == 0 {
			// This scope held no images; widen the scope (or give up on the
			// final stage) instead of re-sending an identical request.
			continue
		}

		for _, o := range overrides {
			if a.config.Session == nil {
				break
			}
			if _, err := a.config.Session.AppendContentOverride(o.entryID, o.message, detail, ""); err != nil {
				a.sendEvent(ch, Event{Type: EventStatus, StatusMessage: fmt.Sprintf("Warning: failed to persist image removal for entry %s: %v", o.entryID, err)})
			}
		}

		scope := "this turn"
		if stripAll {
			scope = "the whole conversation"
		}
		if hasVisibleOutput {
			// The turn already streamed visible output; re-running it would
			// duplicate content. The session is healed, so fail this turn.
			a.sendEvent(ch, Event{Type: EventStatus, StatusMessage: fmt.Sprintf("The provider rejected %d image(s) during content inspection and removed them from %s; the current turn cannot be safely retried because it already produced output.", removed, scope)})
			return false
		}
		a.sendEvent(ch, Event{Type: EventStatus, StatusMessage: fmt.Sprintf("The provider rejected %d image(s) during content inspection; removed them from %s and retrying without them.", removed, scope)})
		a.sendEvent(ch, Event{Type: EventRetry, RetryAttempt: *stage, RetryMaxAttempts: maxContentRejectionStages, RetryReason: "content_rejected"})
		return true
	}
	return false
}

func (a *Agent) tryRetryStreamTimeout(ctx context.Context, ch chan<- Event, retried *int, maxRetries int, textContent, thinkContent string, cause error) bool {
	if cause == nil || (maxRetries > 0 && *retried >= maxRetries) {
		return false
	}
	if !provider.IsStreamTimeoutError(cause) {
		return false
	}
	// Only retry turns with no visible output yet: retrying an already-partially-
	// streamed turn would duplicate the partial content the user already saw.
	if textContent != "" || thinkContent != "" {
		return false
	}
	*retried++
	msg := fmt.Sprintf("⚠️ 供应商响应超时（长时间未收到数据），正在自动重试第 %d 次…", *retried)
	if maxRetries > 0 {
		msg = fmt.Sprintf("⚠️ 供应商响应超时（长时间未收到数据），正在自动重试第 %d/%d 次…", *retried, maxRetries)
	}
	delay := streamRecoveryRetryDelay(*retried)
	a.sendEvent(ch, Event{Type: EventStatus, StatusMessage: msg})
	a.sendEvent(ch, Event{Type: EventRetry, RetryAttempt: *retried, RetryMaxAttempts: maxRetries, RetryAfterMS: int(delay.Milliseconds()), RetryReason: "timeout"})
	return waitForStreamRecoveryRetry(ctx, delay)
}

// streamRecoveryRetryDelay bounds retry pressure while a provider is
// unavailable. It shares the provider backoff curve but stays in Agent Core
// because this retry resumes an already-started logical turn.
var streamRecoveryRetryDelay = func(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	return provider.RetryDelay(attempt-1, 1000)
}

// waitForStreamRecoveryRetry waits without making cancellation sluggish. A
// cancelled context still returns true so the loop reaches its canonical
// cancellation terminal path on the next iteration.
func waitForStreamRecoveryRetry(ctx context.Context, delay time.Duration) bool {
	if delay <= 0 {
		return true
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
	return true
}

// tryContinueStreamFailure recovers a turn whose provider stream failed with a
// transient transport error (connection reset, unexpected EOF, gateway 5xx,
// ...) after provider-level retries were unavailable or exhausted. When
// partial visible output was already streamed, the partial turn is persisted
// and a continuation instruction is injected so the retry resumes where the
// stream died instead of duplicating output; when nothing visible was streamed
// yet, the turn is simply re-run. Emitted tool calls block recovery: they have
// already been projected to adapters, and silently dropping them would desync
// the visible transcript. Context-overflow errors have their own recovery
// path. A timeout with no output uses the dedicated fresh-turn retry path;
// after partial output, this continuation path keeps resuming until the run is
// explicitly cancelled.
func (a *Agent) tryContinueStreamFailure(ctx context.Context, ch chan<- Event, retried *int, maxRetries int, textContent, thinkContent, thinkSignature string, replayBlocks []provider.ContentBlock, toolCalls []provider.ToolCallBlock, recoveryAssistantContents *[]provider.ContentBlock, cause error) bool {
	if cause == nil {
		return false
	}
	streamTimeout := provider.IsStreamTimeoutError(cause)
	if !streamTimeout && maxRetries > 0 && *retried >= maxRetries {
		return false
	}
	if ctx.Err() != nil {
		return false
	}
	if len(toolCalls) > 0 || provider.IsContextOverflowError(cause) {
		return false
	}
	// The dedicated timeout path retries an empty turn from scratch. Do not add
	// a continuation entry when there is no partial response to preserve.
	if streamTimeout && textContent == "" && thinkContent == "" {
		return false
	}
	if !streamTimeout && !provider.IsRetryable(cause, 0) {
		return false
	}
	*retried++

	// Persist the already-streamed partial turn so the retry continues it
	// instead of repeating it. Thinking is replayed only when its signature
	// completed; providers such as Anthropic reject unsigned thinking blocks.
	partialContents := replayBlocks
	if len(replayBlocks) == 0 && thinkContent != "" && thinkSignature != "" {
		partialContents = append(partialContents, provider.ContentBlock{Type: "thinking", Thinking: thinkContent, Signature: thinkSignature})
	}
	if textContent != "" {
		partialContents = append(partialContents, provider.ContentBlock{Type: "text", Text: textContent})
	}
	if len(partialContents) > 0 {
		if recoveryAssistantContents != nil {
			for _, block := range partialContents {
				*recoveryAssistantContents = append(*recoveryAssistantContents, cloneContentBlock(block))
			}
		}
		partial := provider.NewAssistantMessage(partialContents)
		recovery := provider.NewSystemInjectedUserMessage(buildStreamRecoveryMessage(textContent))
		a.mu.Lock()
		a.messages = append(a.messages, partial, recovery)
		a.messageIDs = append(a.messageIDs, "", "")
		a.context.Messages = append(a.context.Messages, partial, recovery)
		a.mu.Unlock()
	}

	retryMaxAttempts := maxRetries
	if streamTimeout {
		// A partial response can be continued safely, and a timeout is an
		// availability loss rather than a reason to abandon the user's task.
		retryMaxAttempts = 0
	}
	delay := streamRecoveryRetryDelay(*retried)
	a.sendEvent(ch, Event{Type: EventStatus, StatusMessage: retryCompatibilityStatus(*retried, retryMaxAttempts, int(delay.Milliseconds())), RetryStatus: true, RetryAttempt: *retried, RetryMaxAttempts: retryMaxAttempts, RetryAfterMS: int(delay.Milliseconds())})
	a.sendEvent(ch, Event{
		Type:             EventRetry,
		StatusMessage:    provider.RetryErrorDetail(cause),
		RetryAttempt:     *retried,
		RetryMaxAttempts: retryMaxAttempts,
		RetryAfterMS:     int(delay.Milliseconds()),
		RetryReason:      "stream_interrupted",
		RetryContinue:    len(partialContents) > 0,
	})
	return waitForStreamRecoveryRetry(ctx, delay)
}

func (a *Agent) setMessageID(index int, id string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if index >= 0 && index < len(a.messageIDs) {
		a.messageIDs[index] = id
	}
}

// truncateHistoryForOverflow is the last-resort context recovery used when the
// provider rejects requests for exceeding the context window and LLM-based
// compaction also fails (the summarization request itself no longer fits). It
// drops the oldest messages — cutting only at user/assistant turn boundaries —
// until the estimated request fits a safe share of the context budget, then
// persists the cut as a compaction entry so sessions that are rebuilt from
// storage (e.g. messaging channel sessions) keep the truncated state.
func (a *Agent) truncateHistoryForOverflow(ch chan<- Event) bool {
	a.mu.RLock()
	msgs := make([]provider.Message, len(a.messages))
	copy(msgs, a.messages)
	msgIDs := append([]string(nil), a.messageIDs...)
	a.mu.RUnlock()

	if len(msgs) == 0 {
		return false
	}

	estimator := ctxpkg.ResolveTokenEstimator(a.config.CompactionSettings, a.config.Model)
	fixed := a.frozenTokens + estimator.EstimateTokens(a.buildSessionContextMessage())
	tokensBefore := fixed + estimator.EstimateMessagesTokens(msgs)

	budget, reserve, window, hasBudget := a.requestTokenBudget()
	target := int(float64(budget) * 0.6)
	fits := func(candidate []provider.Message) bool {
		return target > 0 && fixed+estimator.EstimateMessagesTokens(candidate) <= target
	}

	// Candidate cuts start at user/assistant messages only (never at a tool
	// result). When a session is attached, the first kept message must have an
	// entry ID so the cut can be persisted and replayed consistently.
	cut := -1
	lastUser := lastUserTurnIndex(msgs)
	for i := 1; i <= lastUser; i++ {
		if msgs[i].Role != "user" && msgs[i].Role != "assistant" {
			continue
		}
		if a.config.Session != nil && (i >= len(msgIDs) || msgIDs[i] == "") {
			continue
		}
		cut = i
		if fits(msgs[i:]) {
			break
		}
	}
	if cut < 0 {
		if !hasBudget {
			return false
		}
		_, _, replaced := a.replaceLargestToolResultForContext(tokensBefore, budget, window, reserve)
		return replaced
	}

	note := fmt.Sprintf("[Context recovery] The provider rejected the request for exceeding the context window and automatic summarization failed, so %d older messages were dropped without a summary to recover. Earlier context is no longer available.", cut)
	if err := a.commitCompaction(msgs, msgIDs, &ctxpkg.CompactionResult{Summary: note, FirstKeptIndex: cut, TokensBefore: tokensBefore}, nil); err != nil {
		a.sendEvent(ch, Event{Type: EventStatus, StatusMessage: err.Error()})
		return false
	}

	a.sendEvent(ch, Event{Type: EventStatus, StatusMessage: fmt.Sprintf("Context recovery: dropped %d oldest messages after provider context overflow", cut)})
	return true
}
