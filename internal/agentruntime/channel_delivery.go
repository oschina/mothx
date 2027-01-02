package agentruntime

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// ChannelDeliveryTarget is frozen in the private execution intent at ingress.
// ReplyContext belongs to the transport and must never enter provider prompts.
type ChannelDeliveryTarget struct {
	ReplyBudget    int    `json:"replyBudget,omitempty"`
	Platform       string `json:"platform"`
	TargetID       string `json:"targetId"`
	ReplyMessageID string `json:"replyMessageId,omitempty"`
	ReplyContext   string `json:"replyContext,omitempty"`
}

// ReadChannelDeliveryTarget also distinguishes channel submissions from WebUI
// work in a bound session, which can share the same canonical RuntimeSource.
func ReadChannelDeliveryTarget(ctx context.Context, sessionDir, runID string) (*ChannelDeliveryTarget, error) {
	run, err := GetDurableRun(ctx, sessionDir, runID)
	if err != nil || run == nil || run.IntentID == "" {
		return nil, err
	}
	intent, err := (RunStore{SessionDir: sessionDir}).GetIntent(run.IntentID)
	if err != nil || intent == nil {
		return nil, err
	}
	var request struct {
		Target *ChannelDeliveryTarget `json:"channelDelivery"`
	}
	if err := json.Unmarshal(intent.Request, &request); err != nil {
		return nil, fmt.Errorf("decode channel delivery target: %w", err)
	}
	return request.Target, nil
}

// PlanChannelDelivery uses the same transport capabilities and frozen text for
// synchronous, detached and recovered channel runs.
func PlanChannelDelivery(sessionID, runID string, target ChannelDeliveryTarget, caption string, artifacts []SessionAttachment) (DeliveryPlan, string, error) {
	capability := DeliveryCapability{Text: true}
	switch strings.ToLower(strings.TrimSpace(target.Platform)) {
	case "wechat", "qq":
		capability.SendImage, capability.SendFile, capability.SendVideo = true, true, true
	case "feishu":
		capability.SendImage, capability.SendFile = true, true
	}
	frozen := map[string]any{
		"replyBudget":    target.ReplyBudget,
		"replyMessageId": strings.TrimSpace(target.ReplyMessageID),
		"replyContext":   target.ReplyContext,
		"caption":        caption,
	}
	transport, _ := json.Marshal(frozen)
	plan, fallback, err := PlanDelivery(DeliveryPlanRequest{
		SessionID: sessionID, RunID: runID, Platform: target.Platform, TargetID: target.TargetID,
		ReplyMessageID: target.ReplyMessageID, TransportContext: transport,
		Caption: caption, Attachments: artifacts, Capability: capability,
	})
	if err == nil && fallback != "" {
		frozen["fallback"] = fallback
		plan.Intent.TransportContext, _ = json.Marshal(frozen)
	}
	return plan, fallback, err
}
