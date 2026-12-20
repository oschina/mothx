package agentruntime

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/session"
)

func TestRunPermissionsAreBoundToActiveIntent(test *testing.T) {
	root, work := test.TempDir(), test.TempDir()
	manager := session.New(work, root)
	if err := manager.InitWithID("policy-session"); err != nil {
		test.Fatal(err)
	}
	lease, err := session.AcquireExecutionAdmission(root, "policy-session")
	if err != nil {
		test.Fatal(err)
	}
	defer lease.Release()
	settings := config.DefaultSettings()
	settings.Approval.AIAutoReview = false
	snapshot, err := PolicyForSource(SourceWebUI, ModeAgent).BuildPolicySnapshot(PolicySnapshotOptions{Settings: settings, WorkDir: work})
	if err != nil {
		test.Fatal(err)
	}
	snapshot.Sandbox.Backend = "bwrap"
	snapshot.Sandbox.Available = true
	snapshot.Sandbox.Capabilities = &sandbox.ExecutionCapabilities{
		Target: "ssh", Hosting: "exec-server-resident", HostIdentity: "private-identity",
		SSH: &sandbox.SSHTarget{Name: "user@private-host", Workspace: "/private", Resident: true},
	}
	snapshot.Digest = policySnapshotDigest(snapshot)
	fields := snapshot.IntentFields()
	fields["tools"] = []string{"requested"}
	policy, err := json.Marshal(fields)
	if err != nil {
		test.Fatal(err)
	}
	execution := &ExecutionRuntime{}
	execution.SetRunStore(RunStore{SessionDir: root})
	intent := ExecutionIntent{ID: "intent", SessionID: "policy-session", Mode: ModeAgent, Source: "webui", WorkDir: work, Policy: policy}
	run := DurableRun{ID: "active", SessionID: intent.SessionID, Mode: intent.Mode, Source: intent.Source, WorkDir: work, Status: "running", StartedAt: time.Now()}
	if _, err := execution.BeginIntentDurable(test.Context(), intent, run, RunEvent{EventType: "started"}); err != nil {
		test.Fatal(err)
	}
	settings.Approval.AIAutoReview = true
	want := &RunPermissions{RunID: run.ID, Mode: ModeAgent, SandboxLevel: "standard", Backend: "bwrap", Reviewer: "user", Target: "ssh", Hosting: "exec-server-resident"}
	if got := InspectRunPermissions(test.Context(), root, run.SessionID, run.ID); !reflect.DeepEqual(got, want) || !reflect.DeepEqual(got, snapshot.RunPermissions(run.ID)) {
		test.Fatalf("stored permissions = %+v, want %+v", got, want)
	}
	if InspectRunPermissions(test.Context(), root, "other", run.ID) != nil || InspectRunPermissions(test.Context(), root, run.SessionID, "other") != nil {
		test.Fatal("permissions crossed a session or run boundary")
	}
	if err := execution.FinishDurable(run.ID, RunStateCompleted, "", RunEvent{EventType: "finished"}); err != nil {
		test.Fatal(err)
	}
	if InspectRunPermissions(test.Context(), root, run.SessionID, run.ID) != nil {
		test.Fatal("terminal run still exposes active permissions")
	}
}

func TestRunPermissionsOmitIncompleteIntent(test *testing.T) {
	snapshot, err := PolicyForSource(SourceACP, ModeAgent).BuildPolicySnapshot(PolicySnapshotOptions{})
	if err != nil {
		test.Fatal(err)
	}
	encode := func(fields map[string]any) json.RawMessage {
		test.Helper()
		data, err := json.Marshal(fields)
		if err != nil {
			test.Fatal(err)
		}
		return data
	}
	if runPermissionsFromIntent("active", ModeOS, encode(snapshot.IntentFields())) != nil {
		test.Fatal("accepted conflicting intent mode")
	}
	for _, field := range []string{"approval", "planning", "sandbox", "policyVersion", "policyDigest"} {
		fields := snapshot.IntentFields()
		delete(fields, field)
		if runPermissionsFromIntent("active", ModeAgent, encode(fields)) != nil {
			test.Fatalf("accepted incomplete intent without %s", field)
		}
	}
	fields := snapshot.IntentFields()
	fields["sandbox"] = map[string]any{"level": "standard"}
	if runPermissionsFromIntent("active", ModeAgent, encode(fields)) != nil {
		test.Fatal("missing availability must not mean unavailable")
	}
}

func TestRunPermissionsRestrictProjection(test *testing.T) {
	snapshot, err := PolicyForSource(SourceWeChat, ModeAgent).BuildPolicySnapshot(PolicySnapshotOptions{Planning: true})
	if err != nil {
		test.Fatal(err)
	}
	snapshot.Sandbox = PolicySandboxSnapshot{Level: "strict", Backend: "/private", Error: "host /private", WorkDir: "/private"}
	view := snapshot.RunPermissions("current")
	if view == nil || view.Mode != ModeYolo || view.Reviewer != "none" || view.Backend != "" || !slices.Equal(view.Restrictions, []string{"sandbox_unavailable", "planning", "strict_read_only", "source_forced"}) {
		test.Fatalf("unexpected restrictions: %+v", view)
	}
	snapshot.PolicyVersion = "legacy"
	if snapshot.RunPermissions("current") != nil {
		test.Fatal("invented permissions for an unknown policy version")
	}
}
