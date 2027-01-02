// Canonical run-state convergence helpers shared by the ChatPane and tests.
//
// waitForRunCompletion uses local stream events for responsiveness and then
// reconciles against the durable Run snapshot after WS/SSE loss. Long-running
// tasks are normal: an unconfirmed reconcile never fabricates a failed
// terminal state. Polling backs off and keeps following the durable Run until
// a terminal event/snapshot lands or the user cancels.

import { request } from './api.js';
import { getSessionState, markCompletion } from './session-runs.js';
import { eventBelongsToActiveRun } from './session-runs.js';
import { reduceRunEvent } from './session-view.js';
import { normalizeErrorInfo } from './run-error.js';
import { completeTaskNotification } from './task-notifications.js';

export function applyRunSnapshot(sessionID, snapshot, runId, applyViewReducer) {
  if (!snapshot || !runId) return false;
  if (!eventBelongsToActiveRun(getSessionState(sessionID), runId)) return false;
  const status = String(snapshot.status || '').toLowerCase();
  const terminal = ['completed', 'failed', 'incomplete', 'cancelled', 'canceled', 'timed_out', 'expired'].includes(status);
  const retrying = snapshot.progress && String(snapshot.progress.state || 'retrying') === 'retrying';
  const eventType = terminal
    ? (status === 'completed' ? 'finished' : status === 'canceled' ? 'canceled' : status)
    : retrying ? 'run_retrying' : 'status';
  const data = {
    ...(snapshot.progress ? { retry: snapshot.progress, progress: snapshot.progress } : {}),
    ...(snapshot.errorInfo ? { errorInfo: snapshot.errorInfo } : {}),
    ...(snapshot.error ? { error: snapshot.error } : {}),
    intentId: snapshot.intentId || '',
    attempt: snapshot.attempt || 0,
    retryOf: snapshot.retryOf || ''
  };
  applyViewReducer?.(sessionID, (view) => ({
    view: reduceRunEvent(view, {
      id: `run-snapshot-${runId}-${snapshot.lastEventSeq || status}`,
      runId,
      intentId: snapshot.intentId || '',
      attempt: snapshot.attempt || 0,
      eventType,
      status: snapshot.status || '',
      seq: snapshot.lastEventSeq || 0,
      data
    })
  }));
  if (terminal) {
    const terminalError = normalizeErrorInfo(snapshot.errorInfo || snapshot.error);
    markCompletion(sessionID, status === 'completed' ? 'completed' : status, terminalError);
    completeTaskNotification(sessionID, status, runId);
  }
  return terminal;
}

export async function waitForRunCompletion(sessionID, signal, options = {}) {
  const initialPollIntervalMs = Number(options.initialPollIntervalMs || 1000);
  const maxPollIntervalMs = Number(options.maxPollIntervalMs || 5000);
  const getState = options.getState || getSessionState;
  const requestRun = options.requestRun || ((runId, requestOptions) => (
    request(`/api/runs/${encodeURIComponent(runId)}`, { timeoutMs: 5000, ...requestOptions })
  ));
  const applySnapshot = options.applyRunSnapshot || applyRunSnapshot;
  return new Promise((resolve, reject) => {
    let timer = 0;
    let pollIntervalMs = initialPollIntervalMs;
    let stopped = false;
    let settled = false;
    const cleanup = () => {
      stopped = true;
      if (timer) clearTimeout(timer);
      signal?.removeEventListener('abort', onAbort);
    };
    const finish = (err) => {
      if (settled) return;
      settled = true;
      cleanup();
      if (err) reject(err);
      else resolve();
    };
    const onAbort = () => finish();
    signal?.addEventListener('abort', onAbort, { once: true });
    if (signal?.aborted) {
      finish();
      return;
    }

    const locallyFinished = (state) => {
      const status = state?.completion?.status;
      return Boolean(state?.streamCompleted)
        || Boolean(state?.lastError && !state?.retry)
        || status === 'completed'
        || status === 'failed'
        || status === 'canceled'
        || status === 'cancelled'
        || status === 'cancel_requested';
    };

    const poll = async () => {
      if (stopped || signal?.aborted) return finish();
      const state = getState(sessionID);
      if (locallyFinished(state)) return finish();
      const runId = String(state?.completion?.runId || state?.currentRunId || '').trim();
      if (runId) {
        try {
          const snapshot = await requestRun(runId, { signal });
          applySnapshot(sessionID, snapshot, runId);
          if (locallyFinished(getState(sessionID))) return finish();
        } catch (err) {
          if (err?.name === 'AbortError') return finish();
          // A transient GET failure is not a new execution failure. Keep
          // reconciling with backoff; the live stream remains authoritative.
        }
      }
      if (stopped || signal?.aborted) return;
      timer = setTimeout(() => { poll().catch(finish); }, pollIntervalMs);
      pollIntervalMs = Math.min(maxPollIntervalMs, Math.round(pollIntervalMs * 1.5));
    };
    poll().catch(finish);
  });
}
