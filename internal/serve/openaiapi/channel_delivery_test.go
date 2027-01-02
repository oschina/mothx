package openaiapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
	openaiprovider "github.com/oschina/mothx/internal/provider/openai"
	serviceruntime "github.com/oschina/mothx/internal/serve/runtime"
	"github.com/oschina/mothx/internal/session"
)

func TestRecoveredChannelBackgroundRunCommitsFrozenDelivery(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/responses/recovered-response" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_, _ = w.Write([]byte(`{"id":"recovered-response","status":"completed","output":[{"id":"message","type":"message","content":[{"type":"output_text","text":"recovered result"}]}]}`))
	}))
	defer upstream.Close()
	srv := newTestServer(t)
	defer srv.pool.Stop()
	model := srv.model
	p := openaiprovider.NewProviderWithModels("test-key", upstream.URL+"/v1", []*provider.Model{model})
	p.SetUseResponsesAPI(true)
	if err := p.SetResponsesConfig(config.ResponsesConfig{Background: config.BoolPtr(true)}); err != nil {
		t.Fatal(err)
	}
	srv.provider, srv.responsesRuns = p, p.NewResponsesRunManager(srv.settings.GetSessionDir())
	srv.runManager = NewRunManager(srv.settings.GetSessionDir())
	bound, err := session.CreateBound(srv.cfg.GetWorkDir(), srv.settings.GetSessionDir(), "feishu", "original-chat")
	if err != nil {
		t.Fatal(err)
	}
	sess, err := srv.getOrCreateSession(bound.GetHeader().ID, srv.cfg.GetWorkDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	request, _ := json.Marshal(map[string]any{"channelDelivery": agentruntime.ChannelDeliveryTarget{Platform: "feishu", TargetID: "original-chat", ReplyMessageID: "original-message"}})
	intent := agentruntime.ExecutionIntent{ID: "recovered-intent", SessionID: sess.ID, Source: "feishu", Model: model.ID, Mode: "yolo", WorkDir: sess.WorkDir, Request: request, CreatedAt: now}
	run := agentruntime.DurableRun{ID: "recovered-channel", IntentID: intent.ID, SessionID: sess.ID, Source: "feishu", Model: model.ID, Mode: "yolo", WorkDir: sess.WorkDir, Status: "running", StartedAt: now, ConversationTurn: true, ConversationTurnID: "recovered-turn"}
	store := agentruntime.RunStore{SessionDir: srv.settings.GetSessionDir()}
	if _, err := store.CreateIntentAndRunWithEventAndTurn(intent, run, agentruntime.RunEvent{SessionID: sess.ID, RunID: run.ID, EventType: "started", Status: "running", Source: "feishu", Timestamp: now}); err != nil {
		t.Fatal(err)
	}
	remote := session.ResponseRun{SessionID: sess.ID, LocalRunID: "remote-channel", LocalTurnID: run.ConversationTurnID, ResponseID: "recovered-response", Provider: p.Name(), API: "openai-responses", State: "queued", CreatedAt: now, UpdatedAt: now}
	if err := session.SaveResponseRun(srv.settings.GetSessionDir(), remote); err != nil {
		t.Fatal(err)
	}
	guard, err := session.AcquireRecovery(srv.settings.GetSessionDir(), sess.ID, run.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer guard.Release()
	execution := sess.ensureExecution()
	execution.SetRunStore(store)
	execution.SetEventSink(srv.runtimeRunEventSink(sess))
	ctx, err := execution.ReattachDurableRun(context.Background(), run, agentruntime.RunStateRunning, agentruntime.RunEvent{SessionID: sess.ID, RunID: run.ID, EventType: "reattached", Status: "running", Source: "feishu", Timestamp: now})
	if err != nil {
		t.Fatal(err)
	}
	sess.markDurableRun(run.ID)
	sess.beginRunBookkeeping(run.ID)
	sess.Lock()
	srv.monitorRecoveredResponsesBackgroundRun(sess, ctx, responsesRecoveryTarget{
		ResponsesRecovery: agentruntime.ResponsesRecovery{
			Run:      session.SessionRun{ID: run.ID, IntentID: intent.ID, SessionID: sess.ID, Source: "feishu", Model: model.ID, Mode: "yolo", WorkDir: sess.WorkDir},
			Response: remote, ConversationTurnID: run.ConversationTurnID,
		}, driver: srv.responsesRuns, provider: p, model: model,
	}, func() {}, func() {})
	due, err := session.ListDueDeliveryOperations(t.Context(), srv.settings.GetSessionDir(), time.Now())
	if err != nil || len(due) != 1 {
		t.Fatalf("recovered deliveries = %d, error = %v", len(due), err)
	}
	plan, err := session.GetDeliveryPlan(t.Context(), srv.settings.GetSessionDir(), due[0].IntentID)
	if err != nil || plan.Intent.TargetID != "original-chat" || plan.Intent.ReplyMessageID != "original-message" || agentruntime.DeliveryOperationText(plan.Intent.TransportContext, "send_text") != "recovered result" {
		t.Fatal("recovery lost the frozen delivery target or result")
	}
}

func TestChannelBackgroundCompletionCommitsDelivery(t *testing.T) {
	for _, testCase := range []struct{ platform, status string }{
		{"wechat", "completed"}, {"feishu", "completed"}, {"wechat", "incomplete"}, {"wechat", "failed"},
	} {
		t.Run(testCase.platform+"/"+testCase.status, func(t *testing.T) {

			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == http.MethodPost && r.URL.Path == "/v1/responses":
					_, _ = w.Write([]byte(`{"id":"external-response","status":"queued"}`))
				case r.Method == http.MethodGet && r.URL.Path == "/v1/responses/external-response":
					if testCase.status == "failed" {
						_, _ = w.Write([]byte("{\"id\":\"external-response\",\"status\":\"failed\",\"error\":{\"code\":\"server_error\",\"message\":\"test failure\"}}"))
						return
					}
					body := `{"id":"external-response","status":"completed","output":[{"id":"external-message","type":"message","content":[{"type":"output_text","text":"external completion","annotations":[{"type":"url_citation","title":"OpenAI","url":"https://openai.com"}]}]}]}`
					body = strings.Replace(body, `"status":"completed"`, `"status":"`+testCase.status+`"`, 1)
					_, _ = w.Write([]byte(body))
				default:
					w.WriteHeader(http.StatusNotFound)
				}
			}))
			defer upstream.Close()

			srv := newTestServer(t)
			defer srv.pool.Stop()
			model := &provider.Model{ID: "m1", Name: "Model 1", ContextWindow: 32768, MaxTokens: 2048}
			p := openaiprovider.NewProviderWithModels("test-key", upstream.URL+"/v1", []*provider.Model{model})
			p.SetUseResponsesAPI(true)
			if err := p.SetResponsesConfig(config.ResponsesConfig{Background: config.BoolPtr(true)}); err != nil {
				t.Fatalf("set Responses config: %v", err)
			}
			srv.provider = p
			srv.model = model
			srv.responsesRuns = p.NewResponsesRunManager(srv.settings.GetSessionDir())
			srv.runManager = NewRunManager(srv.settings.GetSessionDir())

			bound, err := session.CreateBound(srv.cfg.GetWorkDir(), srv.settings.GetSessionDir(), testCase.platform, "review-chat")
			if err != nil {
				t.Fatal(err)
			}
			sess, err := srv.getOrCreateSession(bound.GetHeader().ID, srv.cfg.GetWorkDir())
			if err != nil {
				t.Fatalf("create session: %v", err)
			}
			completed := make(chan string, 1)
			runID, err := srv.SubmitExternalResponsesBackground(serviceruntime.BackgroundRequest{
				SessionID: sess.ID, WorkDir: sess.WorkDir, Platform: testCase.platform, UserID: "review-chat", IdempotencyScope: "channel", ReplyMessageID: "message-1", ReplyContext: "reply-1", FinalReplyBudget: 3, Mode: "yolo", Input: agentruntime.RunInput{Text: "run externally"},
				Progress: func(text string) { completed <- text },
			})
			if err != nil || runID == "" {
				t.Fatalf("submit external background: runID=%q err=%v", runID, err)
			}

			deadline := time.Now().Add(10 * time.Second)
			for {
				run, getErr := agentruntime.GetDurableRun(t.Context(), srv.settings.GetSessionDir(), runID)
				if getErr != nil {
					t.Fatalf("get session run: %v", getErr)
				}
				if run != nil && run.Status == testCase.status {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("external background run did not complete: %#v", run)
				}
				time.Sleep(20 * time.Millisecond)
			}
			select {
			case <-completed:
				t.Fatal("durable channel completion was also sent through progress")
			default:
			}
			run, err := agentruntime.GetDurableRun(t.Context(), srv.settings.GetSessionDir(), runID)
			if err != nil {
				t.Fatal(err)
			}
			events, err := session.ListSessionRunEvents(srv.settings.GetSessionDir(), sess.ID)
			if err != nil {
				t.Fatal(err)
			}
			pending := agentruntime.ReplayDeliveries(events)
			due, err := session.ListDueDeliveryOperations(t.Context(), srv.settings.GetSessionDir(), time.Now())
			if err != nil {
				t.Fatal(err)
			}
			if len(pending) != 0 || len(due) != 1 {
				t.Fatalf("completed bound run with source %s, pending handoffs=%d, queued sends=%d before transport acknowledgement", run.Source, len(pending), len(due))
			}
			plan, err := session.GetDeliveryPlan(t.Context(), srv.settings.GetSessionDir(), due[0].IntentID)
			if err != nil || plan == nil {
				t.Fatalf("delivery plan: %v", err)
			}
			wantText := "external completion\n\nAttachments:\n- OpenAI: https://openai.com"
			if testCase.status == "failed" {
				wantText = "Responses background run ended with status failed"
			}
			if plan.Intent.TargetID != "review-chat" || plan.Intent.ReplyMessageID != "message-1" || agentruntime.DeliveryOperationText(plan.Intent.TransportContext, "send_text") != wantText {
				t.Fatal("delivery lost frozen target or final text")
			}
			var transport struct {
				ReplyContext string
				ReplyBudget  int
			}
			if err := json.Unmarshal(plan.Intent.TransportContext, &transport); err != nil || (transport.ReplyContext != "reply-1" || transport.ReplyBudget != 3) {
				t.Fatal("delivery lost frozen reply context")
			}
			messages, err := session.ListSessionMessagesWithSeq(srv.settings.GetSessionDir(), sess.ID)
			if err != nil {
				t.Fatal(err)
			}
			assistantCount, terminalCount := 0, 0
			for _, item := range messages {
				if item.EntryID == session.RunAssistantEntryID(runID) {
					assistantCount++
				}
			}
			for _, event := range events {
				if event.RunID == runID && (event.EventType == "finished" || event.EventType == "failed") {
					terminalCount++
				}
			}
			wantAssistant := 1
			if testCase.status == "failed" {
				wantAssistant = 0
			}
			if assistantCount != wantAssistant || terminalCount != 1 {
				t.Fatalf("assistant entries=%d terminal events=%d", assistantCount, terminalCount)
			}
		})
	}
}
