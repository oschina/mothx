package openai

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/provider"
)

func TestInterruptedHostedItemPreventsTransportRetry(t *testing.T) {
	stream := strings.NewReader("data: {\"type\":\"response.output_item.added\",\"item\":{\"type\":\"mcp_call\",\"id\":\"item-1\"}}\n\n")
	events := make(chan provider.StreamEvent, 8)
	visible, err := new(Provider).parseResponsesSSE(context.Background(), stream, events, provider.ChatParams{}, nil)
	if !visible || !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("visible=%v, error=%v", visible, err)
	}
}

func TestHostedMergePreservesSearchOptionsAndMCPServers(t *testing.T) {
	configured := []responsesTool{
		{Type: "web_search", Extra: map[string]any{"search_context_size": "low"}},
		{Type: "mcp", Extra: map[string]any{"server_label": "first"}},
		{Type: "mcp", Extra: map[string]any{"server_label": "second"}},
	}
	client := Provider{responsesConfig: &responsesConfig{hostedTools: configured}}
	tools := client.mergeResponsesTools([]responsesTool{{Type: "web_search"}})
	if len(tools) != 3 || tools[0].Extra["search_context_size"] != "low" || tools[1].Extra["server_label"] != "first" || tools[2].Extra["server_label"] != "second" {
		t.Fatalf("unexpected merged tools: %#v", tools)
	}
}
