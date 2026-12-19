package tools

import (
	"context"
	"errors"
	"io"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/oschina/mothx/internal/sandbox"
)

func inputTestJob(t *testing.T) (context.Context, *writeStdinTool, *os.File, *BackgroundJob) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("Linux stdin pipes")
	}
	ctx := sandbox.ContextWithRunTasks(t.Context(), "run")
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reader.Close(); writer.Close() })
	manager := NewJobManager()
	input := &jobInput{owner: inputOwner{"agent", "policy"}, workDir: t.TempDir(), pipe: writer, index: 1}
	job := manager.addJob(nil, 0, "cat", nil, newJobOutput(10), sandbox.RunScopeFromContext(ctx), input)
	return ctx, &writeStdinTool{manager: manager}, reader, job
}

func TestJobInputBinding(t *testing.T) {
	ctx, tool, reader, job := inputTestJob(t)
	params := map[string]any{"jobId": 1, "inputIndex": 1, "text": "中文\n"}
	for _, invalid := range []map[string]any{
		{"jobId": 1, "inputIndex": 1}, {"jobId": 1, "inputIndex": 1, "text": "\x00"},
		{"jobId": 1, "inputIndex": 1, "text": strings.Repeat("测", 700)},
		{"jobId": 1, "inputIndex": 1, "eof": "true"}, {"jobId": 1, "inputIndex": 1, "text": "ok", "command": "other"},
		{"jobId": 1.1, "inputIndex": 1, "eof": true}, {"jobId": 1, "inputIndex": 0, "text": "ok"},
	} {
		if _, _, err := tool.manager.PrepareJobInput(ctx, invalid, "agent", "policy"); err == nil {
			t.Fatalf("accepted invalid input: %v", invalid)
		}
	}
	for _, test := range []struct {
		ctx           context.Context
		agent, policy string
	}{
		{sandbox.ContextWithRunTasks(t.Context(), "run"), "agent", "policy"},
		{ctx, "child", "policy"}, {ctx, "agent", "changed"},
	} {
		if _, _, err := tool.manager.PrepareJobInput(test.ctx, params, test.agent, test.policy); err == nil {
			t.Fatal("accepted another scope, agent or policy")
		}
	}
	if _, err := tool.Execute(ctx, params); err == nil {
		t.Fatal("accepted input without approval")
	}
	approved, request, err := tool.manager.PrepareJobInput(ctx, params, "agent", "policy")
	if err != nil || request["command"] != "cat" || request["workDir"] != job.input.workDir {
		t.Fatalf("review: %v %v", request, err)
	}
	if _, err := tool.Execute(approved, map[string]any{"jobId": 1, "inputIndex": 1, "text": "changed"}); err == nil {
		t.Fatal("input change after approval")
	}
	results := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := tool.Execute(approved, params)
			results <- err
		}()
	}
	first, second := <-results, <-results
	if (first == nil) == (second == nil) || job.input.nextIndex() != 2 {
		t.Fatalf("expected one write: %v, %v", first, second)
	}
	job.markDone(0, nil, nil)
	data, err := io.ReadAll(reader)
	if err != nil || string(data) != "中文\n" || job.input.nextIndex() != 0 {
		t.Fatalf("pipe: %q %v", data, err)
	}
}

func TestJobInputLostDelivery(test *testing.T) {
	ctx, tool, reader, job := inputTestJob(test)
	params := map[string]any{"jobId": 1, "inputIndex": 1, "text": "once"}
	approved, _, err := tool.manager.PrepareJobInput(ctx, params, "agent", "policy")
	if err != nil {
		test.Fatal(err)
	}
	if err := reader.Close(); err != nil {
		test.Fatal(err)
	}
	result, err := tool.Execute(approved, params)
	if err == nil || !strings.Contains(err.Error(), "delivery-unknown") || result.Diagnostic == nil || result.Diagnostic.RetrySafe || result.PermissionDenied {
		test.Fatalf("unexpected input diagnostic: %+v %v", result.Diagnostic, err)
	}
	if _, err := tool.Execute(approved, params); err == nil || job.input.nextIndex() != 0 {
		test.Fatal("allowed another write after losing input")
	}
}

func TestJobInputBlockedCancellation(t *testing.T) {
	ctx, tool, _, job := inputTestJob(t)
	if err := job.input.pipe.SetWriteDeadline(time.Now().Add(50 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if _, err := job.input.pipe.Write(make([]byte, 2<<20)); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("expected full pipe: %v", err)
	}
	params := map[string]any{"jobId": 1, "inputIndex": 1, "text": strings.Repeat("a", 2048)}
	approved, _, err := tool.manager.PrepareJobInput(ctx, params, "agent", "policy")
	if err != nil {
		t.Fatal(err)
	}
	writeCtx, cancel := context.WithCancel(approved)
	defer cancel()
	result := make(chan error, 1)
	go func() {
		_, err := tool.Execute(writeCtx, params)
		result <- err
	}()
	deadline := time.Now().Add(time.Second)
	for job.input.nextIndex() != 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	cancel()
	select {
	case err := <-result:
		if err == nil || !strings.Contains(err.Error(), "do not retry") || job.input.nextIndex() != 0 {
			t.Fatalf("uncertain write not closed: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("cancellation did not unblock write")
	}
}
