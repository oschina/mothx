import assert from 'node:assert/strict';
import test from 'node:test';

import { applyRunSnapshot, waitForRunCompletion } from './run-completion.js';
import {
  getSessionState,
  removeSessionState,
  updateSessionState
} from './session-runs.js';
import { sessionStateWithView, viewFromSessionState } from './session-view.js';

test('waitForRunCompletion resolves immediately when the local stream completed', async () => {
  let calls = 0;
  await waitForRunCompletion('run-local', undefined, {
    getState: () => ({ streamCompleted: true }),
    requestRun: async () => {
      calls += 1;
      return {};
    }
  });
  assert.equal(calls, 0);
});

test('waitForRunCompletion keeps reconciling a long-running run until it converges', async () => {
  let status = 'running';
  let polling = 0;
  const finished = waitForRunCompletion('run-long', undefined, {
    initialPollIntervalMs: 1,
    maxPollIntervalMs: 2,
    getState: () => ({ completion: { status: status === 'completed' ? 'completed' : 'running', runId: 'r1' }, currentRunId: 'r1' }),
    requestRun: async () => {
      polling += 1;
      if (polling >= 6) status = 'completed';
      return { status: polling >= 6 ? 'completed' : 'running' };
    },
    applyRunSnapshot: () => true
  });
  await finished;
  assert.equal(polling, 6);
});

test('waitForRunCompletion stops polling on abort', async () => {
  const controller = new AbortController();
  let calls = 0;
  const pending = waitForRunCompletion('run-abort', controller.signal, {
    initialPollIntervalMs: 5,
    maxPollIntervalMs: 5,
    getState: () => ({ completion: { status: 'running', runId: 'r1' }, currentRunId: 'r1' }),
    requestRun: async () => {
      calls += 1;
      controller.abort();
      return { status: 'running' };
    }
  });
  await pending;
  assert.equal(calls, 1);
});

test('applyRunSnapshot projects a terminal snapshot into the run view', (t) => {
  const id = 'run-snapshot-state';
  removeSessionState(id);
  t.after(() => removeSessionState(id));
  updateSessionState(id, (state) => ({ ...state, currentRunId: 'run-1' }));

  const terminal = applyRunSnapshot(id, {
    status: 'failed',
    error: { message: 'boom' },
    lastEventSeq: 9,
    intentId: 'intent-1',
    attempt: 2
  }, 'run-1', (sessionId, reduce) => {
    updateSessionState(sessionId, (state) => sessionStateWithView(state, reduce(viewFromSessionState(state)).view));
  });

  assert.equal(terminal, true);
  const state = getSessionState(id);
  assert.equal(state.lastError?.message || state.lastError?.detail || '', 'boom');
  assert.equal(state.runEvents.length, 1);
  assert.equal(state.runEvents[0].eventType, 'failed');
  assert.equal(state.runEvents[0].intentId, 'intent-1');
});
