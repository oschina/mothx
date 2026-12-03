package acp

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestDispatchManageAsyncRejectsWhenConcurrencyFull(t *testing.T) {
	var out bytes.Buffer
	slots := make(chan struct{}, 1)
	slots <- struct{}{}
	srv := &server{w: &out, manageAsyncSlots: slots}

	srv.dispatchRequest(rpcRequest{
		JSONRPC: "2.0",
		ID:      json.RawMessage("1"),
		Method:  "mothx/manage/providers/test",
	})

	if !strings.Contains(out.String(), "manage request busy") {
		t.Fatalf("expected structured busy response, got %q", out.String())
	}
}
