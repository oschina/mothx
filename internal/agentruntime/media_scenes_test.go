package agentruntime

import (
	"context"
	"encoding/base64"
	"fmt"
	"image/jpeg"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/tools"
)

func TestMediaSceneTimeline(t *testing.T) {
	first := "frame:0    pts:100000  pts_time:0.1\nlavfi.scd.mafd=0.000\n"
	second := "frame:1    pts:133333  pts_time:0.133333\nlavfi.scd.mafd=15.000\n"
	scan, err := parseSceneScan([]byte(first+second), 100000, 200000)
	if err != nil {
		t.Fatal(err)
	}
	if result := scan.result(); len(result.Contents) != 0 || !strings.Contains(result.Text, "Candidate change times (seconds): 0.133333.") {
		t.Fatalf("expected the original microsecond timestamp: %s", result.Text)
	}
	for _, invalid := range []string{
		"", second, first + first, first + "frame:1 pts:150000 pts_time:0.15\n",
		strings.Replace(first, "100000", "99999", 1),
		strings.Replace(first, "100000", "200000", 1),
		strings.Replace(first, "100000", "N/A", 1),
		strings.Replace(first, "scd.mafd", "other", 1),
		strings.Replace(first, "0.000", "NaN", 1),
		strings.Replace(first, "0.000", "101", 1),
		strings.Replace(first, "0.000", "-1", 1),
	} {
		if scan, err := parseSceneScan([]byte(invalid), 100000, 200000); err == nil || scan != nil {
			t.Fatalf("accepted malformed or out-of-range scene data: %q", invalid)
		}
	}
}

func TestMediaSceneTimelineLimits(t *testing.T) {
	var output strings.Builder
	for index := range 2 * maxSceneMarks {
		fmt.Fprintf(&output, "frame:%d pts:%d pts_time:%d\nlavfi.scd.mafd=%d\n", index, index*1000000, index, 20+index%2)
	}
	scan, err := parseSceneScan([]byte(output.String()), 0, 2*maxSceneMarks*1000000)
	if err != nil {
		t.Fatal(err)
	}
	if result := scan.result(); !strings.Contains(result.Text, "Showing 12 of 24") || !strings.Contains(result.Text, "1.000000, 3.000000, 5.000000") || !strings.Contains(result.Text, "21.000000, 23.000000.") {
		t.Fatalf("dense timeline must retain the strongest changes across the range: %s", result.Text)
	}
	output.Reset()
	for index := range maxSceneFrames + 1 {
		fmt.Fprintf(&output, "frame:%d pts:%d pts_time:%.6f\nlavfi.scd.mafd=0\n", index, index, float64(index)/1e6)
	}
	if scan, err := parseSceneScan([]byte(output.String()), 0, 1000000); err == nil || !strings.Contains(err.Error(), "shorter interval") || scan != nil {
		t.Fatalf("oversized scan was reported as complete: %v", err)
	}
}

func TestMediaScenesSandboxFlash(t *testing.T) {
	root, workDir, manager := inputTestSession(t)
	backend := mediaTestSandbox(t, workDir)
	processor := mediaProcessor{backend: backend.(sandbox.CommandStarter), workDir: workDir}
	video := processor.run(t.Context(), `exec /usr/bin/env -i /usr/bin/ffmpeg -nostdin -v error -filter_threads 1 -f lavfi -i color=red:size=160x96:rate=10 -vf 'drawbox=color=green:t=fill:enable=eq(n\,13)' -t 4 -c:v mpeg4 -threads 1 -g 12 -f avi pipe:1`, nil, 1<<20)
	if len(video) == 0 {
		t.Fatal("could not create single-frame color change")
	}
	inputs, err := NewInputMaterializer(root, workDir, DefaultInputPolicy())
	if err != nil {
		t.Fatal(err)
	}
	registry := tools.NewRegistry(workDir, backend)
	registry.Register(tools.NewReadTool(registry))
	rt := &SessionRuntime{ID: manager.GetHeader().ID, Inputs: inputs}
	policy := admittedPolicy{runtime: rt, runID: "flash", directory: workDir, backend: backend, registry: registry}
	clip := prepareTestMedia(t, inputs, rt.ID, policy.runID, "webui", AttachmentVideo, "flash.avi", "video/avi", video)
	input := InputSubmission{PreprocessMedia: true, Resources: []PreparedInput{clip.Prepared()}}
	reader := policy.newMediaReader(input, &provider.Model{Input: []string{"image", "audio"}})
	if reader == nil {
		t.Fatal("video reader unavailable")
	}
	access := reader.(*mediaAccess)
	counter := &countingMediaBackend{CommandStarter: access.processor.backend}
	access.processor.backend = counter
	read, _ := registry.WithMediaReader(reader).Get("read")
	ctx := agent.ContextWithParentRunID(t.Context(), policy.runID)
	scan := map[string]any{"path": clip.RelativePath, "mediaMode": "scenes", "start": 0, "end": 4}
	for option, value := range map[string]any{
		"frames": 1, "width": 320, "imageMode": "detail", "maxLongEdge": 200,
		"crop":  map[string]any{"x": 0, "y": 0, "width": 10, "height": 10},
		"track": 0, "channel": 0, "audioMode": "speech",
	} {
		scan[option] = value
		if _, err := read.Execute(ctx, scan); err == nil {
			t.Fatalf("scene scan accepted %s", option)
		}
		delete(scan, option)
	}
	for _, invalid := range []any{nil, 0, tools.MaxSceneScanSeconds + 1} {
		scan["end"] = invalid
		if _, err := read.Execute(ctx, scan); err == nil {
			t.Fatalf("scene scan accepted end=%v", invalid)
		}
	}
	scan["end"] = 4
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := read.Execute(cancelled, scan); err == nil {
		t.Fatal("cancelled scene scan succeeded")
	}
	if _, err := read.Execute(agent.ContextWithParentRunID(ctx, "other"), scan); err == nil || counter.probes != 0 || counter.decodes != 0 {
		t.Fatal("unauthorized or invalid scan reached the sandbox")
	}
	checkColor := func(block provider.ContentBlock, greenExpected bool) {
		t.Helper()
		if block.Image == nil {
			t.Fatal("missing video sample")
		}
		image, err := jpeg.Decode(base64.NewDecoder(base64.StdEncoding, strings.NewReader(block.Image.Data)))
		if err != nil {
			t.Fatal(err)
		}
		red, green, _, _ := image.At(32, 32).RGBA()
		if (green > red) != greenExpected {
			t.Fatalf("unexpected sample: red=%d green=%d", red, green)
		}
	}
	uniform, err := read.Execute(ctx, map[string]any{"path": clip.RelativePath, "start": 0, "end": 4, "frames": 4})
	if err != nil || len(uniform.Contents) != 5 {
		t.Fatalf("uniform scan: %s %v", uniform.Text, err)
	}
	for _, frame := range uniform.Contents[1:] {
		checkColor(frame, false)
	}
	scan["mediaMode"] = "timeline"
	if _, err := read.Execute(ctx, scan); err == nil || !strings.Contains(err.Error(), "mediaMode=scenes") || counter.decodes != 1 {
		t.Fatalf("video without an audio track should suggest scenes without decoding: %v", err)
	}
	scan["mediaMode"] = "scenes"
	before := access.bytesLeft
	denied := &mediaTestBackend{fail: true}
	access.processor.backend = denied
	if result, err := read.Execute(ctx, scan); err == nil || result.Text != "" || len(denied.commands) != 1 {
		t.Fatalf("denied scan retried or returned a timeline: %q %v", result.Text, err)
	}
	access.processor.backend = counter
	for range 2 {
		changes, err := read.Execute(ctx, scan)
		if err != nil || !strings.Contains(changes.Text, "Candidate change times (seconds): 1.300000, 1.400000.") || len(changes.Contents) != 0 {
			t.Fatalf("single-frame flash not located: %s %v", changes.Text, err)
		}
	}
	if counter.probes != 1 || counter.decodes != 2 || access.bytesLeft != before {
		t.Fatalf("repeated scan used extra probes, decodes or media bytes: %d/%d/%d", counter.probes, counter.decodes, before-access.bytesLeft)
	}
	scan["end"] = 1.3
	still, err := read.Execute(ctx, scan)
	if err != nil || !strings.Contains(still.Text, "No strong visual changes detected") {
		t.Fatalf("scan included the exclusive end: %s %v", still.Text, err)
	}
	flash, err := read.Execute(ctx, map[string]any{"path": clip.RelativePath, "start": 1.3, "end": 1.4})
	if err != nil || len(flash.Contents) != 2 {
		t.Fatalf("could not inspect the change: %s %v", flash.Text, err)
	}
	checkColor(flash.Contents[1], true)
	access.decodesLeft = 0
	access.bytesLeft = 0
	if result, err := read.Execute(ctx, scan); err != nil || !strings.Contains(result.Text, "No strong visual changes detected") {
		t.Fatalf("cached text-only scan required new media or decode budget: %v", err)
	}
	scan["end"] = 2
	if _, err := read.Execute(ctx, scan); err == nil || !strings.Contains(err.Error(), "decode budget") || counter.decodes != 4 {
		t.Fatalf("scene scans bypassed the Run decode limit: %v", err)
	}
}
