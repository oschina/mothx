import assert from 'node:assert/strict';
import test from 'node:test';

import { createChatHistoryController } from './chat-history-controller.js';
import {
  getSessionState,
  removeSessionState,
  updateSessionState
} from './session-runs.js';

function makeController(overrides = {}) {
  const calls = {
    latest: [],
    before: [],
    runEvents: [],
    capabilityEvents: [],
    runtime: [],
    restored: [],
    marked: [],
    errors: [],
    scrollAdjusted: [],
    sessionCreated: 0
  };
  let loadError = null;
  const scrollEl = { scrollHeight: 1000, scrollTop: 100 };
  const deps = {
    currentSession: () => 'history-s1',
    runLifecycle: () => 1,
    tr: () => (key) => key,
    loadLatest: async (id, limit) => {
      calls.latest.push([id, limit]);
      return {
        messages: [
          { id: 'm1', seq: 1, role: 'user', content: 'old' },
          { id: 'm2', seq: 2, role: 'assistant', content: 'reply' }
        ],
        hasMore: true
      };
    },
    loadBefore: async (id, before, limit) => {
      calls.before.push([id, before, limit]);
      return {
        messages: [
          { id: 'm0', seq: 1, role: 'user', content: 'older' },
          { id: 'm2', seq: 2, role: 'assistant', content: 'old' }
        ],
        hasMore: false
      };
    },
    loadRunEvents: async (id) => {
      calls.runEvents.push(id);
      return [];
    },
    loadCapabilityEvents: async (id) => {
      calls.capabilityEvents.push(id);
      return [];
    },
    loadRuntime: async (id, lifecycle) => {
      calls.runtime.push([id, lifecycle]);
    },
    getState: (id) => getSessionState(id),
    restoreScroll: async (id) => {
      calls.restored.push(id);
    },
    markAutoLoad: (id) => {
      calls.marked.push(id);
    },
    setLoadError: (err) => {
      loadError = err;
      calls.errors.push(err);
    },
    onLoadingStart: () => {},
    scrollElement: () => scrollEl,
    nextTick: async () => {
      scrollEl.scrollHeight = 1200;
    },
    onScrollAdjusted: (top) => {
      calls.scrollAdjusted.push(top);
    },
    setSessionCreated: () => {
      calls.sessionCreated += 1;
    },
    ...overrides
  };
  const controller = createChatHistoryController(deps);
  return { controller, calls, scrollEl, getLoadError: () => loadError };
}

test('loadSessionMessages loads transcript, events, runtime, and marks history ready', async (t) => {
  const id = 'history-s1';
  removeSessionState(id);
  t.after(() => removeSessionState(id));
  updateSessionState(id, (state) => ({
    ...state,
    messages: [{ role: 'user', content: 'pending' }]
  }));
  const { controller, calls, getLoadError } = makeController();

  await controller.loadSessionMessages(id, 1);

  const state = getSessionState(id);
  assert.equal(state.historyLoaded, true);
  assert.deepEqual(calls.latest, [[id, 50]]);
  assert.deepEqual(calls.runEvents, [id]);
  assert.deepEqual(calls.capabilityEvents, [id]);
  assert.deepEqual(calls.runtime, [[id, 1]]);
  assert.deepEqual(calls.restored, [id]);
  assert.deepEqual(calls.marked, [id]);
  assert.equal(calls.sessionCreated, 1);
  assert.equal(getLoadError(), null);
  assert.equal(state.cursor.entrySeq, 2);
  assert.ok(state.messages.some((message) => message.id === 'm1'));
  assert.ok(state.messages.some((message) => message.role === 'user' && message.content === 'pending'));
});

test('history load advances the entry cursor without acknowledging an in-flight projection', async (t) => {
  const id = 'history-half-frame';
  removeSessionState(id);
  t.after(() => removeSessionState(id));
  updateSessionState(id, (state) => ({
    ...state,
    cursor: { ...state.cursor, entrySeq: 5 }
  }));
  let injected = false;
  const { controller } = makeController({
    currentSession: () => id,
    loadRunEvents: async () => {
      if (!injected) {
        injected = true;
        // A following moreForSeq projection may already be rendered, but its
        // shared entry seq is not acknowledged until the final projection.
        updateSessionState(id, (state) => ({
          ...state,
          messages: [...state.messages, { id: 'half-frame', seq: 9, role: 'toolCall', toolName: 'read', toolCallId: 'c1' }]
        }));
      }
      return [];
    }
  });

  await controller.loadSessionMessages(id, 1);

  const state = getSessionState(id);
  assert.equal(state.cursor.entrySeq, 5, 'the confirmed cursor wins over an unconfirmed half-frame seq');
  assert.ok(state.messages.some((message) => message.id === 'm2'));
});

test('invalidate drops an in-flight history load without applying stale data', async (t) => {
  const id = 'history-stale';
  removeSessionState(id);
  t.after(() => removeSessionState(id));
  let resolveLatest;
  const { controller, calls } = makeController({
    currentSession: () => id,
    loadLatest: () => new Promise((resolve) => { resolveLatest = resolve; })
  });

  const pending = controller.loadSessionMessages(id, 1);
  controller.invalidate();
  resolveLatest({ messages: [{ id: 'm1', seq: 1, role: 'user', content: 'stale' }], hasMore: false });
  await pending;

  const state = getSessionState(id);
  assert.equal(state.historyLoaded, false);
  assert.equal(state.messages.length, 0);
  assert.deepEqual(calls.runtime, []);
  assert.equal(calls.sessionCreated, 0);
});

test('loadMoreHistory prepends older unique entries while preserving scroll offset', async (t) => {
  const id = 'history-page';
  removeSessionState(id);
  t.after(() => removeSessionState(id));
  updateSessionState(id, (state) => ({
    ...state,
    messages: [
      { id: 'm2', seq: 2, role: 'assistant', content: 'old' },
      { id: 'm3', seq: 3, role: 'user', content: 'new' }
    ],
    earliestSeq: 2,
    hasMore: true,
    historyLoaded: true
  }));
  const { controller, calls, scrollEl } = makeController({ currentSession: () => id });

  await controller.loadMoreHistory();

  const state = getSessionState(id);
  assert.deepEqual(calls.before, [[id, 2, 50]]);
  assert.equal(state.earliestSeq, 1);
  assert.equal(state.hasMore, false);
  assert.equal(state.messages[0].id, 'm0');
  assert.equal(state.messages.length, 3);
  assert.equal(scrollEl.scrollTop, 300);
  assert.deepEqual(calls.scrollAdjusted, [300]);
  assert.equal(state.loading, false);
});

test('history load failures surface a normalized error and leave history unloaded', async (t) => {
  const id = 'history-error';
  removeSessionState(id);
  t.after(() => removeSessionState(id));
  const { controller, getLoadError } = makeController({
    currentSession: () => id,
    loadLatest: async () => { throw new Error('offline'); }
  });

  await controller.loadSessionMessages(id, 1);

  assert.equal(getSessionState(id).historyLoaded, false);
  assert.equal(getLoadError()?.message, 'offline');
});
