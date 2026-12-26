import assert from 'node:assert/strict';
import test from 'node:test';

import { createChatRunController } from './chat-run-controller.js';
import {
  getSessionState,
  registerCompletion,
  removeSessionState,
  updateSessionState
} from './session-runs.js';
import { isContextCompacting, sessionStateWithView, viewFromSessionState } from './session-view.js';

function applyViewReducer(id, reduce) {
  let effects = {};
  updateSessionState(id, (state) => {
    const result = reduce(viewFromSessionState(state));
    effects = result.effects || {};
    return sessionStateWithView(state, result.view);
  });
  return { effects };
}

function makeController(t, overrides = {}) {
  const sessionId = 'run-controller-test';
  removeSessionState(sessionId);
  t.after(() => removeSessionState(sessionId));
  let lifecycle = 0;
  const calls = {
    allocated: [],
    errors: [],
    notices: [],
    runtimeLoads: [],
    reloadedMessages: [],
    subAgents: [],
    stoppedSubmitting: [],
    retrySubmitting: [],
    displayModes: [],
    sessionCreated: 0
  };
  const state = {
    sessionID: sessionId,
    runtime: null,
    runID: '',
    intentID: '',
    optimisticRunEventID: '',
    prompt: 'hello',
    pendingAttachments: [],
    apiEnabled: true,
    selectedModelSupportsImages: false,
    isNewSession: false,
    selectedModelID: 'm1',
    providerID: 'p1',
    newSessionMode: 'agent',
    selectedTeamID: '',
    selectedTeamInvalid: false,
    activeSkills: [],
    visibleSessionTools: { browser: true },
    workDir: '/repo',
    activeSession: { mode: 'agent' },
    activeSessionWorkDir: '/repo',
    runtimeMode: 'agent',
    messagesLength: 1,
    busy: false,
    canStop: false,
    stopSubmitting: false,
    retrySubmitting: false,
    persistentRunError: null
  };
  const deps = {
    tr: () => (key) => key,
    getState: () => state,
    getRunLifecycle: () => lifecycle,
    bumpRunLifecycle: () => ++lifecycle,
    allocateSession: (id) => { calls.allocated.push(id); },
    applyViewReducer,
    loadRuntime: async (id, version) => { calls.runtimeLoads.push([id, version]); },
    loadSessionMessages: async (id, version) => { calls.reloadedMessages.push([id, version]); },
    loadSubAgents: async (id) => { calls.subAgents.push(id); },
    scrollChatToBottom: () => {},
    clearComposerInput: () => {
      state.prompt = '';
      state.pendingAttachments = [];
    },
    setSessionCreated: () => { calls.sessionCreated += 1; },
    setRuntimeDisplayMode: (mode) => { calls.displayModes.push(mode); },
    setStopSubmitting: (flag) => { calls.stoppedSubmitting.push(flag); },
    setRetrySubmitting: (flag) => { calls.retrySubmitting.push(flag); },
    setError: (err) => { calls.errors.push(err); },
    setNotice: (notice) => { calls.notices.push(notice); },
    upsertSession: () => {},
    refreshSessions: async () => {},
    refreshStatsSummary: async () => {},
    getSessionRuntime: async (id) => ({ sessionId: id, displayMode: 'code', execution: { running: false } }),
    moveSessionTools: () => {},
    waitForCompletion: async () => {},
    ...overrides
  };
  return { controller: createChatRunController(deps), state, calls, sessionId };
}

test('oversized encoded requests keep the draft and do not allocate a session', async (t) => {
  const { controller, state, calls } = makeController(t);
  state.sessionID = '';
  state.isNewSession = true;
  state.maxRunRequestBytes = 512;
  state.prompt = '字'.repeat(170);
  state.pendingAttachments = [{ kind: 'file', filename: 'clip.mp4', dataUrl: 'data:video/mp4;base64,AA==' }];
  await controller.sendPrompt();
  assert.deepEqual(calls.errors, ['chat.error.requestTooLarge']);
  assert.equal(calls.allocated.length, 0);
  assert.equal(state.prompt.length, 170);
  assert.equal(state.pendingAttachments.length, 1);
});

test('media submissions leave input capabilities to the selected provider and model', async (t) => {
  const { controller, state } = makeController(t);
  const originalFetch = globalThis.fetch;
  t.after(() => { globalThis.fetch = originalFetch; });
  const payloads = [];
  globalThis.fetch = async (url, options) => {
    payloads.push(JSON.parse(options.body));
    return Response.json({ command: true, message: 'ok' });
  };
  for (const model of ['vision', 'omni']) {
    state.selectedModelID = model;
    state.providerID = 'custom';
    state.pendingAttachments = [{ kind: 'file', filename: 'clip.mp4', mediaType: 'video/mp4', dataUrl: 'data:video/mp4;base64,AA==' }];
    await controller.sendPrompt();
  }
  assert.deepEqual(payloads.map((payload) => payload.model), ['vision', 'omni']);
  for (const payload of payloads) {
    assert.equal(payload.provider, 'custom');
    assert.equal(payload.attachments[0].filename, 'clip.mp4');
    assert.equal('preprocessMedia' in payload, false);
  }
});

test('endless toggle refreshes runtime without submitting the draft or attachments', async (t) => {
  const { controller, state, calls } = makeController(t, { clearComposerInput: () => assert.fail('cleared draft') });
  state.pendingAttachments = [{ kind: 'image', filename: 'draft.png' }];
  const originalFetch = globalThis.fetch;
  t.after(() => { globalThis.fetch = originalFetch; });
  const payloads = [];
  globalThis.fetch = async (_, options) => {
    payloads.push(JSON.parse(options.body));
    return Response.json({ command: true });
  };
  await controller.setEndless(true);
  await controller.setEndless(false);
  assert.deepEqual(payloads.map(payload => payload.message), ['/endless on', '/endless off']);
  assert.deepEqual(payloads.map(payload => payload.attachments), [[], []]);
  assert.equal(calls.runtimeLoads.length, 2);
});

test('manual compaction is visible while the command is pending', async (t) => {
  const { controller, state, sessionId } = makeController(t);
  state.prompt = '/compact';
  const originalFetch = globalThis.fetch;
  t.after(() => { globalThis.fetch = originalFetch; });
  let finish;
  globalThis.fetch = () => new Promise((resolve) => {
    finish = () => resolve(Response.json({ command: true, message: 'Context compacted.' }));
  });
  const request = controller.sendPrompt();
  const pending = getSessionState(sessionId);
  assert.equal(isContextCompacting(pending, pending.optimisticRunEventID), true);
  finish();
  await request;
  assert.equal(isContextCompacting(getSessionState(sessionId), pending.optimisticRunEventID), false);
});

test('sendPrompt guards double submit while session allocation is in flight', async (t) => {
  const { controller, state, calls, sessionId } = makeController(t, {
    allocateSession: (id) => { state.sessionID = id; }
  });
  state.sessionID = '';
  state.isNewSession = true;
  state.workDir = '/repo';
  state.newSessionEndless = true;
  let resolveAllocation;
  const callsByUrl = [];
  const originalFetch = globalThis.fetch;
  globalThis.fetch = async (url, options) => {
    callsByUrl.push([url, options]);
    if (url === '/api/session-id') {
      return new Promise((resolve) => {
        resolveAllocation = () => resolve(new Response(JSON.stringify({ sessionId }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' }
        }));
      });
    }
    if (String(url).endsWith('/runs')) {
      return new Response(JSON.stringify({ runId: 'run-1', intentId: 'intent-1', status: 'queued' }), {
        status: 202,
        headers: { 'Content-Type': 'application/json' }
      });
    }
    return new Response(JSON.stringify({}), {
      status: 200,
      headers: { 'Content-Type': 'application/json' }
    });
  };
  t.after(() => { globalThis.fetch = originalFetch; });

  const first = controller.sendPrompt();
  const second = controller.sendPrompt();
  await new Promise((resolve) => setTimeout(resolve, 0));
  assert.equal(callsByUrl.filter(([url]) => url === '/api/session-id').length, 1);
  resolveAllocation();
  await Promise.all([first, second]);

  assert.equal(callsByUrl.filter(([url]) => url === '/api/session-id').length, 1);
  assert.equal(callsByUrl.filter(([url]) => String(url).endsWith('/runs')).length, 1);
  const runCall = callsByUrl.find(([url]) => String(url).endsWith('/runs'));
  assert.equal(JSON.parse(runCall[1].body).mode, 'agent');
  assert.equal(JSON.parse(runCall[1].body).endless, true);
  assert.equal(state.prompt, '');
  assert.equal(getSessionState(sessionId).completion, null);
  assert.equal(calls.sessionCreated, 1);
});

async function captureNewSessionRunBody(t, newSessionMode) {
  const { controller, state, sessionId } = makeController(t);
  state.sessionID = '';
  state.isNewSession = true;
  state.newSessionMode = newSessionMode;
  const bodies = [];
  const originalFetch = globalThis.fetch;
  globalThis.fetch = async (url, options) => {
    if (url === '/api/session-id') {
      return new Response(JSON.stringify({ sessionId }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' }
      });
    }
    if (String(url).endsWith('/runs')) {
      bodies.push(JSON.parse(options.body));
      return new Response(JSON.stringify({ runId: 'run-1', intentId: 'intent-1', status: 'queued' }), {
        status: 202,
        headers: { 'Content-Type': 'application/json' }
      });
    }
    return new Response(JSON.stringify({}), {
      status: 200,
      headers: { 'Content-Type': 'application/json' }
    });
  };
  try {
    await controller.sendPrompt();
  } finally {
    globalThis.fetch = originalFetch;
  }
  assert.equal(bodies.length, 1);
  return bodies[0];
}

test('new session without an explicit mode omits the run mode', async (t) => {
  const body = await captureNewSessionRunBody(t, '');
  assert.equal('mode' in body, false);
});

test('new session preserves an explicitly selected yolo mode', async (t) => {
  const body = await captureNewSessionRunBody(t, 'yolo');
  assert.equal(body.mode, 'yolo');
});

test('a failed stop request does not abort the local active completion', async (t) => {
  const { controller, state, calls, sessionId } = makeController(t);
  const stopController = new AbortController();
  registerCompletion(sessionId, stopController, { idempotencyKey: 'k1' });
  state.canStop = true;
  state.runtime = { activeRun: { runId: 'run-1', status: 'running' } };
  const originalFetch = globalThis.fetch;
  globalThis.fetch = async () => new Response(JSON.stringify({
    error: { message: 'stop failed', code: 'internal_error' }
  }), {
    status: 500,
    headers: { 'Content-Type': 'application/json' }
  });
  t.after(() => { globalThis.fetch = originalFetch; });

  await controller.stop();

  assert.deepEqual(calls.stoppedSubmitting, [true, false]);
  assert.equal(calls.errors.length, 1);
  assert.notEqual(getSessionState(sessionId).completion, null);
  assert.equal(stopController.signal.aborted, false);
  assert.deepEqual(calls.runtimeLoads, [[sessionId, calls.runtimeLoads[0][1]]]);
});

test('stop marks cancelling and reconciles the runtime snapshot after acceptance', async (t) => {
  const { controller, state, calls, sessionId } = makeController(t);
  state.canStop = true;
  state.runtime = { activeRun: { runId: 'run-1', status: 'running' } };
  const putUrls = [];
  const originalFetch = globalThis.fetch;
  globalThis.fetch = async (url) => {
    putUrls.push(String(url));
    return new Response(JSON.stringify({}), {
      status: 200,
      headers: { 'Content-Type': 'application/json' }
    });
  };
  t.after(() => { globalThis.fetch = originalFetch; });

  await controller.stop();

  assert.deepEqual(putUrls, [`/api/sessions/${sessionId}/stop`]);
  assert.equal(calls.notices.length, 1);
  assert.deepEqual(calls.displayModes, ['code']);
  assert.equal(getSessionState(sessionId).runtime.displayMode, 'code');
  assert.deepEqual(calls.stoppedSubmitting, [true, false]);
});
