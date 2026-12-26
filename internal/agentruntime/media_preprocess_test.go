package agentruntime

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"image/jpeg"
	"io"
	"os"
	"path/filepath"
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
		{"codec_type":"audio","codec_name":"aac","sample_rate":"44100","channels":2},
		{"codec_type":"audio","codec_name":"opus","sample_rate":"48000","channels":1}]}`))
	if !ok || info.videoCodec != "h264" || info.width != 1920 || info.height != 1080 || info.durationSeconds != 0 || !slices.Equal(info.audioTracks, []audioTrack{{"aac", 44100, 2}, {"opus", 48000, 1}}) {
		t.Fatalf("unexpected media info: %+v", info)
	}
	for _, invalid := range []string{`{`, `{}`, `{"streams":[{"codec_type":"video","codec_name":"h264","width":8000,"height":8000}]}`} {
		if _, ok := parseMediaInfo([]byte(invalid)); ok {
			t.Fatalf("accepted invalid probe: %s", invalid)
		}
	}
	for _, format := range []string{"aac", "mp3", "amr"} {
		info, ok := parseMediaInfo([]byte(`{"format":{"format_name":"` + format + `","duration":"9.25"},"streams":[{"codec_type":"audio","codec_name":"` + format + `"}]}`))
		if !ok || info.durationText("%.3fs") != "estimated 9.250s" {
			t.Fatalf("%s duration must be treated as an estimate: %+v", format, info)
		}
	}
}

func TestMediaPreprocessModelCapabilitiesAndFallback(t *testing.T) {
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
	input = input.WithRunPolicy(&provider.Model{Input: []string{"text", "image"}}, nil)
	if msg := build(); len(backend.commands) != 0 || len(msg.Contents) != 0 || !strings.Contains(msg.Content, "does not support audio") {
		t.Fatal("audio must stay in the workspace when the selected model cannot listen")
	}
	input = input.WithRunPolicy(rt.Model, nil)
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

func TestMediaDeliveryFollowsSelectedModel(t *testing.T) {
	root, workDir, manager := inputTestSession(t)
	inputs, err := NewInputMaterializer(root, workDir, DefaultInputPolicy())
	if err != nil {
		t.Fatal(err)
	}
	backend := &mediaTestBackend{}
	backend.capabilities = sandbox.ExecutionCapabilities{Target: "local", Platform: "linux", StdinPipe: true}
	sessionRuntime := &SessionRuntime{
		ID: manager.GetHeader().ID, Manager: manager, Inputs: inputs, WorkDir: workDir, SandboxEnabled: true,
		Registry: tools.NewRegistry(workDir, backend), Model: &provider.Model{Input: []string{"audio", "image", "video"}},
	}
	sessionRuntime.Registry.Register(tools.NewReadTool(sessionRuntime.Registry))
	video := prepareTestMedia(t, inputs, sessionRuntime.ID, "run", "webui", AttachmentFile, "clip.mp4", "video/mp4", mp4Payload())
	input := InputSubmission{Resources: []PreparedInput{video.Prepared()}}
	visual := []string{"info", "video", "scenes"}
	sound := []string{"info", "audio", "silence"}
	joint := []string{"info", "video", "scenes", "audio", "silence", "timeline"}
	for _, test := range []struct {
		name, api, hint string
		declared, modes []string
		inline          bool
	}{
		{"text", "", "workspace file only", []string{"text"}, nil, false},
		{"vision", "", "video frames only", []string{"text", " Image "}, visual, false},
		{"audio", "", "audio track only", []string{"AUDIO"}, sound, false},
		{"vision and audio", "", "mediaMode=audio for sound", []string{"image", "audio"}, joint, false},
		{"native video only", "", "inline video", []string{"video"}, nil, true},
		{"native video first", "google-gemini", "inline video", []string{"image", "audio", "video"}, joint, true},
		{"protocol strips media", "anthropic-messages", "video frames only", []string{"image", "audio", "video"}, visual, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			model := &provider.Model{InputAPI: test.api, Input: provider.InputsForAPI(test.api, test.declared)}
			snapshot, err := PolicyForSource(SourceWebUI, ModeAgent).BuildPolicySnapshot(PolicySnapshotOptions{
				SessionMode: ModeAgent, WorkDir: workDir, Settings: config.DefaultSettings(), Registry: sessionRuntime.Registry,
				Submission: &PolicySubmission{RunID: "run", Runtime: sessionRuntime, Input: input, Model: model},
			})
			if err != nil || !slices.Equal(snapshot.Tools.MediaModes, test.modes) {
				t.Fatalf("modes = %v, want %v: %v", snapshot.Tools.MediaModes, test.modes, err)
			}
			message, err := sessionRuntime.BuildUserMessage(t.Context(), input.WithRunPolicy(model, &snapshot))
			if err != nil || !strings.Contains(message.Content, test.hint) || !strings.Contains(message.Content, video.RelativePath) {
				t.Fatalf("expected %q in manifest: %s (%v)", test.hint, message.Content, err)
			}
			if test.inline {
				if len(message.Contents) != 2 || message.Contents[1].Video == nil || message.Contents[1].Video.Data != base64.StdEncoding.EncodeToString(mp4Payload()) {
					t.Fatal("expected the original video without conversion")
				}
			} else if len(message.Contents) != 0 {
				t.Fatal("unexpected inline media")
			}
		})
	}
	if len(backend.commands) != 0 {
		t.Fatal("selecting model capabilities must not start decoding")
	}
}

func TestMediaToolsFrameTimestamp(t *testing.T) {
	for _, raw := range []string{"", "frame:0 pts:NaN pts_time:NaN", "frame:0 pts:250000 pts_time:0.25", "frame:0 pts:800000 pts_time:0.8", "frame:0 pts:500000 extra", "frame:1 pts:500000 pts_time:0.5"} {
		if got := frameLabel(raw, 0, 260000, 800000, 4); got != "unknown" {
			t.Fatalf("unexpected timestamp %s for %q", got, raw)
		}
	}
}

func TestMediaDecodeFrom(t *testing.T) {
	for _, command := range []string{mediaProbe, mediaFrames, mediaAudio, mediaDecodeFrom(0), mediaDecodeFrom(110.25)} {
		if !strings.Contains(command, " -protocol_whitelist pipe,cache ") || !strings.Contains(command, " cache:pipe:0") {
			t.Fatalf("media input must stay on the sandbox's seekable stdin: %s", command)
		}
	}
	for _, start := range []float64{0, 0.25, mediaPreroll} {
		if strings.Contains(mediaDecodeFrom(start), " -ss ") {
			t.Fatalf("unexpected seek near the beginning at %.3f", start)
		}
	}
	input, _, ok := strings.Cut(mediaDecodeFrom(110.250123), " -i cache:pipe:0")
	if !ok || !strings.Contains(input, " -ss 108.250123 ") || !strings.Contains(input, " -copyts -start_at_zero ") {
		t.Fatalf("missing input seek with original timeline: %s", input)
	}
}

type countingMediaBackend struct {
	sandbox.CommandStarter
	decodes int
	probes  int
	seeks   int
}

func (backend *countingMediaBackend) StartCommand(ctx context.Context, shell, command string, opts sandbox.ExecOpts, stdout, stderr io.Writer) (sandbox.Process, error) {
	if strings.HasPrefix(command, mediaDecode) {
		backend.decodes++
		if input, _, ok := strings.Cut(command, " -i "+mediaSeekablePipe); ok && strings.Contains(input, " -ss ") {
			backend.seeks++
		}
	}
	if command == mediaProbe {
		backend.probes++
	}
	return backend.CommandStarter.StartCommand(ctx, shell, command, opts, stdout, stderr)
}

func mediaTestSandbox(t *testing.T, workDir string) sandbox.Sandbox {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("requires a local stdin-capable sandbox")
	}
	for _, binary := range []string{"/usr/bin/ffmpeg", "/usr/bin/ffprobe"} {
		if _, err := os.Stat(binary); err != nil {
			t.Skip(err)
		}
	}
	backend, err := sandbox.NewManager(workDir).GetForLevel(sandbox.LevelStandard)
	if err != nil {
		t.Skip(err)
	}
	return backend
}

func TestMediaToolsSandboxSeek(t *testing.T) {
	root, workDir, manager := inputTestSession(t)
	backend := mediaTestSandbox(t, workDir)
	processor := mediaProcessor{backend: backend.(sandbox.CommandStarter), workDir: workDir}
	pcm := make([]byte, 120*pcmBytesPerSecond)
	first := 110*pcmBytesPerSecond + pcmBytesPerSecond/4
	stop := first + pcmBytesPerSecond/2
	binary.LittleEndian.PutUint16(pcm[first:], 1234)
	binary.LittleEndian.PutUint16(pcm[stop-2:], 5678)
	binary.LittleEndian.PutUint16(pcm[stop:], 9012)
	processor.run(t.Context(), `exec /usr/bin/env -i /usr/bin/ffmpeg -nostdin -v error -filter_threads 1 -f lavfi -i testsrc2=size=128x96:rate=4 -f s16le -ar 16000 -ac 1 -i pipe:0 -vf 'drawbox=x=0:y=0:w=64:h=64:color=black:t=fill,drawbox=x=0:y=0:w=64:h=64:color=white:t=fill:enable=gte(t\,110.5)' -t 120 -c:v mpeg4 -threads 1 -g 8 -bf 2 -c:a alac -output_ts_offset 5 -f mp4 late.mp4`, pcm, 1024)
	video, err := os.ReadFile(filepath.Join(workDir, "late.mp4"))
	index, payload := bytes.LastIndex(video, []byte("moov")), bytes.Index(video, []byte("mdat"))
	if err != nil || payload < 0 || index-payload < 64<<10 {
		t.Fatalf("could not prepare a tail-indexed MP4: %v", err)
	}
	processor.run(t.Context(), `exec /usr/bin/env -i /usr/bin/ffmpeg -nostdin -v error -filter_threads 1 -f lavfi -i 'anoisesrc=r=16000:d=8:seed=7,apad=whole_dur=40' -threads 1 -t 40 -c:a aac -f adts late.aac`, nil, 1024)
	inputs, err := NewInputMaterializer(root, workDir, DefaultInputPolicy())
	if err != nil {
		t.Fatal(err)
	}
	registry := tools.NewRegistry(workDir, backend)
	registry.Register(tools.NewReadTool(registry))
	rt := &SessionRuntime{ID: manager.GetHeader().ID, Inputs: inputs}
	policy := admittedPolicy{runtime: rt, runID: "seek", directory: workDir, backend: backend, registry: registry}
	reader := policy.newMediaReader(InputSubmission{WorkspaceMediaPaths: []string{"late.mp4", "late.aac"}}, &provider.Model{Input: []string{"image", "audio"}})
	if reader == nil {
		t.Fatal("workspace reader unavailable")
	}
	access := reader.(*mediaAccess)
	counter := &countingMediaBackend{CommandStarter: access.processor.backend}
	access.processor.backend = counter
	read, _ := registry.WithMediaReader(reader).Get("read")
	ctx := agent.ContextWithParentRunID(t.Context(), "seek")
	frames, err := read.Execute(ctx, map[string]any{"path": "late.mp4", "start": 110.25, "end": 110.75, "frames": 2})
	if err != nil || len(frames.Contents) != 3 || !strings.Contains(frames.Text, "#1 at 110.250s in [110.250,110.500)s, #2 at 110.500s in [110.500,110.750)s") {
		t.Fatalf("seek changed the sampling timeline: %s %v", frames.Text, err)
	}
	for index, block := range frames.Contents[1:] {
		if block.Image == nil {
			t.Fatalf("missing image at sample %d", index)
		}
		image, err := jpeg.Decode(base64.NewDecoder(base64.StdEncoding, strings.NewReader(block.Image.Data)))
		if err != nil {
			t.Fatal(err)
		}
		red, _, _, _ := image.At(32, 32).RGBA()
		if (red > 32767) != (index == 1) {
			t.Fatalf("wrong frame after seek at sample %d", index)
		}
	}
	audio, err := read.Execute(ctx, map[string]any{"path": "late.mp4", "mediaMode": "audio", "start": 110.25, "end": 110.75})
	if err != nil || len(audio.Contents) != 2 || audio.Contents[1].Audio == nil || audio.Contents[1].Audio.Data != base64.StdEncoding.EncodeToString(pcmWAV(pcm[first:stop], 16000, 1)) {
		t.Fatalf("audio did not match the exact half-open interval after seek: %v", err)
	}
	if counter.probes != 1 || counter.decodes != 2 || counter.seeks != 2 {
		t.Fatalf("expected one probe and two input seeks, got probes=%d decodes=%d seeks=%d", counter.probes, counter.decodes, counter.seeks)
	}
	scenes, err := read.Execute(ctx, map[string]any{"path": "late.mp4", "mediaMode": "scenes", "start": 110.5, "end": 111})
	if err != nil || !strings.Contains(scenes.Text, "Candidate change times (seconds): 110.500000.") || counter.probes != 1 || counter.decodes != 3 || counter.seeks != 3 {
		t.Fatalf("seek missed the change at the start of the interval: %s %v", scenes.Text, err)
	}
	tail, err := read.Execute(ctx, map[string]any{"path": "late.aac", "start": 30.25, "end": 30.75})
	if err != nil || len(tail.Contents) != 2 || tail.Contents[1].Audio == nil || tail.Contents[1].Audio.Bytes != 44+pcmBytesPerSecond/2 {
		t.Fatalf("bitrate-based duration estimate cut off the actual AAC tail: %v", err)
	}
	quiet, err := read.Execute(ctx, map[string]any{"path": "late.aac", "mediaMode": "silence", "start": 30.25, "end": 30.75})
	if err != nil || !strings.Contains(quiet.Text, "quiet [30.250000,30.750000)") {
		t.Fatalf("quiet AAC tail lost after seeking: %s %v", quiet.Text, err)
	}
	access.bytesLeft = 44 + tools.MaxAudioClipSeconds*pcmBytesPerSecond
	full, err := read.Execute(ctx, map[string]any{"path": "late.mp4", "mediaMode": "audio", "start": 8.04, "end": 68.04})
	if err != nil || len(full.Contents) != 2 || access.bytesLeft != 0 {
		t.Fatalf("exactly 60 seconds did not fit the clip and byte limits: %v", err)
	}
}

func TestMediaPreprocessSandboxFFmpeg(t *testing.T) {
	root, workDir, manager := inputTestSession(t)
	backend := mediaTestSandbox(t, workDir)
	processor := mediaProcessor{backend: backend.(sandbox.CommandStarter), workDir: workDir, remaining: 2}
	model := &provider.Model{Input: []string{"audio", "image"}}
	limits := model.MediaLimits()
	wav := pcmWAV(make([]byte, pcmBytesPerSecond), 16000, 1)
	blocks, note := processor.convert(t.Context(), wav, AttachmentAudio, model, &limits)
	if len(blocks) != 1 || blocks[0].Audio == nil || blocks[0].Audio.Bytes != len(wav) {
		t.Fatalf("sandboxed audio conversion failed: %s", note)
	}
	video := processor.run(t.Context(), `exec /usr/bin/env -i /usr/bin/ffmpeg -v error -f lavfi -i color=size=64x64:rate=4 -i pipe:0 -vf 'drawbox=x=0:y=0:w=32:h=64:color=white:t=fill,drawbox=color=white:t=fill:enable=gte(t\,0.5)' -t 1 -threads 1 -c:v mpeg4 -g 12 -c:a pcm_s16le -f avi pipe:1`, wav, 1<<20)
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
	rt.Registry.Register(tools.NewReadTool(rt.Registry))
	clip := prepareTestMedia(t, inputs, rt.ID, "media-run", "webui", AttachmentVideo, "clip.avi", "video/avi", video)
	input := InputSubmission{Resources: []PreparedInput{clip.Prepared()}}
	snapshot, err := PolicyForSource(SourceWebUI, ModeAgent).BuildPolicySnapshot(PolicySnapshotOptions{
		SessionMode: ModeAgent, WorkDir: workDir, Settings: config.DefaultSettings(), Registry: rt.Registry,
		Submission: &PolicySubmission{RunID: "media-run", Runtime: rt, Input: input, Model: model},
	})
	if err != nil || snapshot.admission == nil {
		t.Fatalf("admission failed: %v", err)
	}
	message, err := rt.BuildUserMessage(t.Context(), input.WithRunPolicy(model, &snapshot))
	if err != nil || len(message.Contents) != 0 || !strings.Contains(message.Content, "not inlined; use read") {
		t.Fatalf("expected on-demand delivery without preview: %v %s", err, message.Content)
	}
	view := rt.Registry.WithMediaReader(snapshot.admission.mediaReader)
	ctx := agent.ContextWithParentRunID(t.Context(), "media-run")
	tool, ok := view.Get("read")
	if !ok || !slices.Equal(snapshot.Tools.Effective, []string{"read"}) || !slices.Equal(snapshot.Tools.MediaModes, []string{"info", "video", "scenes", "audio", "silence", "timeline"}) {
		t.Fatalf("unexpected tool policy: %+v", snapshot.Tools)
	}
	base, _ := rt.Registry.Get("read")
	if strings.Contains(string(base.Parameters()), "mediaMode") || !strings.Contains(string(tool.Parameters()), `"scenes"`) || !strings.Contains(tool.Description(), "mediaMode=scenes") || !strings.Contains(string(tool.Parameters()), `"timeline"`) {
		t.Fatal("media schema must be scoped to the run")
	}
	for _, name := range []string{"info", "video", "audio"} {
		params := map[string]any{"path": clip.RelativePath}
		if name != "info" {
			params["start"], params["end"] = 0.25, 0.75
		}
		if name == "audio" {
			params["mediaMode"] = "audio"
		}
		if name == "video" {
			params["frames"] = 2
		}
		result, err := tool.Execute(ctx, params)
		if err != nil {
			t.Fatalf("%s failed: %v", name, err)
		}
		switch name {
		case "info":
			if !strings.Contains(result.Text, "mpeg4 64x64") || !strings.Contains(result.Text, "audio tracks: 1") {
				t.Fatal(result.Text)
			}
		case "video":
			if len(result.Contents) != 3 || result.Contents[1].Image == nil || result.Contents[2].Image == nil || !strings.Contains(result.Text, "[0.500,0.750)") {
				t.Fatal(result.Text)
			}
			for index, block := range result.Contents[1:] {
				image, err := jpeg.Decode(base64.NewDecoder(base64.StdEncoding, strings.NewReader(block.Image.Data)))
				if err != nil {
					t.Fatal(err)
				}
				red, _, _, _ := image.At(48, 32).RGBA()
				if (red > 32767) != (index == 1) {
					t.Fatalf("sample %d missed the black-to-white transition", index)
				}
			}
			params["start"], params["end"], params["frames"] = 0.26, 0.8, 1
			later, err := tool.Execute(ctx, params)
			if err != nil || !strings.Contains(later.Text, "#1 at 0.500s in [0.260,0.800)s") {
				t.Fatalf("frame rounded outside interval: %s %v", later.Text, err)
			}
			processor := &snapshot.admission.mediaReader.(*mediaAccess).processor
			counter := &countingMediaBackend{CommandStarter: processor.backend}
			processor.backend = counter
			params["frames"] = 4
			sparse, err := tool.Execute(ctx, params)
			if err != nil || counter.decodes != 1 || len(sparse.Contents) != 3 || !strings.Contains(sparse.Text, "#1 at 0.500s in [0.395,0.530)s, #2 at 0.750s in [0.665,0.800)s") {
				t.Fatalf("sparse bins: %d decodes, %s, %v", counter.decodes, sparse.Text, err)
			}
			params["start"], params["end"] = 0, 1
			full, err := tool.Execute(ctx, params)
			if err != nil || counter.decodes != 2 || len(full.Contents) != 5 || !strings.Contains(full.Text, "#4 at 0.750s") {
				t.Fatalf("four bins: %d decodes, %s, %v", counter.decodes, full.Text, err)
			}
			full.Contents[1].Image.Data = "modified"
			again, err := tool.Execute(ctx, params)
			if err != nil || counter.probes != 0 || counter.decodes != 2 || len(again.Contents) != 5 || again.Contents[1].Image.Data == "modified" {
				t.Fatalf("video cache: probes=%d decodes=%d err=%v", counter.probes, counter.decodes, err)
			}
			params["start"] = 0.26
			params["end"] = 0.5
			if empty, err := tool.Execute(ctx, params); err == nil || len(empty.Contents) != 0 {
				t.Fatal("empty interval must not include either neighboring frame")
			}
			params = map[string]any{"path": clip.RelativePath, "start": 0, "end": 0.5, "imageMode": "detail", "maxLongEdge": 16, "crop": map[string]any{"x": 32, "y": 8, "width": 32, "height": 16}}
			access := snapshot.admission.mediaReader.(*mediaAccess)
			before := access.bytesLeft
			cropped, err := tool.Execute(ctx, params)
			if err != nil || len(cropped.Contents) != 2 {
				t.Fatalf("crop: %s %v", cropped.Text, err)
			}
			frame := cropped.Contents[1].Image
			if frame == nil || !frame.Cropped || frame.CropX != 32 || frame.CropY != 8 || frame.OriginalWidth != 64 || frame.Width != 16 || frame.Height != 8 || frame.Scale != 0.5 || frame.Detail != "detail" || before-access.bytesLeft != frame.Bytes {
				t.Fatalf("wrong cropped frame metadata: %s", cropped.Text)
			}
			decoded, err := jpeg.Decode(base64.NewDecoder(base64.StdEncoding, strings.NewReader(frame.Data)))
			if err != nil {
				t.Fatal(err)
			}
			if red, _, _, _ := decoded.At(2, 4).RGBA(); red > 4096 {
				t.Fatal("crop included the white half")
			}
			params["crop"] = map[string]any{"x": 50, "y": 0, "width": 32, "height": 16}
			if _, err := tool.Execute(ctx, params); err == nil || !strings.Contains(err.Error(), "invalid crop") {
				t.Fatalf("expected out-of-bounds crop rejection, got %v", err)
			}
			for _, invalid := range []any{nil, map[string]any{"width": 16, "height": 16}} {
				params["crop"] = invalid
				if _, err := tool.Execute(ctx, params); err == nil || !strings.Contains(err.Error(), "video crop requires") {
					t.Fatalf("incomplete crop not rejected: %v", err)
				}
			}
			params["crop"] = map[string]any{"x": 0, "y": 0, "width": 16, "height": 16}
			params["imageMode"] = "raw"
			if _, err := tool.Execute(ctx, params); err == nil {
				t.Fatal("raw accepted transforms")
			}
			delete(params, "crop")
			delete(params, "maxLongEdge")
			raw, err := tool.Execute(ctx, params)
			if err != nil || len(raw.Contents) != 2 || raw.Contents[1].Image.Detail != "raw" || raw.Contents[1].Image.Width != 64 {
				t.Fatalf("raw frame: %s %v", raw.Text, err)
			}
		case "audio":
			if len(result.Contents) != 2 || result.Contents[1].Audio == nil || result.Contents[1].Audio.Bytes != 44+pcmBytesPerSecond/2 {
				t.Fatal(result.Text)
			}
		}
	}
	listener := snapshot.admission.newMediaReader(input, &provider.Model{Input: []string{"audio"}})
	audioRead, _ := rt.Registry.WithMediaReader(listener).Get("read")
	if _, err := audioRead.Execute(ctx, map[string]any{"path": clip.RelativePath, "mediaMode": "video", "start": 0.25, "end": 0.75}); err == nil {
		t.Fatal("audio-only model requested frames")
	}
	track, err := audioRead.Execute(ctx, map[string]any{"path": clip.RelativePath, "start": 0.25, "end": 0.75})
	if err != nil || len(track.Contents) != 2 || track.Contents[1].Audio == nil || track.Contents[1].Audio.Bytes != 44+pcmBytesPerSecond/2 {
		t.Fatalf("audio-only range of a video should default to its soundtrack: %v", err)
	}
	projectPath := "project clip.avi"
	if err := os.WriteFile(filepath.Join(workDir, projectPath), video, 0600); err != nil {
		t.Fatal(err)
	}
	stereo := make([]byte, 48000*4)
	binary.LittleEndian.PutUint16(stereo[12000*4:], 1234)
	binary.LittleEndian.PutUint16(stereo[12000*4+2:], 5678)
	if err := os.WriteFile(filepath.Join(workDir, "stereo.wav"), pcmWAV(stereo, 48000, 2), 0600); err != nil {
		t.Fatal(err)
	}
	workspace := InputSubmission{WorkspaceMediaPaths: []string{projectPath, "stereo.wav"}}
	reader := snapshot.admission.newMediaReader(workspace, model)
	if reader == nil {
		t.Fatal("workspace reader unavailable")
	}
	projectRead, _ := rt.Registry.WithMediaReader(reader).Get("read")
	projectAccess := reader.(*mediaAccess)
	counter := &countingMediaBackend{CommandStarter: projectAccess.processor.backend}
	projectAccess.processor.backend = counter
	for _, mode := range []string{"scenes", "timeline"} {
		if _, err := projectRead.Execute(ctx, map[string]any{"path": "stereo.wav", "mediaMode": mode, "start": 0, "end": 1}); err == nil || counter.probes != 0 {
			t.Fatalf("a video in the same run enabled %s scans of an audio file", mode)
		}
	}
	meta, err := projectRead.Execute(ctx, map[string]any{"path": "stereo.wav"})
	if err != nil || !strings.Contains(meta.Text, "48000 Hz, 2 channels") {
		t.Fatalf("stereo metadata: %s %v", meta.Text, err)
	}
	for _, sample := range []struct {
		mode                    string
		channel, rate, channels int
	}{
		{"speech", -1, 16000, 1}, {"detail", -1, 48000, 2}, {"detail", 0, 48000, 1}, {"detail", 1, 48000, 1},
	} {
		params := map[string]any{"path": "stereo.wav", "start": 0.25, "end": 0.75, "audioMode": sample.mode}
		if sample.channel >= 0 {
			params["channel"] = sample.channel
		}
		result, err := projectRead.Execute(ctx, params)
		if err != nil || len(result.Contents) != 2 || result.Contents[1].Audio == nil {
			t.Fatalf("sample %+v: %v", sample, err)
		}
		decoded, err := base64.StdEncoding.DecodeString(result.Contents[1].Audio.Data)
		if err != nil || len(decoded) != 44+sample.rate*sample.channels || int(binary.LittleEndian.Uint32(decoded[24:])) != sample.rate || int(binary.LittleEndian.Uint16(decoded[22:])) != sample.channels || int(binary.LittleEndian.Uint32(decoded[28:])) != sample.rate*sample.channels*2 || int(binary.LittleEndian.Uint16(decoded[32:])) != sample.channels*2 {
			t.Fatalf("invalid WAV for %+v", sample)
		}
		before := projectAccess.bytesLeft
		result.Contents[1].Audio.Data = "modified"
		cached, err := projectRead.Execute(ctx, params)
		if err != nil || len(cached.Contents) != 2 || cached.Contents[1].Audio.Data != base64.StdEncoding.EncodeToString(decoded) || before-projectAccess.bytesLeft != len(decoded) {
			t.Fatalf("cached audio must be isolated and charged: %v", err)
		}
		if sample.mode == "detail" {
			for index := range sample.channels {
				source := max(0, sample.channel) + index
				if got := binary.LittleEndian.Uint16(decoded[44+index*2:]); got != []uint16{1234, 5678}[source] {
					t.Fatalf("channel %d returned %d", source, got)
				}
			}
		}
	}
	if counter.probes != 1 || counter.decodes != 4 {
		t.Fatalf("expected one probe and four distinct audio decodes, got %d/%d", counter.probes, counter.decodes)
	}
	if _, err := projectRead.Execute(ctx, map[string]any{"path": clip.RelativePath, "start": 0, "end": 1}); err == nil {
		t.Fatal("workspace authorization extended to attachment")
	}
	if _, err := tool.Execute(ctx, map[string]any{"path": projectPath, "start": 0, "end": 1}); err == nil {
		t.Fatal("attachment authorization extended to workspace")
	}
	for _, mode := range []string{"video", "audio"} {
		result, err := projectRead.Execute(ctx, map[string]any{"path": projectPath, "mediaMode": mode, "start": 0.25, "end": 0.75})
		if err != nil || len(result.Contents) != 2 || mode == "video" && result.Contents[1].Image == nil || mode == "audio" && result.Contents[1].Audio == nil {
			t.Fatalf("workspace %s: %v %s", mode, err, result.Text)
		}
	}
	projectAccess.processor.remaining = 0
	projectAccess.decodesLeft = 0
	if _, err := projectRead.Execute(ctx, map[string]any{"path": "stereo.wav", "start": 0.25, "end": 0.75}); err != nil {
		t.Fatalf("cache hit required new probe or decode: %v", err)
	}
	if _, err := projectRead.Execute(ctx, map[string]any{"path": "stereo.wav", "start": 0.25, "end": 0.5}); err == nil || !strings.Contains(err.Error(), "decode budget") {
		t.Fatalf("new interval bypassed decode budget: %v", err)
	}
	projectAccess.bytesLeft = 100
	if _, err := projectRead.Execute(ctx, map[string]any{"path": "stereo.wav", "start": 0.25, "end": 0.75}); err == nil || !strings.Contains(err.Error(), "cached media") || projectAccess.bytesLeft != 100 {
		t.Fatalf("cache hit bypassed remaining budget: %v", err)
	}
}

func TestMediaCacheEviction(t *testing.T) {
	var cache mediaCache
	result := tools.NewImageToolResult("frame", "image/jpeg", strings.Repeat("A", mediaCacheBytes/3-128))
	for _, name := range []string{"a", "b", "c"} {
		cache.store(mediaCacheKey{options: name}, result, 1)
	}
	if _, ok := cache.lookup(mediaCacheKey{options: "a"}); !ok {
		t.Fatal("expected a hit")
	}
	cache.store(mediaCacheKey{options: "d"}, result, 1)
	if _, ok := cache.lookup(mediaCacheKey{options: "b"}); ok || cache.bytes > mediaCacheBytes || len(cache.entries) != 3 {
		t.Fatal("oldest entry not evicted")
	}
	oversize := tools.NewImageToolResult("large", "image/jpeg", strings.Repeat("A", mediaCacheBytes))
	cache.store(mediaCacheKey{options: "large"}, oversize, 1)
	if _, ok := cache.lookup(mediaCacheKey{options: "large"}); ok || len(cache.entries) != 3 {
		t.Fatal("oversized result should bypass cache")
	}
}

func TestMediaAudioLimits(t *testing.T) {
	backend := &mediaTestBackend{}
	access := mediaAccess{processor: mediaProcessor{backend: backend}, audioLimit: 7 << 20, bytesLeft: 16 << 20}
	invalidChannel := 2
	for _, sample := range []struct {
		source  audioTrack
		channel *int
		want    string
	}{
		{audioTrack{rate: 48000, channels: 2}, nil, "shorten the interval"},
		{audioTrack{rate: 48000, channels: 2}, &invalidChannel, "channel unavailable"},
		{audioTrack{rate: 48000, channels: 6}, nil, "channel selection"},
		{audioTrack{}, nil, "unknown"},
	} {
		_, err := access.audio(t.Context(), nil, 0, 60, mediaRequest{AudioMode: "detail", Channel: sample.channel}, sample.source)
		if err == nil || !strings.Contains(err.Error(), sample.want) {
			t.Fatalf("expected %q, got %v", sample.want, err)
		}
	}
	access.bytesLeft = 1000
	if _, err := access.audio(t.Context(), nil, 0, 1, mediaRequest{AudioMode: "speech"}, audioTrack{}); err == nil || !strings.Contains(err.Error(), "shorten the interval") {
		t.Fatalf("run budget: %v", err)
	}
	if len(backend.commands) != 0 || access.bytesLeft != 1000 {
		t.Fatal("invalid request consumed decoder budget")
	}
}

func TestWorkspaceMediaScope(t *testing.T) {
	root, workDir, manager := inputTestSession(t)
	inputs, err := NewInputMaterializer(root, workDir, DefaultInputPolicy())
	if err != nil {
		t.Fatal(err)
	}
	backend := &mediaTestBackend{}
	backend.capabilities = sandbox.ExecutionCapabilities{Target: "local", Platform: "linux", StdinPipe: true}
	registry := tools.NewRegistry(workDir, backend)
	registry.Register(tools.NewReadTool(registry))
	rt := &SessionRuntime{ID: manager.GetHeader().ID, Inputs: inputs}
	policy := admittedPolicy{runtime: rt, runID: "project", directory: workDir, backend: backend, registry: registry}
	model := &provider.Model{Input: []string{"audio"}}
	for _, file := range []string{"sample.wav", "second.wav", ".private.wav", "not-media.txt"} {
		if err := os.WriteFile(filepath.Join(workDir, file), wavPayload(), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink("sample.wav", filepath.Join(workDir, "alias.wav")); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{"alias.wav", ".private.wav", "../sample.wav", "not-media.txt", "missing.wav", filepath.Join(workDir, "sample.wav")} {
		if policy.newMediaReader(InputSubmission{WorkspaceMediaPaths: []string{path}}, model) != nil {
			t.Fatalf("accepted %s", path)
		}
	}
	reader := policy.newMediaReader(InputSubmission{WorkspaceMediaPaths: []string{"sample.wav"}}, model)
	if reader == nil {
		t.Fatal("workspace reader unavailable")
	}
	read, _ := registry.WithMediaReader(reader).Get("read")
	ctx := agent.ContextWithParentRunID(t.Context(), "project")
	if _, err := read.Execute(ctx, map[string]any{"path": "second.wav", "start": 0, "end": 1}); err == nil {
		t.Fatal("unlisted file accepted")
	}
	for range 2 {
		if _, err := read.Execute(ctx, map[string]any{"path": "sample.wav"}); err != nil {
			t.Fatal(err)
		}
	}
	if len(backend.commands) != 1 {
		t.Fatal("metadata was not reused")
	}
	path := filepath.Join(workDir, "sample.wav")
	original, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	changed := wavPayload()
	changed[len(changed)-1] ^= 1
	if err := os.WriteFile(path, changed, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, original.ModTime(), original.ModTime()); err != nil {
		t.Fatal(err)
	}
	if _, err := read.Execute(ctx, map[string]any{"path": "sample.wav"}); err != nil || len(backend.commands) != 2 {
		t.Fatalf("changed bytes with identical file metadata must be probed again: %v", err)
	}
	if err := os.Rename(filepath.Join(workDir, "sample.wav"), filepath.Join(workDir, "old.wav")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(workDir, "second.wav"), filepath.Join(workDir, "sample.wav")); err != nil {
		t.Fatal(err)
	}
	if _, err := read.Execute(ctx, map[string]any{"path": "sample.wav"}); err == nil || len(backend.commands) != 2 {
		t.Fatal("replaced file reached decoder")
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
	registry := tools.NewRegistry(workDir, backend)
	registry.Register(tools.NewReadTool(registry))
	policy := admittedPolicy{runtime: rt, runID: "run", directory: workDir, backend: backend, registry: registry}
	input := InputSubmission{Resources: []PreparedInput{clip.Prepared()}}
	model := &provider.Model{Input: []string{"image", "audio"}}
	for _, unsupported := range []*provider.Model{nil, {}, {Input: []string{"text", "image", "video"}}} {
		if policy.newMediaReader(input, unsupported) != nil {
			t.Fatal("model without audio input received an audio reader")
		}
	}
	available := policy.newMediaReader(input, model)
	if available == nil || !slices.Equal(available.Modes(), []string{"info", "audio", "silence"}) {
		t.Fatal("unexpected tools for audio")
	}
	ctx := agent.ContextWithParentRunID(t.Context(), "run")
	read, _ := registry.WithMediaReader(available).Get("read")
	if _, err := read.Execute(agent.ContextWithParentRunID(ctx, "other"), map[string]any{"path": clip.RelativePath}); err == nil {
		t.Fatal("wrong run")
	}
	for _, params := range []map[string]any{
		{"path": other.RelativePath, "start": 0, "end": 1},
		{"path": clip.RelativePath, "start": 0, "end": 61},
		{"path": clip.RelativePath, "start": 2, "end": 1},
		{"path": clip.RelativePath, "start": -1, "end": 1},
		{"path": clip.RelativePath, "start": "0; exit", "end": 1},
		{"path": clip.RelativePath, "start": 0, "end": 1, "frames": 1},
		{"path": clip.RelativePath, "start": 0, "end": 1, "imageMode": "detail"},
		{"path": clip.RelativePath, "start": 0, "end": 1, "audioMode": "raw"},
		{"path": clip.RelativePath, "start": 0, "end": 1, "channel": -1},
		{"path": clip.RelativePath, "start": 0, "end": 1, "channel": nil},
		{"path": clip.RelativePath, "start": 0, "end": 1, "mediaMode": "video"},
		{"path": clip.RelativePath, "start": 0, "end": 1, "mediaMode": "scenes"},
		{"path": clip.RelativePath, "mediaMode": "silence"},
		{"path": clip.RelativePath, "mediaMode": "silence", "start": 0, "end": tools.MaxSilenceScanSeconds + 1},
		{"path": clip.RelativePath, "mediaMode": "silence", "start": 0, "end": 1, "audioMode": "detail"},
		{"path": clip.RelativePath, "mediaMode": "silence", "start": 0, "end": 1, "channel": -1},
		{"path": clip.RelativePath, "mediaMode": "silence", "start": 0, "end": 1, "track": nil},
		{"path": clip.RelativePath, "mediaMode": "silence", "start": 0, "end": 1, "frames": 1},
		{"path": clip.RelativePath, "start": 0, "end": 1, "attachment_id": other.ID},
	} {
		if _, err := read.Execute(ctx, params); err == nil {
			t.Fatalf("accepted %v", params)
		}
	}
	if len(backend.commands) != 0 {
		t.Fatal("invalid request started subprocess")
	}
	restored, err := rt.AttachPreparedInput(ctx, "retry", []PreparedInput{{ResourceID: clip.ID}})
	if err != nil || len(restored.Resources) != 1 || restored.Resources[0] != clip.Prepared() {
		t.Fatalf("retry did not recover canonical attachment: %v", err)
	}
	retry := policy.newMediaReader(restored, model)
	if retry == nil {
		t.Fatal("missing media reader for restored attachment")
	}
	retryRead, _ := registry.WithMediaReader(retry).Get("read")
	if result, err := retryRead.Execute(ctx, map[string]any{"path": clip.RelativePath}); err != nil || !strings.Contains(result.Text, "audio tracks: 1") {
		t.Fatalf("retry probe: %s %v", result.Text, err)
	}
	path, err := inputs.resourcePath(clip.RelativePath)
	if err != nil {
		t.Fatal(err)
	}
	changed := bytes.Clone(wavPayload())
	changed[len(changed)-1] ^= 1
	if err := os.WriteFile(path, changed, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := retryRead.Execute(ctx, map[string]any{"path": clip.RelativePath}); err == nil || len(backend.commands) != 1 {
		t.Fatal("modified attachment reached the decoder")
	}
	backend.capabilities.StdinPipe = false
	if policy.newMediaReader(input, model) != nil {
		t.Fatal("tools exposed without safe stdin")
	}
}
