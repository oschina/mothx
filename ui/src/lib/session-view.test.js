import test from 'node:test';
import assert from 'node:assert/strict';

import {
  emptySessionView,
  isContextCompacting,
  viewFromSessionState,
  sessionStateWithView,
  normalizeSessionMessage,
  mergeLoadedSessionMessages,
  shouldRenderAssistantMessage,
  upsertTranscriptMessageInView,
  appendAssistantDeltaToView,
  appendThinkingDeltaToView,
  closeThinkingInView,
  normalizeSessionMessages,
  reduceTranscriptEvent,
  reduceToolStatusEvent,
  reduceRunEvent,
  reduceRunSubmission,
  reduceCapabilityEvent,
  reduceRuntimeSnapshot,
  reduceStreamDone,
  reduceStreamError,
  reduceApprovalRequest,
  reduceApprovalResolved,
  normalizeToolResultDetail,
  canForkAssistantMessage,
  supportsAttachmentDownload
} from './session-view.js';

test('attachment downloads stay available without an explicit capability rejection', () => {
  assert.equal(supportsAttachmentDownload(null), true);
  assert.equal(supportsAttachmentDownload({}), true);
  assert.equal(supportsAttachmentDownload({ attachmentDownload: true }), true);
  assert.equal(supportsAttachmentDownload({ attachmentDownload: false }), false);
  assert.equal(supportsAttachmentDownload({ responses: { supportsAttachmentDownload: true } }), true);
  assert.equal(supportsAttachmentDownload({ responses: { supportsAttachmentDownload: false } }), false);
});

const tr = (key) => key;

test('compaction follows the current run through replay, completion and cancellation', () => {
  const start = { id: 'a', runId: 'one', eventType: 'compaction_started', status: 'running' };
  const active = reduceRunEvent(emptySessionView(), start);
  assert.equal(isContextCompacting(active), true);
  assert.equal(isContextCompacting(reduceRunSubmission(active, { runId: 'two' })), false);
  assert.equal(isContextCompacting(reduceStreamDone(active)), false);
  for (const [eventType, status] of [['compaction_finished', 'running'], ['finished', 'canceled'], ['failed', 'failed']]) {
    const ended = reduceRunEvent(active, { id: 'b', runId: 'one', eventType, status });
    assert.equal(isContextCompacting(ended), false);
  }
});

test('assistant_delta concatenates into the last assistant message', () => {
  let view = emptySessionView();
  view = appendAssistantDeltaToView(view, 'Hello');
  view = appendAssistantDeltaToView(view, ' world');
  assert.equal(view.messages.length, 1);
  assert.equal(view.messages[0].role, 'assistant');
  assert.equal(view.messages[0].content, 'Hello world');
});

test('history reload keeps a live assistant when the server snapshot is stale', () => {
  const loaded = [{ id: 'u1', role: 'user', content: 'question' }];
  const current = [
    { id: 'u1', role: 'user', content: 'question' },
    { role: 'assistant', content: 'answer already streamed' }
  ];
  const merged = mergeLoadedSessionMessages(loaded, current);
  assert.equal(merged.length, 2);
  assert.equal(merged[1].role, 'assistant');
  assert.equal(merged[1].content, 'answer already streamed');
});

test('history reload upgrades a partial persisted assistant with the live text', () => {
  const loaded = [{ id: 'a1', role: 'assistant', content: 'partial' }];
  const current = [{ role: 'assistant', content: 'partial response' }];
  const merged = mergeLoadedSessionMessages(loaded, current);
  assert.equal(merged.length, 1);
  assert.equal(merged[0].content, 'partial response');
});

test('attachments transcript event merges provider-neutral attachments into assistant message', () => {
  let view = { ...emptySessionView(), messages: [{ role: 'assistant', content: 'answer' }] };
  ({ view } = reduceTranscriptEvent(view, {
    type: 'attachments',
    message: {
      role: 'assistant',
      attachments: [
        { kind: 'citation', name: 'Source', url: 'https://example.test/source' },
        { kind: 'file', providerRef: 'file_123' }
      ]
    }
  }, tr));
  assert.equal(view.messages.length, 1);
  assert.equal(view.messages[0].attachments.length, 2);
  assert.equal(view.messages[0].attachments[0].url, 'https://example.test/source');
  assert.equal(view.messages[0].attachments[1].providerRef, 'file_123');
});

test('hosted item transcript events update lifecycle state by item id', () => {
  let view = emptySessionView();
  ({ view } = reduceTranscriptEvent(view, { type: 'hosted_item', hostedItem: { id: 'search-1', type: 'web_search_call', status: 'in_progress' } }, tr));
  ({ view } = reduceTranscriptEvent(view, { type: 'hosted_item', hostedItem: { id: 'search-1', status: 'completed' } }, tr));
  assert.equal(view.hostedItems.length, 1);
  assert.equal(view.hostedItems[0].type, 'web_search_call');
  assert.equal(view.hostedItems[0].status, 'completed');
});

test('hosted item run events restore lifecycle state after reconnect', () => {
  let view = emptySessionView();
  view = reduceRunEvent(view, {
    id: 'run-event-1',
    eventType: 'hosted_item',
    data: { hostedItem: { id: 'file-1', type: 'file_search_call', status: 'completed' } }
  });
  assert.deepEqual(view.hostedItems, [{ id: 'file-1', type: 'file_search_call', status: 'completed' }]);
});

test('delta after a tool call starts a new assistant message', () => {
  let view = emptySessionView();
  view = { ...view, messages: [{ role: 'toolCall', toolName: 'read', toolCallId: 'c1' }] };
  view = appendAssistantDeltaToView(view, 'done');
  assert.equal(view.messages.length, 2);
  assert.equal(view.messages[1].content, 'done');
});

test('transcript message upserts by id and replay dedupe is a no-op', () => {
  let view = emptySessionView();
  const frame = { type: 'message', message: { id: 'm1', role: 'assistant', content: 'full text', seq: 7 } };
  const first = reduceTranscriptEvent(view, frame, tr).view;
  assert.equal(first.messages.length, 1);
  assert.equal(first.cursor.entrySeq, 7);

  // Same frame replayed (e.g. WebSocket history replay after a refresh):
  // must return the identical view so the UI can skip render + scroll.
  const second = reduceTranscriptEvent(first, frame, tr).view;
  assert.equal(second, first);
});

test('tool status running/completed pairs toolResult after its toolCall', () => {
  let view = emptySessionView();
  view = reduceToolStatusEvent(view, { tool: 'read', toolCallId: 'c1', status: 'running', args: { path: '/tmp/a' } }, tr).view;
  assert.equal(view.messages.length, 1);
  assert.equal(view.messages[0].role, 'toolCall');

  view = reduceToolStatusEvent(view, { tool: 'read', toolCallId: 'c1', status: 'completed', summary: 'ok' }, tr).view;
  assert.equal(view.messages.length, 2);
  assert.equal(view.messages[1].role, 'toolResult');
  assert.equal(view.messages[1].toolCallId, 'c1');
  assert.equal(view.toolEvents.length, 2);
});

test('empty assistant placeholder is replaced by the first tool call', () => {
  let view = emptySessionView();
  view = { ...view, messages: [{ role: 'assistant', content: '' }] };
  view = reduceToolStatusEvent(view, { tool: 'bash', toolCallId: 'c1', status: 'running', args: { command: 'ls' } }, tr).view;
  assert.equal(view.messages.length, 1);
  assert.equal(view.messages[0].role, 'toolCall');
});

test('run events upsert and track streamCompleted', () => {
  let view = { ...emptySessionView(), streamCompleted: true };
  view = reduceRunEvent(view, { id: 'r1', eventType: 'started', status: 'running', seq: 3 });
  assert.equal(view.streamCompleted, false);
  assert.equal(view.cursor.runSeq, 3);
  view = reduceRunEvent(view, { id: 'r1', eventType: 'finished', status: 'completed', seq: 4 });
  assert.equal(view.runEvents.length, 1);
  assert.equal(view.runEvents[0].status, 'completed');
  view = reduceStreamDone(view);
  assert.equal(view.streamCompleted, true);
});

test('retry progress keeps the accepted Run active and preserves its identity', () => {
  let view = reduceRunSubmission(emptySessionView(), { runId: 'run_2', intentId: 'intent_2', attempt: 1 });
  view = reduceRunEvent(view, {
    id: 'event-retry-2',
    runId: 'run_2',
    intentId: 'intent_2',
    eventType: 'run_retrying',
    status: 'running',
    seq: 7,
    data: {
      attempt: 2,
      maxAttempts: 3,
      phase: 'model',
      retryAfterMs: 1200,
      messageKey: 'run.retrying'
    }
  });
  assert.equal(view.currentRunId, 'run_2');
  assert.equal(view.intentId, 'intent_2');
  assert.equal(view.retry.attempt, 2);
  assert.equal(view.retry.maxAttempts, 3);
  assert.equal(view.streamCompleted, false);
  assert.equal(view.lastError, null);
});

test('terminal ErrorInfo is deduplicated into one retryable error card', () => {
  const failed = {
    id: 'event-failed-3',
    runId: 'run_3',
    eventType: 'failed',
    status: 'failed',
    data: {
      intentId: 'intent_3',
      attempt: 1,
      errorInfo: {
        message: 'The service is temporarily unavailable.',
        code: 'provider_unavailable',
        retryMode: 'user',
        retryable: true,
        runId: 'run_3',
        intentId: 'intent_3'
      }
    }
  };
  let view = reduceRunEvent(emptySessionView(), failed);
  view = reduceStreamError(view, failed.data.errorInfo, tr, { runId: failed.runId, intentId: failed.data.intentId }).view;
  view = reduceRunEvent(view, failed);
  view = reduceStreamError(view, failed.data.errorInfo, tr, { runId: failed.runId, intentId: failed.data.intentId }).view;
  assert.equal(view.messages.length, 1);
  assert.equal(view.messages[0].runId, 'run_3');
  assert.equal(view.messages[0].retryable, true);
  assert.equal(view.lastError.code, 'provider_unavailable');
  assert.equal(view.intentId, 'intent_3');
});

test('a new accepted attempt clears a prior run error without retaining its card', () => {
  let view = reduceStreamError(emptySessionView(), {
    message: 'old failure',
    runId: 'run_3',
    retryMode: 'user',
    retryable: true
  }, tr).view;
  view = reduceRunSubmission(view, { runId: 'run_4', intentId: 'intent_3', attempt: 2 });
  assert.equal(view.messages.length, 0);
  assert.equal(view.lastError, null);
  assert.equal(view.currentRunId, 'run_4');
  assert.equal(view.attempt, 2);
});

test('missing optional error context does not become a literal undefined identifier', () => {
  const { view } = reduceStreamError(emptySessionView(), { message: 'request failed' }, tr, {
    runId: undefined,
    intentId: undefined
  });
  assert.equal(view.messages[0].runId, '');
  assert.equal(view.messages[0].intentId, '');
  assert.equal(view.lastError.intentId, '');
});

test('a delayed terminal event for another Run cannot replace the current retry state', () => {
  let view = reduceRunSubmission(emptySessionView(), { runId: 'run_new', intentId: 'intent_1', attempt: 2 });
  view = { ...view, cursor: { ...view.cursor, runSeq: 10 } };
  view = reduceRunEvent(view, {
    id: 'event-old-failure',
    seq: 9,
    runId: 'run_old',
    eventType: 'failed',
    status: 'failed',
    data: { errorInfo: { message: 'old failure', runId: 'run_old' } }
  });
  assert.equal(view.currentRunId, 'run_new');
  assert.equal(view.lastError, null);
  assert.equal(view.runEvents.length, 1, 'the event remains available for audit');
});

test('capability events upsert and bump capability cursor', () => {
  let view = emptySessionView();
  view = reduceCapabilityEvent(view, { id: 'cap1', seq: 9 });
  assert.equal(view.capabilityEvents.length, 1);
  assert.equal(view.cursor.capabilitySeq, 9);
});

test('runtime snapshot replaces view runtime', () => {
  const view = reduceRuntimeSnapshot(emptySessionView(), { mode: 'yolo', pendingApprovals: [] });
  assert.equal(view.runtime.mode, 'yolo');
});

test('approval request folds into runtime and resolution removes it', () => {
  let view = emptySessionView();
  const item = { approvalId: 'a1', sessionId: 's1', tool: { name: 'bash' } };
  const requested = reduceApprovalRequest(view, item, 's1');
  assert.equal(requested.applies, true);
  view = requested.view;
  assert.equal(view.runtime.pendingApprovals.length, 1);

  view = reduceApprovalResolved(view, { approvalId: 'a1' });
  assert.equal(view.runtime.pendingApprovals.length, 0);
});

test('approval request for another session does not apply', () => {
  const view = emptySessionView();
  const item = { approvalId: 'a1', sessionId: 'other' };
  const { applies, view: next } = reduceApprovalRequest(view, item, 's1');
  assert.equal(applies, false);
  assert.equal(next, view);
});

test('sub-agent deltas go to subAgentTranscripts, not main messages', () => {
  let view = emptySessionView();
  const frame = { type: 'assistant_delta', message: { agentId: 'agent-1', role: 'assistant', content: 'hi' } };
  const { view: next, effects } = reduceTranscriptEvent(view, frame, tr);
  assert.equal(next.messages.length, 0);
  assert.equal(next.subAgentTranscripts['agent-1'].length, 1);
  assert.equal(next.subAgentTranscripts['agent-1'][0].content, 'hi');
  assert.equal(next.subAgents.length, 1);
  assert.equal(effects.subAgentTranscriptAgent, 'agent-1');
});

test('sub-agent status and tool events update child transcript/list state', () => {
  let view = emptySessionView();
  let result = reduceTranscriptEvent(view, {
    type: 'subagent_status',
    message: { agentId: 'child-1', content: 'done', summary: 'finished' }
  }, tr);
  view = result.view;
  assert.equal(view.subAgents[0].id, 'child-1');
  assert.equal(view.subAgents[0].status, 'done');
  assert.equal(result.effects.subAgentRefresh, true);

  result = reduceTranscriptEvent(view, {
    type: 'assistant_delta',
    message: { agentId: 'child-1', role: 'assistant', content: 'result' }
  }, tr);
  view = result.view;
  assert.equal(view.subAgentTranscripts['child-1'].at(-1).content, 'result');

  result = reduceToolStatusEvent(view, {
    agentId: 'child-1', tool: 'grep', toolCallId: 'call-1', status: 'running', args: { pattern: 'TODO' }
  }, tr);
  view = result.view;
  assert.equal(view.subAgentTranscripts['child-1'].at(-1).role, 'toolCall');
  assert.equal(result.effects.subAgentTranscriptAgent, 'child-1');

  result = reduceToolStatusEvent(view, {
    agentId: 'child-1', tool: 'grep', toolCallId: 'call-1', status: 'failed', summary: 'boom', isError: true
  }, tr);
  assert.equal(result.view.subAgentTranscripts['child-1'].at(-1).role, 'toolResult');
  assert.equal(result.view.subAgentTranscripts['child-1'].at(-1).isError, true);
});
test('sub-agent error status updates list, transcript, and error details', () => {
  let view = emptySessionView();
  let result = reduceTranscriptEvent(view, {
    type: 'subagent_status',
    message: { agentId: 'child-error', content: 'error', summary: 'child provider failed' }
  }, tr);
  view = result.view;
  assert.equal(view.subAgents.length, 1);
  assert.equal(view.subAgents[0].status, 'error');
  assert.equal(view.subAgents[0].active, true, 'status updates should preserve the existing active default until server refresh');
  assert.equal(view.subAgents[0].error, 'child provider failed');
  assert.equal(view.subAgentTranscripts['child-error'].at(-1).role, 'status');
  assert.equal(view.subAgentTranscripts['child-error'].at(-1).isError, true);
  assert.equal(result.effects.subAgentRefresh, true);

  result = reduceTranscriptEvent(view, {
    type: 'assistant_delta',
    message: { agentId: 'child-error', role: 'assistant', content: 'partial output' }
  }, tr);
  assert.equal(result.view.subAgentTranscripts['child-error'].at(-1).content, 'partial output');
});
test('stream error reuses the empty assistant placeholder', () => {
  let view = { ...emptySessionView(), messages: [{ role: 'assistant', content: '' }] };
  const { view: next, effects } = reduceStreamError(view, 'boom', tr);
  assert.equal(next.messages.length, 1);
  assert.equal(next.messages[0].isError, true);
  assert.ok(next.messages[0].content.includes('boom'));
  assert.equal(effects.forceScroll, true);
});

test('a new run clears the previous transient stream error', () => {
  let view = emptySessionView();
  view = reduceStreamError(view, 'upstream failed', tr).view;
  assert.equal(view.messages.length, 1);
  assert.equal(view.messages[0].transientError, true);

  view = reduceRunEvent(view, { id: 'run-2', eventType: 'started', status: 'running', seq: 2 });
  assert.equal(view.messages.length, 0);
});

test('a new persisted user message clears a previous transient stream error', () => {
  let view = reduceStreamError(emptySessionView(), 'upstream failed', tr).view;
  ({ view } = reduceTranscriptEvent(view, {
    type: 'message',
    message: { id: 'user-2', seq: 3, role: 'user', content: 'retry' }
  }, tr));
  assert.equal(view.messages.length, 1);
  assert.equal(view.messages[0].role, 'user');
});

test('viewFromSessionState/sessionStateWithView round trip', () => {
  const state = {
    sessionId: 's1',
    messages: [{ role: 'assistant', content: 'x' }],
    toolEvents: [{ type: 'tool' }],
    runEvents: [{ id: 'r1' }],
    capabilityEvents: [],
    runtime: { mode: 'agent' },
    cursor: { entrySeq: 1, runSeq: 2, capabilitySeq: 3 },
    streamCompleted: true,
    subAgents: [{ id: 'a' }],
    subAgentTranscripts: { a: [] },
    completion: null,
    historyLoaded: true
  };
  const view = viewFromSessionState(state);
  assert.equal(view.messages.length, 1);
  const next = sessionStateWithView(state, { ...view, streamCompleted: false });
  assert.equal(next.streamCompleted, false);
  assert.equal(next.historyLoaded, true, 'unrelated state fields are preserved');
  assert.equal(next.cursor.runSeq, 2);
});

test('normalizeSessionMessage maps plan tool calls to plan role', () => {
  const normalized = normalizeSessionMessage({
    role: 'toolCall',
    toolName: 'plan',
    arguments: { title: 't', steps: [{ title: 's1', status: 'done' }] }
  }, tr);
  assert.equal(normalized.role, 'plan');
  assert.equal(normalized.plan.steps[0].status, 'done');
});

test('empty assistant placeholders stay hidden after history replay', () => {
  assert.equal(shouldRenderAssistantMessage({ role: 'assistant', content: '' }, 0, 3, false), false);
  assert.equal(shouldRenderAssistantMessage({ role: 'assistant', content: 'answer' }, 0, 3, false), true);
  assert.equal(shouldRenderAssistantMessage({ role: 'assistant', content: '' }, 2, 3, true), true);
});

test('replayed assistant message merges into its live streaming copy instead of the last one', () => {
  // Live: turn-2 text streamed, tool ran, turn-3 text is streaming.
  let view = {
    ...emptySessionView(),
    messages: [
      { id: 'u1', seq: 1, role: 'user', content: 'hi' },
      { id: 'a1', seq: 2, role: 'assistant', content: '第一部分。' },
      { id: 'tc1', seq: 3, role: 'toolCall', toolName: 'read', toolCallId: 'c1' },
      { id: 'tr1', seq: 4, role: 'toolResult', toolName: 'read', toolCallId: 'c1', summary: 'ok' }
    ]
  };
  view = reduceTranscriptEvent(view, { type: 'assistant_delta', message: { role: 'assistant', content: '第二部分。' } }, tr).view;
  view = reduceToolStatusEvent(view, { tool: 'bash', toolCallId: 'c2', status: 'running', args: { command: 'go test' } }, tr).view;
  view = reduceToolStatusEvent(view, { tool: 'bash', toolCallId: 'c2', status: 'completed', summary: 'ok' }, tr).view;
  view = reduceTranscriptEvent(view, { type: 'assistant_delta', message: { role: 'assistant', content: '总结。' } }, tr).view;

  // SSE/replay delivers the persisted turn-2 message mid-stream: it must
  // merge into its live copy (position 4), never into the streaming tail.
  view = upsertTranscriptMessageInView(view, { id: 'a2', seq: 5, role: 'assistant', content: '第二部分。' });
  assert.equal(view.messages.length, 8);
  assert.equal(view.messages[4].id, 'a2');
  assert.equal(view.messages[4].content, '第二部分。');
  assert.equal(view.messages[7].content, '总结。');

  // Streaming keeps appending to the tail message afterwards.
  view = reduceTranscriptEvent(view, { type: 'assistant_delta', message: { role: 'assistant', content: '完毕。' } }, tr).view;
  assert.equal(view.messages.length, 8);
  assert.equal(view.messages[7].content, '总结。完毕。');
});

test('replayed user message does not duplicate the live optimistic one', () => {
  let view = {
    ...emptySessionView(),
    messages: [{ role: 'user', content: 'hello' }, { role: 'assistant', content: '' }]
  };
  view = upsertTranscriptMessageInView(view, { id: 'u1', seq: 1, role: 'user', content: 'hello' });
  assert.equal(view.messages.length, 2);
  assert.equal(view.messages[0].id, 'u1');
});

test('replay cannot erase a live assistant body with an empty persisted payload', () => {
  let view = emptySessionView();
  view = appendAssistantDeltaToView(view, '已经收到的回答');
  view = upsertTranscriptMessageInView(view, {
    id: 'a1', seq: 2, role: 'assistant', content: '', attachments: [{ kind: 'citation', url: '/a' }]
  });
  assert.equal(view.messages.length, 1);
  assert.equal(view.messages[0].content, '已经收到的回答');
  assert.equal(view.messages[0].attachments.length, 1);
});

test('replay cannot replace a longer live assistant body with a short prefix', () => {
  let view = emptySessionView();
  view = appendAssistantDeltaToView(view, '完整的回答内容');
  view = upsertTranscriptMessageInView(view, {
    id: 'a2', seq: 3, role: 'assistant', content: '完整的'
  });
  assert.equal(view.messages[0].content, '完整的回答内容');
});

test('assistant messages fork only when no tool call or later turn follows', () => {
  const messages = [
    { role: 'user', content: 'hi' },
    { role: 'assistant', content: 'answer', seq: 2 },
    { role: 'user', content: 'next' }
  ];
  assert.equal(canForkAssistantMessage(messages, 1, false), true);
  assert.equal(canForkAssistantMessage(messages, 1, true), false);
  assert.equal(canForkAssistantMessage([
    { role: 'assistant', content: 'answer', seq: 2 },
    { role: 'toolCall', toolName: 'read' }
  ], 0, false), false);
  assert.equal(canForkAssistantMessage([
    { role: 'assistant', content: 'answer', seq: 2 },
    { role: 'assistant', content: 'later', seq: 3 }
  ], 0, false), false);
  assert.equal(canForkAssistantMessage([
    { role: 'assistant', content: 'streaming' }
  ], 0, false), false);
});

test('tool result detail normalizes text and image blocks', () => {
  const detail = normalizeToolResultDetail({
    toolName: 'read',
    contents: [
      { type: 'text', text: '1\thello' },
      { type: 'image', image: { mimeType: 'image/png', data: 'AQID', bytes: 3 } }
    ]
  });
  assert.equal(detail.toolName, 'read');
  assert.equal(detail.content, '1\thello');
  assert.deepEqual(detail.readLines, [{ number: '1', text: 'hello' }]);
  assert.equal(detail.images.length, 1);
  assert.equal(detail.images[0].dataUrl, 'data:image/png;base64,AQID');
  assert.deepEqual(normalizeToolResultDetail(null), { content: '', images: [] });
});

test('replayed tool messages without a live match insert in seq order before the live tail', () => {
  let view = {
    ...emptySessionView(),
    messages: [
      { id: 'u1', seq: 1, role: 'user', content: 'hi' },
      { role: 'assistant', content: 'streaming…' }
    ]
  };
  view = upsertTranscriptMessageInView(view, { id: 'tc9', seq: 9, role: 'toolCall', toolName: 'bash', toolCallId: 'c9' });
  assert.equal(view.messages.length, 3);
  assert.equal(view.messages[1].id, 'tc9');
  assert.equal(view.messages[2].content, 'streaming…');
});

test('thinking and answer deltas stay separate and preserve their order', () => {
  let view = emptySessionView();
  view = appendThinkingDeltaToView(view, 'check ', { runId: 'r1', timestamp: '2026-12-20T00:00:00Z' });
  view = appendThinkingDeltaToView(view, 'files', { runId: 'r1', timestamp: '2026-12-20T00:00:00Z' });
  view = appendAssistantDeltaToView(closeThinkingInView(view, '2026-12-20T00:00:02Z'), 'answer', { runId: 'r1' });
  assert.equal(view.messages.length, 2);
  assert.equal(view.messages[0].role, 'thinking');
  assert.equal(view.messages[0].content, 'check files');
  assert.equal(view.messages[0].completedAt, '2026-12-20T00:00:02Z');
  assert.equal(view.messages[1].role, 'assistant');
  assert.equal(view.messages[1].content, 'answer');
  assert.equal(view.messages[1].runId, 'r1');
});

test('history thinking blocks split by content order and never become blank assistant bubbles', () => {
  const message = {
    id: 'run-assistant-r1:assistant',
    seq: 4,
    role: 'assistant',
    contents: [
      { type: 'thinking', thinking: 'inspect the package' },
      { type: 'text', text: 'final answer' }
    ]
  };
  const parts = normalizeSessionMessages(message, tr);
  assert.equal(parts.length, 2);
  assert.equal(parts[0].role, 'thinking');
  assert.equal(parts[0].id, 'run-assistant-r1:assistant:thinking:0');
  assert.equal(parts[0].content, 'inspect the package');
  assert.equal(parts[1].role, 'assistant');
  assert.equal(parts[1].id, 'run-assistant-r1:assistant');
  assert.equal(parts[1].content, 'final answer');
  assert.equal(shouldRenderAssistantMessage({ id: parts[0].id, role: 'thinking', content: 'inspect the package' }, 1, 1, true), false);
});

test('replaying a thinking-and-answer entry is idempotent', () => {
  const frame = {
    type: 'message',
    runId: 'r1',
    message: {
      id: 'run-assistant-r1:assistant',
      seq: 9, role: 'assistant',
      contents: [{ type: 'thinking', thinking: 'reason' }, { type: 'text', text: 'answer' }]
    }
  };
  let view = emptySessionView();
  ({ view } = reduceTranscriptEvent(view, frame, tr));
  assert.equal(view.messages.length, 2);
  const first = view;
  ({ view } = reduceTranscriptEvent(view, frame, tr));
  assert.equal(view, first);
});

test('history snapshot merges live thinking and answer without duplicating them', () => {
  const loaded = normalizeSessionMessages({
    id: 'run-assistant-r1:assistant',
    seq: 5,
    role: 'assistant',
    contents: [{ type: 'thinking', thinking: 'live reasoning' }, { type: 'text', text: 'live answer' }]
  }, tr);
  const current = [
    { role: 'thinking', content: 'live reasoning', runId: 'r1' },
    { role: 'assistant', content: 'live answer', runId: 'r1' }
  ];
  const merged = mergeLoadedSessionMessages(loaded, current);
  assert.equal(merged.length, 2);
  assert.equal(merged[0].role, 'thinking');
  assert.equal(merged[1].role, 'assistant');
  assert.equal(merged[1].id, 'run-assistant-r1:assistant');
});

test('streamed deltas never bleed into another run', () => {
  let view = { ...emptySessionView(), messages: [
    { role: 'assistant', content: 'first run', runId: 'r1' },
    { role: 'thinking', content: 'first thought', runId: 'r1' }
  ] };
  view = appendAssistantDeltaToView(view, ' next', { runId: 'r2' });
  assert.equal(view.messages.length, 3);
  assert.equal(view.messages[2].content, ' next');
  assert.equal(view.messages[2].runId, 'r2');
  assert.equal(view.messages[0].content, 'first run');
});

test('sub-agent thinking stays in its own transcript', () => {
  let view = emptySessionView();
  ({ view } = reduceTranscriptEvent(view, {
    type: 'thinking_delta',
    runId: 'r1',
    message: { role: 'assistant', agentId: 'a1', content: 'child reasoning' }
  }, tr));
  assert.equal(view.messages.length, 0);
  assert.equal(view.subAgents.length, 1);
  assert.equal(view.subAgentTranscripts.a1[0].role, 'thinking');
  assert.equal(view.subAgentTranscripts.a1[0].content, 'child reasoning');
});

test('moreForSeq projections acknowledge the entry only after the final frame', () => {
  let view = emptySessionView();
  const first = {
    type: 'message',
    moreForSeq: true,
    message: {
      id: 'run-assistant-r1:assistant',
      seq: 7,
      role: 'assistant',
      contents: [
        { type: 'thinking', thinking: 'look up the file' },
        { type: 'text', text: 'answer' }
      ]
    }
  };
  const last = {
    type: 'message',
    message: { id: 'tc1', seq: 7, role: 'toolCall', toolName: 'read', toolCallId: 'c1', arguments: { path: 'x' } }
  };
  ({ view } = reduceTranscriptEvent(view, first, tr));
  assert.equal(view.cursor.entrySeq, 0, 'first projection must not acknowledge the shared entry seq');
  ({ view } = reduceTranscriptEvent(view, last, tr));
  assert.equal(view.cursor.entrySeq, 7, 'final projection acknowledges the entry');

  const complete = view;
  ({ view } = reduceTranscriptEvent(view, first, tr));
  assert.equal(view, complete, 'replaying the first projection must not duplicate its reasoning or answer');
  ({ view } = reduceTranscriptEvent(view, last, tr));
  assert.equal(view, complete, 'replaying the final tool projection must remain idempotent');
});

test('closeThinkingInView closes only the open tail once', () => {
  const finished = { role: 'thinking', content: 'first', completedAt: '2026-12-20T00:00:01Z' };
  const open = { role: 'thinking', content: 'second' };
  let view = { ...emptySessionView(), messages: [finished, open] };
  view = closeThinkingInView(view, '2026-12-20T00:00:03Z');
  assert.equal(view.messages[0], finished, 'a finished segment must not be rewritten');
  assert.equal(view.messages[1].completedAt, '2026-12-20T00:00:03Z');
  const closed = view;
  view = closeThinkingInView(view, '2026-12-20T00:00:04Z');
  assert.equal(view, closed, 'a closed tail must not be rewritten again');
  view = appendAssistantDeltaToView({ ...view, messages: [closeThinkingInView(view, '').messages[0], { role: 'assistant', content: 'body' }] }, ' more', { runId: 'r1' });
  assert.equal(closeThinkingInView(view, '2026-12-20T00:00:05Z'), view, 'an answer tail cannot re-close earlier reasoning');
});

test('live merge never crosses a user turn or a different persisted id', () => {
  const loaded = [
    { id: 'a1', role: 'assistant', content: 'same answer' },
    { id: 'u2', role: 'user', content: 'next question' }
  ];
  const merged = mergeLoadedSessionMessages(loaded, [{ role: 'assistant', content: 'same answer' }]);
  assert.equal(merged.length, 3, 'new-turn text must not fold back into the previous answer');
  assert.equal(merged[2].content, 'same answer');

  const another = mergeLoadedSessionMessages(
    [{ id: 'a1', role: 'assistant', content: 'same answer' }],
    [{ id: 'a2', role: 'assistant', content: 'same answer' }]
  );
  assert.equal(another.length, 2, 'two different persisted ids stay separate');
});

test('stream deltas respect message id and run boundaries', () => {
  let view = {
    ...emptySessionView(),
    messages: [{ id: 'a1', role: 'assistant', content: 'first', runId: 'r1' }]
  };
  view = appendAssistantDeltaToView(view, ' tail', { runId: 'r1', messageId: 'a1' });
  assert.equal(view.messages.length, 1, 'same id and run keeps appending');
  assert.equal(view.messages[0].content, 'first tail');

  view = appendAssistantDeltaToView(view, ' other', { runId: 'r2', messageId: 'a1' });
  assert.equal(view.messages.length, 2, 'a new run starts a new segment');
  assert.equal(view.messages[1].content, ' other');

  view = appendAssistantDeltaToView(view, ' next', { runId: 'r2', messageId: 'a2' });
  assert.equal(view.messages.length, 3, 'a different persisted id starts a new segment');
  assert.equal(view.messages[2].id, 'a2');
});

test('assistant content blocks do not duplicate the last answer or attachments', () => {
  const message = {
    id: 'run-assistant-r1:assistant',
    seq: 4,
    role: 'assistant',
    content: 'AB',
    contents: [
      { type: 'text', text: 'A' },
      { type: 'thinking', thinking: 'reason' },
      { type: 'text', text: 'B' },
      { type: 'image', image: { data: 'aGVsbG8=', mimeType: 'image/png', bytes: 5 } }
    ],
    attachments: [{ kind: 'file', providerRef: 'file_1', name: 'report.md' }]
  };
  const parts = normalizeSessionMessages(message, tr);
  const answers = parts.filter((part) => part.role === 'assistant');
  assert.deepEqual(parts.map((part) => part.content), ['A', 'reason', 'B']);
  assert.equal(answers.length, 2);
  assert.equal(answers[0].images.length, 0, 'earlier text segment must not repeat images');
  assert.equal(answers[1].images.length, 1);
  assert.equal(answers[0].attachments.length, 0, 'earlier text segment must not repeat attachments');
  assert.equal(answers[1].attachments.length, 1);

  const historyLine = normalizeSessionMessages({ ...message, content: 'A\nB' }, tr);
  assert.deepEqual(historyLine.map((part) => part.content), ['A', 'reason', 'B']);
});

test('a reasoning-only entry keeps its attachments on the trailing assistant segment', () => {
  const parts = normalizeSessionMessages({
    id: 'run-assistant-r2:assistant',
    seq: 6,
    role: 'assistant',
    contents: [{ type: 'thinking', thinking: 'reason' }],
    attachments: [{ kind: 'file', providerRef: 'file_2', name: 'out.md' }]
  }, tr);
  assert.equal(parts.length, 2);
  assert.equal(parts[0].role, 'thinking');
  assert.equal(parts[1].role, 'assistant');
  assert.equal(parts[1].attachments.length, 1);
});

test('REST merge keeps live timing and the stable stream key', () => {
  const loaded = [{ id: 'a1', role: 'assistant', content: 'partial' }];
  const live = [{ id: 'a1', role: 'assistant', content: 'partial answer', startedAt: '2026-12-20T00:00:00Z', streamKey: 'assistant:r1::t:0' }];
  const merged = mergeLoadedSessionMessages(loaded, live);
  assert.equal(merged[0].content, 'partial answer');
  assert.equal(merged[0].startedAt, '2026-12-20T00:00:00Z');
  assert.equal(merged[0].streamKey, 'assistant:r1::t:0');
});

test('equal REST content still keeps live timing and the stable stream key', () => {
  const loaded = [{ id: 'a1', seq: 4, role: 'assistant', content: 'same answer' }];
  const live = [{
    id: 'a1',
    role: 'assistant',
    content: 'same answer',
    startedAt: '2026-12-20T00:00:00Z',
    completedAt: '2026-12-20T00:00:02Z',
    streamKey: 'assistant:r1::t:0'
  }];
  const merged = mergeLoadedSessionMessages(loaded, live);
  assert.equal(merged[0].id, 'a1');
  assert.equal(merged[0].seq, 4);
  assert.equal(merged[0].content, 'same answer');
  assert.equal(merged[0].startedAt, '2026-12-20T00:00:00Z');
  assert.equal(merged[0].completedAt, '2026-12-20T00:00:02Z');
  assert.equal(merged[0].streamKey, 'assistant:r1::t:0');

  const liveOnly = mergeLoadedSessionMessages(
    [{ role: 'assistant', content: 'same answer' }],
    [{ role: 'assistant', content: 'same answer', startedAt: '2026-12-20T00:00:00Z', streamKey: 'assistant:r1::t:1' }]
  );
  assert.equal(liveOnly.length, 1);
  assert.equal(liveOnly[0].startedAt, '2026-12-20T00:00:00Z');
  assert.equal(liveOnly[0].streamKey, 'assistant:r1::t:1');
});

test('a final projection without displayable content still advances the entry cursor', () => {
  let view = emptySessionView();
  ({ view } = reduceTranscriptEvent(view, {
    type: 'message',
    message: { id: 'plan-result', seq: 8, role: 'toolResult', toolName: 'plan', summary: '' }
  }, tr));
  assert.equal(view.messages.length, 0);
  assert.equal(view.cursor.entrySeq, 8);
});
