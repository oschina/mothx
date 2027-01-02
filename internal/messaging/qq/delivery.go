package qq

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"strings"
	"time"

	"github.com/oschina/mothx/internal/messaging"
	"github.com/oschina/mothx/internal/session"
)

const maxUploadBytes = 20 << 20

type textCheckpoint struct {
	Next int `json:"next"`
}

func messageSequence(id string, index int) uint32 {
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(id))
	return (hash.Sum32()+uint32(index))%65535 + 1
}
func replyMessage(context string) string {
	var reply struct {
		MessageID string `json:"messageId"`
	}
	_ = json.Unmarshal([]byte(context), &reply)
	return reply.MessageID
}

func (b *Bot) SendMessage(ctx context.Context, target, text string) error {
	_, err := b.sendText(ctx, target, "", session.GenerateID(), text, nil, nil)
	return err
}

func (b *Bot) send(ctx context.Context, target string, body map[string]any) (string, error) {
	endpoint, err := targetPath(target, "messages")
	if err != nil {
		return "", err
	}
	var result struct {
		ID string `json:"id"`
	}
	if err := b.client.call(ctx, "POST", endpoint, body, &result); err != nil {
		return "", err
	}
	if result.ID == "" {
		return "", errors.New("QQ message receipt is missing")
	}
	return result.ID, nil
}

func (b *Bot) sendText(ctx context.Context, target, replyID, id, text string, state []byte, checkpoint func(context.Context, []byte) error) (messaging.DurableDeliveryResult, error) {
	var progress textCheckpoint
	if len(state) > 0 && json.Unmarshal(state, &progress) != nil {
		return messaging.DurableDeliveryResult{Status: "failed", FailureCode: "invalid_checkpoint"}, nil
	}
	runes := []rune(text)
	chunks := (len(runes) + 1999) / 2000
	if progress.Next < 0 || progress.Next > chunks {
		return messaging.DurableDeliveryResult{Status: "failed", FailureCode: "invalid_checkpoint"}, nil
	}
	result := messaging.DurableDeliveryResult{Status: "delivered", ProviderState: state}
	for progress.Next < chunks {
		index := progress.Next
		body := map[string]any{"content": string(runes[index*2000 : min((index+1)*2000, len(runes))]), "msg_type": 0, "msg_seq": messageSequence(id, index)}
		if replyID != "" {
			body["msg_id"] = replyID
		}
		messageID, err := b.send(ctx, target, body)
		if err != nil {
			failed := deliveryError(err, false)
			failed.ProviderState = result.ProviderState
			return failed, err
		}
		progress.Next++
		result.ProviderMessageID = messageID
		result.ProviderState, _ = json.Marshal(progress)
		if checkpoint != nil {
			if err := checkpoint(ctx, result.ProviderState); err != nil {
				result.Status = "uncertain"
				result.FailureCode = "checkpoint_failed"
				return result, err
			}
		}
	}
	return result, nil
}

func deliveryError(err error, upload bool) messaging.DurableDeliveryResult {
	result := messaging.DurableDeliveryResult{Status: "uncertain", FailureCode: "transport_error"}
	var apiErr *apiError
	if errors.As(err, &apiErr) {
		result.Status = "failed"
		result.FailureCode = fmt.Sprintf("qq_api_%d", apiErr.Code)
		if apiErr.Status == 429 || (upload && apiErr.Status >= 500) {
			result.Status = "retry_wait"
			result.FailureCode = "transport_error"
		}
	} else if upload {
		result.Status = "retry_wait"
	}
	if result.Status == "retry_wait" {
		next := time.Now().Add(5 * time.Second)
		result.NextAttemptAt = &next
	}
	return result
}

func (b *Bot) upload(ctx context.Context, target, filename string, kind messaging.AttachmentKind, open func(context.Context) (io.ReadCloser, error)) (string, error) {
	if open == nil {
		return "", errors.New("QQ artifact reader is missing")
	}
	reader, err := open(ctx)
	if err != nil {
		return "", err
	}
	defer reader.Close()
	data, err := io.ReadAll(io.LimitReader(reader, maxUploadBytes+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxUploadBytes {
		return "", &apiError{Status: 413}
	}
	fileType := 4
	switch kind {
	case messaging.AttachmentImage:
		fileType = 1
	case messaging.AttachmentVideo:
		fileType = 2
	case messaging.AttachmentAudio:
		fileType = 3
	}
	endpoint, err := targetPath(target, "files")
	if err != nil {
		return "", err
	}
	var result struct {
		Info string `json:"file_info"`
	}
	body := map[string]any{"file_type": fileType, "srv_send_msg": false, "file_data": base64.StdEncoding.EncodeToString(data)}
	if fileType == 4 {
		body["file_name"] = filename
	}
	if err := b.client.call(ctx, "POST", endpoint, body, &result); err != nil {
		return "", err
	}
	if result.Info == "" {
		return "", errors.New("QQ upload receipt is missing")
	}
	return result.Info, nil
}

func (b *Bot) sendMedia(ctx context.Context, target, replyID, id, asset string) (string, error) {
	if asset == "" {
		return "", errors.New("QQ uploaded asset is missing")
	}
	body := map[string]any{"content": " ", "msg_type": 7, "msg_seq": messageSequence(id, 0), "media": map[string]string{"file_info": asset}}
	if replyID != "" {
		body["msg_id"] = replyID
	}
	return b.send(ctx, target, body)
}

func (b *Bot) ExecuteDurableDelivery(ctx context.Context, request messaging.DurableDeliveryRequest) (messaging.DurableDeliveryResult, error) {
	if request.Intent.Platform != "qq" {
		return messaging.DurableDeliveryResult{Status: "failed", FailureCode: "delivery_platform_mismatch"}, nil
	}
	var frozen struct {
		ReplyMessageID string `json:"replyMessageId"`
		ReplyContext   string `json:"replyContext"`
		Fallback       string `json:"fallback"`
	}
	_ = json.Unmarshal(request.Intent.TransportContext, &frozen)
	replyID := frozen.ReplyMessageID
	if replyID == "" {
		replyID = replyMessage(frozen.ReplyContext)
	}
	operation := request.Operation
	switch operation.OperationKind {
	case "send_text", "send_fallback_text":
		text := request.Caption
		if operation.OperationKind == "send_fallback_text" {
			text = frozen.Fallback
		}
		result, _ := b.sendText(ctx, request.Intent.TargetID, replyID, operation.ID, text, operation.ProviderState, request.Checkpoint)
		return result, nil
	case "upload_artifact":
		asset, err := b.upload(ctx, request.Intent.TargetID, request.ArtifactFilename, request.ArtifactKind, request.OpenArtifact)
		if err != nil {
			return deliveryError(err, true), nil
		}
		return messaging.DurableDeliveryResult{Status: "uploaded", ProviderAssetID: asset}, nil
	case "send_artifact":
		if request.Dependency == nil {
			return messaging.DurableDeliveryResult{Status: "failed", FailureCode: "upload_missing"}, nil
		}
		id, err := b.sendMedia(ctx, request.Intent.TargetID, replyID, operation.ID, request.Dependency.ProviderAssetID)
		if err != nil {
			return deliveryError(err, false), nil
		}
		return messaging.DurableDeliveryResult{Status: "delivered", ProviderMessageID: id}, nil
	default:
		return messaging.DurableDeliveryResult{Status: "failed", FailureCode: "unsupported_operation"}, nil
	}
}

func (b *Bot) deliver(ctx context.Context, msg messaging.InboundMessage, response messaging.MessageResponse) error {
	texts := response.TextDeliveries
	if len(texts) == 0 && response.TextDelivery != nil {
		texts = []messaging.OutboundText{*response.TextDelivery}
	}
	if len(texts) == 0 && strings.TrimSpace(response.Text) != "" {
		if _, err := b.sendText(ctx, msg.ChatID, msg.MessageID, msg.MessageID+":reply", response.Text, nil, nil); err != nil {
			return err
		}
	}
	for _, text := range texts {
		if text.Prepare != nil {
			if err := text.Prepare(ctx); err != nil {
				return err
			}
		}
		var state []byte
		if text.State != nil {
			state = text.State()
		}
		content := text.Text
		if content == "" {
			content = response.Text
		}
		result, err := b.sendText(ctx, text.TargetID, text.ReplyMessageID, text.ID, content, state, text.Checkpoint)
		if text.Complete != nil {
			text.Complete(ctx, result.Status, result.ProviderMessageID, result.FailureCode)
		}
		if err != nil {
			return err
		}
	}
	for _, attachment := range response.Attachments {
		if err := b.deliverAttachment(ctx, attachment); err != nil {
			return err
		}
	}
	return nil
}

func (b *Bot) deliverAttachment(ctx context.Context, attachment messaging.OutboundAttachment) error {
	if attachment.Prepare != nil {
		if err := attachment.Prepare(ctx); err != nil {
			return err
		}
	}
	asset := attachment.ProviderAssetID
	if asset == "" {
		var err error
		asset, err = b.upload(ctx, attachment.TargetID, attachment.Filename, attachment.Kind, attachment.Open)
		result := messaging.DurableDeliveryResult{Status: "uploaded", ProviderAssetID: asset}
		if err != nil {
			result = deliveryError(err, true)
		}
		if attachment.CompleteUpload != nil {
			attachment.CompleteUpload(ctx, result.Status, result.ProviderAssetID, "", result.FailureCode)
		}
		if err != nil {
			return err
		}
	}
	if attachment.PrepareSend != nil {
		if err := attachment.PrepareSend(ctx); err != nil {
			return err
		}
	}
	id, err := b.sendMedia(ctx, attachment.TargetID, replyMessage(attachment.ReplyContext), attachment.SendOperationID, asset)
	result := messaging.DurableDeliveryResult{Status: "delivered"}
	if err != nil {
		result = deliveryError(err, false)
	}
	if attachment.CompleteSend != nil {
		attachment.CompleteSend(ctx, result.Status, asset, id, result.FailureCode)
	} else if attachment.Complete != nil {
		attachment.Complete(ctx, result.Status, id, result.FailureCode)
	}
	return err
}
