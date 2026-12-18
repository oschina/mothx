// Approval and question response orchestration for ChatPane.

import { postJSON as defaultPostJSON } from './api.js';
import { activeApproval as defaultActiveApproval, setError as defaultSetError } from './stores.js';
import { approvalSessionID } from './approval.js';
import {
  reduceRunEvent,
  reduceApprovalResolved,
  reduceQuestionResolved
} from './session-view.js';

export function createChatApprovalsController(deps = {}) {
  const postJSON = deps.postJSON || defaultPostJSON;
  const activeApproval = deps.activeApproval || defaultActiveApproval;
  const setError = deps.setError || defaultSetError;
  const currentSession = () => deps.currentSession?.() || '';
  const applyViewReducer = (sessionID, reducer) => deps.applyViewReducer?.(sessionID, reducer);
  const isApprovalSubmitting = () => Boolean(deps.isApprovalSubmitting?.());
  const setApprovalSubmitting = (flag) => deps.setApprovalSubmitting?.(flag);
  const isQuestionSubmitting = () => Boolean(deps.isQuestionSubmitting?.());
  const setQuestionSubmitting = (flag) => deps.setQuestionSubmitting?.(flag);
  const setSelectedApprovalID = (id) => deps.setSelectedApprovalID?.(id);
  const setShowApprovalCenter = (open) => deps.setShowApprovalCenter?.(open);
  const setSelectedQuestionID = (id) => deps.setSelectedQuestionID?.(id);
  const clearQuestionAnswer = (questionId) => deps.clearQuestionAnswer?.(questionId);

  function recordApprovalResolution(resolution, sessionID) {
    if (!resolution?.approvalId || !sessionID) return;
    const id = `approval-resolution-${resolution.approvalId}-${resolution.status || 'resolved'}`;
    applyViewReducer(sessionID, (view) => ({
      view: reduceRunEvent(view, {
        id,
        sessionId: sessionID,
        eventType: 'approval_resolved',
        status: resolution.status || 'resolved',
        timestamp: resolution.timestamp || new Date().toISOString(),
        data: { resolution }
      })
    }));
  }

  async function respondApproval(approval, action) {
    const sessionId = currentSession();
    const targetSessionID = approvalSessionID(approval, sessionId);
    if (!approval?.approvalId || !targetSessionID || isApprovalSubmitting()) return;
    setApprovalSubmitting(true);
    try {
      const resolved = await postJSON(
        `/api/sessions/${encodeURIComponent(targetSessionID)}/approvals/${encodeURIComponent(approval.approvalId)}`,
        { action }
      );
      if (action === 'take_over') return;
      recordApprovalResolution(resolved, targetSessionID);
      applyViewReducer(targetSessionID, (view) => ({ view: reduceApprovalResolved(view, resolved) }));
      if (targetSessionID === sessionId) {
        activeApproval.set(null);
        setSelectedApprovalID('');
        setShowApprovalCenter(false);
      }
    } catch (err) {
      setError(err);
    } finally {
      setApprovalSubmitting(false);
    }
  }

  async function respondQuestion(question, answer) {
    const sessionId = currentSession();
    const targetSessionID = question?.sessionId || sessionId;
    if (!question?.questionId || !targetSessionID || isQuestionSubmitting()) return;
    setQuestionSubmitting(true);
    try {
      const resolved = await postJSON(
        `/api/sessions/${encodeURIComponent(targetSessionID)}/questions/${encodeURIComponent(question.questionId)}`,
        { answer }
      );
      applyViewReducer(targetSessionID, (view) => ({ view: reduceQuestionResolved(view, resolved) }));
      if (targetSessionID === sessionId) {
        setSelectedQuestionID('');
        clearQuestionAnswer(question.questionId);
      }
    } catch (err) {
      setError(err);
    } finally {
      setQuestionSubmitting(false);
    }
  }

  return {
    respondApproval,
    respondQuestion
  };
}
