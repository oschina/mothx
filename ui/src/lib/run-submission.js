// Idempotent run submission with bounded transport reconciliation. A POST can
// be accepted while its HTTP response is lost, so the same body and
// Idempotency-Key are retried a bounded number of times; Serve can return the
// existing Run instead of creating a second one. Final transport ambiguity is
// reported as submission_unknown and never replays the prompt under a new key.

import { ApiError, postJSON } from './api.js';
import { normalizeErrorInfo } from './run-error.js';

export function isSubmissionTransportUnknown(error) {
  if (!error) return false;
  if (error.name === 'AbortError') return false;
  if (error.name === 'TimeoutError') return true;
  if (error.code === 'network_error' || error.code === 'request_timeout' || error.code === 'submission_unknown') return true;
  return Boolean(error.retryable && ['transport', 'transient'].includes(String(error.failureClass || '').toLowerCase()));
}

export function waitForReconcileDelay(delayMs, signal) {
  return new Promise((resolve, reject) => {
    if (signal?.aborted) {
      reject(new DOMException('The request was aborted.', 'AbortError'));
      return;
    }
    const timer = setTimeout(() => {
      signal?.removeEventListener('abort', onAbort);
      resolve();
    }, delayMs);
    const onAbort = () => {
      clearTimeout(timer);
      signal?.removeEventListener('abort', onAbort);
      reject(new DOMException('The request was aborted.', 'AbortError'));
    };
    signal?.addEventListener('abort', onAbort, { once: true });
  });
}

export async function submitRunWithReconcile(path, payload, options = {}) {
  const { tr = (key) => key, wait = waitForReconcileDelay, ...requestOptions } = options;
  const signal = requestOptions.signal;
  const headers = requestOptions.headers || {};
  const maxAttempts = 3;
  let lastError = null;
  for (let attempt = 1; attempt <= maxAttempts; attempt += 1) {
    if (signal?.aborted) throw new DOMException('The request was aborted.', 'AbortError');
    try {
      return await postJSON(path, payload, { ...requestOptions, headers });
    } catch (error) {
      lastError = error;
      if (signal?.aborted || !isSubmissionTransportUnknown(error) || attempt >= maxAttempts) break;
      const retryAfter = Number(error?.retryAfterMs || 0) || 0;
      const delayMs = Math.max(retryAfter, Math.min(4000, 500 * (2 ** (attempt - 1))));
      await wait(delayMs, signal);
    }
  }
  if (signal?.aborted) throw new DOMException('The request was aborted.', 'AbortError');
  // Non-transport errors (e.g. session ownership/recovery conflicts, validation) are definitive
  // server responses — rethrow them as-is so callers can inspect the original
  // code/type. Only wrap transport-level ambiguity into submission_unknown.
  if (lastError && !isSubmissionTransportUnknown(lastError)) throw lastError;
  const cause = normalizeErrorInfo(lastError);
  throw new ApiError(tr('chat.run.reconcileUnknown'), {
    code: 'submission_unknown',
    type: 'transport_error',
    failureClass: 'transport',
    phase: 'transport',
    messageKey: 'chat.run.reconcileUnknown',
    retryMode: 'reconcile',
    retryable: true,
    runId: cause?.runId || '',
    intentId: cause?.intentId || '',
    cause: lastError
  });
}
