package agentruntime

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"mime/multipart"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/imageproc"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/tools"
)

type mediaAccess struct {
	sessionID, runID string
	inputs           *InputMaterializer
	allowed          map[string]PreparedInput
	workspace        map[string]os.FileInfo
	modes            []string
	processor        mediaProcessor
	gate             chan struct{}
	bytesLeft        int
	audioLimit       int
	cache            mediaCache
	decodesLeft      int
}

func canReadMedia(model *provider.Model, kind AttachmentKind) bool {
	switch kind {
	case AttachmentAudio:
		return model.SupportsInput("audio")
	case AttachmentVideo:
		return model.SupportsInput("image") || model.SupportsInput("audio")
	default:
		return false
	}
}

func (policy *admittedPolicy) newMediaReader(input InputSubmission, model *provider.Model) tools.MediaReader {
	if (len(input.Resources) == 0 && len(input.WorkspaceMediaPaths) == 0) || policy.failure != nil || policy.runID == "" || model == nil || policy.registry == nil {
		return nil
	}
	read, _ := policy.registry.Get("read")
	if _, ok := read.(*tools.ReadTool); !ok {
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
		allowed: make(map[string]PreparedInput), gate: make(chan struct{}, 1),
		processor:   mediaProcessor{backend: backend, workDir: policy.directory, remaining: 16},
		bytesLeft:   16 << 20,
		decodesLeft: 16,
		audioLimit:  int(min(model.MediaLimits().PerFile, inputs.policy.MaxInlineMediaBytes)),
	}
	video := false
	for _, item := range input.Resources {
		if item.ResourceID != "" && canReadMedia(model, item.Kind) {
			path, err := policy.registry.ResolvePath(item.RelativePath)
			if err != nil || item.RelativePath == "" {
				return nil
			}
			access.allowed[path] = item
			video = video || item.Kind == AttachmentVideo
		}
	}
	if len(input.WorkspaceMediaPaths) > 0 {
		root, err := filepath.EvalSymlinks(policy.directory)
		if err != nil || len(input.WorkspaceMediaPaths) > 16 {
			return nil
		}
		access.workspace = make(map[string]os.FileInfo)
		ctx := tools.ContextWithRunSandbox(context.Background(), policy.backend)
		for _, relative := range input.WorkspaceMediaPaths {
			kind := AttachmentKind(tools.MediaFileKind(relative))
			if kind == "" || !filepath.IsLocal(relative) || relative != filepath.Clean(relative) || strings.ContainsAny(relative, "\r\n\x00") {
				return nil
			}
			for _, part := range strings.Split(filepath.ToSlash(relative), "/") {
				if strings.HasPrefix(part, ".") {
					return nil
				}
			}
			path, err := policy.registry.ResolveToolPath(ctx, relative, false)
			if err != nil || path != filepath.Join(root, relative) {
				return nil
			}
			info, err := os.Lstat(path)
			if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > inputs.policy.MaxFileBytes {
				return nil
			}
			access.allowed[path] = PreparedInput{RelativePath: relative, Kind: kind, Bytes: info.Size()}
			access.workspace[relative] = info
			video = video || kind == AttachmentVideo
		}
	}
	if len(access.allowed) == 0 {
		return nil
	}
	access.modes = []string{"info"}
	canSampleVideo := video && model.SupportsInput("image")
	if canSampleVideo {
		access.modes = append(access.modes, "video", "scenes")
	}
	if model.SupportsInput("audio") {
		access.modes = append(access.modes, "audio", "silence")
		if canSampleVideo {
			access.modes = append(access.modes, "timeline")
		}
	}
	return access
}

func (access *mediaAccess) Modes() []string { return slices.Clone(access.modes) }

func (access *mediaAccess) readData(ctx context.Context, item PreparedInput) ([]byte, error) {
	if item.ResourceID != "" {
		record, data, err := access.inputs.Read(ctx, access.sessionID, item.ResourceID)
		if err != nil || record.Kind != item.Kind || record.RelativePath != item.RelativePath {
			return nil, fmt.Errorf("media attachment unavailable or changed")
		}
		return data, nil
	}
	expected := access.workspace[item.RelativePath]
	if expected == nil {
		return nil, fmt.Errorf("workspace media not authorized")
	}
	root, err := os.OpenRoot(access.processor.workDir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	unchanged := func(info os.FileInfo) bool {
		return info.Mode().IsRegular() && os.SameFile(expected, info) && info.Size() == expected.Size() && info.ModTime().Equal(expected.ModTime())
	}
	info, err := root.Lstat(item.RelativePath)
	if err != nil || !unchanged(info) {
		return nil, fmt.Errorf("workspace media unavailable or changed")
	}
	file, err := root.Open(item.RelativePath)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if info, err := file.Stat(); err != nil || !unchanged(info) {
		return nil, fmt.Errorf("workspace media changed before reading")
	}
	data, err := io.ReadAll(io.LimitReader(file, expected.Size()+1))
	if err != nil || int64(len(data)) != expected.Size() {
		return nil, fmt.Errorf("workspace media read failed")
	}
	if info, err := file.Stat(); err != nil || !unchanged(info) {
		return nil, fmt.Errorf("workspace media changed during reading")
	}
	return data, nil
}

func (access *mediaAccess) ReadMedia(ctx context.Context, path string, params map[string]any, imagePolicy func(imageproc.Mode) imageproc.Policy) (tools.ToolResult, bool, error) {
	item, ok := access.allowed[path]
	if !ok {
		return tools.ToolResult{}, false, nil
	}
	result, err := access.execute(ctx, item, params, imagePolicy)
	return result, true, err
}

type mediaRequest struct {
	Path                 string `json:"path"`
	Mode                 string `json:"mediaMode"`
	Start, End           *float64
	Frames, Width, Track int
	AudioMode            string          `json:"audioMode"`
	Channel              *int            `json:"channel"`
	ImageMode            imageproc.Mode  `json:"imageMode"`
	MaxLongEdge          int             `json:"maxLongEdge"`
	Crop                 *imageproc.Crop `json:"crop"`
}

func mediaIntervalMicros(start, end float64) int64 {
	return int64(math.Round(end*1e6)) - int64(math.Round(start*1e6))
}

func (request mediaRequest) validateInterval() error {
	if request.Mode == "info" {
		if request.Start != nil || request.End != nil {
			return fmt.Errorf("metadata does not take a time range")
		}
		return nil
	}
	var duration int64
	if request.Start != nil && request.End != nil && *request.Start >= 0 && *request.End <= 864000 && *request.Start < *request.End {
		duration = mediaIntervalMicros(*request.Start, *request.End)
	}
	switch {
	case duration < 1000:
		return fmt.Errorf("specify start and end in seconds, at least 0.001 seconds apart in increasing order")
	case request.Mode == "audio" && duration > tools.MaxAudioClipSeconds*1e6:
		return fmt.Errorf("read at most %d seconds of audio at a time", tools.MaxAudioClipSeconds)
	case request.Mode == "silence" && duration > tools.MaxSilenceScanSeconds*1e6:
		return fmt.Errorf("scan at most %d seconds of audio at a time", tools.MaxSilenceScanSeconds)
	case (request.Mode == "scenes" || request.Mode == "timeline") && duration > tools.MaxSceneScanSeconds*1e6:
		return fmt.Errorf("scan at most %d seconds of video at a time", tools.MaxSceneScanSeconds)
	}
	return nil
}

func (access *mediaAccess) execute(ctx context.Context, item PreparedInput, params map[string]any, imagePolicy func(imageproc.Mode) imageproc.Policy) (tools.ToolResult, error) {
	runID, ok := agent.ParentRunIDFromContext(ctx)
	if !ok || runID != access.runID {
		return tools.ToolResult{}, fmt.Errorf("unavailable media attachment for this run")
	}
	request := mediaRequest{Frames: 1, ImageMode: imageproc.ModeAuto, AudioMode: "speech"}
	encoded, err := json.Marshal(params)
	if err != nil {
		return tools.ToolResult{}, fmt.Errorf("invalid media arguments")
	}
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&request) != nil || request.Frames < 1 || request.Frames > 4 || request.Width > 1920 || request.Track < 0 {
		return tools.ToolResult{}, fmt.Errorf("invalid media arguments")
	}
	if request.Mode == "" {
		request.Mode = "info"
		if request.Start != nil || request.End != nil {
			request.Mode = string(item.Kind)
			if item.Kind == AttachmentVideo && !slices.Contains(access.modes, "video") && slices.Contains(access.modes, "audio") {
				request.Mode = "audio"
			}
		}
	}
	needsVideo := request.Mode == "video" || request.Mode == "scenes" || request.Mode == "timeline"
	needsAudio := request.Mode == "audio" || request.Mode == "silence" || request.Mode == "timeline"
	if !slices.Contains(access.modes, request.Mode) || needsVideo && item.Kind != AttachmentVideo {
		return tools.ToolResult{}, fmt.Errorf("media mode %q unavailable for this attachment or model", request.Mode)
	}
	for key, value := range params {
		switch key {
		case "path", "start", "end", "mediaMode":
			continue
		case "track", "channel":
			if needsAudio && value != nil {
				continue
			}
		case "audioMode":
			if request.Mode == "audio" && value != nil {
				continue
			}
		case "frames", "width", "imageMode", "maxLongEdge", "crop":
			if request.Mode == "video" {
				continue
			}
		}
		return tools.ToolResult{}, fmt.Errorf("%s is not valid for %s", key, request.Mode)
	}
	if request.AudioMode != "speech" && request.AudioMode != "detail" || request.Channel != nil && *request.Channel < 0 {
		return tools.ToolResult{}, fmt.Errorf("expected audioMode speech or detail and a non-negative channel index")
	}
	var policy imageproc.Policy
	if request.Mode == "video" {
		_, widthSet := params["width"]
		_, edgeSet := params["maxLongEdge"]
		if value, exists := params["crop"]; exists {
			crop, ok := value.(map[string]any)
			if !ok || request.Crop == nil || crop["x"] == nil || crop["y"] == nil || crop["width"] == nil || crop["height"] == nil {
				return tools.ToolResult{}, fmt.Errorf("video crop requires x, y, width and height in source pixels")
			}
		}
		if request.ImageMode != imageproc.NormalizeMode(string(request.ImageMode)) || widthSet && request.Width < 128 || edgeSet && request.MaxLongEdge < 1 {
			return tools.ToolResult{}, fmt.Errorf("invalid video image mode or dimensions")
		}
		if request.ImageMode == imageproc.ModeRaw && (widthSet || edgeSet || request.Crop != nil) {
			return tools.ToolResult{}, fmt.Errorf("raw video frames cannot be cropped or resized; use detail instead")
		}
		policy = imagePolicy(request.ImageMode)
		policy.Crop, policy.MaxWidth = request.Crop, request.Width
		if edgeSet {
			policy.MaxLongEdge = min(policy.MaxLongEdge, request.MaxLongEdge)
		} else if request.ImageMode == imageproc.ModeAuto {
			policy.MaxHeight = 1080
			if !widthSet {
				policy.MaxWidth = 960
			}
		}
		policy.MaxPixels = min(policy.MaxPixels, 16_000_000)
	}
	if err := request.validateInterval(); err != nil {
		return tools.ToolResult{}, err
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
	if access.bytesLeft <= 0 && (request.Mode == "audio" || request.Mode == "video") {
		return tools.ToolResult{}, fmt.Errorf("media inspection budget exhausted for this run")
	}
	data, err := access.readData(ctx, item)
	if err != nil {
		return tools.ToolResult{}, err
	}
	source := sha256.Sum256(data)
	if err := ctx.Err(); err != nil {
		return tools.ToolResult{}, err
	}
	info, ok := access.cache.probes[source]
	if !ok {
		if access.processor.remaining <= 0 {
			return tools.ToolResult{}, fmt.Errorf("media probe budget exhausted for this run")
		}
		info, ok = access.processor.probe(ctx, data)
		if err := ctx.Err(); err != nil {
			return tools.ToolResult{}, err
		}
		if !ok {
			return tools.ToolResult{}, fmt.Errorf("media probe failed: check local FFprobe with cache protocol support and the input format")
		}
		if access.cache.probes == nil {
			access.cache.probes = make(map[[sha256.Size]byte]mediaInfo)
		}
		access.cache.probes[source] = info
	}
	if request.Mode == "info" {
		text := fmt.Sprintf("duration: %s; bytes: %d; audio tracks: %d", info.durationText("%.3fs"), len(data), len(info.audioTracks))
		for index, track := range info.audioTracks {
			text += fmt.Sprintf("; track %d: %s", index, track.codec)
			if track.rate > 0 {
				text += fmt.Sprintf(", %d Hz", track.rate)
			}
			if track.channels > 0 {
				text += fmt.Sprintf(", %d channels", track.channels)
			}
		}
		if info.videoCodec != "" {
			text += fmt.Sprintf("; video: %s %dx%d", info.videoCodec, info.width, info.height)
		}
		return tools.NewTextToolResult(text), nil
	}
	start, end := *request.Start, *request.End
	if info.durationSeconds > 0 && !info.durationEstimated {
		end = min(end, info.durationSeconds)
		if start >= end {
			return tools.ToolResult{}, fmt.Errorf("requested interval is past the end of the attachment")
		}
	}
	if needsVideo && info.videoCodec == "" {
		return tools.ToolResult{}, fmt.Errorf("no video stream")
	}
	if needsAudio && request.Track >= len(info.audioTracks) {
		if request.Mode == "timeline" && len(info.audioTracks) == 0 {
			return tools.ToolResult{}, fmt.Errorf("no audio track; use mediaMode=scenes for visual changes")
		}
		return tools.ToolResult{}, fmt.Errorf("audio track unavailable (%d tracks)", len(info.audioTracks))
	}
	if request.Mode == "scenes" || request.Mode == "silence" || request.Mode == "timeline" {
		return access.scan(ctx, data, source, info, request, start, end)
	}
	key, err := mediaResultKey(source, request, policy, start, end)
	if err != nil {
		return tools.ToolResult{}, err
	}
	if hit, found := access.cache.lookup(key); found {
		if hit.outputBytes > access.bytesLeft {
			return tools.ToolResult{}, fmt.Errorf("cached media exceeds remaining output budget; request a shorter interval or fewer frames")
		}
		access.bytesLeft -= hit.outputBytes
		return cloneMediaResult(hit.result), nil
	}
	if access.decodesLeft <= 0 {
		return tools.ToolResult{}, fmt.Errorf("media decode budget exhausted for this run")
	}
	before := access.bytesLeft
	var result tools.ToolResult
	if request.Mode == "audio" {
		result, err = access.audio(ctx, data, start, end, request, info.audioTracks[request.Track])
	} else {
		result, err = access.frames(ctx, data, start, end, request, policy)
	}
	if err == nil {
		access.cache.store(key, result, before-access.bytesLeft)
	}
	return result, err
}

func (request mediaRequest) audioSelection(start, end float64, source audioTrack) (string, string, error) {
	filter := fmt.Sprintf("atrim=start=%.6f:end=%.6f", start, end)
	label := fmt.Sprintf("Track %d", request.Track)
	if request.Channel != nil {
		if *request.Channel >= source.channels {
			return "", "", fmt.Errorf("channel unavailable (%d source channels)", source.channels)
		}
		filter += fmt.Sprintf(",pan=mono|c0=c%d", *request.Channel)
		label += fmt.Sprintf(", channel %d", *request.Channel)
	}
	return filter, label, nil
}

func (access *mediaAccess) audio(ctx context.Context, data []byte, start, end float64, request mediaRequest, source audioTrack) (tools.ToolResult, error) {
	filter, label, err := request.audioSelection(start, end, source)
	if err != nil {
		return tools.ToolResult{}, err
	}
	if request.Channel != nil {
		source.channels = 1
	}
	rate, channels := 16000, 1
	if request.AudioMode == "detail" {
		if source.rate == 0 || source.channels == 0 {
			return tools.ToolResult{}, fmt.Errorf("source sample rate or channel count unknown; use speech mode")
		}
		if source.channels > 2 {
			return tools.ToolResult{}, fmt.Errorf("detail mode requires a channel selection for %d-channel audio", source.channels)
		}
		rate, channels = source.rate, source.channels
	}
	bytesPerSecond := rate * channels * 2
	limit := min(access.audioLimit, access.bytesLeft) - 44
	if limit < channels*2 {
		return tools.ToolResult{}, fmt.Errorf("audio output budget exhausted")
	}
	if mediaIntervalMicros(start, end)*int64(bytesPerSecond) > int64(limit)*1e6 {
		return tools.ToolResult{}, fmt.Errorf("audio exceeds remaining budget; shorten the interval to at most %.3fs at %d Hz (%d channels)", math.Floor(1000*float64(limit)/float64(bytesPerSecond))/1000, rate, channels)
	}
	command := fmt.Sprintf("%s -map 0:a:%d -vn -af '%s' -ac %d -ar %d -c:a pcm_s16le -f s16le pipe:1", mediaDecodeFrom(start), request.Track, filter, channels, rate)
	access.decodesLeft--
	pcm := access.processor.run(ctx, command, data, min(tools.MaxAudioClipSeconds*bytesPerSecond, limit))
	if err := ctx.Err(); err != nil {
		return tools.ToolResult{}, err
	}
	if len(pcm) == 0 || len(pcm)%(2*channels) != 0 {
		return tools.ToolResult{}, fmt.Errorf("no audio decoded within interval and budget")
	}
	wav := pcmWAV(pcm, rate, channels)
	access.bytesLeft -= len(wav)
	text := fmt.Sprintf("%s, interval [%.3f,%.3f)s; returned %.3fs of %d Hz, %d-channel PCM16 WAV (%s)", label, start, end, float64(len(pcm))/float64(bytesPerSecond), rate, channels, request.AudioMode)
	block := mediaContentBlock(InputResource{Kind: AttachmentAudio, MediaType: "audio/wav"}, wav)
	return tools.ToolResult{Text: text, Contents: []provider.ContentBlock{{Type: "text", Text: text}, block}}, nil
}

func framePTS(line string) (int64, bool) {
	_, raw, found := strings.Cut(line, "pts:")
	value, _, hasTime := strings.Cut(raw, "pts_time:")
	pts, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	return pts, found && hasTime && err == nil
}

func frameLabel(metadata string, index int, start, end int64, count int) string {
	prefix := fmt.Sprintf("frame:%d ", index)
	for line := range strings.SplitSeq(metadata, "\n") {
		if !strings.HasPrefix(line, prefix) {
			continue
		}
		pts, ok := framePTS(line)
		if !ok || pts < start || pts >= end {
			break
		}
		bin := (pts - start) * int64(count) / (end - start)
		step := float64(end-start) / float64(count)
		from := float64(start) + float64(bin)*step
		return fmt.Sprintf("%.3fs in [%.3f,%.3f)s", float64(pts)/1e6, from/1e6, (from+step)/1e6)
	}
	return "unknown"
}

func (access *mediaAccess) frames(ctx context.Context, data []byte, start, end float64, request mediaRequest, policy imageproc.Policy) (tools.ToolResult, error) {
	first, stop := int64(math.Round(start*1e6)), int64(math.Round(end*1e6))
	if first >= stop {
		return tools.ToolResult{}, fmt.Errorf("empty video interval")
	}
	bin := func(pts string) string {
		return fmt.Sprintf("floor((%s-%d)*%d/%d)", pts, first, request.Frames, stop-first)
	}
	filter := fmt.Sprintf("settb=AVTB,trim=start_pts=%d:end_pts=%d,select='if(isnan(prev_selected_pts),1,gt(%s,%s))'", first, stop, bin("pts"), bin("prev_selected_pts"))
	filter += `,metadata=mode=add:key=mothx:value=1,metadata=mode=print:key=mothx:file='pipe\:2'`
	command := fmt.Sprintf(`%s -map 0:V:0 -an -vf "%s" -frames:v %d -threads 1 -fps_mode passthrough -c:v mjpeg -q:v 3 -f mpjpeg pipe:1`, mediaDecodeFrom(start), filter, request.Frames)
	metadata := &mediaOutput{limit: 4096}
	maxFrame := min(8<<20, int(policy.MaxFileBytes))
	access.decodesLeft--
	output := access.processor.runWithDiagnostics(ctx, command, data, request.Frames*(maxFrame+256), metadata)
	if err := ctx.Err(); err != nil {
		return tools.ToolResult{}, err
	}
	parts := multipart.NewReader(bytes.NewReader(output), "ffmpeg")
	var labels []string
	var images []provider.ContentBlock
	remaining := access.bytesLeft
	for index := range request.Frames {
		part, err := parts.NextPart()
		if err != nil || remaining <= 0 {
			break
		}
		size, err := strconv.Atoi(part.Header.Get("Content-Length"))
		if err != nil || size <= 0 || size > maxFrame || part.Header.Get("Content-Type") != "image/jpeg" {
			continue
		}
		frame, err := io.ReadAll(io.LimitReader(part, int64(size)+1))
		if err != nil || len(frame) != size {
			continue
		}
		if err := ctx.Err(); err != nil {
			return tools.ToolResult{}, err
		}
		framePolicy := policy
		framePolicy.MaxOutputBytes = min(policy.MaxOutputBytes, remaining)
		prepared, err := imageproc.PrepareBytes(frame, framePolicy)
		if err != nil {
			return tools.ToolResult{}, fmt.Errorf("prepare video frame: %w", err)
		}
		if len(prepared.Data) > framePolicy.MaxOutputBytes {
			return tools.ToolResult{}, fmt.Errorf("video frame exceeds output budget; use a smaller crop or fast mode")
		}
		image := tools.PreparedImageContent(prepared)
		remaining -= image.Bytes
		labels = append(labels, fmt.Sprintf("#%d at %s", len(images)+1, frameLabel(metadata.data.String(), index, first, stop, request.Frames)))
		images = append(images, provider.ContentBlock{Type: "image", Image: &image})
	}
	if len(images) == 0 {
		return tools.ToolResult{}, fmt.Errorf("no video frames decoded within interval and budget")
	}
	if err := ctx.Err(); err != nil {
		return tools.ToolResult{}, err
	}
	access.bytesLeft = remaining
	firstImage := images[0].Image
	text := fmt.Sprintf("Returned %d/%d samples, one frame per listed interval in order: %s. Not continuous coverage. First frame: %dx%d, sent %dx%d, mode: %s.", len(images), request.Frames, strings.Join(labels, ", "), firstImage.OriginalWidth, firstImage.OriginalHeight, firstImage.Width, firstImage.Height, firstImage.Detail)
	if firstImage.Cropped {
		text += fmt.Sprintf(" Crop: %dx%d+%d+%d in source pixels.", firstImage.CropWidth, firstImage.CropHeight, firstImage.CropX, firstImage.CropY)
	}
	return tools.ToolResult{Text: text, Contents: append([]provider.ContentBlock{{Type: "text", Text: text}}, images...)}, nil
}
