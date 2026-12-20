package agentruntime

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/oschina/mothx/internal/sandbox"
	"github.com/oschina/mothx/internal/session"
)

type RunPermissions struct {
	RunID        string   `json:"runId"`
	Mode         string   `json:"mode"`
	SandboxLevel string   `json:"sandboxLevel"`
	Backend      string   `json:"backend,omitempty"`
	Target       string   `json:"target,omitempty"`
	Hosting      string   `json:"hosting,omitempty"`
	Reviewer     string   `json:"reviewer"`
	Restrictions []string `json:"restrictions,omitempty"`
}

func (snapshot PolicySnapshot) RunPermissions(runID string) *RunPermissions {
	if runID == "" || snapshot.PolicyVersion != PolicySchemaVersion || snapshot.Digest == "" || !IsValidMode(snapshot.Mode) || strings.TrimSpace(snapshot.Mode) != snapshot.Mode {
		return nil
	}
	boundary := snapshot.Sandbox
	switch boundary.Level {
	case sandbox.LevelStandard.String(), sandbox.LevelStrict.String(), sandbox.LevelNone.String():
	default:
		return nil
	}
	switch snapshot.Approval.Reviewer {
	case "ai", "user", "none":
	default:
		return nil
	}
	view := &RunPermissions{RunID: runID, Mode: snapshot.Mode, SandboxLevel: boundary.Level, Reviewer: snapshot.Approval.Reviewer}
	switch boundary.Backend {
	case "bwrap", "windows-token", "sandbox-exec", "none":
		view.Backend = boundary.Backend
	}
	if !boundary.Available || boundary.Error != "" {
		view.Restrictions = append(view.Restrictions, "sandbox_unavailable")
	} else if caps := boundary.Capabilities; caps != nil {
		switch caps.Target {
		case "local", "ssh":
			view.Target = caps.Target
		}
		switch caps.Hosting {
		case "exec-server", "exec-server-resident":
			view.Hosting = caps.Hosting
		}
	}
	if snapshot.Planning {
		view.Restrictions = append(view.Restrictions, "planning")
	}
	if boundary.Level == sandbox.LevelStrict.String() {
		view.Restrictions = append(view.Restrictions, "strict_read_only")
	}
	if snapshot.ModeReason == "source_forced" {
		view.Restrictions = append(view.Restrictions, "source_forced")
	}
	return view
}

func InspectRunPermissions(ctx context.Context, sessionDir, sessionID, runID string) *RunPermissions {
	if sessionDir == "" || sessionID == "" || runID == "" || ctx.Err() != nil {
		return nil
	}
	mode, policy, err := session.ActiveRunPolicy(ctx, sessionDir, sessionID, runID)
	if err != nil || len(policy) == 0 {
		return nil
	}
	return runPermissionsFromIntent(runID, mode, policy)
}

func runPermissionsFromIntent(runID, mode string, policy json.RawMessage) *RunPermissions {
	var stored struct {
		Mode          string                 `json:"mode"`
		ModeReason    string                 `json:"modeReason"`
		Planning      *bool                  `json:"planning"`
		Approval      PolicyApprovalSnapshot `json:"approval"`
		PolicyVersion string                 `json:"policyVersion"`
		PolicyDigest  string                 `json:"policyDigest"`
		Sandbox       struct {
			Level        string                         `json:"level"`
			Backend      string                         `json:"backend"`
			Available    *bool                          `json:"available"`
			Error        string                         `json:"error"`
			Capabilities *sandbox.ExecutionCapabilities `json:"capabilities"`
		} `json:"sandbox"`
	}
	if json.Unmarshal(policy, &stored) != nil || stored.Mode != mode || stored.Planning == nil || stored.Sandbox.Available == nil {
		return nil
	}
	snapshot := PolicySnapshot{
		Mode: mode, ModeReason: stored.ModeReason, Planning: *stored.Planning,
		Sandbox: PolicySandboxSnapshot{
			Level: stored.Sandbox.Level, Backend: stored.Sandbox.Backend, Available: *stored.Sandbox.Available,
			Error: stored.Sandbox.Error, Capabilities: stored.Sandbox.Capabilities,
		},
		Approval: stored.Approval, PolicyVersion: stored.PolicyVersion, Digest: stored.PolicyDigest,
	}
	return snapshot.RunPermissions(runID)
}
