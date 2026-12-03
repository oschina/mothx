package session

import (
	"testing"
	"time"

	"github.com/oschina/mothx/internal/provider"
)

func TestGetRunMessagesFiltersByRunID(t *testing.T) {
	mgr := New(t.TempDir(), t.TempDir())
	if err := mgr.Init(); err != nil {
		t.Fatal(err)
	}
	sessionID := mgr.GetHeader().ID
	ts := time.Now()
	for _, tc := range []struct{ runID, text string }{{"run-a", "answer A"}, {"run-b", "answer B"}, {"run-a", "answer A2"}} {
		entry := MessageEntry{
			EntryBase: EntryBase{Type: EntryMessage, ID: GenerateID(), Timestamp: ts},
			Message:   provider.NewAssistantMessage([]provider.ContentBlock{{Type: "text", Text: tc.text}}),
		}
		if _, err := mgr.AppendEventStoreEntries(t.Context(), tc.runID, "", []interface{}{entry}); err != nil {
			t.Fatalf("append %s: %v", tc.runID, err)
		}
	}

	messagesA, err := GetRunMessages(mgr.GetSessionDir(), sessionID, "run-a")
	if err != nil {
		t.Fatal(err)
	}
	if len(messagesA) != 2 {
		t.Fatalf("run-a messages = %d, want 2", len(messagesA))
	}
	messagesB, err := GetRunMessages(mgr.GetSessionDir(), sessionID, "run-b")
	if err != nil {
		t.Fatal(err)
	}
	if len(messagesB) != 1 || messagesB[0].Contents[0].Text != "answer B" {
		t.Fatalf("run-b messages = %#v", messagesB)
	}

	// Unknown runs and missing stores yield no messages, not another run's data.
	if messages, err := GetRunMessages(mgr.GetSessionDir(), sessionID, "run-missing"); err != nil || len(messages) != 0 {
		t.Fatalf("unknown run messages = %#v, %v", messages, err)
	}
	if messages, err := GetRunMessages(t.TempDir(), "no-store", "run-a"); err != nil || len(messages) != 0 {
		t.Fatalf("missing store messages = %#v, %v", messages, err)
	}
}
