package agentruntime

import (
	"slices"
	"testing"

	"github.com/oschina/mothx/internal/config"
	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/tools"
)

type capabilitySandbox struct {
	reviewTestSandbox
	capabilities sandbox.ExecutionCapabilities
}

func (backend capabilitySandbox) ExecutionCapabilities() *sandbox.ExecutionCapabilities {
	return &backend.capabilities
}

func TestBuildPolicySnapshotCapabilities(t *testing.T) {
	settings := config.DefaultSettings()
	policy := PolicyForSource(SourceWebUI, settings.DefaultMode)
	dir := t.TempDir()
	snapshot := func(backend sandbox.Sandbox) PolicySnapshot {
		t.Helper()
		result, err := policy.BuildPolicySnapshot(PolicySnapshotOptions{WorkDir: dir, Settings: settings, Backend: backend})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	if snapshot(reviewTestSandbox{}).Sandbox.Capabilities != nil {
		t.Fatal("invented capabilities for unreported backend")
	}
	backend := capabilitySandbox{capabilities: sandbox.ExecutionCapabilities{Target: "local", Platform: "linux", ProcessTree: true}}
	before := snapshot(backend)
	backend.capabilities.ProcessTree = false
	after := snapshot(backend)
	if before.Sandbox.Capabilities == nil || !before.Sandbox.Capabilities.ProcessTree || before.Digest == after.Digest {
		t.Fatalf("capabilities not frozen in policy: %+v -> %+v", before, after)
	}
}

func TestServiceCapabilitiesSnapshot(test *testing.T) {
	settings := config.DefaultSettings()
	policy := PolicyForSource(SourceCLI, ModeAgent)
	backend := capabilitySandbox{capabilities: sandbox.ExecutionCapabilities{Target: "local", Platform: "linux", Services: sandbox.RunnerServiceCapabilities()}}
	opts := PolicySnapshotOptions{Settings: settings, Backend: backend, WorkDir: test.TempDir()}
	before, err := policy.BuildPolicySnapshot(opts)
	if err != nil {
		test.Fatal(err)
	}
	backend.capabilities.Services.Diagnostics[0] = "changed"
	backend.capabilities.Services.Queries = []string{"test-only"}
	services := before.Sandbox.Capabilities.Services
	if services == nil || !slices.Equal(services.Diagnostics, []string{"docker", "podman"}) || services.Queries == nil || len(services.Queries) != 0 || policySnapshotDigest(before) != before.Digest {
		test.Fatalf("service capabilities not frozen: %+v", services)
	}
	after, err := policy.BuildPolicySnapshot(opts)
	if err != nil || after.Digest == before.Digest {
		test.Fatalf("policy does not bind service capabilities: %v", err)
	}
}

func TestBuildPolicySnapshotAgentDefaults(t *testing.T) {
	dir := t.TempDir()
	settings := config.DefaultSettings()
	settings.Approval.AIAutoReview = true
	registry := tools.NewRegistry(dir, sandbox.NewNoneSandbox())
	registry.RegisterDefaults()

	snapshot, err := PolicyForSource(SourceWebUI, settings.DefaultMode).BuildPolicySnapshot(PolicySnapshotOptions{
		WorkDir: dir, Settings: settings, Registry: registry,
	})
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Source != SourceWebUI || snapshot.Mode != ModeAgent || snapshot.ModeReason != "default" {
		t.Fatalf("mode snapshot = %+v", snapshot)
	}
	if snapshot.Sandbox.Level != sandbox.LevelStandard.String() || !snapshot.Sandbox.Network || snapshot.Sandbox.WorkDir != dir {
		t.Fatalf("sandbox snapshot = %+v", snapshot.Sandbox)
	}
	if snapshot.Approval.Reviewer != "ai" || !snapshot.Approval.AutoReview || !snapshot.Approval.CanTakeOver {
		t.Fatalf("approval snapshot = %+v", snapshot.Approval)
	}
	if !snapshot.CanAskUser || snapshot.PolicyVersion == "" || snapshot.Digest == "" {
		t.Fatalf("policy metadata = %+v", snapshot)
	}
	hasBash, hasWrite := false, false
	for _, name := range snapshot.Tools.Effective {
		hasBash = hasBash || name == "bash"
		hasWrite = hasWrite || name == "write"
	}
	if !hasBash || !hasWrite {
		t.Fatalf("effective tools = %v", snapshot.Tools.Effective)
	}

	settings.Approval.AIAutoReview = false
	updated, err := PolicyForSource(SourceWebUI, settings.DefaultMode).BuildPolicySnapshot(PolicySnapshotOptions{
		WorkDir: dir, Settings: settings, Registry: registry,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Approval.Reviewer != "user" || updated.Approval.AutoReview || updated.Approval.CanTakeOver {
		t.Fatalf("manual approval snapshot = %+v", updated.Approval)
	}
	if updated.Digest == snapshot.Digest {
		t.Fatal("policy digest did not change with reviewer policy")
	}
}

func TestBuildPolicySnapshotOSAndLegacyReasons(t *testing.T) {
	dir := t.TempDir()
	settings := config.DefaultSettings()
	registry := tools.NewRegistry(dir, sandbox.NewNoneSandbox())
	registry.RegisterDefaults()

	osSnapshot, err := PolicyForSource(SourceWebUI, settings.DefaultMode).BuildPolicySnapshot(PolicySnapshotOptions{
		RequestedMode: ModeOS, WorkDir: dir, Settings: settings, Registry: registry,
	})
	if err != nil {
		t.Fatal(err)
	}
	if osSnapshot.Mode != ModeOS || len(osSnapshot.Tools.Effective) != 1 || osSnapshot.Tools.Effective[0] != "bash" {
		t.Fatalf("OS snapshot = %+v", osSnapshot)
	}
	if osSnapshot.Sandbox.Level != sandbox.LevelNone.String() {
		t.Fatalf("OS sandbox = %+v", osSnapshot.Sandbox)
	}

	legacy, err := PolicyForSource(SourceWebUI, settings.DefaultMode).BuildPolicySnapshot(PolicySnapshotOptions{
		RequestedMode: ModePlan, WorkDir: dir, Settings: settings, Registry: registry,
	})
	if err != nil {
		t.Fatal(err)
	}
	if legacy.Mode != ModePlan || legacy.ModeReason != "legacy_plan_request" {
		t.Fatalf("legacy plan snapshot = %+v", legacy)
	}

	forced, err := PolicyForSource(SourceWeChat, settings.DefaultMode).BuildPolicySnapshot(PolicySnapshotOptions{
		RequestedMode: ModeAgent, WorkDir: dir, Settings: settings, Registry: registry,
	})
	if err != nil {
		t.Fatal(err)
	}
	if forced.Mode != ModeYolo || forced.ModeReason != "source_forced" || forced.CanAskUser {
		t.Fatalf("forced snapshot = %+v", forced)
	}
}
