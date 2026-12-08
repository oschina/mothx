package agent

import (
	"context"
	"strings"
	"testing"
	"time"

	agentpkg "github.com/oschina/mothx/agent"
)

type controlledChild struct {
	childRunStubAgent
	started chan string
	stream  chan agentpkg.Event
}

func (child *controlledChild) Run(ctx context.Context, message string) <-chan agentpkg.Event {
	child.messages = append(child.messages, agentpkg.NewUserMessage(message))
	stream := child.stream
	child.started <- message
	return stream
}

type childObservations chan ChildRunObservation

func TestLocalChildTurnsDestroyDropsQueue(t *testing.T) {
	manager := NewAgentManager(nil)
	child := &controlledChild{childRunStubAgent: childRunStubAgent{id: "child"}, started: make(chan string, 2), stream: make(chan agentpkg.Event)}
	manager.Register(child)
	observations := make(childObservations, 2)
	manager.SetChildRunRecorder(observations, "session")
	for _, message := range []string{"first", "queued"} {
		if err := manager.submitLocalTurn(ContextWithParentRunID(context.Background(), message), child.ID(), message); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case <-child.started:
	case <-time.After(time.Second):
		t.Fatal("missing start")
	}
	if err := manager.Destroy(child.ID()); err != nil {
		t.Fatal(err)
	}
	close(child.stream)
	select {
	case got := <-observations:
		if got.ParentRunID != "first" || got.Status != "canceled" {
			t.Fatalf("destroyed child = %+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("missing cancellation")
	}
	if _, exists := manager.Status(child.ID()); exists || len(child.started) != 0 {
		t.Fatal("destroyed child became active again")
	}
}

func (observations childObservations) RecordChildRun(observation ChildRunObservation) error {
	observations <- observation
	return nil
}

func TestLocalChildTurnsFIFO(t *testing.T) {
	manager := NewAgentManager(nil)
	child := &controlledChild{childRunStubAgent: childRunStubAgent{id: "child"}, started: make(chan string, 3)}
	manager.Register(child)
	observations := make(childObservations)
	manager.SetChildRunRecorder(observations, "session")
	stream := make(chan agentpkg.Event, 2)
	child.stream = stream
	for _, message := range []string{"first", "second", "third"} {
		_, err := NewSubAgentSendTool(manager).Execute(ContextWithParentRunID(context.Background(), message), map[string]any{"handle": "child", "message": message})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, message := range []string{"first", "second", "third"} {
		select {
		case got := <-child.started:
			if got != message {
				t.Fatalf("started %q, want %q", got, message)
			}
		case <-time.After(time.Second):
			t.Fatal("missing start", message)
		}
		next := make(chan agentpkg.Event, 2)
		child.stream = next
		stream <- agentpkg.Event{Type: agentpkg.EventRunFinished, Status: agentpkg.TaskIncomplete}
		stream <- agentpkg.Event{Type: agentpkg.EventDone}
		close(stream)
		select {
		case got := <-observations:
			if got.ParentRunID != message || got.Status != "incomplete" || !strings.Contains(got.TranscriptJSON, message) {
				t.Fatalf("observation = %+v", got)
			}
		case <-time.After(time.Second):
			t.Fatal("missing history", message)
		}
		stream = next
	}
}

type childRunStubAgent struct {
	id       agentpkg.AgentID
	workDir  string
	messages []agentpkg.Message
}

func (a *childRunStubAgent) ID() agentpkg.AgentID       { return a.id }
func (a *childRunStubAgent) ParentID() agentpkg.AgentID { return "" }
func (a *childRunStubAgent) WorkDir() string            { return a.workDir }
func (a *childRunStubAgent) Run(context.Context, string) <-chan agentpkg.Event {
	ch := make(chan agentpkg.Event)
	close(ch)
	return ch
}
func (a *childRunStubAgent) RunWithMessages(context.Context, []agentpkg.Message) <-chan agentpkg.Event {
	ch := make(chan agentpkg.Event)
	close(ch)
	return ch
}
func (a *childRunStubAgent) Abort()                                  {}
func (a *childRunStubAgent) GetMessages() []agentpkg.Message         { return a.messages }
func (a *childRunStubAgent) SetMessages(messages []agentpkg.Message) { a.messages = messages }
func (a *childRunStubAgent) GetContext() *agentpkg.AgentContext      { return nil }
func (a *childRunStubAgent) SetContext(*agentpkg.AgentContext)       {}
func (a *childRunStubAgent) GetContextUsage() *agentpkg.ContextUsage { return nil }
func (a *childRunStubAgent) LoadHistoryMessages([]agentpkg.Message)  {}
func (a *childRunStubAgent) HandleApprovalResponse(string, bool)     {}

type recordingChildRunRecorder struct {
	observations []ChildRunObservation
}

func (r *recordingChildRunRecorder) RecordChildRun(observation ChildRunObservation) error {
	r.observations = append(r.observations, observation)
	return nil
}

func TestAgentManagerRecordsLocalChildRunThroughRuntimeRecorder(t *testing.T) {
	manager := NewAgentManager(nil)
	recorder := &recordingChildRunRecorder{}
	manager.SetChildRunRecorder(recorder, "session-1")
	child := &childRunStubAgent{
		id: "child-1", workDir: "/workspace/project",
		messages: []agentpkg.Message{agentpkg.NewAssistantMessage([]agentpkg.ContentBlock{{Type: "text", Text: "finished"}})},
	}
	manager.Register(child)
	manager.MarkRunning(child.ID())
	manager.MarkDone(child.ID(), "finished")

	if err := manager.RecordLocalChildRun(child, "run-1", string(agentpkg.TaskSuccess)); err != nil {
		t.Fatalf("RecordLocalChildRun: %v", err)
	}
	if len(recorder.observations) != 1 {
		t.Fatalf("recorded observations = %d, want 1", len(recorder.observations))
	}
	got := recorder.observations[0]
	if got.ChildID != "child-1" || got.SessionID != "session-1" ||
		got.ParentRunID != "run-1" || got.Backend != "local" ||
		got.WorkDir != "/workspace/project" || got.Status != "success" ||
		got.CreatedAt.IsZero() || got.UpdatedAt.IsZero() {
		t.Fatalf("child run observation = %#v", got)
	}
	if !strings.Contains(got.TranscriptJSON, "finished") {
		t.Fatalf("transcript JSON = %s", got.TranscriptJSON)
	}
}

func TestAgentManagerSkipsLocalChildRunWithoutRecorder(t *testing.T) {
	manager := NewAgentManager(nil)
	child := &childRunStubAgent{id: "child-1"}
	if err := manager.RecordLocalChildRun(child, "run-1", "success"); err != nil {
		t.Fatalf("RecordLocalChildRun without recorder: %v", err)
	}
}
