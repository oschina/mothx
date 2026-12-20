package serve

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/session"
)

func responsesProcessFixture(test *testing.T, upstream string) (*config.Settings, string, func() (*exec.Cmd, string)) {
	test.Helper()
	home, workspace := test.TempDir(), test.TempDir()
	test.Setenv("MOTHX_DIR", home)
	test.Setenv("HOME", test.TempDir())
	test.Setenv("SHELL", "/bin/sh")
	for _, key := range []string{"MOTHX_EXEC_SERVER", "MOTHX_EXEC_SERVER_RESIDENT", "MOTHX_EXEC_SERVER_PTY", "MOTHX_SSH_TARGET", "MOTHX_SSH_WORKSPACE", "MOTHX_SSH_RESIDENT"} {
		test.Setenv(key, "")
	}
	if _, err := sandbox.NewManager(workspace).GetForLevel(sandbox.LevelStandard); err != nil {
		test.Skip(err)
	}
	settings := config.DefaultSettings()
	settings.DefaultProvider, settings.DefaultModel = "responses-process-test", "responses-process-model"
	settings.SessionDir = filepath.Join(home, "sessions")
	settings.Providers = map[string]*config.ProviderConfig{
		settings.DefaultProvider: {
			APIKey: rand.Text(), BaseURL: upstream + "/v1", API: "openai-responses",
			Responses: config.ResponsesConfig{Background: config.BoolPtr(true)},
			Models:    []config.ModelConfig{{ID: settings.DefaultModel, Name: "Process Model", ContextWindow: 32768, MaxTokens: 1024, Compat: &config.ModelCompat{SupportsResponses: config.BoolPtr(true), SupportsBackground: config.BoolPtr(true)}}},
		},
	}
	if err := config.SaveGlobalSettings(settings); err != nil {
		test.Fatal(err)
	}
	return settings, workspace, func() (*exec.Cmd, string) {
		test.Helper()
		address := reserveProcessTestAddress(test)
		processContext, cancel := context.WithTimeout(test.Context(), 90*time.Second)
		test.Cleanup(cancel)
		command := exec.CommandContext(processContext, os.Args[0], "-test.run=^TestServeHTTPProcessHelper$")
		command.Dir = workspace
		command.Env = append(os.Environ(), "MOTHX_SERVE_PROCESS_HELPER=1", "MOTHX_SERVE_PROCESS_SANDBOX=1", "MOTHX_SERVE_PROCESS_ADDR="+address,
			"MOTHX_SERVE_PROCESS_WORKDIR="+workspace, "MOTHX_SERVE_PROCESS_PROVIDER="+settings.DefaultProvider, "MOTHX_SERVE_PROCESS_MODEL="+settings.DefaultModel)
		if err := command.Start(); err != nil {
			test.Fatal(err)
		}
		test.Cleanup(func() {
			if command.ProcessState == nil {
				_ = command.Process.Kill()
				_ = command.Wait()
			}
		})
		base := "http://" + address
		waitServeHealth(test, base+"/health", new(bytes.Buffer))
		return command, base
	}
}

func TestServeHTTPProcessResumesPendingWebUIResponses(test *testing.T) {
	var submissions, continuations, resumed atomic.Int32
	var restarted atomic.Bool
	const continued = "webui-continuation"
	tasks := []struct {
		sessionID, state, output, want string
		polled                         chan struct{}
	}{
		{"webui-queued", "queued", `{"id":"msg-text","type":"message","status":"completed","content":[{"type":"output_text","text":"original task completed"}]}`, "completed", make(chan struct{}, 1)},
		{"webui-active", "in_progress", `{"id":"fc-new","type":"function_call","call_id":"call-new","name":"bash","arguments":"{\"command\":\"printf unexpected > marker\"}"}`, "failed", make(chan struct{}, 1)},
		{"webui-expired", "queued", "", "failed", make(chan struct{}, 1)},
		{continued, "in_progress", `{"id":"msg-after-tool","type":"message","status":"completed","content":[{"type":"output_text","text":"tool result received"}]}`, "completed", make(chan struct{}, 1)},
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		if request.Method == http.MethodPost && request.URL.Path == "/v1/responses" {
			var body struct {
				Background bool   `json:"background"`
				Previous   string `json:"previous_response_id"`
				Input      []struct {
					Type   string `json:"type"`
					CallID string `json:"call_id"`
					Output string `json:"output"`
				} `json:"input"`
			}
			if json.NewDecoder(request.Body).Decode(&body) != nil || !body.Background || restarted.Load() {
				test.Error("unexpected submission or replay")
				writer.WriteHeader(http.StatusConflict)
				return
			}
			if body.Previous != "" {
				if continuations.Add(1) != 1 || body.Previous != "resp-tools" || len(body.Input) != 1 || body.Input[0].Type != "function_call_output" ||
					body.Input[0].CallID != "call-write" || !strings.Contains(body.Input[0].Output, "tool-ok") {
					test.Error("unexpected continuation or duplicate tool result")
					writer.WriteHeader(http.StatusConflict)
					return
				}
				_ = json.NewEncoder(writer).Encode(map[string]string{"id": continued, "status": "queued"})
				return
			}
			index := int(submissions.Add(1)) - 1
			if index >= len(tasks) {
				test.Error("reposted a background task or started a new agent")
				writer.WriteHeader(http.StatusConflict)
				return
			}
			task := tasks[index]
			if task.sessionID == continued {
				_, _ = writer.Write([]byte(`{"id":"resp-tools","status":"completed","output":[{"id":"fc-write","type":"function_call","call_id":"call-write","name":"bash","arguments":"{\"command\":\"printf once >> written && printf tool-ok\"}"}]}`))
				return
			}
			_ = json.NewEncoder(writer).Encode(map[string]string{"id": task.sessionID, "status": task.state})
			return
		}
		for _, task := range tasks {
			if request.Method != http.MethodGet || request.URL.Path != "/v1/responses/"+task.sessionID {
				continue
			}
			if !restarted.Load() {
				select {
				case task.polled <- struct{}{}:
				default:
				}
				_ = json.NewEncoder(writer).Encode(map[string]string{"id": task.sessionID, "status": task.state})
				return
			}
			resumed.Add(1)
			if task.output == "" {
				_ = json.NewEncoder(writer).Encode(map[string]string{"id": task.sessionID, "status": "expired"})
				return
			}
			_ = json.NewEncoder(writer).Encode(map[string]any{"id": task.sessionID, "status": "completed", "output": []json.RawMessage{json.RawMessage(task.output)}})
			return
		}
		test.Error("unexpected upstream operation")
		writer.WriteHeader(http.StatusNotFound)
	}))
	defer upstream.Close()
	settings, workspace, start := responsesProcessFixture(test, upstream.URL)
	first, base := start()
	client := http.Client{Timeout: 12 * time.Second}
	runIDs := make(map[string]string)
	for _, task := range tasks {
		response, err := client.Post(base+"/api/sessions/"+task.sessionID+"/runs", "application/json", strings.NewReader(`{"message":"check status","mode":"agent","transcript":true}`))
		if err != nil {
			test.Fatal(err)
		}
		var accepted struct {
			RunID string `json:"runId"`
		}
		err = json.NewDecoder(response.Body).Decode(&accepted)
		_ = response.Body.Close()
		if err != nil || response.StatusCode != http.StatusAccepted || accepted.RunID == "" {
			test.Fatalf("submit: HTTP %d, %v", response.StatusCode, err)
		}
		runIDs[task.sessionID] = accepted.RunID
		select {
		case <-task.polled:
		case <-time.After(10 * time.Second):
			test.Fatalf("missing first poll for %s", task.sessionID)
		}
	}
	if err := first.Process.Kill(); err != nil {
		test.Fatal(err)
	}
	if err := first.Wait(); err == nil {
		test.Fatal("Serve exited normally before the crash")
	}
	restarted.Store(true)
	second, _ := start()
	deadline := time.Now().Add(55 * time.Second)
	for _, task := range tasks {
		runID := runIDs[task.sessionID]
		for {
			run, err := agentruntime.GetDurableRun(test.Context(), settings.SessionDir, runID)
			if err != nil || run == nil {
				test.Fatalf("read original run: %v", err)
			}
			if session.IsTerminalSessionRunStatus(run.Status) {
				if run.Status != task.want || run.Source != "webui" || run.IntentID == "" {
					test.Errorf("%s recovered as %s, want %s", task.sessionID, run.Status, task.want)
				}
				turns, err := session.ListConversationTurns(settings.SessionDir, task.sessionID)
				if err != nil || len(turns) != 1 || turns[0].ID != "turn-"+run.IntentID || turns[0].EndedAt == nil || turns[0].Status != task.want {
					test.Errorf("%s turn not closed correctly: %v", task.state, err)
				}
				break
			}
			if time.Now().After(deadline) {
				test.Fatalf("%s stuck at %s", task.state, run.Status)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	if err := second.Process.Signal(os.Interrupt); err != nil {
		test.Fatal(err)
	}
	if err := second.Wait(); err != nil {
		test.Fatal(err)
	}
	if int(submissions.Load()) != len(tasks) || continuations.Load() != 1 || int(resumed.Load()) != len(tasks) {
		test.Errorf("submitted %d, continued %d, resumed polls %d", submissions.Load(), continuations.Load(), resumed.Load())
	}
	if data, err := os.ReadFile(filepath.Join(workspace, "written")); err != nil || string(data) != "once" {
		test.Errorf("expected exactly one tool execution, got %q, %v", data, err)
	}
	history, err := session.ListSessionMessagesWithSeq(settings.SessionDir, continued)
	if err != nil || len(history) != 4 || history[2].Message.ToolCallID != "call-write" ||
		history[3].EntryID != session.RunAssistantEntryID(runIDs[continued]) || processMessageText(history[3].Message) != "tool result received" {
		test.Errorf("expected the original tool exchange followed by one canonical answer, got %d messages, %v", len(history), err)
	}
	if _, err := os.Stat(filepath.Join(workspace, "marker")); !os.IsNotExist(err) {
		test.Error("recovery executed a command")
	}
	messages, err := session.ListSessionMessagesWithSeq(settings.SessionDir, tasks[0].sessionID)
	if err != nil || len(messages) != 2 || messages[1].EntryID != session.RunAssistantEntryID(runIDs[tasks[0].sessionID]) || processMessageText(messages[1].Message) != "original task completed" {
		test.Errorf("expected a single canonical answer, got %d messages, %v", len(messages), err)
	}
}

func TestServeHTTPProcessCrashDuringResponsesTool(test *testing.T) {
	var submissions atomic.Int32
	var confirmed atomic.Bool
	var streams atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body struct {
			Background bool `json:"background"`
		}
		if request.Method != http.MethodPost || request.URL.Path != "/v1/responses" || json.NewDecoder(request.Body).Decode(&body) != nil {
			writer.WriteHeader(http.StatusNotFound)
			return
		}
		if !body.Background {
			if !confirmed.Load() {
				test.Error("started a new agent request without confirmation")
			}
			streams.Add(1)
			writer.Header().Set("Content-Type", "text/event-stream")
			_, _ = writer.Write([]byte(`data: {"type":"response.output_text.delta","delta":"No further action required."}

data: {"type":"response.completed","response":{"id":"resp-checked","status":"completed"}}

`))
			return
		}
		writer.Header().Set("Content-Type", "application/json")
		if submissions.Add(1) != 1 {
			writer.WriteHeader(http.StatusConflict)
			return
		}
		_, _ = writer.Write([]byte(`{"id":"resp-crash","status":"completed","output":[{"id":"fc-once","type":"function_call","call_id":"call-once","name":"bash","arguments":"{\"command\":\"printf once >> marker && sleep 4\"}"}]}`))
	}))
	defer upstream.Close()
	settings, workspace, start := responsesProcessFixture(test, upstream.URL)
	first, base := start()
	client := http.Client{Timeout: 10 * time.Second}
	response, err := client.Post(base+"/api/sessions/webui-crash/runs", "application/json", strings.NewReader(`{"message":"Append once to marker and wait four seconds","mode":"agent","transcript":true}`))
	if err != nil {
		test.Fatal(err)
	}
	var accepted struct {
		SessionID string `json:"sessionId"`
		RunID     string `json:"runId"`
	}
	err = json.NewDecoder(response.Body).Decode(&accepted)
	_ = response.Body.Close()
	if err != nil || response.StatusCode != http.StatusAccepted || accepted.SessionID == "" || accepted.RunID == "" {
		test.Fatalf("submit: HTTP %d, %v", response.StatusCode, err)
	}
	marker := filepath.Join(workspace, "marker")
	deadline := time.Now().Add(10 * time.Second)
	for {
		if data, err := os.ReadFile(marker); err == nil && string(data) == "once" {
			break
		}
		if time.Now().After(deadline) {
			test.Fatalf("no side effect after %d submissions", submissions.Load())
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := first.Process.Kill(); err != nil {
		test.Fatal(err)
	}
	if err := first.Wait(); err == nil {
		test.Fatal("Serve exited normally before the crash")
	}
	facts, err := session.ReadSessionExecutionFacts(settings.SessionDir, accepted.SessionID)
	if err != nil || len(facts.ActiveRuns) != 1 || facts.ActiveRuns[0].ID != accepted.RunID || facts.RemoteRun == nil || facts.RemoteRun.ResponseID != "resp-crash" || facts.RemoteRun.Provider != settings.DefaultProvider || !facts.HasUnconfirmedResponseTool {
		test.Fatalf("missing active run or Responses archive: %v", err)
	}
	second, restarted := start()
	deadline = time.Now().Add(45 * time.Second)
	for {
		run, err := agentruntime.GetDurableRun(test.Context(), settings.SessionDir, accepted.RunID)
		if err != nil || run == nil {
			test.Fatalf("read restarted run: %v", err)
		}
		if session.IsTerminalSessionRunStatus(run.Status) {
			if run.Status != "failed" || run.FinishedAt == nil {
				test.Fatalf("unexpected recovered status %q", run.Status)
			}
			var info agentruntime.ErrorInfo
			if json.Unmarshal(run.ErrorInfo, &info) != nil || info.Code != "tool_execution_interrupted" || info.SideEffectState != agentruntime.SideEffectUnknown || info.RetryMode != agentruntime.RetryDecisionRequired {
				test.Fatal("missing durable confirmation requirement")
			}
			break
		}
		if time.Now().After(deadline) {
			test.Fatalf("run %s remained %s", run.Source, run.Status)
		}
		time.Sleep(100 * time.Millisecond)
	}
	if data, err := os.ReadFile(marker); err != nil || string(data) != "once" || submissions.Load() != 1 {
		test.Fatalf("replayed tool or continuation: %q, requests %d, %v", data, submissions.Load(), err)
	}
	events, err := session.ListSessionRunEvents(settings.SessionDir, accepted.SessionID)
	if err != nil {
		test.Fatal(err)
	}
	var interrupted int
	var statuses []string
	for _, event := range events {
		if event.RunID != accepted.RunID {
			continue
		}
		statuses = append(statuses, event.EventType+"/"+event.Status)
		if event.EventType == "tool_progress" && event.Status == "interrupted" {
			var progress struct {
				Tool       string `json:"tool"`
				ToolCallID string `json:"toolCallId"`
				Status     string `json:"status"`
				RetrySafe  *bool  `json:"retrySafe"`
			}
			if json.Unmarshal(event.Data, &progress) != nil || progress.Tool != "bash" || progress.ToolCallID != "call-once" || progress.Status != "interrupted" || progress.RetrySafe == nil || *progress.RetrySafe || bytes.Contains(event.Data, []byte("printf")) {
				test.Error("invalid interruption event or leaked arguments")
			}
			interrupted++
		}
	}
	if interrupted != 1 || len(statuses) == 0 || statuses[len(statuses)-1] != "recovered/failed" {
		test.Errorf("unexpected recovery sequence for %s: %v", facts.ActiveRuns[0].Source, statuses)
	}
	turns, err := session.ListConversationTurns(settings.SessionDir, accepted.SessionID)
	intentID := facts.ActiveRuns[0].IntentID
	if err != nil || len(turns) != 1 || intentID == "" || turns[0].IntentID != intentID || turns[0].ID != "turn-"+intentID || turns[0].Status != "failed" || turns[0].EndedAt == nil {
		test.Errorf("turns after recovery: %+v %v", turns, err)
	}
	retry, err := http.NewRequestWithContext(test.Context(), http.MethodPost, restarted+"/api/runs/"+accepted.RunID+"/retry", strings.NewReader(`{}`))
	if err != nil {
		test.Fatal(err)
	}
	retry.Header.Set("Idempotency-Key", "crash-retry")
	retry.Header.Set("Content-Type", "application/json")
	refused, err := client.Do(retry)
	if err != nil {
		test.Fatal(err)
	}
	var refusal struct {
		Error agentruntime.ErrorInfo `json:"error"`
	}
	err = json.NewDecoder(refused.Body).Decode(&refusal)
	_ = refused.Body.Close()
	if err != nil || refused.StatusCode != http.StatusConflict || refusal.Error.Code != "retry_confirmation_required" {
		test.Fatalf("unconfirmed retry: HTTP %d, code %q, %v", refused.StatusCode, refusal.Error.Code, err)
	}
	confirmed.Store(true)
	confirmCrashRecovery(test, &client, restarted, settings.SessionDir, accepted.RunID, *facts.RemoteRun, &streams)
	if err := second.Process.Signal(os.Interrupt); err != nil {
		test.Fatal(err)
	}
	if err := second.Wait(); err != nil {
		test.Fatal(err)
	}
	if data, err := os.ReadFile(marker); err != nil || string(data) != "once" || submissions.Load() != 1 || streams.Load() == 0 {
		test.Fatalf("marker=%q, background=%d, foreground=%d: %v", data, submissions.Load(), streams.Load(), err)
	}
}

func confirmCrashRecovery(test *testing.T, client *http.Client, base, sessionDir, parentID string, remote session.ResponseRun, streams *atomic.Int32) {
	test.Helper()
	url := base + "/api/responses/runs/" + remote.LocalRunID + "/recover?session_id=" + remote.SessionID
	confirm := func() string {
		test.Helper()
		response, err := client.Post(url, "application/json", strings.NewReader(`{"confirm":true,"toolCallIds":["call-once"]}`))
		if err != nil {
			test.Fatal(err)
		}
		defer response.Body.Close()
		var result struct {
			RunID      string `json:"runId"`
			Reattached bool   `json:"reattached"`
			Error      struct {
				Code string `json:"code"`
			} `json:"error"`
		}
		if err := json.NewDecoder(response.Body).Decode(&result); err != nil || response.StatusCode/100 != 2 || result.RunID == "" || result.RunID == parentID || result.Reattached {
			test.Fatalf("confirmation: HTTP %d, code %q, run %q, %v", response.StatusCode, result.Error.Code, result.RunID, err)
		}
		return result.RunID
	}
	fresh := confirm()
	deadline := time.Now().Add(10 * time.Second)
	for {
		run, err := agentruntime.GetDurableRun(test.Context(), sessionDir, fresh)
		if err != nil || run == nil {
			test.Fatalf("recovery run: %v", err)
		}
		if run.Status == "completed" {
			break
		}
		if session.IsTerminalSessionRunStatus(run.Status) || time.Now().After(deadline) {
			events, readErr := session.ListSessionRunEvents(sessionDir, remote.SessionID)
			var statuses []string
			for _, event := range events {
				if event.RunID == fresh {
					statuses = append(statuses, event.EventType+"/"+event.Status)
				}
			}
			test.Fatalf("unexpected confirmation run status: %s, streams %d, events %v, read error %v", run.Status, streams.Load(), statuses, readErr)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if confirm() != fresh {
		test.Error("repeated confirmation created another run")
	}
	parent, err := agentruntime.GetDurableRun(test.Context(), sessionDir, parentID)
	if err != nil || parent == nil || parent.Status != "failed" {
		test.Errorf("confirmation changed the terminal parent: %v", err)
	}
}
