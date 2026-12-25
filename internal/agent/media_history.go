package agent

import (
	"fmt"
	"slices"
	"strings"

	ctxpkg "github.com/oschina/mothx/internal/context"
	"github.com/oschina/mothx/internal/provider"
)

type readMediaSize struct {
	images, audio, video int
	bytes                int64
	oversized            bool
}

func (size readMediaSize) hasMedia() bool {
	return size.images+size.audio+size.video > 0
}

func measureReadMedia(message provider.Message, limits imageRequestBudget) readMediaSize {
	var size readMediaSize
	for _, block := range message.Contents {
		switch mediaBlockKind(block) {
		case "image":
			payload := encodedImagePayloadBytes(block.Image)
			size.images++
			size.bytes += payload
			size.oversized = size.oversized || limits.maxSingleBytes > 0 && payload > limits.maxSingleBytes
		case "audio":
			size.audio++
		case "video":
			size.video++
		}
	}
	return size
}

func omitReadMedia(message provider.Message, size readMediaSize) provider.Message {
	text := message.Content
	if text == "" {
		var parts []string
		for _, block := range message.Contents {
			if block.Type == "text" && block.Text != "" {
				parts = append(parts, block.Text)
			}
		}
		text = strings.Join(parts, "\n")
	}
	note := fmt.Sprintf("[Earlier read media omitted for this request's budget: %d images, %d audio clips, %d videos. Only the description is available.]", size.images, size.audio, size.video)
	message.Content = strings.TrimSpace(text + "\n" + note)
	message.Contents = nil
	return message
}

func lastAssistantIndex(messages []provider.Message) int {
	lastAssistant := len(messages) - 1
	for lastAssistant >= 0 && messages[lastAssistant].Role != "assistant" {
		lastAssistant--
	}
	return lastAssistant
}

func (a *Agent) fitReadMedia(messages []provider.Message) []provider.Message {
	lastAssistant := lastAssistantIndex(messages)
	if lastAssistant <= 0 {
		return messages
	}
	limits := providerImageRequestBudget(a.config.Provider, a.config.Vendor)
	type candidate struct {
		index int
		size  readMediaSize
	}
	var candidates []candidate
	var imageCount int
	var imageBytes int64
	for index, message := range messages {
		size := measureReadMedia(message, limits)
		imageCount += size.images
		imageBytes += size.bytes
		if index < lastAssistant && message.Role == "toolResult" && message.ToolName == "read" && size.hasMedia() {
			candidates = append(candidates, candidate{index, size})
		}
	}
	if len(candidates) == 0 {
		return messages
	}
	budget, _, _, bounded := a.requestTokenBudget()
	estimator := ctxpkg.ResolveTokenEstimator(a.config.CompactionSettings, a.config.Model)
	excess := 0
	if bounded {
		excess = ctxpkg.MeasureRequest(messages, estimator, a.frozenTokens, 0).GuardTokens - budget
	}
	var projected []provider.Message
	for _, item := range candidates {
		overCount := limits.maxImages > 0 && imageCount > limits.maxImages
		overBytes := limits.maxTotalBytes > 0 && imageBytes > limits.maxTotalBytes
		imagePressure := item.size.images > 0 && (item.size.oversized || overCount || overBytes)
		if !imagePressure && excess <= 0 {
			continue
		}
		original := messages[item.index]
		replacement := omitReadMedia(original, item.size)
		saved := ctxpkg.EstimateGuardTokens(original, estimator) - ctxpkg.EstimateGuardTokens(replacement, estimator)
		if !imagePressure && saved <= 0 {
			continue
		}
		if projected == nil {
			projected = slices.Clone(messages)
			clearProjectedUsage(projected[item.index+1:])
			if bounded {
				excess = ctxpkg.MeasureRequest(projected, estimator, a.frozenTokens, 0).GuardTokens - budget
			}
		}
		projected[item.index] = replacement
		excess -= saved
		imageCount -= item.size.images
		imageBytes -= item.size.bytes
	}
	if projected != nil {
		return projected
	}
	return messages
}
