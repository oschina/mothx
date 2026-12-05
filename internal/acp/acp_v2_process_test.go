package acp

import (
	"testing"
)

// TestACPRejectsNullRequestID pins the JSON-RPC envelope rule both ACP versions
// require: a message with a method and `id: null` is invalid and must be
// rejected with -32600 echoing id:null, never treated as a notification.
func TestACPRejectsNullRequestID(t *testing.T) {
	configDir := t.TempDir()
	writeACPPhase1Settings(t, configDir, "process-test", "process-model", "http://127.0.0.1:1/v1", false)
	p := startACPPhase1Process(t, configDir)
	defer p.closeAndWait(t)

	sendACPRequest(t, p.stdin, map[string]any{"jsonrpc": "2.0", "id": nil, "method": "session/list"})
	message := p.readMessage(t)
	if message["id"] != nil {
		t.Fatalf("response id = %#v, want null", message["id"])
	}
	errObj, _ := message["error"].(map[string]any)
	if errObj == nil {
		t.Fatalf("expected an error response, got %#v", message)
	}
	if errObj["code"] != float64(-32600) {
		t.Fatalf("error code = %#v, want -32600", errObj["code"])
	}
}
