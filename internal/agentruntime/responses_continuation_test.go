package agentruntime

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/session"
)

func TestRecoveryWebUIResponsesContinuationChain(test *testing.T) {
	run := session.SessionRun{ID: "run", SessionID: "session", Source: "webui", IntentID: "intent", WorkDir: test.TempDir(), Mode: "agent", Model: "model", Status: "running"}
	remote := func(turnID, localID, status string) session.ResponseRun {
		return session.ResponseRun{SessionID: run.SessionID, LocalTurnID: turnID, LocalRunID: localID, ResponseID: "resp-" + localID, Provider: "alias", API: "openai-responses", State: status}
	}
	tool := func(turnID, callID string) session.ResponseToolFact {
		return session.ResponseToolFact{LocalTurnID: turnID, Provider: "openai", ProviderCallID: callID, ToolName: "bash", ExecutionState: "completed", HasResult: true}
	}
	event := func(kind string, data map[string]any) session.SessionRunEvent {
		test.Helper()
		encoded, err := json.Marshal(data)
		if err != nil || bytes.Contains(encoded, []byte("private result")) {
			test.Fatalf("invalid or unredacted receipt: %v", err)
		}
		return session.SessionRunEvent{SessionID: run.SessionID, RunID: run.ID, Source: run.Source, Model: run.Model, Mode: run.Mode, Status: "running", EventType: kind, Data: encoded}
	}
	fixture := func() session.SessionExecutionFacts {
		first := remote(run.ID, "one", "completed")
		second := remote("run:one", "two", "completed")
		latest := remote("run:two", "three", "queued")
		outputs := []provider.Message{provider.NewToolResultMessage("alpha", "bash", "private result", false), provider.NewToolResultMessage("beta", "bash", "private result", true)}
		facts := session.SessionExecutionFacts{
			ActiveRuns: []session.SessionRun{run}, ResponseTurnID: "turn-intent", RemoteRun: &latest, PriorResponses: []session.ResponseRun{first, second},
			ResponseTools: []session.ResponseToolFact{tool(first.LocalTurnID, "beta"), tool(second.LocalTurnID, "alpha"), tool(first.LocalTurnID, "alpha")},
			ResponseEvents: []session.SessionRunEvent{
				event("remote_started", map[string]any{"responseRunId": first.LocalRunID, "responseId": first.ResponseID, "provider": first.Provider, "state": "queued", "endpointId": "original"}),
				event("remote_continuation", ResponsesContinuationData(&first, &second, "original", "openai", outputs)),
				event("remote_continuation", ResponsesContinuationData(&second, &latest, "original", "openai", outputs[:1])),
			},
		}
		latest.State = "in_progress"
		return facts
	}
	target, ok := responsesRecoveryFromFacts(fixture())
	if !ok || !target.PollOnly || target.Response.LocalRunID != "three" || target.PreviousResponseID != "resp-two" || target.EndpointID != "original" || target.ConversationTurnID != "turn-intent" {
		test.Fatal("did not select the last confirmed continuation for polling")
	}
	for name, change := range map[string]func(*session.SessionExecutionFacts){
		"no receipt":         func(view *session.SessionExecutionFacts) { view.ResponseEvents = view.ResponseEvents[:2] },
		"missing middle":     func(view *session.SessionExecutionFacts) { view.PriorResponses = view.PriorResponses[1:] },
		"replay":             func(view *session.SessionExecutionFacts) { view.ResponseEvents[1].EventType = "remote_state_replay" },
		"prior not complete": func(view *session.SessionExecutionFacts) { view.PriorResponses[1].State = "in_progress" },
		"cancelled":          func(view *session.SessionExecutionFacts) { view.PriorResponses[0].CancelRequested = true },
		"other run":          func(view *session.SessionExecutionFacts) { view.ResponseEvents[1].RunID = "other" },
		"wrong parent":       func(view *session.SessionExecutionFacts) { view.RemoteRun.LocalTurnID = "run:one" },
		"newer request":      func(view *session.SessionExecutionFacts) { view.RemoteRun.ResponseID = "" },
		"missing result":     func(view *session.SessionExecutionFacts) { view.ResponseTools[0].HasResult = false },
		"missing call":       func(view *session.SessionExecutionFacts) { view.ResponseTools = view.ResponseTools[1:] },
		"duplicate call":     func(view *session.SessionExecutionFacts) { view.ResponseTools[0] = view.ResponseTools[2] },
		"interrupted":        func(view *session.SessionExecutionFacts) { view.ResponseTools[1].ExecutionState = "interrupted" },
		"wrong response":     func(view *session.SessionExecutionFacts) { view.ResponseTools[0].ResponseID = "resp-two" },
		"wrong provider":     func(view *session.SessionExecutionFacts) { view.ResponseTools[0].Provider = "other" },
		"wrong tool":         func(view *session.SessionExecutionFacts) { view.ResponseTools[0].ToolName = "read" },
		"unconfirmed effect": func(view *session.SessionExecutionFacts) { view.HasUnconfirmedResponseTool = true },
		"tool on last turn": func(view *session.SessionExecutionFacts) {
			view.ResponseTools = append(view.ResponseTools, tool(view.RemoteRun.LocalTurnID, "unexpected"))
		},
		"legacy receipt": func(view *session.SessionExecutionFacts) {
			view.ResponseEvents[2].Data = []byte(`{"responseRunId":"three","responseId":"resp-three"}`)
		},
		"other endpoint": func(view *session.SessionExecutionFacts) {
			view.ResponseEvents[2].Data = bytes.ReplaceAll(view.ResponseEvents[2].Data, []byte("original"), []byte("other"))
		},
		"wrong predecessor": func(view *session.SessionExecutionFacts) {
			view.ResponseEvents[2].Data = bytes.ReplaceAll(view.ResponseEvents[2].Data, []byte("resp-two"), []byte("resp-one"))
		},
	} {
		changed := fixture()
		change(&changed)
		if defaultRunRecoveryAction(changed) != RecoveryFailLocal {
			test.Errorf("accepted %s", name)
		}
	}
}
