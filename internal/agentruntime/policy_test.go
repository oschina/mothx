package agentruntime

import (
	"slices"
	"testing"

	"github.com/oschina/mothx/internal/session"
)

func TestSelectableModesAndPlanningCommands(t *testing.T) {
	if got := SelectableModes(); !slices.Equal(got, []string{"agent", "yolo", "os"}) {
		t.Fatalf("unexpected modes %v", got)
	}
	for input, want := range map[string]bool{
		"/plan inspect": true, "/mode plan": true, "/mode plan inspect": true,
		"/mode agent": false, "/planner": false, "explain /plan": false,
	} {
		if IsPlanningRequest(input) != want {
			t.Errorf("unexpected planning classification for %q", input)
		}
	}
}

func TestSystemInitPreservesReadOnlySessions(t *testing.T) {
	manager := session.New(t.TempDir(), t.TempDir())
	if err := manager.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.CloseDatabases() })
	for _, legacy := range []string{"router", ModePlan} {
		if _, err := manager.AppendModeChange(legacy); err != nil {
			t.Fatal(err)
		}
		for _, source := range []RuntimeSource{SourceCLI, SourceTUI, SourceACP, SourceWebUI} {
			runtime := &SessionRuntime{Manager: manager, Source: source, EntrySource: source}
			if mode := runtime.PersistedMode(); mode != ModePlan || CanInitializeProject(mode) {
				t.Fatalf("%s restored %q as %q", source, legacy, mode)
			}
		}
	}
	for _, mode := range SelectableModes() {
		if !CanInitializeProject(mode) {
			t.Fatalf("systeminit unavailable in %s", mode)
		}
	}
}

func TestPolicyResolveMode(t *testing.T) {
	tests := []struct {
		name      string
		policy    Policy
		session   string
		requested string
		want      string
	}{
		{
			name:      "wechat cannot be downgraded",
			policy:    Policy{Source: SourceWeChat, DefaultMode: ModeAgent},
			session:   ModeAgent,
			requested: ModePlan,
			want:      ModeYolo,
		},
		{
			name:      "wechat ignores malformed adapter hint",
			policy:    Policy{Source: SourceWeChat, DefaultMode: ModeAgent},
			session:   "not-a-mode",
			requested: "invalid",
			want:      ModeYolo,
		},
		{
			name:   "feishu empty session uses yolo",
			policy: Policy{Source: SourceFeishu, DefaultMode: ModeAgent},
			want:   ModeYolo,
		},
		{
			name:      "regular request overrides session",
			policy:    Policy{Source: SourceWebUI, DefaultMode: ModeAgent},
			session:   ModePlan,
			requested: ModeYolo,
			want:      ModeYolo,
		},
		{
			name:   "regular empty session uses default",
			policy: Policy{Source: SourceWebUI, DefaultMode: ModeAgent},
			want:   ModeAgent,
		},
		{
			name:   "empty policy default falls back to agent",
			policy: Policy{Source: SourceWebUI},
			want:   ModeAgent,
		},
		{
			name:   "explicit default yolo is retained",
			policy: Policy{Source: SourceWebUI, DefaultMode: ModeYolo},
			want:   ModeYolo,
		},
		{
			name:    "persisted yolo is retained",
			policy:  Policy{Source: SourceTUI},
			session: ModeYolo,
			want:    ModeYolo,
		},
		{
			name:      "regular request uses os",
			policy:    Policy{Source: SourceWebUI, DefaultMode: ModeAgent},
			requested: ModeOS,
			want:      ModeOS,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tt.policy.ResolveMode(tt.session, tt.requested)
			if err != nil {
				t.Fatalf("ResolveMode: %v", err)
			}
			if got != tt.want {
				t.Fatalf("ResolveMode() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestModeResolver(t *testing.T) {
	got, err := (ModeResolver{Policy: ExecutionPolicy{Source: SourceFeishu, DefaultMode: ModeAgent}}).Resolve(ModePlan, ModeAgent)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if got != ModeYolo {
		t.Fatalf("Resolve() = %q, want yolo", got)
	}
}

func TestSourceFromSessionHeader(t *testing.T) {
	if got := SourceFromSessionHeader(&session.Header{ChannelType: "feishu"}); got != SourceFeishu {
		t.Fatalf("source = %q, want %q", got, SourceFeishu)
	}
	if got := SourceFromSessionHeader(&session.Header{ChannelType: "local"}); got != SourceUnknown {
		t.Fatalf("local source = %q, want unknown", got)
	}
}

func TestResolveUnattendedMode(t *testing.T) {
	tests := []struct {
		session string
		want    string
	}{
		{session: "", want: ModeYolo},
		{session: ModePlan, want: ModeYolo},
		{session: ModeAgent, want: ModeYolo},
		{session: ModeYolo, want: ModeYolo},
		{session: ModeOS, want: ModeOS},
		{session: " os ", want: ModeOS},
		{session: "not-a-mode", want: ModeYolo},
	}
	for _, tt := range tests {
		if got := ResolveUnattendedMode(tt.session); got != tt.want {
			t.Fatalf("ResolveUnattendedMode(%q) = %q, want %q", tt.session, got, tt.want)
		}
	}
}

func TestQQBindingOverridesEntryMode(t *testing.T) {
	for _, entry := range []RuntimeSource{SourceTUI, SourceCLI, SourceWebUI, SourceACP, SourceQQ} {
		resolved, mode, err := ResolvePolicy(SourceResolutionInput{
			Requested: entry,
			Binding:   &session.Binding{ChannelType: "qq", ChannelID: "group:chat"},
		}, ModeAgent, ModeOS, ModeAgent)
		if err != nil || resolved.Source != SourceQQ || mode != ModeYolo {
			t.Fatalf("entry %s resolved %s/%s, %v", entry, resolved.Source, mode, err)
		}
		if !PolicyForSource(resolved.Source, ModeAgent).RequiresHardCommandGuard() {
			t.Fatalf("entry %s lost hard guards", entry)
		}
	}
}
