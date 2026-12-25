package agentruntime

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image/jpeg"
	"strconv"
	"strings"
	"time"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/tools"
)

type mediaAccess struct {
	sessionID, runID string
	inputs           *InputMaterializer
	allowed          map[string]AttachmentKind
	processor        mediaProcessor
	gate             chan struct{}
	bytesLeft        int
}

type mediaTool struct {
	access            *mediaAccess
	name, description string
}

func (policy *admittedPolicy) newMediaTools(input InputSubmission, model *provider.Model) []tools.Tool {
	if !input.PreprocessMedia || policy.failure != nil || policy.runID == "" || model == nil {
		return nil
	}
	backend := mediaBackend(policy.backend)
	if backend == nil {
		return nil
	}
	policy.runtime.mu.RLock()
	inputs, sessionID := policy.runtime.Inputs, policy.runtime.ID
	policy.runtime.mu.RUnlock()
	if inputs == nil || sessionID == "" {
		return nil
	}
	access := &mediaAccess{
		sessionID: sessionID, runID: policy.runID, inputs: inputs,
		allowed: make(map[string]AttachmentKind), gate: make(chan struct{}, 1),
		processor: mediaProcessor{backend: backend, workDir: policy.directory, remaining: 16},
		bytesLeft: 16 << 20,
	}
	video := false
	for _, item := range input.Resources {
		if item.ResourceID != "" && (item.Kind == AttachmentAudio || item.Kind == AttachmentVideo) {
			access.allowed[item.ResourceID] = item.Kind
			video = video || item.Kind == AttachmentVideo
		}
	}
	if len(access.allowed) == 0 {
		return nil
	}
	available := []tools.Tool{&mediaTool{access, "media_info", "Inspect a current attachment by ID for duration, video size and audio tracks. Duration can be unknown."}}
	if video && model.SupportsInput("image") {
		available = append(available, &mediaTool{access, "read_video", "Sample 1-4 frames from [start,end) seconds. Returns the first frame per nonempty time bin with its timestamp. For an overview use the full duration; narrow the interval around events. Samples may miss brief events."})
	}
	if model.SupportsInput("audio") {
		available = append(available, &mediaTool{access, "read_audio", "Listen to [start,end) seconds of an audio or video attachment (max 60 seconds). Returns mono 16 kHz WAV, not a transcript."})
	}
	if policy.registry != nil {
		for _, tool := range available {
			if _, exists := policy.registry.Get(tool.Name()); exists {
				return nil
			}
		}
	}
	return available
}

func (tool *mediaTool) Name() string               { return tool.name }
func (tool *mediaTool) Description() string        { return tool.description }
func (tool *mediaTool) PromptSnippet() string      { return tool.description }
func (tool *mediaTool) PromptGuidelines() []string { return nil }

func (tool *mediaTool) Parameters() json.RawMessage {
	fields := map[string]any{"attachment_id": map[string]any{"type": "string", "description": "Runtime input file ID from this message, never a path"}}
	required := []string{"attachment_id"}
	if tool.name != "media_info" {
		for _, name := range []string{"start", "end"} {
			fields[name] = map[string]any{"type": "number", "minimum": 0, "maximum": 864000}
			required = append(required, name)
		}
	}
	switch tool.name {
	case "read_video":
		fields["frames"] = map[string]any{"type": "integer", "minimum": 1, "maximum": 4, "description": "Default 1"}
		fields["width"] = map[string]any{"type": "integer", "minimum": 128, "maximum": 1920, "description": "Maximum output width, default 960"}
	case "read_audio":
		fields["track"] = map[string]any{"type": "integer", "minimum": 0, "description": "Zero-based audio track, default 0"}
	}
	schema, _ := json.Marshal(map[string]any{"type": "object", "properties": fields, "required": required, "additionalProperties": false})
	return schema
}

type mediaRequest struct {
	ID                   string `json:"attachment_id"`
	Start, End           *float64
	Frames, Width, Track int
}

func (tool *mediaTool) Execute(ctx context.Context, params map[string]any) (tools.ToolResult, error) {
	access := tool.access
	runID, ok := agent.ParentRunIDFromContext(ctx)
	id, _ := params["attachment_id"].(string)
	kind, allowed := access.allowed[id]
	if !ok || runID != access.runID || !allowed || (tool.name == "read_video" && kind != AttachmentVideo) {
		return tools.ToolResult{}, fmt.Errorf("unavailable media attachment for this run")
	}
	request := mediaRequest{Frames: 1, Width: 960}
	encoded, err := json.Marshal(params)
	if err != nil {
		return tools.ToolResult{}, fmt.Errorf("invalid media arguments")
	}
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&request) != nil || request.Frames < 1 || request.Frames > 4 || request.Width < 128 || request.Width > 1920 || request.Track < 0 {
		return tools.ToolResult{}, fmt.Errorf("invalid media arguments")
	}
	if tool.name != "media_info" {
		if request.Start == nil || request.End == nil || *request.Start < 0 || *request.End > 864000 || *request.End-*request.Start < 0.001 || (tool.name == "read_audio" && *request.End-*request.Start > 60) {
			return tools.ToolResult{}, fmt.Errorf("specify an increasing interval in seconds (max 60 seconds for audio)")
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	select {
	case access.gate <- struct{}{}:
		defer func() { <-access.gate }()
	case <-ctx.Done():
		return tools.ToolResult{}, ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return tools.ToolResult{}, err
	}
	if access.processor.remaining == 0 || access.bytesLeft <= 0 {
		return tools.ToolResult{}, fmt.Errorf("media inspection budget exhausted for this run")
	}
	record, data, err := access.inputs.Read(ctx, access.sessionID, id)
	if err != nil || record.Kind != kind {
		return tools.ToolResult{}, fmt.Errorf("media attachment unavailable or changed")
	}
	info, ok := access.processor.probe(ctx, data)
	if err := ctx.Err(); err != nil {
		return tools.ToolResult{}, err
	}
	if !ok {
		return tools.ToolResult{}, fmt.Errorf("media probe failed: check local FFprobe and streamable input format")
	}
	if tool.name == "media_info" {
		duration := "unknown"
		if info.durationSeconds > 0 {
			duration = fmt.Sprintf("%.3fs", info.durationSeconds)
		}
		text := fmt.Sprintf("duration: %s; bytes: %d; audio tracks: %d", duration, record.Bytes, info.audioTracks)
		if info.audioCodec != "" {
			text += "; first audio codec: " + info.audioCodec
		}
		if info.videoCodec != "" {
			text += fmt.Sprintf("; video: %s %dx%d", info.videoCodec, info.width, info.height)
		}
		return tools.NewTextToolResult(text), nil
	}
	start, end := *request.Start, *request.End
	if info.durationSeconds > 0 {
		end = min(end, info.durationSeconds)
		if start >= end {
			return tools.ToolResult{}, fmt.Errorf("requested interval is past the end of the attachment")
		}
	}
	if tool.name == "read_audio" {
		if request.Track >= info.audioTracks {
			return tools.ToolResult{}, fmt.Errorf("audio track unavailable (%d tracks)", info.audioTracks)
		}
		return access.audio(ctx, data, start, end, request.Track)
	}
	if info.videoCodec == "" {
		return tools.ToolResult{}, fmt.Errorf("no video stream")
	}
	return access.frames(ctx, data, start, end, request)
}

func (access *mediaAccess) audio(ctx context.Context, data []byte, start, end float64, track int) (tools.ToolResult, error) {
	if access.bytesLeft <= 44 {
		return tools.ToolResult{}, fmt.Errorf("audio output budget exhausted")
	}
	command := fmt.Sprintf(mediaDecode+" -i pipe:0 -map 0:a:%d -vn -af 'atrim=start=%.6f:end=%.6f' -ac 1 -ar 16000 -c:a pcm_s16le -f s16le pipe:1", track, start, end)
	pcm := access.processor.run(ctx, command, data, min(60*pcmBytesPerSecond, access.bytesLeft-44))
	if err := ctx.Err(); err != nil {
		return tools.ToolResult{}, err
	}
	if len(pcm) == 0 || len(pcm)%2 != 0 {
		return tools.ToolResult{}, fmt.Errorf("no audio decoded within interval and budget")
	}
	wav := pcmWAV(pcm)
	access.bytesLeft -= len(wav)
	text := fmt.Sprintf("Track %d, interval [%.3f,%.3f)s; returned %.3fs of mono 16 kHz WAV", track, start, end, float64(len(pcm))/pcmBytesPerSecond)
	block := mediaContentBlock(InputResource{Kind: AttachmentAudio, MediaType: "audio/wav"}, wav)
	return tools.ToolResult{Text: text, Contents: []provider.ContentBlock{{Type: "text", Text: text}, block}}, nil
}

func frameTimestamp(metadata string, from, until float64) string {
	for line := range strings.SplitSeq(metadata, "\n") {
		if !strings.HasPrefix(line, "frame:0 ") {
			continue
		}
		_, raw, found := strings.Cut(line, "pts_time:")
		if found {
			seconds, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
			if err == nil && seconds >= from && seconds < until {
				return fmt.Sprintf("%.3fs", seconds)
			}
		}
		break
	}
	return "unknown"
}

func (access *mediaAccess) frames(ctx context.Context, data []byte, start, end float64, request mediaRequest) (tools.ToolResult, error) {
	var labels []string
	var images []provider.ContentBlock
	step := (end - start) / float64(request.Frames)
	for index := range request.Frames {
		if access.bytesLeft <= 0 {
			break
		}
		from, until := start+float64(index)*step, min(end, start+float64(index+1)*step)
		command := fmt.Sprintf(mediaDecode+` -i pipe:0 -map 0:V:0 -an -vf "select='gte(t,%f)*lt(t,%f)',metadata=mode=add:key=mothx:value=1,metadata=mode=print:key=mothx:file='pipe\:2',scale=min(%d\,iw):min(1080\,ih):force_original_aspect_ratio=decrease" -frames:v 1 -threads 1 -c:v mjpeg -f image2pipe pipe:1`, from, until, request.Width)
		metadata := &mediaOutput{limit: 4096}
		frame := access.processor.runWithDiagnostics(ctx, command, data, min(2<<20, access.bytesLeft), metadata)
		if err := ctx.Err(); err != nil {
			return tools.ToolResult{}, err
		}
		config, err := jpeg.DecodeConfig(bytes.NewReader(frame))
		if err != nil || config.Width > request.Width || config.Height > 1080 {
			continue
		}
		access.bytesLeft -= len(frame)
		labels = append(labels, fmt.Sprintf("#%d at %s in [%.3f,%.3f)s", len(images)+1, frameTimestamp(metadata.data.String(), from, until), from, until))
		images = append(images, provider.ContentBlock{Type: "image", Image: &provider.ImageContent{MimeType: "image/jpeg", Data: base64.StdEncoding.EncodeToString(frame), Width: config.Width, Height: config.Height, Bytes: len(frame)}})
	}
	if len(images) == 0 {
		return tools.ToolResult{}, fmt.Errorf("no video frames decoded within interval and budget")
	}
	text := fmt.Sprintf("Returned %d/%d samples, one frame per listed interval in order: %s. Not continuous coverage.", len(images), request.Frames, strings.Join(labels, ", "))
	return tools.ToolResult{Text: text, Contents: append([]provider.ContentBlock{{Type: "text", Text: text}}, images...)}, nil
}
