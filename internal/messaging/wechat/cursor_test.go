package wechat

import (
	"context"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/oschina/mothx/internal/messaging"
)

func startLifecycleTestBot(t *testing.T, handler messaging.MessageHandler) (*Bot, *atomic.Int32) {
	path := filepath.Join(t.TempDir(), "review.json")
	if err := SaveCredentials(&Credentials{UserID: "test", BaseURL: "https://example.test"}, path); err != nil {
		t.Fatal(err)
	}
	bot := NewBot(BotOptions{CredPath: path})
	var received atomic.Bool
	var sends atomic.Int32
	bot.client.HTTP = &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		body := `{"ret":0}`
		switch r.URL.Path {
		case "/ilink/bot/getupdates":
			if received.Swap(true) {
				<-r.Context().Done()
				return nil, r.Context().Err()
			}
			body = `{"ret":0,"get_updates_buf":"next","msgs":[{"message_id":7,"from_user_id":"tester","create_time_ms":1,"message_type":1,"item_list":[{"type":1,"text_item":{"text":"hello"}}]}]}`
		case "/ilink/bot/sendmessage":
			sends.Add(1)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header), Request: r}, nil
	})}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- bot.Start(ctx, handler) }()
	t.Cleanup(func() { cancel(); <-done })
	return bot, &sends
}

func TestCursorWaitsForInboundAdmission(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	defer close(release)
	bot, _ := startLifecycleTestBot(t, func(context.Context, messaging.InboundMessage) (messaging.MessageResponse, error) {
		close(started)
		<-release
		return messaging.MessageResponse{}, nil
	})
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("no inbound message")
	}
	disk, err := LoadCredentials(bot.credPath)
	if err != nil {
		t.Fatal(err)
	}
	if disk.GetUpdatesBuf == "next" {
		t.Error("durable cursor advanced before handler accepted any input")
	}
}

func TestProgressReservesFinalTextBudget(t *testing.T) {
	status := make(chan string, 1)
	bot, sends := startLifecycleTestBot(t, func(_ context.Context, m messaging.InboundMessage) (messaging.MessageResponse, error) {
		for i := 0; i < 70; i++ {
			m.ProgressFunc("progress")
		}
		return messaging.MessageResponse{TextDelivery: &messaging.OutboundText{ID: "op", Text: "final", Complete: func(_ context.Context, state, _, _ string) { status <- state }}}, nil
	})
	select {
	case state := <-status:
		queue := bot.pendingReply("tester")
		queue.mu.Lock()
		defer queue.mu.Unlock()
		if state == "delivered" && len(queue.chunks) == 1 && queue.chunks[0] == "final" {
			t.Errorf("status=%s, progress sends=%d, final response is still queued in memory", state, sends.Load())
		}
	case <-time.After(time.Second * 2):
		t.Fatal("no final state")
	}
}

func TestCursorAcknowledgementsPreserveBatchOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials.json")
	creds := &Credentials{UserID: "first", GetUpdatesBuf: "initial"}
	if err := SaveCredentials(creds, path); err != nil {
		t.Fatal(err)
	}
	bot := NewBot(BotOptions{CredPath: path})
	bot.creds = creds
	acks := &cursorAcks{bot: bot, creds: creds}
	first := acks.begin("first", 2)
	second := acks.begin("second", 1)
	acks.accept(second)
	acks.begin("third", 0)
	acks.accept(first)
	disk, err := LoadCredentials(path)
	if err != nil || disk.GetUpdatesBuf != "initial" {
		t.Fatal("cursor passed an unaccepted message")
	}
	acks.accept(first)
	disk, err = LoadCredentials(path)
	if err != nil || disk.GetUpdatesBuf != "third" || acks.tail != nil {
		t.Fatal("cursor did not include all consecutive accepted batches")
	}
}

func TestPreviousLoginCannotOverwriteCredentials(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials.json")
	old := &Credentials{UserID: "old-account", GetUpdatesBuf: "old"}
	if err := SaveCredentials(old, path); err != nil {
		t.Fatal(err)
	}
	bot := NewBot(BotOptions{CredPath: path})
	bot.creds = old
	current := &Credentials{UserID: "new-account", GetUpdatesBuf: "new"}
	if err := SaveCredentials(current, path); err != nil {
		t.Fatal(err)
	}
	bot.persistCursor(old, "old-response")
	disk, err := LoadCredentials(path)
	if err != nil || *disk != *current {
		t.Fatal("previous bot overwrote new login")
	}
	cleared, err := updateCurrentCredentials(path, *old, nil)
	if err != nil || cleared {
		t.Fatal("previous bot cleared new login")
	}
}

func TestCursorAdmissionAllowsNextMessageDuringExecution(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials.json")
	if err := SaveCredentials(&Credentials{UserID: "bot", BaseURL: "https://example.test"}, path); err != nil {
		t.Fatal(err)
	}
	bot := NewBot(BotOptions{CredPath: path})
	var polls atomic.Int32
	bot.client.HTTP = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		body := "{\"ret\":0}"
		if req.URL.Path == "/ilink/bot/getupdates" {
			switch polls.Add(1) {
			case 1:
				body = "{\"ret\":0,\"get_updates_buf\":\"one\",\"msgs\":[{\"message_id\":1,\"from_user_id\":\"chat\",\"message_type\":1,\"item_list\":[{\"type\":1,\"text_item\":{\"text\":\"work\"}}]}]}"
			case 2:
				body = "{\"ret\":0,\"get_updates_buf\":\"two\",\"msgs\":[{\"message_id\":2,\"from_user_id\":\"chat\",\"message_type\":1,\"item_list\":[{\"type\":1,\"text_item\":{\"text\":\"/stop\"}}]}]}"
			default:
				<-req.Context().Done()
				return nil, req.Context().Err()
			}
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	first := make(chan struct{})
	second := make(chan struct{})
	release := make(chan struct{})
	finished := make(chan struct{})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- bot.Start(ctx, func(_ context.Context, msg messaging.InboundMessage) (messaging.MessageResponse, error) {
			if msg.Text == "work" {
				msg.Accepted()
				msg.Accepted()
				close(first)
				<-release
				close(finished)
			} else {
				msg.Accepted()
				close(second)
			}
			return messaging.MessageResponse{}, nil
		})
	}()
	t.Cleanup(func() { close(release); cancel(); <-done; <-finished })
	for _, received := range []<-chan struct{}{first, second} {
		select {
		case <-received:
		case <-time.After(2 * time.Second):
			t.Fatal("polling blocked behind execution")
		}
	}
	disk, err := LoadCredentials(path)
	if err != nil || disk.GetUpdatesBuf != "two" {
		t.Fatal("admitted input was not checkpointed while execution continued")
	}
}
