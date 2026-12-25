package agentruntime

import (
	"testing"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/provider"
)

// TestExtendBudgetToolIsLeadOnly pins the registration boundary: the model-facing
// renewal tool is added to the shared registry only for the session's
// conversational lead. Transient builds (side questions, knowledge indexing) must
// not register it, and the canonical sub-agent toolset never includes it.
func TestExtendBudgetToolIsLeadOnly(t *testing.T) {
	for _, name := range agent.SubAgentToolNames() {
		if name == agent.IterationBudgetToolName {
			t.Fatalf("the sub-agent toolset must not contain %s", agent.IterationBudgetToolName)
		}
	}

	lead, leadMock := mailboxBuildFixture(t)
	if _, ok := lead.Registry.Get(agent.IterationBudgetToolName); ok {
		t.Fatalf("%s must not exist before a lead build", agent.IterationBudgetToolName)
	}
	if _, err := lead.BuildAgent(mailboxBuildOptions("lead", leadMock)); err != nil {
		t.Fatalf("build lead: %v", err)
	}
	if _, ok := lead.Registry.Get(agent.IterationBudgetToolName); !ok {
		t.Fatalf("a lead build must register %s", agent.IterationBudgetToolName)
	}

	transient, transientMock := mailboxBuildFixture(t)
	if _, err := transient.BuildTransientAgent(transient.Registry, mailboxBuildOptions("side-question", transientMock)); err != nil {
		t.Fatalf("build transient: %v", err)
	}
	if _, ok := transient.Registry.Get(agent.IterationBudgetToolName); ok {
		t.Fatalf("a transient build must not register %s", agent.IterationBudgetToolName)
	}
}

// TestResolveIterationBudget pins the shared budget resolver: the zero policy
// resolves to the source-aware defaults for the supplied soft limit, and an
// explicit policy overrides them field by field.
func TestResolveIterationBudget(t *testing.T) {
	def := ResolveIterationBudget(agent.IterationBudgetPolicy{}, 90)
	if def.Soft != 90 || def.Hard != 180 {
		t.Fatalf("default soft/hard = %d/%d, want 90/180", def.Soft, def.Hard)
	}

	// A lead built without an explicit soft limit gets the 400/600 default pair.
	loop := ResolveIterationBudget(agent.IterationBudgetPolicy{}, 0)
	if loop.Soft != 400 || loop.Hard != 600 {
		t.Fatalf("loop default soft/hard = %d/%d, want 400/600", loop.Soft, loop.Hard)
	}
	if !def.Enabled() {
		t.Fatal("the resolved budget must be enabled")
	}

	override := ResolveIterationBudget(agent.IterationBudgetPolicy{Hard: 100, MaxRenewals: 1}, 90)
	if override.Hard != 100 || override.MaxRenewals != 1 {
		t.Fatalf("override = %#v, want the explicit hard/renewals", override)
	}
	if override.Soft != 90 {
		t.Fatalf("override soft = %d, want the supplied soft limit 90", override.Soft)
	}
}

func TestEndlessOnlyRemovesLeadIterationLimit(t *testing.T) {
	for _, role := range []string{"lead", "child", "auxiliary", "disabled"} {
		t.Run(role, func(t *testing.T) {
			runtime, mock := mailboxBuildFixture(t)
			runtime.Mailbox.SetRunningPredicate(func() bool { return false })
			if _, _, err := runtime.ApplyEndlessCommand(nil); err != nil {
				t.Fatal(err)
			}
			opts := mailboxBuildOptions(role, mock)
			opts.MaxIterations = 1
			switch role {
			case "child":
				opts.ParentID = "lead"
			case "auxiliary":
				opts.AuxiliaryRole = true
			case "disabled":
				if _, _, err := runtime.ApplyEndlessCommand(nil); err != nil {
					t.Fatal(err)
				}
			}
			opts.Provider = &scriptedTitleProvider{models: mock.Models(), responses: [][]provider.StreamEvent{
				{{Type: provider.StreamStart}, {Type: provider.StreamToolCall, ToolCall: &provider.ToolCallBlock{ID: "first", Name: "noop", Arguments: []byte(`{}`)}}, {Type: provider.StreamDone, StopReason: "tool_use"}},
				{{Type: provider.StreamStart}, {Type: provider.StreamTextDelta, TextDelta: "finished"}, {Type: provider.StreamDone, StopReason: "stop"}},
			}}
			built, err := runtime.BuildAgent(opts)
			if err != nil {
				t.Fatal(err)
			}
			want := agent.TaskIncomplete
			if role == "lead" {
				want = agent.TaskSuccess
			}
			if got := runAgentToTerminalStatus(t, built, "go"); got != want {
				t.Fatalf("terminal status = %s, want %s", got, want)
			}
		})
	}
}

func TestEndlessLeadBudget(t *testing.T) {
	for _, source := range []RuntimeSource{SourceTUI, SourceWebUI, SourceWeChat} {
		t.Run(string(source), func(t *testing.T) {
			runtime, mock := mailboxBuildFixtureWithSource(t, source)
			for _, step := range []struct {
				args                      []string
				enabled, changed, invalid bool
			}{
				{[]string{"status"}, false, false, false},
				{nil, true, true, false},
				{[]string{"on"}, true, false, false},
				{[]string{"off", "extra"}, true, false, true},
				{[]string{"status"}, true, false, false},
				{[]string{"off"}, false, true, false},
			} {
				enabled, changed, err := runtime.ApplyEndlessCommand(step.args)
				if enabled != step.enabled || changed != step.changed || (err != nil) != step.invalid {
					t.Fatalf("args %v: enabled=%t changed=%t err=%v", step.args, enabled, changed, err)
				}
				if _, err := runtime.BuildAgent(mailboxBuildOptions("lead", mock)); err != nil {
					t.Fatal(err)
				}
				if _, registered := runtime.Registry.Get(agent.IterationBudgetToolName); registered == enabled {
					t.Fatalf("endless=%t, renewal tool registered=%t", enabled, registered)
				}
			}
		})
	}
}
