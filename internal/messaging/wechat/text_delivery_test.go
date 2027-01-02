package wechat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/messaging"
	"github.com/oschina/mothx/internal/session"
)

func TestDurableTextReplayUsesIdenticalChunks(t *testing.T) {
	b := NewBot(BotOptions{})
	b.creds = &Credentials{UserID: "bot", BaseURL: "https://example.test"}
	var messages []WireMessage
	b.client.HTTP = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		var payload struct{ Msg WireMessage }
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			return nil, err
		}
		messages = append(messages, payload.Msg)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"ret":0}`)), Header: make(http.Header), Request: r}, nil
	})}
	for _, size := range []int{5, 4100} {
		messages = nil
		text := strings.Repeat("x", size)
		if err := b.newReplySession("chat", "").SendWithClientID(t.Context(), text, "test-op"); err != nil {
			t.Fatal(err)
		}
		live := len(messages)
		res, err := b.ExecuteDurableDelivery(t.Context(), messaging.DurableDeliveryRequest{Intent: session.DeliveryIntent{Platform: "wechat", TargetID: "chat"}, Operation: session.DeliveryOperation{ID: "test-op", OperationKind: "send_text", IdempotencyKey: "test-op"}, Caption: text})
		if err != nil || res.Status != "delivered" {
			t.Fatalf("replay: %v %v", res.Status, err)
		}
		if live != len(messages)-live || messages[0].ClientID != messages[live].ClientID {
			t.Errorf("text length %d: live requests=%d, replay requests=%d, first client ID matches=%v", size, live, len(messages)-live, messages[0].ClientID == messages[live].ClientID)
		}
		if !reflect.DeepEqual(messages[:live], messages[live:]) {
			t.Fatal("live and recovered payloads differ")
		}
	}
	messages = nil
	result, err := b.ExecuteDurableDelivery(t.Context(), messaging.DurableDeliveryRequest{
		Intent:    session.DeliveryIntent{Platform: "wechat", TargetID: "chat", TransportContext: []byte(`{"replyBudget":3}`)},
		Operation: session.DeliveryOperation{ID: "background-op", OperationKind: "send_text"},
		Caption:   strings.Repeat("x", 4*(wechatMessageTextLimit-replyFooterLen(0))),
	})
	if err != nil || result.Status != "waiting_more" || len(messages) != 3 {
		t.Fatalf("background final budget = %s, sends = %d, error = %v", result.Status, len(messages), err)
	}
}

func TestDurableTextContinuationSurvivesRestart(t *testing.T) {
	bot := NewBot(BotOptions{})
	bot.creds = &Credentials{UserID: "bot", BaseURL: "https://example.test"}
	var sent []WireMessage
	bot.client.HTTP = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		var payload struct{ Msg WireMessage }
		if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
			return nil, err
		}
		sent = append(sent, payload.Msg)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("{\"ret\":0}")), Header: make(http.Header)}, nil
	})}
	text := strings.Repeat("x", 23*(wechatMessageTextLimit-replyFooterLen(0)))
	var stored []byte
	checkpoint := func(_ context.Context, state []byte) error {
		stored = append([]byte(nil), state...)
		return nil
	}
	reply := bot.newReplySession("chat", "original-context")
	for i := 0; i < 70; i++ {
		if err := reply.SendProgress(t.Context(), "progress"); err != nil {
			t.Fatal(err)
		}
	}
	if len(sent) != 7 {
		t.Fatalf("progress sends = %d", len(sent))
	}
	sent = nil
	result := reply.sendDurableText(t.Context(), text, "operation", nil, checkpoint, "")
	if result.Status != "waiting_more" || len(sent) != 3 {
		t.Fatalf("initial result = %s, sent = %d", result.Status, len(sent))
	}
	// Reconstruct the reply session just as a restarted transport would.
	result, err := bot.ExecuteDurableDelivery(t.Context(), messaging.DurableDeliveryRequest{
		Intent:    session.DeliveryIntent{Platform: "wechat", TargetID: "chat"},
		Operation: session.DeliveryOperation{ID: "operation", OperationKind: "send_text", ProviderState: stored},
		Caption:   text, Checkpoint: checkpoint,
	})
	if err != nil || result.Status != "waiting_more" || len(sent) != 3 {
		t.Fatalf("automatic replay = %s, sent = %d, error = %v", result.Status, len(sent), err)
	}
	result = bot.newReplySession("chat", "more-context").sendDurableText(t.Context(), text, "operation", stored, checkpoint, "more-1")
	if result.Status != "waiting_more" || len(sent) != 13 {
		t.Fatalf("first continuation = %s, sent = %d", result.Status, len(sent))
	}
	result = bot.newReplySession("chat", "more-context").sendDurableText(t.Context(), text, "operation", stored, checkpoint, "more-1")
	if result.Status != "waiting_more" || len(sent) != 13 {
		t.Fatal("duplicate continuation consumed another reply budget")
	}
	result = bot.newReplySession("chat", "last-context").sendDurableText(t.Context(), text, "operation", stored, checkpoint, "more-2")
	if result.Status != "delivered" || len(sent) != 23 {
		t.Fatalf("last continuation = %s, sent = %d", result.Status, len(sent))
	}
	for i, message := range sent {
		if message.ClientID != StableClientID(fmt.Sprintf("operation:%d", i)) {
			t.Fatalf("chunk %d has wrong id", i)
		}
		wantContext := "original-context"
		if i >= 13 {
			wantContext = "last-context"
		} else if i >= 3 {
			wantContext = "more-context"
		}
		if message.ContextToken != wantContext {
			t.Fatalf("chunk %d has wrong reply context", i)
		}
	}
}

func TestDurableTextStopsWhenCheckpointFails(t *testing.T) {
	bot := NewBot(BotOptions{})
	bot.creds = &Credentials{UserID: "bot", BaseURL: "https://example.test"}
	var sent []WireMessage
	bot.client.HTTP = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		var payload struct{ Msg WireMessage }
		if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
			return nil, err
		}
		sent = append(sent, payload.Msg)
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader("{\"ret\":0}")), Header: make(http.Header)}, nil
	})}
	var stored []byte
	checkpoint := func(_ context.Context, state []byte) error {
		if len(sent) > 0 {
			return errors.New("simulated loss before checkpoint commit")
		}
		stored = append([]byte(nil), state...)
		return nil
	}
	text := strings.Repeat("x", 6000)
	result := bot.newReplySession("chat", "original").sendDurableText(t.Context(), text, "operation", nil, checkpoint, "")
	if result.Status != "uncertain" || len(sent) != 1 {
		t.Fatalf("checkpoint failure = %s, sends = %d", result.Status, len(sent))
	}
	// Simulate the process dying before reporting the uncertain result. Its
	// last committed checkpoint must reproduce the identical provider request.
	result = bot.newReplySession("chat", "changed").sendDurableText(t.Context(), text, "operation", stored, nil, "")
	if result.Status != "delivered" || len(sent) != 3 || !reflect.DeepEqual(sent[0], sent[1]) {
		t.Fatal("recovery changed an uncheckpointed chunk or sent past the failure")
	}
}

func TestFailedProgressAttemptsPreserveFinalReplyBudget(t *testing.T) {
	bot := NewBot(BotOptions{})
	bot.creds = &Credentials{UserID: "bot", BaseURL: "https://example.test"}
	attempts := 0
	bot.client.HTTP = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		attempts++
		return nil, errors.New("provider outcome unknown")
	})}
	reply := bot.newReplySession("chat", "context")
	for i := 0; i < 70; i++ {
		_ = reply.SendProgress(t.Context(), "progress")
	}
	if attempts != 7 || reply.remaining != 3 {
		t.Fatalf("progress attempts = %d, final budget = %d", attempts, reply.remaining)
	}
}
