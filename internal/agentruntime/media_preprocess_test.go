package agentruntime

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"image/jpeg"
	"io"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/tools"
)

type mediaTestBackend struct {
	capabilitySandbox
	commands []string
	pcm      []byte
	fail     bool
}

type mediaTestProcess struct{}

func (mediaTestProcess) PID() int           { return 1 }
func (mediaTestProcess) Wait() (int, error) { return 0, nil }

func (backend *mediaTestBackend) StartCommand(ctx context.Context, shell, command string, opts sandbox.ExecOpts, stdout, stderr io.Writer) (sandbox.Process, error) {
	backend.commands = append(backend.commands, command)
	if backend.fail || opts.Stdin == nil || !strings.Contains(command, "-protocol_whitelist pipe") || shell != "/bin/sh" {
		return nil, sandbox.ErrPolicyRejected
	}
	switch command {
	case mediaProbe:
		_, _ = io.WriteString(stdout, `{"format":{"duration":"600.5"},"streams":[{"codec_type":"audio","codec_name":"amr_nb"}]}`)
	case mediaAudio:
		_, _ = stdout.Write(backend.pcm)
	default:
		return nil, sandbox.ErrPolicyRejected
	}
	return mediaTestProcess{}, nil
}

func TestMediaPreprocessProbe(t *testing.T) {
	info, ok := parseMediaInfo([]byte(`{"format":{"duration":"N/A"},"streams":[
		{"codec_type":"video","codec_name":"mjpeg","width":128,"height":128,"disposition":{"attached_pic":1}},
		{"codec_type":"video","codec_name":"h264","width":1920,"height":1080},
		{"codec_type":"audio","codec_name":"aac"},
		{"codec_type":"audio","codec_name":"opus"}]}`))
	if !ok || info != (mediaInfo{videoCodec: "h264", width: 1920, height: 1080, audioCodec: "aac", audioTracks: 2}) {
		t.Fatalf("unexpected media info: %+v", info)
	}
	for _, invalid := range []string{`{`, `{}`, `{"streams":[{"codec_type":"video","codec_name":"h264","width":8000,"height":8000}]}`} {
		if _, ok := parseMediaInfo([]byte(invalid)); ok {
			t.Fatalf("accepted invalid probe: %s", invalid)
		}
	}
}

func TestMediaPreprocessOptInAndFallback(t *testing.T) {
	root, workDir, mgr := inputTestSession(t)
	inputs, err := NewInputMaterializer(root, workDir, DefaultInputPolicy())
	if err != nil {
		t.Fatal(err)
	}
	sessionID := mgr.GetHeader().ID
	data := []byte("#!AMR\n\x00\x01")
	clip := prepareTestMedia(t, inputs, sessionID, "run-media", "webui", AttachmentFile, "test.amr", "", data)
	if clip.Kind != AttachmentAudio || clip.MediaType != "audio/amr" {
		t.Fatalf("unexpected kind %s, type %s", clip.Kind, clip.MediaType)
	}
	backend := &mediaTestBackend{pcm: make([]byte, 61*pcmBytesPerSecond)}
	backend.capabilities = sandbox.ExecutionCapabilities{Target: "local", Platform: "linux", StdinPipe: true}
	rt := &SessionRuntime{ID: sessionID, WorkDir: workDir, Inputs: inputs, Registry: tools.NewRegistry(workDir, backend), Model: &provider.Model{Input: []string{"audio"}}}
	input := InputSubmission{Resources: []PreparedInput{clip.Prepared()}}
	build := func() provider.Message {
		t.Helper()
		msg, err := rt.BuildUserMessage(t.Context(), input)
		if err != nil {
			t.Fatal(err)
		}
		return msg
	}
	if msg := build(); len(backend.commands) != 0 || msg.Contents[1].Audio.Format != "amr" {
		t.Fatal("default delivery must not start preprocessing")
	}
	input.PreprocessMedia = true
	msg := build()
	if len(backend.commands) != 2 || len(msg.Contents) != 3 || !strings.Contains(msg.Content, "source duration: 600.50 seconds") || !strings.Contains(msg.Content, "first 61.00 seconds") {
		t.Fatalf("unexpected delivery: %s", msg.Content)
	}
	for index, seconds := range []int{60, 1} {
		audio := msg.Contents[index+1].Audio
		wav, err := base64.StdEncoding.DecodeString(audio.Data)
		if err != nil || audio.Format != "wav" || len(wav) != 44+seconds*pcmBytesPerSecond || int(binary.LittleEndian.Uint32(wav[40:])) != len(wav)-44 {
			t.Fatalf("invalid segment %d", index)
		}
	}
	backend.fail = true
	if msg := build(); len(backend.commands) != 3 || msg.Contents[1].Audio.Format != "amr" || !strings.Contains(msg.Content, "preprocessing unavailable") {
		t.Fatal("a denied probe must keep the original delivery without retry")
	}
	backend.capabilities.StdinPipe = false
	if msg := build(); len(backend.commands) != 3 || msg.Contents[1].Audio.Format != "amr" {
		t.Fatal("unsupported backend started a process")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := rt.BuildUserMessage(ctx, input); err == nil || len(backend.commands) != 3 {
		t.Fatal("cancelled input must not run preprocessing")
	}
	backend.fail = false
	processor := mediaProcessor{backend: backend, workDir: workDir, remaining: 1}
	if processor.run(t.Context(), mediaAudio, data, 128) != nil {
		t.Fatal("oversized process output must not be delivered")
	}
	_, original, err := inputs.Read(t.Context(), sessionID, clip.ID)
	if err != nil || !bytes.Equal(original, data) {
		t.Fatalf("original media changed: %v", err)
	}
}

func TestMediaToolsFrameTimestamp(t *testing.T) {
	for _, raw := range []string{"", "frame:0 pts_time:NaN", "frame:0 pts_time:0.25", "frame:0 pts_time:0.8", "frame:0 pts_time:0.5 extra", "frame:1 pts_time:0.5"} {
		if got := frameTimestamp(raw, 0.26, 0.8); got != "unknown" {
			t.Fatalf("unexpected timestamp %s for %q", got, raw)
		}
	}
}

func TestMediaPreprocessSandboxFFmpeg(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("requires a local stdin-capable sandbox")
	}
	for _, binary := range []string{"/usr/bin/ffmpeg", "/usr/bin/ffprobe"} {
		if _, err := os.Stat(binary); err != nil {
			t.Skip(err)
		}
	}
	root, workDir, manager := inputTestSession(t)
	backend, err := sandbox.NewManager(workDir).GetForLevel(sandbox.LevelStandard)
	if err != nil {
		t.Skip(err)
	}
	processor := mediaProcessor{backend: backend.(sandbox.CommandStarter), workDir: workDir, remaining: 2}
	model := &provider.Model{Input: []string{"audio", "image"}}
	limits := model.MediaLimits()
	wav := pcmWAV(make([]byte, pcmBytesPerSecond))
	blocks, note := processor.convert(t.Context(), wav, AttachmentAudio, model, &limits)
	if len(blocks) != 1 || blocks[0].Audio == nil || blocks[0].Audio.Bytes != len(wav) {
		t.Fatalf("sandboxed audio conversion failed: %s", note)
	}
	video := processor.run(t.Context(), `exec /usr/bin/env -i /usr/bin/ffmpeg -v error -f lavfi -i color=size=64x64:rate=4 -i pipe:0 -vf 'drawbox=color=white:t=fill:enable=gte(t\,0.5)' -t 1 -threads 1 -c:v mpeg4 -g 12 -c:a pcm_s16le -f avi pipe:1`, wav, 1<<20)
	if len(video) == 0 {
		t.Fatal("could not prepare silent video fixture")
	}
	blocks, note = processor.convert(t.Context(), video, AttachmentVideo, model, &limits)
	if len(blocks) != 2 || blocks[0].Image == nil || blocks[1].Audio == nil || !strings.Contains(note, "preview only") || !strings.Contains(note, "mpeg4 64x64") || !strings.Contains(note, "source audio tracks: 1") {
		t.Fatalf("sandboxed frame extraction failed: %s", note)
	}
	inputs, err := NewInputMaterializer(root, workDir, DefaultInputPolicy())
	if err != nil {
		t.Fatal(err)
	}
	rt := &SessionRuntime{ID: manager.GetHeader().ID, Inputs: inputs, Manager: manager, Registry: tools.NewRegistry(workDir, backend), WorkDir: workDir, SandboxEnabled: true}
	clip := prepareTestMedia(t, inputs, rt.ID, "media-run", "webui", AttachmentVideo, "clip.avi", "video/avi", video)
	input := InputSubmission{PreprocessMedia: true, Resources: []PreparedInput{clip.Prepared()}}
	snapshot, err := PolicyForSource(SourceWebUI, ModeAgent).BuildPolicySnapshot(PolicySnapshotOptions{
		SessionMode: ModeAgent, WorkDir: workDir, Settings: config.DefaultSettings(), Registry: rt.Registry,
		Submission: &PolicySubmission{RunID: "media-run", Runtime: rt, Input: input, Model: model},
	})
	if err != nil || snapshot.admission == nil {
		t.Fatalf("admission failed: %v", err)
	}
	message, err := rt.BuildUserMessage(t.Context(), input.WithRunPolicy(model, &snapshot))
	if err != nil || len(message.Contents) != 0 || !strings.Contains(message.Content, "not inlined; inspect by ID") {
		t.Fatalf("expected on-demand delivery without preview: %v %s", err, message.Content)
	}
	view := rt.Registry.WithRunTools(snapshot.admission.mediaTools)
	ctx := agent.ContextWithParentRunID(t.Context(), "media-run")
	for _, name := range []string{"media_info", "read_video", "read_audio"} {
		tool, ok := view.Get(name)
		if !ok || !slices.Contains(snapshot.Tools.Effective, name) {
			t.Fatalf("missing %s: %v", name, snapshot.Tools.Effective)
		}
		if _, exists := rt.Registry.Get(name); exists {
			t.Fatalf("%s leaked to session", name)
		}
		params := map[string]any{"attachment_id": clip.ID}
		if name != "media_info" {
			params["start"], params["end"] = 0.25, 0.75
		}
		if name == "read_video" {
			params["frames"] = 2
		}
		result, err := tool.Execute(ctx, params)
		if err != nil {
			t.Fatalf("%s failed: %v", name, err)
		}
		switch name {
		case "media_info":
			if !strings.Contains(result.Text, "mpeg4 64x64") || !strings.Contains(result.Text, "audio tracks: 1") {
				t.Fatal(result.Text)
			}
		case "read_video":
			if len(result.Contents) != 3 || result.Contents[1].Image == nil || result.Contents[2].Image == nil || !strings.Contains(result.Text, "[0.500,0.750)") {
				t.Fatal(result.Text)
			}
			for index, block := range result.Contents[1:] {
				image, err := jpeg.Decode(base64.NewDecoder(base64.StdEncoding, strings.NewReader(block.Image.Data)))
				if err != nil {
					t.Fatal(err)
				}
				red, _, _, _ := image.At(32, 32).RGBA()
				if (red > 32767) != (index == 1) {
					t.Fatalf("sample %d missed the black-to-white transition", index)
				}
			}
			params["start"], params["end"], params["frames"] = 0.26, 0.8, 1
			later, err := tool.Execute(ctx, params)
			if err != nil || !strings.Contains(later.Text, "#1 at 0.500s in [0.260,0.800)s") {
				t.Fatalf("frame rounded outside interval: %s %v", later.Text, err)
			}
			params["end"] = 0.5
			if empty, err := tool.Execute(ctx, params); err == nil || len(empty.Contents) != 0 {
				t.Fatal("empty interval must not include either neighboring frame")
			}
		case "read_audio":
			if len(result.Contents) != 2 || result.Contents[1].Audio == nil || result.Contents[1].Audio.Bytes != 44+pcmBytesPerSecond/2 {
				t.Fatal(result.Text)
			}
		}
	}
}

func TestMediaToolsScopeAndValidation(t *testing.T) {
	root, workDir, manager := inputTestSession(t)
	inputs, err := NewInputMaterializer(root, workDir, DefaultInputPolicy())
	if err != nil {
		t.Fatal(err)
	}
	backend := &mediaTestBackend{}
	backend.capabilities = sandbox.ExecutionCapabilities{Target: "local", Platform: "linux", StdinPipe: true}
	rt := &SessionRuntime{ID: manager.GetHeader().ID, Inputs: inputs}
	clip := prepareTestMedia(t, inputs, rt.ID, "run", "webui", AttachmentAudio, "test.wav", "audio/wav", wavPayload())
	other := prepareTestMedia(t, inputs, rt.ID, "previous", "webui", AttachmentAudio, "other.wav", "audio/wav", wavPayload())
	policy := admittedPolicy{runtime: rt, runID: "run", directory: workDir, backend: backend}
	input := InputSubmission{Resources: []PreparedInput{clip.Prepared()}}
	model := &provider.Model{Input: []string{"image", "audio"}}
	if len(policy.newMediaTools(input, model)) != 0 {
		t.Fatal("tools require opt-in")
	}
	input.PreprocessMedia = true
	if available := policy.newMediaTools(input, &provider.Model{}); len(available) != 1 || available[0].Name() != "media_info" {
		t.Fatal("text-only model received media readers")
	}
	available := policy.newMediaTools(input, model)
	if len(available) != 2 || available[1].Name() != "read_audio" {
		t.Fatal("unexpected tools for audio")
	}
	ctx := agent.ContextWithParentRunID(t.Context(), "run")
	if _, err := available[0].Execute(agent.ContextWithParentRunID(ctx, "other"), map[string]any{"attachment_id": clip.ID}); err == nil {
		t.Fatal("wrong run")
	}
	for _, params := range []map[string]any{
		{"attachment_id": other.ID, "start": 0, "end": 1},
		{"attachment_id": clip.ID, "start": 0, "end": 61},
		{"attachment_id": clip.ID, "start": 2, "end": 1},
		{"attachment_id": clip.ID, "start": -1, "end": 1},
		{"attachment_id": clip.ID, "start": "0; exit", "end": 1},
		{"attachment_id": clip.ID, "start": 0, "end": 1, "path": "other.wav"},
	} {
		if _, err := available[1].Execute(ctx, params); err == nil {
			t.Fatalf("accepted %v", params)
		}
	}
	if len(backend.commands) != 0 {
		t.Fatal("invalid request started subprocess")
	}
	backend.capabilities.StdinPipe = false
	if len(policy.newMediaTools(input, model)) != 0 {
		t.Fatal("tools exposed without safe stdin")
	}
}
