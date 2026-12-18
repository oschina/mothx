import assert from 'node:assert/strict';
import test from 'node:test';

import { createChatApprovalsController } from './chat-approvals-controller.js';
import { emptySessionView } from './session-view.js';

function makeController(overrides = {}) {
  const state = {
    sessionID: 'approval-session',
    approvalSubmitting: false,
    questionSubmitting: false,
    selectedApprovalID: 'approval-1',
    showApprovalCenter: true,
    selectedQuestionID: 'question-1',
    answers: { 'question-1': 'yes' },
    view: null,
    errors: [],
    posts: [],
    activeApprovalSet: [],
    clearedQuestions: []
  };
  const deps = {
    postJSON: async (path, body) => {
      state.posts.push([path, body]);
      if (path.includes('/approvals/')) {
        return { approvalId: 'approval-1', status: 'approved', action: body.action };
      }
      return { questionId: 'question-1', answer: body.answer };
    },
    activeApproval: { set: (value) => { state.activeApprovalSet.push(value); } },
    setError: (err) => { state.errors.push(err); },
    currentSession: () => state.sessionID,
    applyViewReducer: (sessionID, reduce) => {
      const result = reduce(state.view);
      state.view = result.view || result;
    },
    isApprovalSubmitting: () => state.approvalSubmitting,
    setApprovalSubmitting: (flag) => { state.approvalSubmitting = flag; },
    isQuestionSubmitting: () => state.questionSubmitting,
    setQuestionSubmitting: (flag) => { state.questionSubmitting = flag; },
    setSelectedApprovalID: (id) => { state.selectedApprovalID = id; },
    setShowApprovalCenter: (open) => { state.showApprovalCenter = open; },
    setSelectedQuestionID: (id) => { state.selectedQuestionID = id; },
    clearQuestionAnswer: (id) => { delete state.answers[id]; state.clearedQuestions.push(id); },
    ...overrides
  };
  return { controller: createChatApprovalsController(deps), state };
}

test('respondApproval posts the action, records resolution, and clears the modal', async () => {
  const { controller, state } = makeController();
  state.view = {
    ...emptySessionView(),
    runtime: {
      pendingApprovals: [
        { approvalId: 'approval-1', sessionId: 'approval-session', tool: { name: 'bash' } }
      ]
    }
  };

  await controller.respondApproval({ approvalId: 'approval-1', sessionId: 'approval-session' }, 'approve_once');

  assert.deepEqual(state.posts, [
    ['/api/sessions/approval-session/approvals/approval-1', { action: 'approve_once' }]
  ]);
  assert.equal(state.approvalSubmitting, false);
  assert.deepEqual(state.runtime ?? state.view.runtime.pendingApprovals, []);
  assert.ok(state.view.runEvents.some((event) => event.eventType === 'approval_resolved'));
  assert.equal(state.selectedApprovalID, '');
  assert.equal(state.showApprovalCenter, false);
  assert.deepEqual(state.activeApprovalSet, [null]);
});

test('take_over keeps the same approval pending and records no resolution', async () => {
  const { controller, state } = makeController({
    postJSON: async (path, body) => {
      state.posts.push([path, body]);
      return { approvalId: 'approval-1', sessionId: 'approval-session', action: 'take_over', status: 'pending' };
    }
  });
  state.view = {
    ...emptySessionView(),
    runtime: {
      pendingApprovals: [
        { approvalId: 'approval-1', sessionId: 'approval-session', reviewing: true, actions: ['take_over'] }
      ]
    }
  };

  await controller.respondApproval({ approvalId: 'approval-1', sessionId: 'approval-session' }, 'take_over');

  assert.deepEqual(state.posts, [
    ['/api/sessions/approval-session/approvals/approval-1', { action: 'take_over' }]
  ]);
  assert.equal(state.approvalSubmitting, false);
  assert.equal(state.view.runtime.pendingApprovals.length, 1, 'the re-projected request stays pending');
  assert.equal(state.view.runtime.pendingApprovals[0].approvalId, 'approval-1');
  assert.equal(state.view.runEvents.some((event) => event.eventType === 'approval_resolved'), false, 'takeover is not a resolution');
  assert.equal(state.showApprovalCenter, true, 'takeover keeps the approval card open');
  assert.equal(state.selectedApprovalID, 'approval-1');
  assert.deepEqual(state.activeApprovalSet, [], 'takeover must not clear the active approval');
});

test('respondApproval routes to the originating session and guards duplicates', async () => {
  const { controller, state } = makeController();
  state.sessionID = 'other-session';
  state.approvalSubmitting = true;
  await controller.respondApproval({ approvalId: 'approval-1', sessionId: 'origin-session' }, 'deny_once');
  assert.deepEqual(state.posts, []);

  state.approvalSubmitting = false;
  state.view = { ...emptySessionView(), runtime: { pendingApprovals: [] } };
  await controller.respondApproval({ approvalId: 'approval-1', sessionId: 'origin-session' }, 'deny_once');
  assert.deepEqual(state.posts[0][0], '/api/sessions/origin-session/approvals/approval-1');
  assert.equal(state.showApprovalCenter, true, 'another session\'s approval must not close this pane\'s modal');
});

test('respondQuestion resolves the pending question and clears its answer', async () => {
  const { controller, state } = makeController();
  state.view = {
    ...emptySessionView(),
    runtime: {
      pendingQuestions: [
        { questionId: 'question-1', sessionId: 'approval-session', question: 'continue?' }
      ]
    }
  };

  await controller.respondQuestion({ questionId: 'question-1', sessionId: 'approval-session' }, 'yes');

  assert.deepEqual(state.posts, [
    ['/api/sessions/approval-session/questions/question-1', { answer: 'yes' }]
  ]);
  assert.equal(state.questionSubmitting, false);
  assert.deepEqual(state.view.runtime.pendingQuestions, []);
  assert.equal(state.selectedQuestionID, '');
  assert.deepEqual(state.clearedQuestions, ['question-1']);
  assert.deepEqual(state.answers, {});
});

test('approval failures surface through setError and release the submitting guard', async () => {
  const { controller, state } = makeController({
    postJSON: async () => { throw new Error('offline'); }
  });
  state.view = {
    ...emptySessionView(),
    runtime: { pendingApprovals: [{ approvalId: 'approval-1', sessionId: 'approval-session' }] }
  };

  await controller.respondApproval({ approvalId: 'approval-1', sessionId: 'approval-session' }, 'approve_once');

  assert.equal(state.errors.length, 1);
  assert.equal(state.approvalSubmitting, false);
  assert.equal(state.view.runtime.pendingApprovals.length, 1);
  assert.equal(state.selectedApprovalID, 'approval-1');
});
