package openaiapi

import (
	"context"
	"encoding/json"
	"time"

	"github.com/oschina/mothx/internal/agent"
	"github.com/oschina/mothx/internal/agentruntime"
	"github.com/oschina/mothx/internal/provider"
	"github.com/oschina/mothx/internal/tools"
)

func (s *Server) recoverBackgroundApproval(ctx context.Context, sess *APISession, lead *agent.Agent, runID string, event agent.Event) {
	respond := lead.ApprovalResponder(sess.AgentMgr, event)
	if event.ToolCallID == "" || event.ApprovalID == "" || runID == "" || lead.ApprovalOwner(sess.AgentMgr, event) != lead {
		respond(false)
		return
	}
	if event.ApprovalTool == tools.ReadinessToolName || event.ApprovalTool == "write_stdin" || event.ApprovalTool == "bash" && (event.ApprovalArgs["stdin"] == true || event.ApprovalArgs["sshTarget"] != nil) {
		respond(false)
		return
	}
	records, err := agentruntime.LoadRunDecisionRecordsContext(ctx, s.settings.GetSessionDir(), sess.ID, runID)
	if err != nil {
		provider.DebugLogf("recover approval for run %q: %v", runID, err)
		respond(false)
		return
	}
	var request SessionApprovalRequest
	record, terminal := agentruntime.ReplayApproval(records, func(candidate agentruntime.DecisionRecord) bool {
		var stored SessionApprovalRequest
		if json.Unmarshal(candidate.Payload, &stored) != nil || stored.ToolCallID != event.ToolCallID {
			return false
		}
		request = stored
		return true
	})
	if record.ID == "" {
		s.registerSessionApproval(sess, lead, event)
		return
	}
	args, err := json.Marshal(event.ApprovalArgs)
	matches := err == nil && record.SessionID == sess.ID && request.SessionID == sess.ID && request.RunID == runID && request.ApprovalID == record.ID &&
		request.PolicyDigest != "" && request.PolicyDigest == lead.ApprovalPolicyDigest() && matchesRecoveredApproval(request, event.ToolCallID, event.ApprovalTool, args)
	if terminal.ID != "" {
		respond(matches && event.ApprovalTool != "path_access" && event.ApprovalTool != "git_access" && matchesRecoveredResolution(terminal, request) && approvalGranted(terminal.Value))
		return
	}
	request.deadline = record.ExpiresAt
	if matches && record.ManualTakeover != nil && s.resumeManualApproval(sess, lead, event, request, record, respond) {
		return
	}
	status := agentruntime.DecisionStatusCancelled
	if !record.ExpiresAt.IsZero() && !time.Now().Before(record.ExpiresAt) {
		status = agentruntime.DecisionStatusTimedOut
	}
	resolution := &SessionApprovalResolution{ApprovalID: record.ID, SessionID: sess.ID, Action: "deny_once", Status: status, Attempt: record.ManualTakeover}
	if request.SessionID != sess.ID || request.RunID != runID || request.ApprovalID != record.ID {
		respond(false)
		return
	}
	if err := s.recordSessionApprovalResolution(sess, request, resolution); err != nil {
		provider.DebugLogf("close interrupted approval %q: %v", record.ID, err)
		respond(false)
		return
	}
	sess.approvalMu.Lock()
	if sess.Decisions != nil {
		sess.Decisions.Discard(record.ID)
	}
	sess.approvalMu.Unlock()
	if matches && record.ManualTakeover == nil && status != agentruntime.DecisionStatusTimedOut {
		s.registerSessionApproval(sess, lead, event)
		return
	}
	respond(false)
}

func (s *Server) resumeManualApproval(sess *APISession, lead *agent.Agent, event agent.Event, request SessionApprovalRequest, record agentruntime.DecisionRecord, respond func(bool)) bool {
	request.Reviewing = false
	request.Actions = []string{"approve_once", "deny_once"}
	decision := agentruntime.DecisionRequest{ID: record.ID, RunID: record.RunID, SessionID: sess.ID, Kind: agentruntime.DecisionApproval}
	decision = decision.WithApprovalTarget(event.ToolCallID, event.ApprovalTool, event.ApprovalArgs, record.ExpiresAt).WithApprovalProjection(request)
	sess.approvalMu.Lock()
	if sess.activeRunID != record.RunID || sess.activeRunStatus != "running" || sess.activeRunAgent != lead {
		sess.approvalMu.Unlock()
		return false
	}
	if _, exists := sess.pendingApprovals[record.ID]; exists {
		sess.approvalMu.Unlock()
		respond(false)
		return true
	}
	if sess.Decisions == nil {
		sess.Decisions = &agentruntime.DecisionService{}
		sess.Runtime.SetDecisions(sess.Decisions)
	}
	err := sess.Decisions.ResumeManualApproval(record, decision, func(action string) error {
		respond(action == "approve_once")
		return nil
	}, func() error {
		return s.expireRecoveredApproval(sess, request)
	})
	if err != nil {
		sess.approvalMu.Unlock()
		return false
	}
	if sess.pendingApprovals == nil {
		sess.pendingApprovals = make(map[string]pendingSessionApproval)
	}
	sess.pendingApprovals[record.ID] = pendingSessionApproval{Request: request}
	sess.approvalMu.Unlock()
	s.publishSessionStreamEvent(sess.ID, "approval_request", request)
	s.getEventBroker().PublishApprovalEvent(sess.ID, request.RunID, "approval_request", request)
	s.publishSessionRuntime(sess)
	return true
}

func (s *Server) expireRecoveredApproval(sess *APISession, request SessionApprovalRequest) error {
	sess.approvalMu.Lock()
	_, pending := sess.pendingApprovals[request.ApprovalID]
	decisions := sess.Decisions
	sess.approvalMu.Unlock()
	if !pending {
		return nil
	}
	resolution := &SessionApprovalResolution{ApprovalID: request.ApprovalID, SessionID: sess.ID, Action: "deny_once", Status: agentruntime.DecisionStatusTimedOut}
	_, err := decisions.ResolveWith(agentruntime.DecisionResolution{ID: request.ApprovalID, Kind: agentruntime.DecisionApproval, Status: resolution.Status, Value: resolution.Action}, func(decision agentruntime.DecisionRequest) error {
		resolution.Attempt = decision.ReviewAttempt()
		return s.recordSessionApprovalResolution(sess, request, resolution)
	})
	if err != nil {
		return err
	}
	sess.approvalMu.Lock()
	delete(sess.pendingApprovals, request.ApprovalID)
	sess.approvalMu.Unlock()
	s.publishSessionStreamEvent(sess.ID, "approval_resolved", resolution)
	s.getEventBroker().PublishApprovalEvent(sess.ID, request.RunID, "approval_resolved", resolution)
	return nil
}
