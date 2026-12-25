package openaiapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEndlessFirstWebPrompt(t *testing.T) {
	server := newTestServer(t)
	defer server.pool.Stop()
	id := "endless-first"
	if _, err := server.getOrCreateSession(id, server.cfg.GetWorkDir()); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/api/sessions/"+id+"/runs", strings.NewReader(`{"message":"hello","model":"default","endless":true}`))
	response := httptest.NewRecorder()
	server.HandleSubmitRun(response, request)
	if response.Code != http.StatusAccepted {
		t.Fatalf("submit status %d", response.Code)
	}
	snapshot, err := server.GetSessionRuntime(id)
	if err != nil || !snapshot.Endless {
		t.Fatalf("first prompt did not enable endless: %v", err)
	}
}

func TestEndlessWebRuntime(t *testing.T) {
	server := newTestServer(t)
	defer server.pool.Stop()
	sess, err := server.getOrCreateSession("endless-test", server.cfg.GetWorkDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"/endless on", "/endless status", "/endless off"} {
		result := server.handleCommand(sess, command)
		if result == nil || result.Error {
			t.Fatalf("%s: %+v", command, result)
		}
		snapshot, err := server.GetSessionRuntime(sess.ID)
		if err != nil || snapshot.Endless != (command != "/endless off") {
			t.Fatalf("wrong runtime state after %s: %v", command, err)
		}
	}
}
