import test from 'node:test';
import assert from 'node:assert/strict';
import { get } from 'svelte/store';
import { language, t } from './preferences.js';
import { approvalSessionID, shouldAdoptApprovalSession, approvalRequestOwnership, applyApprovalRequestToRuntime, approvalHistoryFromRunEvents, approvalHistoryMessage, approvalOffersTakeover } from './approval.js';

function translate(locale, key) {
  language.set(locale);
  return get(t)(key);
}

test('manual takeover replaces review status without adding a second approval', () => {
  const request = { approvalId: 'one', sessionId: 'session', reviewing: true };
  const runtime = applyApprovalRequestToRuntime({}, 'session', request);
  const manual = applyApprovalRequestToRuntime(runtime, 'session', { ...request, reviewing: false });
  assert.deepEqual(manual.pendingApprovals, [{ ...request, reviewing: false }]);
});

test('manual takeover is offered only while reviewing with the take_over action', () => {
  const request = { approvalId: 'one', sessionId: 'session', reviewing: true, actions: ['take_over'] };
  assert.equal(approvalOffersTakeover(request), true);
  assert.equal(approvalOffersTakeover({ ...request, reviewing: false }), false);
  assert.equal(approvalOffersTakeover({ ...request, actions: [] }), false);
  assert.equal(approvalOffersTakeover({ approvalId: 'one', reviewing: true }), false);
});

test('approval request establishes a newly streamed session before transcript chunks', () => {
  const approval = { approvalId: 'approval-1', sessionId: 'new-session' };

  assert.equal(shouldAdoptApprovalSession('', approval), true);
  assert.equal(approvalSessionID(approval, ''), 'new-session');
});

test('approval response targets its originating session rather than selected state', () => {
  const approval = { approvalId: 'approval-1', sessionId: 'origin-session' };

  assert.equal(approvalSessionID(approval, 'other-selected-session'), 'origin-session');
  assert.equal(shouldAdoptApprovalSession('other-selected-session', approval), false);
});


test('approval falls back to the current session for compatible legacy frames', () => {
  assert.equal(approvalSessionID({ approvalId: 'approval-1' }, 'existing-session'), 'existing-session');
  assert.equal(shouldAdoptApprovalSession('', { approvalId: 'approval-1' }), false);
});

test('late approval from an old streamed session does not contaminate current runtime', () => {
  const currentRuntime = {
    sessionId: 'current-session',
    pendingApprovals: [{ approvalId: 'current-approval', sessionId: 'current-session' }]
  };
  const lateApproval = { approvalId: 'old-approval', sessionId: 'old-session' };

  assert.deepEqual(approvalRequestOwnership('current-session', lateApproval), {
    sessionID: 'old-session', adopt: false, belongs: false
  });
  assert.deepEqual(applyApprovalRequestToRuntime(currentRuntime, 'current-session', lateApproval), currentRuntime);
  assert.equal(approvalSessionID(lateApproval, 'current-session'), 'old-session');
});

test('current session approval is visible and response routing remains with its source session', () => {
  const approval = { approvalId: 'current-approval', sessionId: 'current-session' };
  const runtime = applyApprovalRequestToRuntime({ sessionId: 'current-session', pendingApprovals: [] }, 'current-session', approval);

  assert.deepEqual(runtime.pendingApprovals, [approval]);
  assert.equal(approvalSessionID(runtime.pendingApprovals[0], 'different-selected-session'), 'current-session');
});

test('approval audit history is reconstructed from persisted session run events', () => {
  const events = [
    { eventType: 'finished', data: {} },
    { eventType: 'approval_resolved', data: { resolution: { approvalId: 'older', action: 'deny_once', timestamp: '2026-07-18T00:00:00Z' } } },
    { eventType: 'approval_resolved', data: { resolution: { approvalId: 'newer', action: 'approve_once', timestamp: '2026-07-18T01:00:00Z' } } }
  ];

  assert.deepEqual(approvalHistoryFromRunEvents(events).map((item) => item.approvalId), ['newer', 'older']);
});

test('AI review history shows the localized reason instead of the raw code', () => {
  const item = { action: 'deny_once', message: 'AI · unsafe_effect', review: { reasonCode: 'unsafe_effect' } };

  assert.equal(approvalHistoryMessage(item, (key) => translate('zh', key)), '操作可能造成损害');
  assert.equal(approvalHistoryMessage(item, (key) => translate('en', key)), 'The action may cause harm');
  assert.deepEqual(item.review, { reasonCode: 'unsafe_effect' });
});

test('legacy AI message-only history resolves the same localized reason', () => {
  const item = { action: 'deny_once', message: 'AI · insufficient_context' };

  assert.equal(approvalHistoryMessage(item, (key) => translate('zh', key)), '信息不足，无法确认授权');
  assert.equal(approvalHistoryMessage(item, (key) => translate('en', key)), 'Not enough information to confirm approval');
});

test('unknown AI review reasons fall back without echoing the code or parameters', () => {
  const reviewed = { action: 'deny_once', message: 'AI · raw_code /private/path', review: { reasonCode: 'raw_code /private/path' } };
  const legacy = { action: 'deny_once', message: 'AI · raw_code /private/path' };

  for (const item of [reviewed, legacy]) {
    for (const locale of ['zh', 'en']) {
      const text = approvalHistoryMessage(item, (key) => translate(locale, key));
      assert.doesNotMatch(text, /raw_code|AI ·|\/private\/path/);
    }
  }
  assert.equal(approvalHistoryMessage(reviewed, (key) => translate('zh', key)), '代审原因不可用');
});

test('reviewed reason wins over the legacy message and non-AI history stays unchanged', () => {
  const reviewed = { action: 'approve_once', message: 'AI · outside_intent', review: { reasonCode: 'within_intent' } };
  const manual = { action: 'approve_once', message: 'approval accepted' };

  assert.equal(approvalHistoryMessage(reviewed, (key) => translate('zh', key)), '操作符合你的请求');
  assert.equal(approvalHistoryMessage(manual, (key) => translate('zh', key)), 'approval accepted');
});
