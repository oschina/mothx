package tools

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/oschina/mothx/internal/imageproc"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/util"
)

// ReadTool reads file contents.
type ReadTool struct {
	registry *Registry
	media    MediaReader
}

type MediaReader interface {
	Modes() []string
	ReadMedia(context.Context, string, map[string]any, func(imageproc.Mode) imageproc.Policy) (ToolResult, bool, error)
}

const (
	MaxSceneScanSeconds   = 120
	MaxSilenceScanSeconds = 300
	MaxAudioClipSeconds   = 60
)

// NewReadTool creates a new read tool.
func NewReadTool(r *Registry) *ReadTool {
	return &ReadTool{registry: r}
}

func (t *ReadTool) Name() string { return "read" }

func (t *ReadTool) Description() string {
	description := "Read text and images (jpg, png, gif, webp). Use offset/limit for large text files; output is truncated at 50KB. Use imageMode=detail for OCR, screenshots, diagrams or small text."
	if t.media != nil {
		description += " For authorized media files, use the listed path alone for metadata."
		modes := t.media.Modes()
		if len(modes) > 1 {
			description += " Use start/end in seconds for a time range."
		}
		if slices.Contains(modes, "scenes") {
			description += fmt.Sprintf(" Video samples can miss events. Use mediaMode=scenes with start/end (up to %ds) to locate abrupt visual changes without returning images, then mediaMode=video to inspect short intervals at those timestamps.", MaxSceneScanSeconds)
		}
		if slices.Contains(modes, "silence") {
			description += fmt.Sprintf(" Use mediaMode=silence with start/end (up to %ds) to locate sound and quiet ranges without returning audio, then mediaMode=audio to listen. Sound does not imply speech.", MaxSilenceScanSeconds)
		}
		if slices.Contains(modes, "timeline") {
			description += fmt.Sprintf(" For video with sound, use mediaMode=timeline (up to %ds) to find visual changes near sound starts or stops, then inspect the suggested times.", MaxSceneScanSeconds)
		}
	}
	return description
}

func (t *ReadTool) PromptSnippet() string {
	return "Read file contents (preferred for inspecting files)"
}

func (t *ReadTool) PromptGuidelines() []string {
	return []string{
		"Use read to examine files instead of cat or sed.",
		"For image OCR, screenshots, diagrams, or small UI text, use read with imageMode=\"detail\".",
		"For localized image questions, use the crop parameter in source image pixels before reading the full image at high detail.",
	}
}

func (t *ReadTool) Parameters() json.RawMessage {
	base := json.RawMessage(`{
		"type": "object",
		"properties": {
			"path": {
				"type": "string",
				"description": "Path to the file to read"
			},
			"offset": {
				"type": "integer",
				"description": "Line number to start reading from (1-indexed)"
			},
			"limit": {
				"type": "integer",
				"description": "Maximum number of lines to read"
			},
			"imageMode": {
				"type": "string",
				"enum": ["auto", "fast", "detail", "raw"],
				"description": "Image processing mode for image files. auto balances quality and request size; fast uses lower resolution; detail preserves more detail; raw sends the original file after safety checks."
			},
			"maxLongEdge": {
				"type": "integer",
				"description": "Optional maximum long edge in pixels for image resizing"
			},
			"crop": {
				"type": "object",
				"description": "Optional crop rectangle in source image pixels before resizing",
				"properties": {
					"x": {"type": "integer"},
					"y": {"type": "integer"},
					"width": {"type": "integer"},
					"height": {"type": "integer"}
				},
				"required": ["x", "y", "width", "height"]
			}
		},
		"required": ["path"]
	}`)
	if t.media == nil {
		return base
	}
	var schema struct {
		Type       string         `json:"type"`
		Properties map[string]any `json:"properties"`
		Required   []string       `json:"required"`
	}
	if json.Unmarshal(base, &schema) != nil {
		return base
	}
	fields := schema.Properties
	modes := t.media.Modes()
	modeDescription := "Default info without a range."
	if slices.Contains(modes, "video") {
		modeDescription += " A video range defaults to sampled frames."
	} else if slices.Contains(modes, "audio") {
		modeDescription += " A range defaults to audio, including for video files."
	}
	if slices.Contains(modes, "audio") {
		modeDescription += fmt.Sprintf(" Select audio to listen to up to %ds of an audio track.", MaxAudioClipSeconds)
	}
	if slices.Contains(modes, "silence") {
		modeDescription += " Select silence for a text timeline of an audio or video track (optional track and channel, no audioMode)."
	}
	if slices.Contains(modes, "scenes") {
		modeDescription += " Select scenes for candidate video change times (start/end only, no frame or audio options)."
	}
	if slices.Contains(modes, "timeline") {
		modeDescription += " Select timeline for a text-only joint scan of video and sound (start/end, optional track and channel)."
	}
	fields["mediaMode"] = map[string]any{"type": "string", "enum": modes, "description": modeDescription}
	if len(modes) > 1 {
		for _, name := range []string{"start", "end"} {
			fields[name] = map[string]any{"type": "number", "minimum": 0, "maximum": 864000, "description": "Seconds on the original timeline in [start,end)."}
		}
	}
	for _, mode := range modes {
		switch mode {
		case "video":
			fields["imageMode"].(map[string]any)["description"] = "Image or sampled frame quality. Use detail for small text. Video raw returns the extracted JPEG without further resizing, subject to size limits. Crop uses source frame pixels before resizing."
			fields["frames"] = map[string]any{"type": "integer", "minimum": 1, "maximum": 4, "description": "Sample one frame per equal time bin, default 1"}
			fields["width"] = map[string]any{"type": "integer", "minimum": 128, "maximum": 1920, "description": "Maximum video frame width, default 960 in auto mode. Omit for raw."}
		case "audio":
			fields["track"] = map[string]any{"type": "integer", "minimum": 0, "description": "Zero-based audio track, default 0."}
			fields["audioMode"] = map[string]any{"type": "string", "enum": []string{"speech", "detail"}, "description": "speech (default): 16 kHz mono. detail: source sample rate and mono/stereo channels. Both return 16-bit PCM WAV. Use short intervals for detail."}
			fields["channel"] = map[string]any{"type": "integer", "minimum": 0, "description": "Isolate one zero-based channel within the selected audio track, e.g. 0 left or 1 right for stereo."}
		}
	}
	encoded, _ := json.Marshal(schema)
	return encoded
}

// imageMimeType maps file extensions to MIME types.
var imageMimeType = map[string]string{
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".png":  "image/png",
	".gif":  "image/gif",
	".webp": "image/webp",
}

func (t *ReadTool) Execute(ctx context.Context, params map[string]any) (ToolResult, error) {
	path, _ := params["path"].(string)
	if path == "" {
		return ToolResult{}, fmt.Errorf("path is required")
	}

	path, err := t.registry.ResolveToolPath(ctx, path, false)
	if err != nil {
		return ToolResult{}, fmt.Errorf("invalid path: %w", err)
	}

	if t.media != nil {
		if result, handled, err := t.media.ReadMedia(ctx, path, params, t.registry.ImagePolicy); handled || err != nil {
			return result, err
		}
	}
	for _, key := range []string{"mediaMode", "start", "end", "frames", "width", "track", "channel", "audioMode"} {
		if _, exists := params[key]; exists {
			return ToolResult{}, fmt.Errorf("media options require an authorized media file in this run")
		}
	}
	ext := strings.ToLower(filepath.Ext(path))
	if mimeType, ok := imageMimeType[ext]; ok {
		policy, err := t.imageReadPolicy(params)
		if err != nil {
			return ToolResult{}, err
		}
		info, err := os.Stat(path)
		if err != nil {
			return ToolResult{}, fmt.Errorf("cannot stat image file: %w", err)
		}
		if policy.MaxFileBytes > 0 && info.Size() > policy.MaxFileBytes {
			return ToolResult{}, fmt.Errorf("image file too large: %d bytes (max %d)", info.Size(), policy.MaxFileBytes)
		}
		result, err := imageproc.PrepareFile(path, policy)
		if err != nil {
			return ToolResult{}, fmt.Errorf("cannot read image file: %w", err)
		}
		desc := imageDescription(path, mimeType, result)
		return NewImageToolResultWithContent(desc, PreparedImageContent(result)), nil
	}

	file, err := os.Open(path)
	if err != nil {
		return ToolResult{}, fmt.Errorf("cannot read file: %w", err)
	}
	defer file.Close()
	reader := bufio.NewReader(file)
	header, _ := reader.Peek(512)
	mime := http.DetectContentType(header)
	if strings.HasPrefix(mime, "audio/") || strings.HasPrefix(mime, "video/") || MediaFileKind(path) != "" {
		return ToolResult{}, fmt.Errorf("audio/video cannot be read as text; use a current attachment or an authorized workspace file with a compatible model and local sandbox")
	}
	if bytes.IndexByte(header, 0) >= 0 {
		return ToolResult{}, fmt.Errorf("binary file cannot be read as text")
	}
	data, err := io.ReadAll(reader)
	if err != nil {
		return ToolResult{}, fmt.Errorf("cannot read file: %w", err)
	}

	content := string(data)
	lines := strings.Split(content, "\n")

	offset := 0
	if v, ok := params["offset"].(float64); ok && v > 0 {
		offset = int(v) - 1 // Convert to 0-indexed
	}

	limit := len(lines)
	if v, ok := params["limit"].(float64); ok && v > 0 {
		limit = int(v)
	}

	// Clamp
	if offset >= len(lines) {
		return NewTextToolResult("(end of file)"), nil
	}
	end := offset + limit
	if end > len(lines) {
		end = len(lines)
	}

	selected := lines[offset:end]

	// Number lines
	var sb strings.Builder
	for i, line := range selected {
		lineNum := offset + i + 1
		sb.WriteString(fmt.Sprintf("%d\t%s\n", lineNum, line))
	}

	result := sb.String()

	// Truncate
	const maxBytes = 50000
	if len(result) > maxBytes {
		result = util.TruncateString(result, maxBytes) + fmt.Sprintf("\n... (truncated, total %d lines)", len(lines))
	}

	return NewTextToolResult(result), nil
}

func PreparedImageContent(result imageproc.Result) provider.ImageContent {
	meta := result.Meta
	return provider.ImageContent{
		Data: base64.StdEncoding.EncodeToString(result.Data), MimeType: result.MimeType,
		Width: meta.Width, Height: meta.Height, Bytes: meta.Bytes,
		OriginalWidth: meta.OriginalWidth, OriginalHeight: meta.OriginalHeight, OriginalBytes: meta.OriginalBytes,
		Detail: meta.Detail, Scale: meta.Scale, Cropped: meta.Cropped,
		CropX: meta.CropX, CropY: meta.CropY, CropWidth: meta.CropWidth, CropHeight: meta.CropHeight,
	}
}

func MediaFileKind(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".aac", ".amr", ".flac", ".m4a", ".mp3", ".oga", ".ogg", ".opus", ".wav", ".wma":
		return "audio"
	case ".avi", ".m4v", ".mkv", ".mov", ".mp4", ".mpeg", ".mpg", ".webm", ".wmv", ".3gp":
		return "video"
	}
	return ""
}

func (t *ReadTool) imageReadPolicy(params map[string]any) (imageproc.Policy, error) {
	mode := imageproc.NormalizeMode("")
	if v, ok := params["imageMode"].(string); ok {
		mode = imageproc.NormalizeMode(v)
	}
	policy := t.registry.ImagePolicy(mode)
	if v, ok := params["maxLongEdge"].(float64); ok && v > 0 {
		policy.MaxLongEdge = int(v)
	} else if v, ok := params["maxLongEdge"].(int); ok && v > 0 {
		policy.MaxLongEdge = v
	}
	if crop, ok, err := imageCropParam(params["crop"]); err != nil {
		return imageproc.Policy{}, err
	} else if ok {
		policy.Crop = crop
	}
	return policy, nil
}

func imageDescription(path, sourceMime string, result imageproc.Result) string {
	original := fmt.Sprintf("%dx%d %s %s", result.Meta.OriginalWidth, result.Meta.OriginalHeight, formatBytes(result.Meta.OriginalBytes), sourceMime)
	sent := fmt.Sprintf("%dx%d %s %s", result.Meta.Width, result.Meta.Height, formatBytes(result.Meta.Bytes), result.MimeType)
	crop := ""
	if result.Meta.Cropped {
		crop = fmt.Sprintf(", crop: %dx%d+%d+%d", result.Meta.CropWidth, result.Meta.CropHeight, result.Meta.CropX, result.Meta.CropY)
	}
	if result.Meta.Resized || result.Meta.Transcoded || result.Meta.OriginalBytes != result.Meta.Bytes || sourceMime != result.MimeType {
		return fmt.Sprintf("[Image file: %s, original: %s%s, sent: %s, mode: %s]", path, original, crop, sent, result.Meta.Detail)
	}
	return fmt.Sprintf("[Image file: %s, %s%s, mode: %s]", path, sent, crop, result.Meta.Detail)
}

func imageCropParam(value any) (*imageproc.Crop, bool, error) {
	if value == nil {
		return nil, false, nil
	}
	obj, ok := value.(map[string]any)
	if !ok {
		return nil, false, fmt.Errorf("crop must be an object")
	}
	crop := &imageproc.Crop{
		X:      intParamValue(obj["x"]),
		Y:      intParamValue(obj["y"]),
		Width:  intParamValue(obj["width"]),
		Height: intParamValue(obj["height"]),
	}
	return crop, true, nil
}

func intParamValue(value any) int {
	switch v := value.(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	case json.Number:
		i, _ := v.Int64()
		return int(i)
	default:
		return 0
	}
}

func formatBytes(n int) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%dB", n)
	}
	kb := float64(n) / unit
	if kb < unit {
		return fmt.Sprintf("%.1fKB", kb)
	}
	return fmt.Sprintf("%.1fMB", kb/unit)
}
