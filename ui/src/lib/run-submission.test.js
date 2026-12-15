import assert from 'node:assert/strict';
import test from 'node:test';

import { ApiError } from './api.js';
import { isSubmissionTransportUnknown, submitRunWithReconcile, waitForReconcileDelay } from './run-submission.js';

function mockFetch(t, implementation) {
  const original = globalThis.fetch;
  globalThis.fetch = implementation;
  t.after(() => { globalThis.fetch = original; });
}

test('submitRunWithReconcile retries transport failures with the same body and key', async (t) => {
  const calls = [];
  mockFetch(t, async (path, options) => {
    calls.push({ path, options });
    if (calls.length < 3) throw new TypeError('offline');
    return new Response(JSON.stringify({ runId: 'run_1' }), {
      status: 202,
      headers: { 'Content-Type': 'application/json' }
    });
  });

  const result = await submitRunWithReconcile('/api/sessions/s1/runs', { message: 'hi' }, {
    headers: { 'Idempotency-Key': 'key_1' },
    wait: async () => {}
  });

  assert.equal(result.runId, 'run_1');
  assert.equal(calls.length, 3);
  for (const call of calls) {
    assert.equal(call.path, '/api/sessions/s1/runs');
    assert.equal(new Headers(call.options.headers).get('idempotency-key'), 'key_1');
    assert.deepEqual(JSON.parse(call.options.body), { message: 'hi' });
  }
});

test('submitRunWithReconcile does not retry definitive server errors', async (t) => {
  let calls = 0;
  mockFetch(t, async () => {
    calls += 1;
    return new Response(JSON.stringify({
      error: { message: 'Session is busy', code: 'session_run_active', retryable: false }
    }), {
      status: 409,
      headers: { 'Content-Type': 'application/json' }
    });
  });

  await assert.rejects(submitRunWithReconcile('/api/sessions/s1/runs', { message: 'hi' }, {
    wait: async () => {}
  }), (error) => {
    assert.ok(error instanceof ApiError);
    assert.equal(error.code, 'session_run_active');
    return true;
  });
  assert.equal(calls, 1);
});

test('submitRunWithReconcile reports exhausted transport failures as submission_unknown', async (t) => {
  let calls = 0;
  mockFetch(t, async () => {
    calls += 1;
    throw new TypeError('offline');
  });

  await assert.rejects(submitRunWithReconcile('/api/sessions/s1/runs', { message: 'hi' }, {
    wait: async () => {}
  }), (error) => {
    assert.ok(error instanceof ApiError);
    assert.equal(error.code, 'submission_unknown');
    assert.equal(error.retryMode, 'reconcile');
    assert.equal(error.retryable, true);
    return true;
  });
  assert.equal(calls, 3);
});

test('submitRunWithReconcile stops when the caller aborts', async (t) => {
  const controller = new AbortController();
  mockFetch(t, async (_path, options) => {
    controller.abort(new DOMException('cancelled', 'AbortError'));
    throw options.signal.reason;
  });

  await assert.rejects(submitRunWithReconcile('/api/sessions/s1/runs', { message: 'hi' }, {
    signal: controller.signal,
    wait: async () => {}
  }), (error) => error?.name === 'AbortError');
});

test('transport classification only retries ambiguous failures', () => {
  assert.equal(isSubmissionTransportUnknown(null), false);
  assert.equal(isSubmissionTransportUnknown({ name: 'AbortError' }), false);
  assert.equal(isSubmissionTransportUnknown({ name: 'TimeoutError' }), true);
  assert.equal(isSubmissionTransportUnknown({ code: 'network_error' }), true);
  assert.equal(isSubmissionTransportUnknown({ retryable: true, failureClass: 'transient' }), true);
  assert.equal(isSubmissionTransportUnknown({ retryable: false, failureClass: 'validation' }), false);
});

test('waitForReconcileDelay rejects when aborted', async () => {
  const controller = new AbortController();
  const waiting = waitForReconcileDelay(1000, controller.signal);
  controller.abort();
  await assert.rejects(waiting, (error) => error?.name === 'AbortError');
});
