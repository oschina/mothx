package agentruntime

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"image/jpeg"
	"io"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/tools"
)

func TestMediaTimelineMatching(t *testing.T) {
	scenes := &sceneScan{stop: 5e6, frames: 50, changes: []sceneChange{
		{900000, 85}, {1150000, 20}, {1250000, 50}, {1350000, 15}, {1750000, 20},
		{2749999, 40}, {4000000, 60},
	}}
	sound := &soundScan{rate: 1000, end: 5, decoded: audioSpan{1000, 4000}, sound: []audioSpan{{1200, 2000}, {3000, 3900}}}
	result := mediaTimeline(scenes, sound, "Track 0")
	for _, want := range []string{
		"Nearby pairs within 250 ms: 2", "Video 1.250000s; sound starts ~1.200000s; listen [1.000000,1.750000)s",
		"Video 1.750000s; sound ends ~2.000000s", "Other changes: video 0.900000s, video 1.150000s, video 1.350000s, video 2.749999s, sound starts ~3.000000s, sound ends ~3.900000s, video 4.000000s",
	} {
		if !strings.Contains(result.Text, want) {
			t.Fatalf("missing %q in %s", want, result.Text)
		}
	}
	if len(result.Contents) != 0 || strings.Count(result.Text, "sound starts ~1.200000s") != 1 {
		t.Fatal("a single sound transition was reused or returned media")
	}
	sound.sound = []audioSpan{sound.decoded}
	continuous := mediaTimeline(scenes, sound, "Track 0")
	if !strings.Contains(continuous.Text, "Nearby pairs within 250 ms: 0") || strings.Contains(continuous.Text, "sound starts") || strings.Contains(continuous.Text, "sound ends") {
		t.Fatalf("clipped audio created artificial changes: %s", continuous.Text)
	}
}

func TestMediaTimelineMatchesBeforeTruncating(t *testing.T) {
	scenes := &sceneScan{stop: 24e6, frames: 240}
	for index := range 24 {
		scenes.changes = append(scenes.changes, sceneChange{int64(index) * 1e6, float64(20 + index%2)})
	}
	sound := &soundScan{rate: 1000, end: 24, decoded: audioSpan{0, 24000}}
	for index := range 13 {
		first := int64(index)*1000 + 400
		if index == 12 {
			first = 12000
		}
		sound.sound = append(sound.sound, audioSpan{first, first + 100})
	}
	if strings.Contains(scenes.result().Text, "12.000000") || strings.Contains(sound.result("Track 0").Text, "sound [12.000000") {
		t.Fatal("fixture must hide the coincident change in both individual summaries")
	}
	result := mediaTimeline(scenes, sound, "Track 0")
	if !strings.Contains(result.Text, "Nearby pairs within 250 ms: 1") || !strings.Contains(result.Text, "Video 12.000000s; sound starts ~12.000000s") || !strings.Contains(result.Text, "More changes omitted") || strings.Contains(result.Text, "video 23.000000s") {
		t.Fatalf("joint match was lost among earlier changes: %s", result.Text)
	}
}

type jointScanBackend struct {
	calls   int
	audio   string
	tooLong bool
}

func (backend *jointScanBackend) StartCommand(_ context.Context, _, _ string, _ sandbox.ExecOpts, stdout, stderr io.Writer) (sandbox.Process, error) {
	backend.calls++
	if backend.audio == "" {
		return nil, sandbox.ErrPolicyRejected
	}
	_, _ = io.WriteString(stdout, "frame:0 pts:0 pts_time:0\nlavfi.scd.mafd=0\n")
	_, _ = io.WriteString(stderr, backend.audio)
	if backend.tooLong {
		_, _ = stderr.Write(make([]byte, 3<<20))
	}
	return mediaTestProcess{}, nil
}

func TestMediaTimelineIncompleteOutput(t *testing.T) {
	for name, backend := range map[string]*jointScanBackend{
		"denied":    {},
		"truncated": {audio: audioStatsFrame(0, "-inf") + "frame:1 pts:20 pts_time:0.02\n"},
		"overflow":  {audio: audioStatsFrame(0, "-inf"), tooLong: true},
	} {
		t.Run(name, func(t *testing.T) {
			access := mediaAccess{processor: mediaProcessor{backend: backend}, decodesLeft: 2}
			info := mediaInfo{audioTracks: []audioTrack{{rate: 1000, channels: 1}}}
			result, err := access.scan(t.Context(), nil, sha256.Sum256(nil), info, mediaRequest{Mode: "timeline"}, 0, 1)
			if err == nil || result.Text != "" || len(access.cache.entries) != 0 || backend.calls != 1 || access.decodesLeft != 0 {
				t.Fatalf("expected one failed joint scan without partial results: calls=%d cache=%d result=%q err=%v", backend.calls, len(access.cache.entries), result.Text, err)
			}
		})
	}
}

func TestMediaTimelineSandboxMatroska(t *testing.T) {
	workDir := t.TempDir()
	backend := mediaTestSandbox(t, workDir)
	processor := mediaProcessor{backend: backend.(sandbox.CommandStarter), workDir: workDir, remaining: 1}
	const rate = 44100
	pcm := make([]byte, 4*rate*2)
	for index := range rate / 2 {
		binary.LittleEndian.PutUint16(pcm[(2*rate+index)*2:], 4000)
	}
	video := processor.run(t.Context(), `exec /usr/bin/env -i /usr/bin/ffmpeg -nostdin -v error -filter_threads 1 -f lavfi -i color=size=96x64:rate=10:duration=4 -i pipe:0 -map 0:v:0 -map 1:a:0 -vf 'drawbox=color=white:t=fill:enable=between(n\,20\,24)' -c:v mpeg4 -threads 1 -g 10 -c:a aac -f matroska pipe:1`, pcmWAV(pcm, rate, 1), 1<<20)
	info, ok := processor.probe(t.Context(), video)
	if !ok || len(info.audioTracks) != 1 || info.audioTracks[0].rate != rate {
		t.Fatal("could not prepare MKV with 44.1 kHz AAC")
	}
	access := mediaAccess{processor: processor, decodesLeft: 2}
	result, err := access.scan(t.Context(), video, sha256.Sum256(video), info, mediaRequest{Mode: "timeline"}, 0, 4)
	if err != nil || !strings.Contains(result.Text, "Nearby pairs within 250 ms: 2") || !strings.Contains(result.Text, "sound starts ~") || !strings.Contains(result.Text, "sound ends ~") {
		t.Fatalf("could not pair the two MKV changes: %s, %v", result.Text, err)
	}
}

func TestMediaTimelineSandbox(t *testing.T) {
	root, workDir, manager := inputTestSession(t)
	backend := mediaTestSandbox(t, workDir)
	processor := mediaProcessor{backend: backend.(sandbox.CommandStarter), workDir: workDir}
	const rate = 16000
	pcm := make([]byte, 6*rate*4)
	for index := range rate / 2 {
		binary.LittleEndian.PutUint16(pcm[(2*rate+index)*4:], 4000)
		binary.LittleEndian.PutUint16(pcm[(4*rate+index)*4+2:], 6000)
	}
	processor.run(t.Context(), `exec /usr/bin/env -i /usr/bin/ffmpeg -nostdin -v error -filter_threads 1 -f lavfi -i color=size=96x64:rate=10:duration=8 -f lavfi -i anullsrc=r=16000:cl=mono:duration=8 -itsoffset 1.25 -i pipe:0 -map 0:v:0 -map 1:a:0 -map 2:a:0 -vf 'drawbox=color=white:t=fill:enable=between(n\,32\,38)+eq(n\,52)' -c:v mpeg4 -threads 1 -g 10 -c:a alac -output_ts_offset 5 -f mp4 joint.mp4`, pcmWAV(pcm, rate, 2), 1024)
	inputs, err := NewInputMaterializer(root, workDir, DefaultInputPolicy())
	if err != nil {
		t.Fatal(err)
	}
	registry := tools.NewRegistry(workDir, backend)
	registry.Register(tools.NewReadTool(registry))
	rt := &SessionRuntime{ID: manager.GetHeader().ID, Inputs: inputs}
	policy := admittedPolicy{runtime: rt, runID: "timeline", directory: workDir, backend: backend, registry: registry}
	reader := policy.newMediaReader(InputSubmission{WorkspaceMediaPaths: []string{"joint.mp4"}}, &provider.Model{Input: []string{"image", "audio"}})
	if reader == nil {
		t.Fatal("joint media reader unavailable")
	}
	access := reader.(*mediaAccess)
	counter := &countingMediaBackend{CommandStarter: access.processor.backend}
	access.processor.backend = counter
	read, _ := registry.WithMediaReader(reader).Get("read")
	ctx := agent.ContextWithParentRunID(t.Context(), policy.runID)
	scan := map[string]any{"path": "joint.mp4", "mediaMode": "timeline", "track": 1, "channel": 0, "start": 2.25, "end": 7.25}
	for key, value := range map[string]any{"frames": 1, "width": 320, "imageMode": "detail", "audioMode": "speech", "offset": 1, "end": 123, "start": nil, "track": -1, "channel": nil} {
		old, set := scan[key]
		scan[key] = value
		if _, err := read.Execute(ctx, scan); err == nil {
			t.Fatalf("timeline accepted invalid option %s", key)
		}
		if set {
			scan[key] = old
		} else {
			delete(scan, key)
		}
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	for _, invalid := range []context.Context{cancelled, agent.ContextWithParentRunID(ctx, "other")} {
		if _, err := read.Execute(invalid, scan); err == nil || counter.probes != 0 || counter.decodes != 0 {
			t.Fatal("cancelled or unrelated run reached the joint decoder")
		}
	}
	for _, option := range []string{"track", "channel"} {
		original := scan[option]
		scan[option] = 2
		if _, err := read.Execute(ctx, scan); err == nil || counter.decodes != 0 || access.decodesLeft != 16 {
			t.Fatalf("invalid %s should be rejected before decoding: %v", option, err)
		}
		scan[option] = original
	}
	access.decodesLeft = 1
	if _, err := read.Execute(ctx, scan); err == nil || !strings.Contains(err.Error(), "decode budget") || counter.decodes != 0 || access.decodesLeft != 1 {
		t.Fatalf("joint scan did not check the full budget first: %v", err)
	}
	access.decodesLeft = 16
	before := access.bytesLeft
	check := func(want string) string {
		t.Helper()
		result, err := read.Execute(ctx, scan)
		if err != nil || len(result.Contents) != 0 || !strings.Contains(result.Text, want) {
			t.Fatalf("expected %q; got %q, %v", want, result.Text, err)
		}
		return result.Text
	}
	text := check("Nearby pairs within 250 ms: 2")
	if !strings.Contains(text, "Video 3.200000s; sound starts ~3.250000s; listen [2.700000,3.750000)s") || !strings.Contains(text, "Video 3.900000s; sound ends ~3.750000s") {
		t.Fatalf("incorrect times for delayed second track: %s", text)
	}
	remaining := access.decodesLeft
	access.decodesLeft, access.bytesLeft = 0, 0
	check(text)
	access.decodesLeft, access.bytesLeft = remaining, before
	scan["mediaMode"] = "silence"
	check("sound [3.250000,3.750000)")
	scan = map[string]any{"path": "joint.mp4", "mediaMode": "scenes", "start": 2.25, "end": 7.25}
	check("3.200000, 3.900000, 5.200000, 5.300000")
	if counter.probes != 1 || counter.decodes != 1 || counter.seeks != 1 || access.decodesLeft != 14 || access.bytesLeft != before {
		t.Fatalf("expected both scans in one process: %d probes, %d decodes, %d seeks, %d left", counter.probes, counter.decodes, counter.seeks, access.decodesLeft)
	}
	scan["mediaMode"], scan["track"], scan["channel"] = "timeline", 1, 1
	check("Video 5.200000s; sound starts ~5.250000s")
	scan["track"], scan["channel"] = 0, 0
	check("Nearby pairs within 250 ms: 0")
	if counter.decodes != 3 || access.decodesLeft != 12 || access.bytesLeft != before {
		t.Fatal("switching a channel or track repeated the video decode")
	}
	scan["mediaMode"], scan["track"], scan["end"] = "silence", 1, 4.25
	check("sound [3.250000,3.750000)")
	scan["mediaMode"] = "timeline"
	check("Nearby pairs within 250 ms: 2")
	if counter.decodes != 5 || access.decodesLeft != 10 {
		t.Fatal("previously scanned audio was not reused")
	}
	scan["start"], scan["end"] = 0, 1
	if result, err := read.Execute(ctx, scan); err == nil || result.Text != "" {
		t.Fatal("missing audio coverage treated as silence")
	}
	scan = map[string]any{"path": "joint.mp4", "mediaMode": "scenes", "start": 0, "end": 1}
	check("No strong visual changes detected")
	if counter.decodes != 7 {
		t.Fatal("failed joint scan cached partial data")
	}
	frame, err := read.Execute(ctx, map[string]any{"path": "joint.mp4", "mediaMode": "video", "start": 3.2, "end": 3.3})
	if err != nil || len(frame.Contents) != 2 || frame.Contents[1].Image == nil {
		t.Fatalf("frame read failed: %v", err)
	}
	image, err := jpeg.Decode(base64.NewDecoder(base64.StdEncoding, strings.NewReader(frame.Contents[1].Image.Data)))
	if err != nil {
		t.Fatal(err)
	}
	if red, _, _, _ := image.At(32, 32).RGBA(); red < 32768 {
		t.Fatal("reported frame did not show the flash")
	}
	clip, err := read.Execute(ctx, map[string]any{"path": "joint.mp4", "mediaMode": "audio", "track": 1, "channel": 0, "start": 2.7, "end": 3.75})
	if err != nil || len(clip.Contents) != 2 || clip.Contents[1].Audio == nil {
		t.Fatalf("clip read failed: %v", err)
	}
	wav, err := base64.StdEncoding.DecodeString(clip.Contents[1].Audio.Data)
	onset := 44 + 55*rate*2/100
	if err != nil || len(wav) != 44+105*rate*2/100 || binary.LittleEndian.Uint16(wav[onset-2:]) != 0 || binary.LittleEndian.Uint16(wav[onset:]) != 4000 {
		t.Fatalf("reported audio window did not contain the expected onset: %v", err)
	}
}
