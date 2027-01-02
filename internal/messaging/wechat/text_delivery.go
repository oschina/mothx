package wechat

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/oschina/mothx/internal/messaging"
)

// Each checkpoint identifies the next stable chunk and the remaining sends
// for the original inbound message, including progress already sent.
type textDeliveryState struct {
	Version      int    `json:"version"`
	Next         int    `json:"next"`
	Remaining    int    `json:"remaining"`
	ReplyContext string `json:"replyContext"`
	MoreID       string `json:"moreId,omitempty"`
}

func (s *replySession) sendDurableText(ctx context.Context, text, operationID string, raw []byte, checkpoint func(context.Context, []byte) error, moreID string) messaging.DurableDeliveryResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := textDeliveryState{Version: 1, Remaining: s.remaining, ReplyContext: s.contextToken}
	if len(raw) > 0 && string(raw) != "{}" && string(raw) != "null" {
		if err := json.Unmarshal(raw, &state); err != nil || state.Version != 1 {
			return messaging.DurableDeliveryResult{Status: "failed", FailureCode: "invalid_text_checkpoint"}
		}
	}
	chunks := chunkText(text, wechatMessageTextLimit-replyFooterLen(0))
	if strings.TrimSpace(text) == "" {
		chunks = nil
	}
	if state.Next < 0 || state.Next > len(chunks) || state.Remaining < 0 || state.Remaining > wechatMaxRepliesPerMessage {
		return messaging.DurableDeliveryResult{Status: "failed", FailureCode: "invalid_text_checkpoint"}
	}
	if moreID != "" && state.MoreID != moreID {
		state.MoreID = moreID
		state.Remaining = s.remaining
		state.ReplyContext = s.contextToken
	}
	result := messaging.DurableDeliveryResult{}
	save := func() bool {
		result.ProviderState, _ = json.Marshal(state)
		if checkpoint != nil {
			if err := checkpoint(ctx, result.ProviderState); err != nil {
				result.Status, result.FailureCode = "uncertain", "text_checkpoint_failed"
				return false
			}
		}
		return true
	}
	// Freeze the budget and reply context before any provider effect. A crash
	// can then retry the same chunk with the same ID, content and footer.
	if !save() {
		return result
	}
	for state.Next < len(chunks) && state.Remaining > 0 {
		clientID := StableClientID(fmt.Sprintf("%s:%d", operationID, state.Next))
		result.ProviderMessageID = clientID
		if err := s.bot.sendChunkWithClientID(ctx, s.userID, chunks[state.Next], state.ReplyContext, state.Remaining-1, clientID); err != nil {
			result.Status, result.FailureCode = wechatSendFailureStatus(err), wechatErrorCode(err)
			return result
		}
		state.Next++
		state.Remaining--
		s.remaining = state.Remaining
		if !save() {
			return result
		}
	}
	result.Status = "delivered"
	if state.Next < len(chunks) {
		result.Status = "waiting_more"
	}
	return result
}
