package agent

import (
	"testing"

	agentpkg "github.com/oschina/mothx/agent"
	"github.com/oschina/mothx/internal/provider"
)

func TestChatParamsBridgePreservesAbortChannel(t *testing.T) {
	abort := make(chan struct{})
	pub := agentpkg.ChatParams{Abort: abort}
	internal := ChatParamsFromPublic(pub)
	if internal.Abort != abort {
		t.Fatal("public abort channel was replaced by a bridge")
	}
	back := ChatParamsToPublic(internal)
	if back.Abort != abort {
		t.Fatal("internal abort channel was replaced by a bridge")
	}
	close(abort)
	select {
	case <-back.Abort:
	default:
		t.Fatal("abort signal did not propagate through the public bridge")
	}
}

func TestChatParamsBridgePreservesModelID(t *testing.T) {
	pub := agentpkg.ChatParams{
		ModelID:      "kimi-2.5",
		SystemPrompt: "test",
		MaxTokens:    1234,
	}

	internal := ChatParamsFromPublic(pub)
	if internal.ModelID != "kimi-2.5" {
		t.Fatalf("internal ModelID = %q, want kimi-2.5", internal.ModelID)
	}

	back := ChatParamsToPublic(provider.ChatParams{
		ModelID:      "kimi-2.5",
		SystemPrompt: "test",
		MaxTokens:    1234,
	})
	if back.ModelID != "kimi-2.5" {
		t.Fatalf("public ModelID = %q, want kimi-2.5", back.ModelID)
	}
}

func TestUsageBridgePreservesServerToolUse(t *testing.T) {
	internalUsage := &provider.Usage{Input: 10, Output: 2, ServerToolUse: &provider.ServerToolUsage{WebSearchRequests: 3, ToolSearch: 1, ToolFetchRequests: 2}}
	public := UsageToPublic(internalUsage)
	if public == nil || public.ServerToolUse == nil || public.ServerToolUse.WebSearchRequests != 3 || public.ServerToolUse.ToolSearch != 1 || public.ServerToolUse.ToolFetchRequests != 2 {
		t.Fatalf("public usage = %#v, want hosted-tool counters", public)
	}
	back := ServerToolUsageFromPublic(public.ServerToolUse)
	if back == nil || back.WebSearchRequests != 3 || back.ToolSearch != 1 || back.ToolFetchRequests != 2 {
		t.Fatalf("internal usage = %#v, want hosted-tool counters", back)
	}
}

func TestToolResultImagesExtractionAndPublicProjection(t *testing.T) {
	contents := []provider.ContentBlock{
		{Type: "text", Text: "screenshot captured"},
		{Type: "image", Image: &provider.ImageContent{MimeType: "image/png", Data: "cG5nLWRhdGE="}},
		{Type: "image"}, // nil payload is skipped
		{Type: "image", Image: &provider.ImageContent{MimeType: "image/jpeg", Data: ""}}, // empty payload is skipped
	}
	images := toolResultImages(contents)
	if len(images) != 1 {
		t.Fatalf("toolResultImages = %#v, want exactly the populated image block", images)
	}
	if images[0].MimeType != "image/png" || images[0].Data != "cG5nLWRhdGE=" {
		t.Fatalf("extracted image = %#v, want the exact tool payload", images[0])
	}
	if extracted := toolResultImages(nil); extracted != nil {
		t.Fatalf("toolResultImages(nil) = %#v, want nil", extracted)
	}

	// The bridge must carry the payloads through to the public SDK event
	// unchanged so adapters (ACP tool_call_update images) can project them.
	public := EventToPublic(Event{
		Type:       EventToolExecutionEnd,
		ToolCallID: "call-1",
		ToolName:   "read",
		ToolResult: "screenshot captured",
		ToolImages: images,
	})
	if len(public.ToolImages) != 1 {
		t.Fatalf("public ToolImages = %#v, want the projected payload", public.ToolImages)
	}
	if public.ToolImages[0].MimeType != "image/png" || public.ToolImages[0].Data != "cG5nLWRhdGE=" {
		t.Fatalf("public image = %#v, want identical mime/base64 payload", public.ToolImages[0])
	}
	if empty := EventToPublic(Event{Type: EventToolExecutionEnd}); empty.ToolImages != nil {
		t.Fatalf("public ToolImages without payloads = %#v, want nil", empty.ToolImages)
	}
}

func TestChatParamsExtensionsRoundTrip(t *testing.T) {
	pub := agentpkg.ChatParams{
		StopSequences: []string{"END"},
		UserID:        "user-1",
		SafetyCheck:   "high",
		Tools:         []agentpkg.ToolDefinition{{Name: "read", DeferLoading: true}},
	}
	internal := ChatParamsFromPublic(pub)
	if len(internal.StopSequences) != 1 || internal.StopSequences[0] != "END" || internal.UserID != "user-1" || internal.SafetyCheck != "high" {
		t.Fatalf("internal params = %#v", internal)
	}
	if len(internal.Tools) != 1 || !internal.Tools[0].DeferLoading {
		t.Fatalf("internal tool = %#v, want defer_loading", internal.Tools)
	}
	back := ChatParamsToPublic(internal)
	if len(back.StopSequences) != 1 || back.StopSequences[0] != "END" || back.UserID != "user-1" || back.SafetyCheck != "high" {
		t.Fatalf("public params = %#v", back)
	}
	if len(back.Tools) != 1 || !back.Tools[0].DeferLoading {
		t.Fatalf("public tool = %#v, want defer_loading", back.Tools)
	}
}

func TestContentBlockProviderReplayRoundTrip(t *testing.T) {
	raw := []byte(`{"type":"server_tool_use","id":"srv-1","name":"web_search"}`)
	block := provider.ContentBlock{Type: "server_tool_use", ToolName: "web_search", Raw: raw}
	pub := ContentBlockToPublic(block)
	if pub.ToolName != "web_search" || string(pub.Raw) != string(raw) {
		t.Fatalf("public block = %#v, want tool name and raw block", pub)
	}
	back := ContentBlockFromPublic(pub)
	if back.ToolName != "web_search" || string(back.Raw) != string(raw) {
		t.Fatalf("internal block = %#v, want tool name and raw block", back)
	}
}

func TestContentBlockMediaRoundTrip(t *testing.T) {
	audio := provider.ContentBlock{Type: "audio", Audio: &provider.AudioContent{MimeType: "audio/wav", Format: "wav", Data: "YQ==", Bytes: 1}}
	pub := ContentBlockToPublic(audio)
	if pub.Audio == nil || pub.Audio.Data != "YQ==" || pub.Audio.Format != "wav" {
		t.Fatalf("public audio = %#v", pub.Audio)
	}
	if back := ContentBlockFromPublic(pub); back.Audio == nil || *back.Audio != *audio.Audio {
		t.Fatalf("internal audio = %#v", back.Audio)
	}
	video := provider.ContentBlock{Type: "video", Video: &provider.VideoContent{MimeType: "video/mp4", Data: "Yg==", URL: "https://example.com/v.mp4", Bytes: 1}}
	pubVideo := ContentBlockToPublic(video)
	if pubVideo.Video == nil || pubVideo.Video.URL != "https://example.com/v.mp4" {
		t.Fatalf("public video = %#v", pubVideo.Video)
	}
	if back := ContentBlockFromPublic(pubVideo); back.Video == nil || *back.Video != *video.Video {
		t.Fatalf("internal video = %#v", back.Video)
	}
}
