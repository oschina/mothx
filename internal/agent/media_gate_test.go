package agent

import (
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/provider"
)

func TestMediaHistoryFitsReadResultsWithoutChangingReplay(t *testing.T) {
	model := &provider.Model{Input: []string{"audio", "image"}, ContextWindow: 1700}
	runner := &Agent{config: AgentLoopConfig{Config: Config{Model: model, MaxTokens: 500}}}
	old := provider.NewToolResultMessageWithContents("old", "read", "Track 0 [2,9)s", []provider.ContentBlock{
		{Type: "text", Text: "Track 0 [2,9)s"},
		{Type: "audio", Audio: &provider.AudioContent{Bytes: 2 << 20, Data: "YWJj"}},
	}, false)
	usage := &provider.Usage{Input: 8000}
	latest := provider.NewToolResultMessageWithContents("new", "read", "frame at 12s", []provider.ContentBlock{
		{Type: "image", Image: &provider.ImageContent{Width: 256, Height: 256, Data: "YWJj"}},
	}, false)
	runner.messages = []provider.Message{old, {Role: "assistant", Usage: usage}, latest}
	projected, err := runner.prepareRequestMessages(provider.NewSystemInjectedUserMessage("context"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(projected) != 4 || projected[1].ToolCallID != "old" || !strings.Contains(projected[1].Content, "Track 0 [2,9)s") || !strings.Contains(projected[1].Content, "1 audio") || len(projected[1].Contents) != 0 || projected[2].Usage != nil || projected[3].Contents[0].Image == nil {
		t.Fatalf("unexpected projection: %+v", projected)
	}
	if runner.messages[0].Contents[1].Audio == nil || runner.messages[1].Usage != usage {
		t.Fatal("request changed original history")
	}
	model.ContextWindow = 32000
	restored := runner.buildRequestMessages(provider.Message{})
	if restored[1].Contents[1].Audio == nil || restored[2].Usage != usage {
		t.Fatal("larger budget did not restore original audio and usage")
	}
	model.Input = []string{"text"}
	textOnly := runner.buildRequestMessages(provider.Message{})
	if textOnly[2].Usage != nil || !strings.Contains(textOnly[1].Content, "audio unavailable") {
		t.Fatal("model switch retained stale usage or lost explanation")
	}
}

func TestMediaHistoryKeepsFrameGroupsAndUserImages(t *testing.T) {
	model := &provider.Model{Input: []string{"image"}}
	runner := &Agent{config: AgentLoopConfig{Config: Config{Model: model, Provider: provider.NewMockProvider("groq", []*provider.Model{model}, nil)}}}
	frame := provider.ContentBlock{Type: "image", Image: &provider.ImageContent{Width: 64, Height: 64, Data: "YWJj"}}
	history := []provider.Message{
		{Role: "user", Contents: []provider.ContentBlock{frame}},
		provider.NewToolResultMessageWithContents("first", "read", "frames at 1s and 2s", []provider.ContentBlock{frame, frame}, false),
		{Role: "assistant"},
		provider.NewToolResultMessageWithContents("second", "read", "frames at 3s and 4s", []provider.ContentBlock{frame, frame}, false),
		{Role: "assistant"},
		provider.NewToolResultMessageWithContents("third", "read", "frames at 5s and 6s", []provider.ContentBlock{frame, frame}, false),
	}
	got := runner.fitReadMedia(history)
	if err := runner.validateImageRequestBudget(got); err != nil {
		t.Fatal(err)
	}
	if len(got[0].Contents) != 1 || len(got[1].Contents) != 0 || !strings.Contains(got[1].Content, "2 images") || len(got[3].Contents) != 2 || len(got[5].Contents) != 2 || len(history[1].Contents) != 2 {
		t.Fatal("expected only the oldest frame group to be omitted")
	}
	runner.config.Provider = nil
	if restored := runner.fitReadMedia(history); len(restored[1].Contents) != 2 {
		t.Fatal("old frames did not return after provider switch")
	}
}

func TestMediaBudgetPrefersLatestTurnWithoutChangingHistory(t *testing.T) {
	model := &provider.Model{InputAPI: "google-gemini", Input: []string{"audio", "video"}}
	agent := &Agent{config: AgentLoopConfig{Model: model}}
	data := strings.Repeat("AAAA", (6<<20)/3)
	messages := []provider.Message{
		{Role: "user", Contents: []provider.ContentBlock{{Type: "video", Video: &provider.VideoContent{Data: data}}}},
		{Role: "user", Contents: []provider.ContentBlock{{Type: "audio", Audio: &provider.AudioContent{Data: data}}}},
	}
	result := agent.stripUnsupportedMedia(messages)
	if !strings.Contains(result[0].Contents[0].Text, "inline media limit") || result[1].Contents[0].Audio == nil || messages[0].Contents[0].Video == nil {
		t.Fatal("expected a request-local placeholder only for the older video")
	}
	model.InputAPI = "openai-chat"
	result = agent.stripUnsupportedMedia(messages)
	if result[0].Contents[0].Video == nil || result[1].Contents[0].Audio == nil {
		t.Fatal("per-file limit must not impose an aggregate cap")
	}
}

func TestSupportsInputUsesModelCapabilities(t *testing.T) {
	a := &Agent{config: AgentLoopConfig{Model: &provider.Model{ID: "omni", Input: []string{"text", "audio"}}}}
	if !a.supportsInput("audio") {
		t.Fatal("audio input should be supported")
	}
	if a.supportsInput("video") || a.supportsImages() {
		t.Fatal("unsupported modalities must not be claimed")
	}
	none := &Agent{}
	if none.supportsInput("audio") || none.supportsImages() {
		t.Fatal("nil model must not claim input support")
	}
}

func TestRejectedImageInMixedMessageKeepsModelVisibleExplanation(t *testing.T) {
	message := provider.Message{Role: "user", Contents: []provider.ContentBlock{{Type: "text", Text: "describe"}, {Type: "image", Image: &provider.ImageContent{}}}}
	got, removed := stripImagesFromMessage(message, "filtered")
	if removed != 1 || len(got.Contents) != 2 || got.Contents[0].Text != "describe" || !strings.Contains(got.Contents[1].Text, "filtered") {
		t.Fatalf("mixed content after image rejection = %#v", got.Contents)
	}
}

func TestStripUnsupportedMediaRewritesOnlyUnsupportedBlocks(t *testing.T) {
	a := &Agent{config: AgentLoopConfig{Model: &provider.Model{ID: "text-model", Input: []string{"text"}}}}
	messages := []provider.Message{{
		Role: "user",
		Contents: []provider.ContentBlock{
			{Type: "text", Text: "watch this"},
			{Type: "video", Video: &provider.VideoContent{MimeType: "video/mp4", Data: "dmlkZW8="}},
		},
	}}
	out := a.stripUnsupportedMedia(messages)
	if len(out) != 1 || len(out[0].Contents) != 2 {
		t.Fatalf("rewritten = %#v", out)
	}
	if out[0].Contents[0].Type != "text" {
		t.Fatalf("text block = %#v", out[0].Contents[0])
	}
	if out[0].Contents[1].Type != "text" || !strings.Contains(out[0].Contents[1].Text, "[video unavailable:") {
		t.Fatalf("video placeholder = %#v", out[0].Contents[1])
	}
	if messages[0].Contents[1].Type != "video" || messages[0].Contents[1].Video == nil {
		t.Fatal("stripUnsupportedMedia mutated the persisted history")
	}

	a.config.Model = &provider.Model{ID: "omni", Input: []string{"text", "video"}}
	capable := a.stripUnsupportedMedia(messages)
	if capable[0].Contents[1].Type != "video" || capable[0].Contents[1].Video == nil {
		t.Fatalf("capable model must keep video blocks: %#v", capable[0].Contents[1])
	}
}
