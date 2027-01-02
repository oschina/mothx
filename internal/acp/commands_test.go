package acp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/browser"
	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/esm"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/session"
	"github.com/oschina/mothx/internal/tools"
)

// newCommandFixtureServer builds an ACP server with one bound session whose
// Runtime owns a real registry, so capability commands exercise the same
// Runtime path production uses.
func newCommandFixtureServer(t *testing.T) (*server, *sessionRuntime, *syncedBuffer) {
	t.Helper()
	workDir, sessionDir := t.TempDir(), t.TempDir()
	settings := config.DefaultSettings()
	settings.ContextFiles.Enabled = false
	settings.SessionDir = sessionDir

	manager, err := agentruntime.CreateSession(agentruntime.CreateSessionOptions{WorkDir: workDir, SessionDir: sessionDir})
	if err != nil {
		t.Fatalf("create session: %v", err)
	}
	registry := tools.NewRegistry(workDir, sandbox.NewNoneSandbox())
	registry.RegisterDefaults()
	runtime, err := agentruntime.AttachSessionResources(agentruntime.AttachedResources{
		ID: manager.GetHeader().ID, Source: agentruntime.SourceACP, WorkDir: workDir, Manager: manager,
		Registry: registry, Settings: settings,
	})
	if err != nil {
		t.Fatalf("attach runtime: %v", err)
	}
	t.Cleanup(runtime.Close)
	model := &provider.Model{ID: "m1", Name: "M1"}
	p := provider.NewMockProvider("mock", []*provider.Model{model}, nil)
	if err := runtime.ConfigureSession(p, "mock", model, agentruntime.ModeYolo, ""); err != nil {
		t.Fatalf("configure session: %v", err)
	}
	if err := runtime.ConfigureCapabilities(false, false, false, false); err != nil {
		t.Fatalf("configure capabilities: %v", err)
	}

	output := &syncedBuffer{}
	srv := newPhase1FixtureServer(output)
	srv.settings = settings
	srv.allow = &config.AllowConfig{}
	rt := &sessionRuntime{id: manager.GetHeader().ID, runtime: runtime, registry: registry, mgr: manager}
	srv.sessions[rt.id] = rt
	return srv, rt, output
}

func TestACPBrowserCommandTogglesRuntimeCapability(t *testing.T) {
	srv, rt, _ := newCommandFixtureServer(t)

	if result := srv.handleLocalCommand(rt, "/browser status"); !result.handled || result.failure || !strings.Contains(result.message, "Browser: OFF") {
		t.Fatalf("status = %#v", result)
	}
	if result := srv.handleLocalCommand(rt, "/browser on"); !result.handled || result.failure || !strings.Contains(result.message, "Browser: ON") {
		t.Fatalf("enable = %#v", result)
	}
	if _, browserEnabled, _ := rt.runtime.CapabilitySnapshot(); !browserEnabled {
		t.Fatal("runtime browser capability is false after /browser on")
	}
	if _, ok := rt.registry.Get("browser"); !ok {
		t.Fatal("registry has no browser tool after /browser on")
	}
	if result := srv.handleLocalCommand(rt, "/browser off"); !result.handled || result.failure {
		t.Fatalf("disable = %#v", result)
	}
	if _, ok := rt.registry.Get("browser"); ok {
		t.Fatal("browser tool survived /browser off")
	}
	caps, ok, err := session.LoadSessionCapabilities(rt.mgr.GetSessionDir(), rt.id)
	if err != nil || !ok || caps.Browser {
		t.Fatalf("persisted capabilities = %#v ok=%v err=%v, want browser disabled", caps, ok, err)
	}
	if result := srv.handleLocalCommand(rt, "/browser maybe"); !result.handled || !result.failure {
		t.Fatalf("invalid action = %#v, want a usage failure", result)
	}
}

func TestACPSubagentCommandTogglesRuntimeCapability(t *testing.T) {
	srv, rt, _ := newCommandFixtureServer(t)

	if result := srv.handleLocalCommand(rt, "/subagent status"); !result.handled || result.failure || !strings.Contains(result.message, "Subagent mode: OFF") {
		t.Fatalf("status = %#v", result)
	}
	if result := srv.handleLocalCommand(rt, "/subagent on"); !result.handled || result.failure || !strings.Contains(result.message, "Subagent mode: ON") {
		t.Fatalf("enable = %#v", result)
	}
	if !rt.runtime.SubAgentCapabilitySnapshot() {
		t.Fatal("runtime sub-agent capability is false after /subagent on")
	}
	for _, name := range agent.SubAgentToolNames() {
		if _, ok := rt.registry.Get(name); !ok {
			t.Fatalf("registry missing %s after /subagent on", name)
		}
	}
	if result := srv.handleLocalCommand(rt, "/subagent off"); !result.handled || result.failure {
		t.Fatalf("disable = %#v", result)
	}
	for _, name := range agent.SubAgentToolNames() {
		if _, ok := rt.registry.Get(name); ok {
			t.Fatalf("registry kept %s after /subagent off", name)
		}
	}
	caps, ok, err := session.LoadSessionCapabilities(rt.mgr.GetSessionDir(), rt.id)
	if err != nil || !ok || caps.MultiAgent {
		t.Fatalf("persisted capabilities = %#v ok=%v err=%v, want sub-agent disabled", caps, ok, err)
	}
}

func TestACPBrowserCommandRefreshesSkillContext(t *testing.T) {
	srv, rt, _ := newCommandFixtureServer(t)
	if result := srv.handleLocalCommand(rt, "/browser on"); !result.handled || result.failure {
		t.Fatalf("enable = %#v", result)
	}
	// The capability injects the built-in skill as an active skill; the
	// "Available Skills" catalog lists it either way.
	activeMarker := "## Active Skill: " + browser.SkillName
	if !strings.Contains(rt.runtime.ExtraContext, activeMarker) {
		t.Fatalf("browser skill not activated in extra context: %q", rt.runtime.ExtraContext)
	}
	if result := srv.handleLocalCommand(rt, "/browser off"); !result.handled || result.failure {
		t.Fatalf("disable = %#v", result)
	}
	if strings.Contains(rt.runtime.ExtraContext, activeMarker) {
		t.Fatalf("browser skill stayed active after /browser off: %q", rt.runtime.ExtraContext)
	}
}

func TestACPESMCommandLifecycleUsesSharedStore(t *testing.T) {
	srv, rt, _ := newCommandFixtureServer(t)
	store := esm.NewStore(srv.settings.GetSessionDir())
	ctx := context.Background()
	// This case covers the command's control-plane mapping to the shared store.
	// A live coordinator would race it by executing roles in the background,
	// which is exactly what the dedicated execution cases cover separately.
	coordinator := srv.ensureESMCoordinator()
	coordinator.mu.Lock()
	coordinator.closed = true
	coordinator.mu.Unlock()

	if result := srv.handleLocalCommand(rt, "/esm"); !result.handled || result.failure || !strings.Contains(result.message, "Status: none") {
		t.Fatalf("empty status = %#v", result)
	}
	if result := srv.handleLocalCommand(rt, "/esm ship the native slash commands"); !result.handled || result.failure ||
		!strings.Contains(result.message, "ship the native slash commands") {
		t.Fatalf("create = %#v", result)
	}
	obj, err := store.Get(ctx, rt.id)
	if err != nil || obj.Status != esm.StatusActive {
		t.Fatalf("persisted objective = %#v, err = %v", obj, err)
	}
	if result := srv.handleLocalCommand(rt, "/esm another objective"); !result.handled || !result.failure || !strings.Contains(result.message, "already exists") {
		t.Fatalf("duplicate create = %#v", result)
	}
	if result := srv.handleLocalCommand(rt, "/esm guide prioritize failing tests"); !result.handled || result.failure || !strings.Contains(result.message, "Guidance queued") {
		t.Fatalf("guide = %#v", result)
	}
	pending, err := store.PendingGuidance(ctx, rt.id)
	if err != nil || len(pending) != 1 || pending[0].Guidance != "prioritize failing tests" {
		t.Fatalf("pending guidance = %#v, err = %v", pending, err)
	}
	if result := srv.handleLocalCommand(rt, "/esm pause"); !result.handled || result.failure || !strings.Contains(result.message, "paused") {
		t.Fatalf("pause = %#v", result)
	}
	if result := srv.handleLocalCommand(rt, "/esm resume"); !result.handled || result.failure || !strings.Contains(result.message, "active") {
		t.Fatalf("resume = %#v", result)
	}
	if result := srv.handleLocalCommand(rt, "/esm edit ship the updated objective"); !result.handled || result.failure || !strings.Contains(result.message, "ship the updated objective") {
		t.Fatalf("edit = %#v", result)
	}
	if result := srv.handleLocalCommand(rt, "/esm clear"); !result.handled || result.failure || !strings.Contains(result.message, "cleared") {
		t.Fatalf("clear = %#v", result)
	}
	if _, err := store.Get(ctx, rt.id); err != esm.ErrNotFound {
		t.Fatalf("objective after clear = %v, want ErrNotFound", err)
	}
}

func TestACPESMCommandRejectsLifecycleChangeUnderActiveRun(t *testing.T) {
	srv, rt, _ := newCommandFixtureServer(t)
	store := esm.NewStore(srv.settings.GetSessionDir())
	if _, err := store.Create(context.Background(), rt.id, "ship the objective"); err != nil {
		t.Fatal(err)
	}
	rt.cancelMu.Lock()
	rt.runID = "run-active"
	rt.cancelMu.Unlock()

	if result := srv.handleLocalCommand(rt, "/esm pause"); !result.handled || !result.failure || !strings.Contains(result.message, "require the current run") {
		t.Fatalf("pause under active run = %#v", result)
	}
	if result := srv.handleLocalCommand(rt, "/esm clear"); !result.handled || !result.failure {
		t.Fatalf("clear under active run = %#v", result)
	}
	// A running lead may still receive a new objective and guidance.
	if result := srv.handleLocalCommand(rt, "/esm guide keep tests green"); !result.handled || result.failure {
		t.Fatalf("guide under active run = %#v", result)
	}
	if result := srv.handleLocalCommand(rt, "/esm edit ship the next objective"); !result.handled || result.failure {
		t.Fatalf("edit under active run = %#v", result)
	}
}

// A role run owns a durable Run for its whole lifetime, so a lifecycle control
// from another process sees the session as busy instead of mutating the
// objective underneath a running role.
func TestACPESMRoleRunProjectsDurableExecution(t *testing.T) {
	srv, rt, _ := newCommandFixtureServer(t)
	adapter := &acpESMRuntimeAdapter{server: srv, rt: rt, workDir: rt.runtime.WorkDir, mode: agentruntime.ModeYolo}
	req := esm.RoleRequest{
		SessionID: rt.id, RunID: "esm_role_durable", Role: esm.RoleWorker,
		WorkDir: rt.runtime.WorkDir, Mode: agentruntime.ModeYolo, MaxIterations: esm.LongTaskMaxIterations,
		Prompt: "inspect the repository",
	}
	release, err := adapter.AcquireRole(context.Background(), req)
	if err != nil {
		t.Fatalf("acquire role admission: %v", err)
	}

	// The mock provider returns no usable report, so the role fails; what
	// matters here is that its durable Run was created and terminalized.
	if _, runErr := adapter.RunRole(context.Background(), req); runErr == nil {
		t.Fatal("role run unexpectedly succeeded with a mock provider")
	}
	// The role's admission lease is released only after its durable Run
	// terminalized, mirroring the supervisor's role lifecycle.
	release()
	run, err := agentruntime.GetDurableRun(context.Background(), srv.settings.GetSessionDir(), req.RunID)
	if err != nil {
		t.Fatalf("load role durable run: %v", err)
	}
	if run == nil || run.SessionID != rt.id {
		t.Fatalf("role durable run = %#v", run)
	}
	if session.IsNonTerminalSessionRunStatus(run.Status) {
		t.Fatalf("role durable run stayed non-terminal: %q", run.Status)
	}
	// The shared coordinator releases the admission lease on its own goroutine
	// after the runner returns, so the projection converges instead of flipping
	// synchronously with the role.
	deadline := time.Now().Add(2 * time.Second)
	for {
		snapshot, err := agentruntime.InspectSessionExecution(srv.settings.GetSessionDir(), rt.id)
		if err != nil {
			t.Fatalf("inspect execution: %v", err)
		}
		if !snapshot.Busy {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("execution snapshot still busy after the role terminalized: %#v", snapshot)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestACPLocalCommandLeavesUnknownTextToPromptPath(t *testing.T) {
	srv, rt, _ := newCommandFixtureServer(t)
	if result := srv.handleLocalCommand(rt, "hello"); result.handled {
		t.Fatalf("plain text = %#v, want unhandled", result)
	}
	if result := srv.handleLocalCommand(rt, "/unknown-command"); result.handled {
		t.Fatalf("unknown command = %#v, want unhandled", result)
	}
	// Multi-line content is prompt text even when it starts with a slash.
	if result := srv.handleLocalCommand(rt, "/browser on\nthen continue"); result.handled {
		t.Fatalf("multi-line text = %#v, want unhandled", result)
	}
}

func TestACPAvailableCommandsAdvertiseBuiltinCommands(t *testing.T) {
	srv, _, _ := newCommandFixtureServer(t)
	srv.skillsMgr = nil
	if commands := srv.availableCommands(); commands != nil {
		t.Fatalf("commands without a skill catalog = %#v, want none", commands)
	}
}

func TestACPESMSessionEventProjectsCanonicalObjective(t *testing.T) {
	store := esm.NewStore(t.TempDir())
	event := esmSessionEvent("session-1", nil)
	if event["status"] != "none" || event["event"] != "esm" {
		t.Fatalf("empty event = %#v", event)
	}
	_ = store
	obj := &esm.Objective{
		SessionID: "session-1", ESMID: "esm-1", Revision: 3, Objective: "ship it",
		Status: esm.StatusActive, Phase: esm.PhaseWorker, TokensUsed: 42, ProgressSummary: "half done",
		RemainingWork: []string{"finish tests"},
	}
	event = esmSessionEvent("session-1", obj)
	if event["status"] != string(esm.StatusActive) || event["objective"] != "ship it" || event["revision"] != int64(3) {
		t.Fatalf("event = %#v", event)
	}
	raw, err := json.Marshal(event)
	if err != nil || !strings.Contains(string(raw), `"event":"esm"`) {
		t.Fatalf("wire event = %s, err = %v", raw, err)
	}
}
