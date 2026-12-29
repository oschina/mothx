package acp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

// Prompt turns are intentionally unbounded; every other request has a bounded
// default so a wedged child cannot leave a management panel loading forever.
func TestRequestTimeoutPolicy(t *testing.T) {
	if timeout, bounded := requestTimeout("session/prompt"); bounded || timeout != 0 {
		t.Fatalf("session/prompt timeout = (%v, %v), want unbounded", timeout, bounded)
	}
	for _, method := range []string{"initialize", "session/load", "mothx/manage/providers/list", "mothx/worktree/create"} {
		timeout, bounded := requestTimeout(method)
		if !bounded || timeout != defaultRequestTimeout {
			t.Fatalf("%s timeout = (%v, %v), want (%v, true)", method, timeout, bounded, defaultRequestTimeout)
		}
	}
}

type deadlineErrorPipe struct {
	io.WriteCloser
	err error
}

func (pipe deadlineErrorPipe) SetWriteDeadline(time.Time) error { return pipe.err }

func TestStdinDeadlineFailureDoesNotWrite(t *testing.T) {
	reader, writer := io.Pipe()
	defer reader.Close()
	client := NewClient(nil, nil, nil)
	client.stdin = deadlineErrorPipe{writer, os.ErrClosed}
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, err := client.CallContext(ctx, "initialize", nil)
	if !errors.Is(err, os.ErrClosed) || !client.Closed() {
		t.Fatalf("unexpected deadline error: err=%v closed=%v", err, client.Closed())
	}
}

func TestInitializeWithoutPipeDeadline(t *testing.T) {
	reader, writer := io.Pipe()
	defer reader.Close()
	client := NewClient(nil, nil, nil)
	client.stdin = deadlineErrorPipe{writer, os.ErrNoDeadline}
	defer client.Close()
	go func() {
		var request Incoming
		if json.NewDecoder(reader).Decode(&request) == nil && request.Method == "initialize" {
			client.readLoop(io.NopCloser(strings.NewReader(fmt.Sprintf(`{"jsonrpc":"2.0","id":%s,"result":{"protocolVersion":1}}`, request.ID))))
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	result, err := client.CallContext(ctx, "initialize", map[string]any{"protocolVersion": 1})
	if err != nil || client.Closed() || len(result) == 0 {
		t.Fatalf("initialize: result=%s err=%v", result, err)
	}
}

func TestBlockedStdinWithoutPipeDeadline(t *testing.T) {
	reader, writer := io.Pipe()
	defer reader.Close()
	client := NewClient(nil, nil, nil)
	client.stdin = deadlineErrorPipe{writer, os.ErrNoDeadline}
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_, err := client.CallContext(ctx, "initialize", nil)
	if !errors.Is(err, context.DeadlineExceeded) || !client.Closed() {
		t.Fatalf("blocked initialize: err=%v closed=%v", err, client.Closed())
	}
	// Closing stdin after the deadline must release the goroutine still
	// blocked inside Write, and later sends must fail before touching it.
	deadline := time.Now().Add(2 * time.Second)
	for {
		_, readErr := reader.Read(make([]byte, 1))
		if readErr != nil {
			if !errors.Is(readErr, io.ErrClosedPipe) && !errors.Is(readErr, io.EOF) {
				t.Fatalf("unexpected reader error after stdin close: %v", readErr)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("stdin was not closed after blocked write timeout")
		}
	}
	if err := client.Notify("session/cancel", map[string]any{"sessionId": "s1"}); !errors.Is(err, errNotConnected) {
		t.Fatalf("write after failed pipe = %v, want errNotConnected", err)
	}
}

func TestCallContextDeadlineInterruptsBlockedStdin(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	exited := make(chan error, 1)
	client := NewClient(nil, nil, func(err error) { exited <- err })
	client.stdin = writer
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	started := time.Now()
	_, err = client.CallContext(ctx, "session/prompt", map[string]any{"prompt": strings.Repeat("x", 1<<20)})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("blocked write error = %v, want deadline exceeded", err)
	}
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("blocked write ignored context for %v", elapsed)
	}
	if !client.Closed() {
		t.Fatal("a partial JSON write must close the unusable connection")
	}
	select {
	case cause := <-exited:
		if !errors.Is(cause, ErrStreamFailed) {
			t.Fatalf("exit cause = %v", cause)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("blocked write did not report connection failure")
	}
}

func TestCallContextReturnsOnDeadline(t *testing.T) {
	client := NewClient(nil, nil, nil)
	startACPChild(t, client, "silent")

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	if _, err := client.CallContext(ctx, "initialize", map[string]any{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("CallContext error = %v, want context deadline", err)
	}
}

func TestMain(suite *testing.M) {
	scenario := os.Getenv("MOTHX_NATIVE_ACP_TEST_CHILD")
	if len(os.Args) == 2 && os.Args[1] == "acp" && scenario != "" {
		runACPChild(scenario)
		return
	}
	os.Exit(suite.Run())
}

func runACPChild(scenario string) {
	out := bufio.NewWriter(os.Stdout)
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 64*1024), 1<<20)
	for in.Scan() {
		var req struct {
			ID     int    `json:"id"`
			Method string `json:"method"`
		}
		if json.Unmarshal(in.Bytes(), &req) != nil {
			continue
		}
		if scenario == "silent" {
			continue
		}
		if scenario == "eof" {
			_ = os.Stdout.Close()
			continue
		}
		if scenario == "huge" {
			fmt.Fprintf(out, `{"jsonrpc":"2.0","id":%d,"result":{"blob":"%s"}}`+"\n", req.ID, strings.Repeat("a", 256*1024))
			out.Flush()
			continue
		}
		// A large final line keeps the reader busy, which widens the window in
		// which cmd.Wait used to close the pipe before the line was drained.
		fmt.Fprintf(out, `{"jsonrpc":"2.0","id":%d,"result":{"ok":true,"pad":"%s"}}`+"\n", req.ID, strings.Repeat("a", 1<<20))
		out.Flush()
		return
	}
}

func startACPChild(t *testing.T, client *Client, scenario string) {
	t.Helper()
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := client.Start(binary, t.TempDir(), append(os.Environ(), "MOTHX_NATIVE_ACP_TEST_CHILD="+scenario)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Shutdown(3 * time.Second) })
}

func waitClientClosed(t *testing.T, client *Client, what string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if client.Closed() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("%s: the ACP client never reached a closed state", what)
}

// The pipes the client owns must deliver everything a child writes before it
// exits. With cmd.StdoutPipe, cmd.Wait closed the read end as soon as the
// process exited and the final response was lost part of the time on a
// multi-core machine; the loss is scheduling dependent, so this is a guard
// rather than a deterministic reproduction.
func TestOwnedPipesDeliverTheFinalMessageBeforeExit(t *testing.T) {
	iterations := 30
	if testing.Short() {
		iterations = 1
	} else if raceDetector {
		// The race-instrumented child takes about a second to start.
		iterations = 6
	}
	for iteration := 0; iteration < iterations; iteration++ {
		client := NewClient(nil, nil, nil)
		startACPChild(t, client, "final")
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		raw, err := client.CallContext(ctx, "initialize", map[string]any{})
		cancel()
		if err != nil {
			t.Fatalf("iteration %d: the final response was lost: %v", iteration, err)
		}
		if len(raw) <= 1<<20 {
			t.Fatalf("iteration %d: final response was truncated or lost (len=%d): %v", iteration, len(raw), err)
		}
		waitClientClosed(t, client, fmt.Sprintf("iteration %d", iteration))
		for _, line := range client.StderrTail(4) {
			if strings.Contains(line, "ACP stdout reader") {
				t.Fatalf("iteration %d: spurious reader error %q", iteration, line)
			}
		}
		client.Close()
	}
}

func TestLiveChildClosingStdoutFailsPrompt(t *testing.T) {
	client := NewClient(nil, nil, nil)
	startACPChild(t, client, "eof")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := client.CallContext(ctx, "session/prompt", nil); !errors.Is(err, ErrStreamFailed) {
		t.Fatalf("prompt error = %v, want ErrStreamFailed", err)
	}
}

// A line beyond the reader's limit cannot be skipped safely, so it must fail
// the connection like a crash. Before, the reader stopped silently: the child
// stayed alive, onExit never fired, and every later call waited for its
// deadline.
func TestOversizedLineFailsTheConnectionInsteadOfStalling(t *testing.T) {
	exited := make(chan error, 1)
	client := NewClient(nil, nil, func(err error) { exited <- err })
	client.maxLineBytes = 64 * 1024
	startACPChild(t, client, "huge")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := client.CallContext(ctx, "initialize", map[string]any{}); !errors.Is(err, ErrStreamFailed) {
		t.Fatalf("oversized line error = %v, want ErrStreamFailed", err)
	}
	select {
	case err := <-exited:
		if !errors.Is(err, ErrStreamFailed) {
			t.Fatalf("onExit cause = %v, want ErrStreamFailed", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("onExit was not reported for the broken stream")
	}
	// The connection is closed: a later call fails immediately instead of
	// waiting for its deadline, on the bounded path and the unbounded one.
	for _, method := range []string{"mothx/manage/env/get", "session/prompt"} {
		start := time.Now()
		_, err := client.Call(method, map[string]any{})
		if !errors.Is(err, errNotConnected) {
			t.Fatalf("%s error = %v, want the not-connected error", method, err)
		}
		if elapsed := time.Since(start); elapsed > 2*time.Second {
			t.Fatalf("%s waited %v on a failed connection", method, elapsed)
		}
	}
}
