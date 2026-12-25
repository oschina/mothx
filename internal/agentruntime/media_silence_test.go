package agentruntime

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/tools"
)

func audioStatsFrame(index int, peak string) string {
	return fmt.Sprintf("frame:%d    pts:%d pts_time:%.2f\nlavfi.astats.Overall.Peak_level=%s\nlavfi.astats.Overall.Number_of_samples=20.000000\n", index, index*20, float64(index)/50, peak)
}

func TestMediaIntervalPrecision(t *testing.T) {
	for mode, limit := range map[string]int{"audio": tools.MaxAudioClipSeconds, "silence": tools.MaxSilenceScanSeconds, "scenes": tools.MaxSceneScanSeconds, "timeline": tools.MaxSceneScanSeconds} {
		start, end := 8.04, float64(limit*100+804)/100
		request := mediaRequest{Mode: mode, Start: &start, End: &end}
		if err := request.validateInterval(); err != nil {
			t.Fatalf("exactly %ds %s request rejected: %v", limit, mode, err)
		}
		end += 0.000001
		if err := request.validateInterval(); err == nil {
			t.Fatalf("accepted %s interval one microsecond over the limit", mode)
		}
	}
}

func TestMediaSilenceTimeline(t *testing.T) {
	var output strings.Builder
	for index := range 55 {
		peak := "-inf"
		switch index {
		case 0:
			peak = "-45.000100"
		case 1, 26, 52:
			peak = "-45.000000"
		}
		output.WriteString(audioStatsFrame(index, peak))
	}
	scan, err := parseSoundScan([]byte(output.String()), 0, 2, 1000)
	if err != nil {
		t.Fatal(err)
	}
	result := scan.result("Track 0")
	want := "quiet [0.000000,0.020000); sound [0.020000,0.540000); quiet [0.540000,1.040000); sound [1.040000,1.060000); quiet [1.060000,1.100000)"
	if !strings.Contains(result.Text, want) || !strings.Contains(result.Text, "decoded [0.000000,1.100000)") || len(result.Contents) != 0 {
		t.Fatalf("unexpected peak threshold, pause merging or coverage: %s", result.Text)
	}
	frame := audioStatsFrame(0, "-inf")
	for _, invalid := range []string{
		"", frame + frame, frame + audioStatsFrame(2, "0"), frame + "frame:1 pts:20 pts_time:0.02\n",
		strings.Replace(frame, "pts:0", "pts:-1", 1),
		strings.Replace(frame, "pts:0", "pts:1999", 1),
		frame + strings.Replace(audioStatsFrame(1, "0"), "pts:20", "pts:40", 1),
		strings.Replace(frame, "Peak_level", "other", 1),
		strings.Replace(frame, "-inf", "NaN", 1),
		strings.Replace(frame, "-inf", "+inf", 1),
		strings.Replace(frame, "=20.000000", "=0", 1),
		strings.Replace(frame, "=20.000000", "=21", 1),
	} {
		if scan, err := parseSoundScan([]byte(invalid), 0, 2, 1000); err == nil || scan != nil {
			t.Fatalf("invalid audio statistics treated as silence: %q", invalid)
		}
	}
}

func TestMediaSilenceTimestampRounding(t *testing.T) {
	const rate = 44100
	window := audioWindowSize(rate)
	var output strings.Builder
	write := func(index, shift, samples int, peak string) {
		pts := index*window + shift
		fmt.Fprintf(&output, "frame:%d pts:%d pts_time:%.6f\nlavfi.astats.Overall.Peak_level=%s\nlavfi.astats.Overall.Number_of_samples=%d.000000\n", index, pts, float64(pts)/rate, peak, samples)
	}
	for index := range maxFullAudioWindows {
		shift := 0
		if index >= 31 {
			shift = -9
		} else if index >= 4 {
			shift = -7
		}
		peak := "-inf"
		if index == 50 {
			peak = "-12"
		}
		write(index, shift, window, peak)
	}
	write(maxFullAudioWindows, -9, 9, "-inf")
	scan, err := parseSoundScan([]byte(output.String()), 0, tools.MaxSilenceScanSeconds, rate)
	if err != nil || scan.decoded.stop != tools.MaxSilenceScanSeconds*rate || len(scan.sound) != 1 || scan.sound[0] != (audioSpan{rate - 9, rate - 9 + int64(window)}) {
		t.Fatalf("rounded Matroska timestamps must preserve the sound position and partial last window: %+v, %v", scan, err)
	}
	for _, shifts := range [][]int{{0, 45}, {0, -45}, {0, 30, 60}, {0, 30, -30}} {
		output.Reset()
		for index, shift := range shifts {
			write(index, shift, window, "-inf")
		}
		if scan, err := parseSoundScan([]byte(output.String()), 0, 1, rate); err == nil || scan != nil {
			t.Fatalf("accepted audio discontinuity with sample offsets %v", shifts)
		}
	}
}

func TestMediaSilenceTimelineLimits(t *testing.T) {
	var output strings.Builder
	for index := range maxFullAudioWindows {
		output.WriteString(audioStatsFrame(index, "-3"))
	}
	scan, err := parseSoundScan([]byte(output.String()), 0, tools.MaxSilenceScanSeconds, 1000)
	if err != nil {
		t.Fatal(err)
	}
	result := scan.result("Track 0")
	if strings.Count(result.Text, "sound [") != 5 || !strings.Contains(result.Text, "sound [240.000000,300.000000)") || strings.Contains(result.Text, "quiet [") {
		t.Fatalf("continuous audio does not fit the clip limit: %s", result.Text)
	}
	output.WriteString(audioStatsFrame(maxFullAudioWindows, "-inf"))
	if scan, err := parseSoundScan([]byte(output.String()), 0, tools.MaxSilenceScanSeconds, 1000); err == nil || scan != nil {
		t.Fatalf("oversized scan reported success: %v", err)
	}
	output.Reset()
	for index := range (maxSoundRanges + 1) * audioWindowsPerSecond {
		peak := "-inf"
		if index%audioWindowsPerSecond == 0 {
			peak = "-20"
		}
		output.WriteString(audioStatsFrame(index, peak))
	}
	scan, err = parseSoundScan([]byte(output.String()), 0, 13, 1000)
	if err != nil {
		t.Fatal(err)
	}
	result = scan.result("Track 0")
	if strings.Count(result.Text, "sound [") != maxSoundRanges || !strings.Contains(result.Text, "resume the scan at 12.000000s") || strings.Contains(result.Text, "quiet [12.") {
		t.Fatalf("dense timeline lacks an accurate continuation: %s", result.Text)
	}
}

func TestMediaSilenceSandbox(t *testing.T) {
	root, workDir, manager := inputTestSession(t)
	backend := mediaTestSandbox(t, workDir)
	const rate = 16000
	pcm := make([]byte, (4*rate+80)*4)
	for index := range rate / 5 {
		binary.LittleEndian.PutUint16(pcm[4*(rate+index):], 4000)
		binary.LittleEndian.PutUint16(pcm[4*(rate+index)+2:], 65536-4000)
		binary.LittleEndian.PutUint16(pcm[4*(rate*14/10+index)+2:], 3000)
		binary.LittleEndian.PutUint16(pcm[4*(rate*24/10+index):], 2000)
	}
	wav := pcmWAV(pcm, rate, 2)
	processor := mediaProcessor{backend: backend.(sandbox.CommandStarter), workDir: workDir}
	processor.run(t.Context(), `exec /usr/bin/env -i /usr/bin/ffmpeg -nostdin -v error -filter_threads 1 -f lavfi -i color=size=64x64:rate=4:duration=6 -f lavfi -i anullsrc=r=16000:cl=mono:duration=6 -itsoffset 1.25 -i pipe:0 -map 0:v:0 -map 1:a:0 -map 2:a:0 -c:v mpeg4 -threads 1 -c:a alac -output_ts_offset 5 -f mp4 tracks.mp4`, wav, 1024)
	inputs, err := NewInputMaterializer(root, workDir, DefaultInputPolicy())
	if err != nil {
		t.Fatal(err)
	}
	registry := tools.NewRegistry(workDir, backend)
	registry.Register(tools.NewReadTool(registry))
	rt := &SessionRuntime{ID: manager.GetHeader().ID, Inputs: inputs}
	policy := admittedPolicy{runtime: rt, runID: "silence", directory: workDir, backend: backend, registry: registry}
	clip := prepareTestMedia(t, inputs, rt.ID, policy.runID, "webui", AttachmentAudio, "stereo.wav", "audio/wav", wav)
	input := InputSubmission{PreprocessMedia: true, Resources: []PreparedInput{clip.Prepared()}, WorkspaceMediaPaths: []string{"tracks.mp4"}}
	reader := policy.newMediaReader(input, &provider.Model{Input: []string{"audio"}})
	if reader == nil {
		t.Fatal("audio reader unavailable")
	}
	access := reader.(*mediaAccess)
	counter := &countingMediaBackend{CommandStarter: access.processor.backend}
	access.processor.backend = counter
	read, _ := registry.WithMediaReader(reader).Get("read")
	ctx := agent.ContextWithParentRunID(t.Context(), policy.runID)
	scan := map[string]any{"path": clip.RelativePath, "mediaMode": "silence", "start": 0, "end": 300}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	for _, invalid := range []context.Context{cancelled, agent.ContextWithParentRunID(ctx, "other")} {
		if _, err := read.Execute(invalid, scan); err == nil || counter.probes != 0 || counter.decodes != 0 {
			t.Fatal("cancelled or unrelated run reached audio decoder")
		}
	}
	for _, option := range []string{"track", "channel"} {
		scan[option] = 2
		if _, err := read.Execute(ctx, scan); err == nil || counter.decodes != 0 {
			t.Fatalf("invalid %s reached the decoder", option)
		}
		delete(scan, option)
	}
	denied := &mediaTestBackend{fail: true}
	access.processor.backend = denied
	if result, err := read.Execute(ctx, scan); err == nil || result.Text != "" || len(denied.commands) != 1 {
		t.Fatalf("denied scan retried or reported silence: %q %v", result.Text, err)
	}
	access.processor.backend = counter
	check := func(want string) {
		t.Helper()
		result, err := read.Execute(ctx, scan)
		if err != nil || !strings.Contains(result.Text, want) || len(result.Contents) != 0 {
			t.Fatalf("expected %q; got %q, %v", want, result.Text, err)
		}
	}
	before := access.bytesLeft
	for range 2 {
		check("quiet [0.000000,1.000000); sound [1.000000,1.600000); quiet [1.600000,2.400000); sound [2.400000,2.600000); quiet [2.600000,4.005000)")
	}
	if counter.probes != 1 || counter.decodes != 1 || before != access.bytesLeft {
		t.Fatalf("expected a single text-only scan, got %d probes, %d decodes and %d bytes", counter.probes, counter.decodes, before-access.bytesLeft)
	}
	scan["channel"] = 0
	check("sound [1.000000,1.200000); quiet [1.200000,2.400000)")
	scan["channel"] = 1
	check("sound [1.000000,1.600000); quiet [1.600000,4.005000)")
	scan = map[string]any{"path": "tracks.mp4", "mediaMode": "silence", "start": 0, "end": 6}
	check("quiet [0.000000,6.000000)")
	scan["track"] = 1
	check("Track 1, decoded [1.250000,5.255000)")
	scan["start"], scan["end"], scan["channel"] = 3.25, 5.25, 0
	check("quiet [3.250000,3.650000); sound [3.650000,3.850000); quiet [3.850000,5.250000)")
	if counter.probes != 2 || counter.decodes != 6 || counter.seeks != 1 || before != access.bytesLeft {
		t.Fatalf("unexpected budget after scans: probes=%d decodes=%d seeks=%d", counter.probes, counter.decodes, counter.seeks)
	}
	audio, err := read.Execute(ctx, map[string]any{"path": "tracks.mp4", "mediaMode": "audio", "track": 1, "channel": 0, "start": 3.65, "end": 3.85})
	if err != nil || len(audio.Contents) != 2 || audio.Contents[1].Audio == nil {
		t.Fatalf("could not listen to the reported interval: %v", err)
	}
	decoded, err := base64.StdEncoding.DecodeString(audio.Contents[1].Audio.Data)
	if err != nil || len(decoded) != 44+2*rate/5 || binary.LittleEndian.Uint16(decoded[44:]) != 2000 || binary.LittleEndian.Uint16(decoded[len(decoded)-2:]) != 2000 || before-access.bytesLeft != len(decoded) {
		t.Fatalf("reported interval did not recover the expected samples: %v", err)
	}
	access.bytesLeft, access.decodesLeft = 0, 0
	check("sound [3.650000,3.850000)")
	scan["channel"] = 1
	if _, err := read.Execute(ctx, scan); err == nil || !strings.Contains(err.Error(), "decode budget") || counter.decodes != 7 {
		t.Fatalf("new silence scan bypassed the Run budget: %v", err)
	}
	if err := os.WriteFile(filepath.Join(workDir, "tracks.mp4"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	scan["channel"] = 0
	if _, err := read.Execute(ctx, scan); err == nil || !strings.Contains(err.Error(), "changed") {
		t.Fatalf("cached timeline was not revalidated: %v", err)
	}
}
