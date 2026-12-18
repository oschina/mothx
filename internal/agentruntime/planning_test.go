package agentruntime

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/provider"
)

func TestPlanVersionConfirmationSurvivesReload(t *testing.T) {
	runtime, manager := nativeTitleRuntime(t)
	runtime.Registry.RegisterDefaults()
	mock := &scriptedTitleProvider{models: []*provider.Model{{ID: "plan"}}}
	for range 6 {
		mock.responses = append(mock.responses, []provider.StreamEvent{
			{Type: provider.StreamStart}, {Type: provider.StreamTextDelta, TextDelta: "Inspect, change and verify."},
			{Type: provider.StreamDone, StopReason: "stop"},
		})
	}
	run := func(mode, input string, writable bool) string {
		t.Helper()
		lead, err := runtime.BuildAgent(AgentBuildOptions{Mode: mode, Provider: mock, Model: mock.models[0]})
		if err != nil {
			t.Fatal(err)
		}
		lead.LoadHistoryMessages(manager.GetMessages())
		backend, _ := lead.RunSandbox()
		for _, source := range []RuntimeSource{SourceTUI, SourceWebUI, SourceACP} {
			snapshot, err := PolicyForSource(source, mode).BuildPolicySnapshot(PolicySnapshotOptions{
				SessionMode: mode, Settings: config.DefaultSettings(), Registry: runtime.Registry, Backend: backend,
				Submission: &PolicySubmission{Text: input, Runtime: runtime},
			})
			if err != nil || snapshot.Planning == writable || slices.Contains(snapshot.Tools.Effective, "write") != writable || snapshot.PlanningVersion != LatestPlanVersion(manager, nil) {
				t.Fatalf("%s %q: snapshot=%+v err=%v", source, input, snapshot, err)
			}
			if snapshot.Planning && (len(snapshot.Sandbox.WritableRoots) != 0 || snapshot.Approval.Reviewer != "none" || slices.Contains(snapshot.Tools.Effective, "bash")) {
				t.Fatalf("unexpected read-only surface: %+v", snapshot)
			}
		}
		var streamed strings.Builder
		for event := range lead.Run(context.Background(), input) {
			if event.Error != nil {
				t.Fatal(event.Error)
			}
			streamed.WriteString(event.TextDelta)
		}
		if err := manager.Reload(); err != nil {
			t.Fatal(err)
		}
		request := mock.request(mock.callCount() - 1)
		write := false
		for _, tool := range request.Tools {
			write = write || tool.Name == "write"
		}
		if write != writable {
			t.Fatalf("%s %q write=%t", mode, input, write)
		}
		history := manager.GetMessages()
		version := history[len(history)-1].PlanVersion
		if LatestPlanVersion(manager, nil) != version {
			t.Fatal("runtime projection differs from the latest response")
		}
		if version != "" && !strings.Contains(streamed.String(), "/plan execute "+version) {
			t.Fatal("streamed version differs from persisted plan")
		}
		return version
	}
	first := run(ModeAgent, "/plan inspect", false)
	second := run(ModeAgent, "revise the tests", false)
	if first == "" || second == "" || first == second {
		t.Fatal("expected two distinct persisted plan versions")
	}
	revised := run(ModeYolo, "/plan execute "+second, false)
	if revised == "" || revised == second {
		t.Fatal("changed permissions must require a new confirmation")
	}
	run(ModeYolo, "/plan execute "+revised, true)
	run(ModeYolo, "/plan execute "+revised, false)
	run(ModeYolo, "/plan execute "+first, false)
}

func TestPlanPolicyAndConfirmation(t *testing.T) {
	settings := config.DefaultSettings()
	cfg := agent.Config{Settings: settings, Mode: ModeYolo}
	issued := planningRequest([]provider.Message{provider.NewUserMessage("/plan inspect")}, cfg, nil, false)
	plan := provider.Message{Role: "assistant", PlanVersion: issued.Version, PlanPolicy: issued.Policy, PlanMode: cfg.Mode}
	confirm := provider.NewUserMessage("/plan execute " + issued.Version)
	history := []provider.Message{plan, confirm}
	if planningRequest(history, cfg, nil, false).ReadOnly {
		t.Fatal("current plan not executable")
	}
	if !planningRequest(history, cfg, nil, true).ReadOnly {
		t.Fatal("background replay authorized execution")
	}
	settings.Sandbox.Enabled = true
	if !planningRequest(history, cfg, nil, false).ReadOnly {
		t.Fatal("changed sandbox reused confirmation")
	}
	cfg.Mode = ModeOS
	if turn := planningRequest([]provider.Message{provider.NewUserMessage("/plan inspect")}, cfg, nil, false); !turn.ReadOnly || !strings.Contains(turn.Prompt, "No read-only shell") {
		t.Fatal("OS must plan without shell access")
	}
}

func TestPlanProjectionUsesCompletedTurnBeforeManagerReload(t *testing.T) {
	_, manager := nativeTitleRuntime(t)
	if _, err := manager.AppendMessage(provider.NewUserMessage("/plan inspect")); err != nil {
		t.Fatal(err)
	}
	answer := provider.NewAssistantMessage([]provider.ContentBlock{{Type: "text", Text: "Inspect changes"}})
	answer.PlanVersion = "current"
	execution := &ExecutionRuntime{
		durable: &DurableRun{SessionID: manager.GetHeader().ID, AssistantMessage: &answer},
		state:   RunStateRunning,
	}
	if LatestPlanVersion(manager, execution) != "" {
		t.Fatal("uncommitted plan exposed")
	}
	execution.finished, execution.state = true, RunStateCompleted
	if LatestPlanVersion(manager, execution) != answer.PlanVersion {
		t.Fatal("missing version after terminal commit")
	}
	if _, err := manager.AppendMessage(provider.NewUserMessage("/plan end")); err != nil {
		t.Fatal(err)
	}
	if LatestPlanVersion(manager, execution) != "" {
		t.Fatal("stale version after exit")
	}
}

func TestPlanningReplayCannotReauthorizeExecution(t *testing.T) {
	runtime, manager := nativeTitleRuntime(t)
	runtime.Registry.RegisterDefaults()
	mock := &scriptedTitleProvider{models: []*provider.Model{{ID: "test"}}}
	for range 2 {
		mock.responses = append(mock.responses, []provider.StreamEvent{
			{Type: provider.StreamTextDelta, TextDelta: "Inspect changes"}, {Type: provider.StreamDone, StopReason: "stop"},
		})
	}
	lead, err := runtime.BuildAgent(AgentBuildOptions{Mode: ModeYolo, Provider: mock, Model: mock.models[0]})
	if err != nil {
		t.Fatal(err)
	}
	for event := range lead.Run(context.Background(), "/plan inspect") {
		if event.Error != nil {
			t.Fatal(event.Error)
		}
	}
	history := manager.GetMessages()
	version := history[len(history)-1].PlanVersion
	if version == "" {
		t.Fatal("missing plan")
	}
	if _, err := manager.AppendMessage(provider.NewUserMessage("/plan execute " + version)); err != nil {
		t.Fatal(err)
	}
	lead.LoadHistoryMessages(manager.GetMessages())
	for event := range lead.RunWithLoadedHistory(context.Background()) {
		if event.Error != nil {
			t.Fatal(event.Error)
		}
	}
	if tools := mock.request(1).Tools; len(tools) != 0 {
		t.Fatalf("replayed confirmation exposed %d tools", len(tools))
	}
}
