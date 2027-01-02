// Run lifecycle orchestration for a ChatPane: prompt submission with
// idempotency, retry, stop, and durable run reconciliation. Svelte-reactive
// state stays in the pane and is exposed through getters/callbacks so the
// ordering rules and guards can be unit-tested.

import { postJSON, request } from './api.js';
import { submitRunWithReconcile } from './run-submission.js';
import { applyRunSnapshot, waitForRunCompletion } from './run-completion.js';
import {
  ensureSessionState,
  getSessionState,
  updateSessionState,
  registerCompletion,
  markCompletion,
  clearCompletion,
  abortCompletion,
  completionOwnedBy,
  stopObserver,
  setCompletionRun,
  isCompletionActive,
  isSessionRuntimeBusy
} from './session-runs.js';
import {
  upsertSession as defaultUpsertSession,
  refreshSessions as defaultRefreshSessions,
  refreshStatsSummary as defaultRefreshStatsSummary,
  getSessionRuntime as defaultGetSessionRuntime,
  moveSessionTools as defaultMoveSessionTools,
  setError as defaultSetError,
  setNotice as defaultSetNotice
} from './stores.js';
import {
  reduceRunSubmission,
  reduceStreamError
} from './session-view.js';
import { normalizeErrorInfo, errorDisplayMessage } from './run-error.js';
import { displayModeFromSnapshot } from './chat-runtime-state.js';
import { armTaskNotification, completeTaskNotification, requestTaskNotificationPermission } from './task-notifications.js';

const EXECUTION_CONFLICT_CODES = new Set([
  'session_run_active',
  'session_run_owned_elsewhere',
  'session_reserved',
  'session_recovery_in_progress',
  'session_recovery_failed',
  'session_execution_state_unavailable'
]);

export function createChatRunController(deps = {}) {
  const tr = () => deps.tr?.() || ((key) => key);
  const getState = () => deps.getState?.() || {};
  const applyViewReducer = (id, reducer, options) => deps.applyViewReducer?.(id, reducer, options);
  const loadRuntime = (id, lifecycle) => deps.loadRuntime?.(id, lifecycle);
  const loadSessionMessages = (id, lifecycle) => deps.loadSessionMessages?.(id, lifecycle);
  const loadSubAgents = (id) => deps.loadSubAgents?.(id);
  const setError = deps.setError || defaultSetError;
  const setNotice = deps.setNotice || defaultSetNotice;
  const upsertSession = deps.upsertSession || defaultUpsertSession;
  const refreshSessions = deps.refreshSessions || defaultRefreshSessions;
  const refreshStatsSummary = deps.refreshStatsSummary || defaultRefreshStatsSummary;
  const getSessionRuntime = deps.getSessionRuntime || defaultGetSessionRuntime;
  const moveSessionTools = deps.moveSessionTools || defaultMoveSessionTools;
  const waitForCompletion = deps.waitForCompletion || ((sessionID, signal) => (
    waitForRunCompletion(sessionID, signal, { applyRunSnapshot: reconcileRunSnapshot })
  ));

  let submitInFlight = false;

  function reconcileRunSnapshot(sessionID, snapshot, runId) {
    return applyRunSnapshot(sessionID, snapshot, runId, deps.applyViewReducer);
  }

  function newWebUIRequestID() {
    if (globalThis.crypto?.randomUUID) return globalThis.crypto.randomUUID();
    return `webui-${Date.now()}-${Math.random().toString(16).slice(2)}`;
  }

  function newRunRequestKey() {
    return `webui-run-${newWebUIRequestID()}`;
  }

  function acceptedRun(result = {}) {
    return {
      runId: String(result.runId || result.runID || '').trim(),
      intentId: String(result.intentId || result.intentID || '').trim(),
      attempt: Number(result.attempt || 0) || 0,
      status: String(result.status || 'queued').trim() || 'queued'
    };
  }

  function buildOptimisticSessionInfo(id, firstMessage = '', overrides = {}) {
    const state = getState();
    const now = new Date().toISOString();
    const cwd = String(state.workDir || '').trim() || state.activeSessionWorkDir || '';
    return {
      id,
      workDir: cwd,
      mode: overrides.mode || state.newSessionMode || state.runtimeMode || 'agent',
      active: true,
      running: false,
      lastUsed: now,
      messageCount: Math.max(1, state.messagesLength || 1),
      preview: firstMessage,
      title: '',
      ...overrides
    };
  }

  function beginOptimisticRunEvent(targetSessionID = '', compacting = false) {
    const state = getState();
    const target = targetSessionID || state.sessionID || '';
    const id = `local-run-${Date.now()}`;
    const runID = `local_${Date.now()}`;
    const event = {
      id,
      runId: runID,
      sessionId: target,
      eventType: 'started',
      source: 'webui',
      status: 'running',
      model: state.selectedModelID || 'default',
      mode: state.activeSession?.mode || '',
      timestamp: new Date().toISOString(),
      data: {
        workDir: state.isNewSession ? String(state.workDir || '').trim() : state.activeSessionWorkDir,
        optimistic: true,
        compacting
      }
    };
    if (target) {
      updateSessionState(target, (current) => ({
        ...current,
        runEvents: [...current.runEvents.filter((item) => item.id !== id), event]
      }));
    }
    return id;
  }

  function finishOptimisticRunEvent(sessionID, status, error = null, optimisticID = '') {
    const state = getState();
    const localID = sessionID
      ? optimisticID || getSessionState(sessionID).optimisticRunEventID || state.optimisticRunEventID || ''
      : '';
    if (localID && sessionID) {
      applyViewReducer(sessionID, (view) => {
        const idx = view.runEvents.findIndex((item) => item.id === localID);
        if (idx < 0) return { view };
        const eventType = status === 'failed' ? 'failed' : status === 'canceled' ? 'canceled' : 'finished';
        const runEvents = [...view.runEvents];
        runEvents[idx] = {
          ...runEvents[idx], eventType, status, timestamp: new Date().toISOString(),
          data: { ...(runEvents[idx].data || {}), ...(error ? { error } : {}) }
        };
        return { view: { ...view, runEvents } };
      });
    }
    if (sessionID) upsertSession({ id: sessionID, active: true, running: false });
  }

  function recordAcceptedRun(sessionID, controller, result, idempotencyKey) {
    const submission = acceptedRun(result);
    if (!submission.runId) throw new Error(tr()('chat.error.runNotAccepted'));
    setCompletionRun(sessionID, controller, { ...submission, idempotencyKey });
    armTaskNotification(sessionID, submission.runId);
    const optimisticID = getSessionState(sessionID).optimisticRunEventID || getState().optimisticRunEventID || '';
    applyViewReducer(sessionID, (view) => {
      let next = reduceRunSubmission(view, submission);
      const index = next.runEvents.findIndex((item) => item.id === optimisticID);
      if (index >= 0) {
        const runEvents = [...next.runEvents];
        runEvents[index] = {
          ...runEvents[index],
          runId: submission.runId,
          status: submission.status,
          data: {
            ...(runEvents[index].data || {}),
            optimistic: false,
            intentId: submission.intentId,
            attempt: submission.attempt
          }
        };
        next = { ...next, runEvents };
      }
      return { view: next };
    });
    return submission;
  }

  function finalizeSubmittedRun(sessionID, controller, optimisticID = '') {
    if (!completionOwnedBy(getSessionState(sessionID), controller)) return;
    const state = getSessionState(sessionID);
    const error = state.lastError;
    const canceled = state.completion?.status === 'cancel_requested';
    const status = canceled ? 'canceled' : error ? 'failed' : 'completed';
    const runId = String(state.currentRunId || state.completion?.runId || '').trim();
    finishOptimisticRunEvent(sessionID, status, error, optimisticID);
    markCompletion(sessionID, status, error);
    completeTaskNotification(sessionID, status, runId);
    deps.setSessionCreated?.();
  }

  async function reloadRunStatus(error = null) {
    const state = getState();
    const effectiveError = error || state.persistentRunError || null;
    const runId = String(effectiveError?.runId || state.runID || '').trim();
    if (!state.sessionID) return;
    try {
      if (!runId) {
        await loadSessionMessages(state.sessionID);
        return;
      }
      const snapshot = await request(`/api/runs/${encodeURIComponent(runId)}`, { timeoutMs: 10000 });
      reconcileRunSnapshot(state.sessionID, snapshot, runId);
      await loadRuntime(state.sessionID);
    } catch (err) {
      setError(errorDisplayMessage(normalizeErrorInfo(err) || err, tr(), tr()('chat.run.reconcileUnknown')));
    }
  }

  async function submitPrompt(command) {
    const state = getState();
    const outgoing = command || String(state.prompt || '').trim();
    const outgoingAttachments = command ? [] : state.pendingAttachments || [];
    if ((!outgoing && outgoingAttachments.length === 0) || !state.apiEnabled) return;
    const outgoingImages = outgoingAttachments.filter((a) => a.kind === 'image');
    if (outgoingImages.length > 0 && !state.selectedModelSupportsImages) {
      setError(tr()('chat.error.modelNoImages'));
      return;
    }
    const creatingSession = state.isNewSession;
    if (creatingSession && !String(state.workDir || '').trim()) {
      setError(tr()('chat.error.needWorkDir'));
      return;
    }
    requestTaskNotificationPermission();

    const payload = {
      message: outgoing,
      model: state.selectedModelID || 'default',
      provider: state.providerID || undefined,
      mode: creatingSession && state.newSessionMode ? state.newSessionMode : undefined,
      endless: creatingSession && state.newSessionEndless ? true : undefined,
      expertId: creatingSession && !state.selectedTeamInvalid ? state.selectedTeamID || undefined : undefined,
      tools: state.visibleSessionTools ? Object.keys(state.visibleSessionTools).filter((key) => state.visibleSessionTools[key]) : [],
      skills: state.activeSkills,
      attachments: outgoingAttachments.map(({ kind, filename, mediaType, dataUrl, size }) => ({ kind, filename, mediaType, dataUrl, size })),
      transcript: true,
      workDir: String(state.workDir || '').trim() || undefined
    };
    if (outgoingAttachments.length && state.maxRunRequestBytes > 0 && new Blob([JSON.stringify(payload)]).size > state.maxRunRequestBytes) {
      setError(tr()('chat.error.requestTooLarge', { limit: state.maxRunRequestBytes / 1048576 }));
      return;
    }

    let runSessionID = state.sessionID;
    let creatingExplicitSession = false;
    if (!runSessionID) {
      try {
        const allocated = await postJSON('/api/session-id', {});
        runSessionID = String(allocated?.sessionId || '').trim();
        if (!runSessionID) throw new Error('The server did not return a session ID.');

        // The server owns session identity. Durable session creation remains
        // deferred to the run submission, preserving the new-chat UX.
        creatingExplicitSession = true;
        deps.allocateSession?.(runSessionID);
      } catch (err) {
        setError(err);
        return;
      }
    }
    const latestState = getState();
    const existingState = getSessionState(runSessionID);
    if (
      isCompletionActive(existingState)
      || isSessionRuntimeBusy(latestState.runtime || existingState.runtime)
    ) {
      setError(tr()('chat.error.sessionActive'));
      return;
    }
    if (creatingExplicitSession) {
      ensureSessionState(runSessionID);
      moveSessionTools('__new__', runSessionID);
      deps.allocateSession?.(runSessionID);
    }
    stopObserver(runSessionID);
    const runLifecycle = deps.bumpRunLifecycle?.() || 0;

    const controller = new AbortController();
    const idempotencyKey = newRunRequestKey();
    registerCompletion(runSessionID, controller, { idempotencyKey });
    const compacting = outgoingAttachments.length === 0 && /^\/compact(?:\s|$)/.test(outgoing);
    const optimisticID = beginOptimisticRunEvent(runSessionID, compacting);
    updateSessionState(runSessionID, (current) => ({
      ...current,
      streamCompleted: false,
      toolEvents: [],
      streamUsesTranscript: false,
      optimisticRunEventID: optimisticID,
      messages: [
        ...current.messages,
        {
          role: 'user',
          content: outgoing,
          images: outgoingImages,
          files: outgoingAttachments.filter((a) => a.kind === 'file')
        }
      ]
    }));
    if (creatingExplicitSession) {
      upsertSession(buildOptimisticSessionInfo(runSessionID, outgoing));
      refreshSessions().catch(() => {});
    }
    deps.scrollChatToBottom?.({ force: true });
    if (!command) deps.clearComposerInput?.();
    try {
      // The run is submitted to the server and events are received via
      // WebSocket/SSE. Keep this key for the full submission attempt so a
      // transport-level retry can reconcile rather than create another Run.
      const submitResult = await submitRunWithReconcile(`/api/sessions/${encodeURIComponent(runSessionID)}/runs`, payload, {
        signal: controller.signal,
        headers: { 'Idempotency-Key': idempotencyKey },
        tr: tr()
      });
      if (!completionOwnedBy(getSessionState(runSessionID), controller)) return;
      if (submitResult && submitResult.command) {
        // Slash commands run synchronously on the server and never create a
        // durable Run; render the result as a chat message like the TUI.
        finishOptimisticRunEvent(runSessionID, submitResult.error ? 'failed' : 'completed', submitResult.error ? new Error(submitResult.message || 'command failed') : null, optimisticID);
        applyViewReducer(runSessionID, (view) => ({
          view: { ...view, messages: [...view.messages, { role: 'assistant', content: submitResult.message || '', isError: !!submitResult.error }] },
          effects: { forceScroll: true }
        }));
        markCompletion(runSessionID, submitResult.error ? 'failed' : 'completed');
        if (/^\/endless(?:\s|$)/.test(outgoing)) await loadRuntime(runSessionID, runLifecycle);
        return;
      }
      recordAcceptedRun(runSessionID, controller, submitResult, idempotencyKey);
      markCompletion(runSessionID, 'running');
      // The run may have reached an approval/question wait before the new
      // session was subscribed to the runs WebSocket. Reconcile the runtime
      // immediately after acceptance so that early decision events cannot
      // leave the agent blocked with no visible prompt.
      await loadRuntime(runSessionID, runLifecycle);
      if (creatingExplicitSession) {
        upsertSession(buildOptimisticSessionInfo(runSessionID, outgoing, { running: true }));
        refreshSessions().catch(() => {});
      }
      applyViewReducer(runSessionID, (view) => ({
        view: { ...view, messages: [...view.messages, { role: 'assistant', content: '' }] },
        effects: { forceScroll: true }
      }));
      // Events are reduced by the app-wide session stream dispatcher; this
      // pane only waits for the canonical completion in sessionRunStates.
      await waitForCompletion(runSessionID, controller.signal);
      finalizeSubmittedRun(runSessionID, controller, optimisticID);
    } catch (err) {
      if (!completionOwnedBy(getSessionState(runSessionID), controller)) return;
      const canceled = err?.name === 'AbortError';
      const error = normalizeErrorInfo(err);
      const runId = String(getSessionState(runSessionID).currentRunId || getSessionState(runSessionID).completion?.runId || '').trim();
      finishOptimisticRunEvent(runSessionID, canceled ? 'canceled' : 'failed', canceled ? null : error || err, optimisticID);
      if (!canceled) {
        applyViewReducer(runSessionID, (view) => reduceStreamError(view, error || err, tr(), {
          runId: error?.runId || '',
          intentId: error?.intentId || ''
        }));
      }
      markCompletion(runSessionID, canceled ? 'canceled' : 'failed', canceled ? '' : err);
      completeTaskNotification(runSessionID, canceled ? 'canceled' : 'failed', runId);
      if (canceled) setNotice(tr()('chat.notice.stopped'));
      else if (!error?.runId) setError(errorDisplayMessage(error || err, tr(), tr()('chat.taskFailed')));
      // When the server reports an execution ownership/recovery conflict, fetch
      // the canonical runtime snapshot so the UI can render the blocking state.
      if (EXECUTION_CONFLICT_CODES.has(error?.code) && runLifecycle === deps.getRunLifecycle?.()) {
        try {
          const snapshot = await getSessionRuntime(runSessionID);
          if (runLifecycle === deps.getRunLifecycle?.()) {
            deps.setRuntimeDisplayMode?.(displayModeFromSnapshot(snapshot));
            updateSessionState(runSessionID, (current) => ({ ...current, runtime: snapshot }));
          }
        } catch {
          // opportunistic
        }
      }
    } finally {
      clearCompletion(runSessionID, controller);
      try { await refreshSessions(); } catch {
        // opportunistic
      }
      try { await refreshStatsSummary(); } catch {
        // opportunistic
      }
      if (runLifecycle === deps.getRunLifecycle?.() && !getSessionState(runSessionID).completion) {
        try { await loadSessionMessages(runSessionID, runLifecycle); } catch {
          // opportunistic
        }
        try { await loadSubAgents(runSessionID); } catch {
          // opportunistic
        }
      }
      updateSessionState(runSessionID, (current) => current.optimisticRunEventID === optimisticID
        ? { ...current, optimisticRunEventID: '' }
        : current);
    }
  }

  async function sendPrompt(command) {
    // Reserve submission synchronously so a double Enter/click cannot allocate
    // two session IDs while the first /api/session-id request is still in flight.
    if (submitInFlight) return;
    submitInFlight = true;
    try {
      await submitPrompt(command);
    } finally {
      submitInFlight = false;
    }
  }

  async function retryRun(message, confirmSideEffects = false) {
    const state = getState();
    const previousRunID = String(message?.runId || message?.error?.runId || state.runID || '').trim();
    if (!state.sessionID || !previousRunID || state.busy || state.retrySubmitting) return;
    requestTaskNotificationPermission();

    deps.setRetrySubmitting?.(true);
    stopObserver(state.sessionID);
    const runLifecycle = deps.bumpRunLifecycle?.() || 0;
    const controller = new AbortController();
    const idempotencyKey = newRunRequestKey();
    registerCompletion(state.sessionID, controller, { idempotencyKey });
    const optimisticID = beginOptimisticRunEvent(state.sessionID);
    updateSessionState(state.sessionID, (current) => ({
      ...current,
      streamCompleted: false,
      streamUsesTranscript: false,
      optimisticRunEventID: optimisticID
    }));
    try {
      const result = await submitRunWithReconcile(`/api/runs/${encodeURIComponent(previousRunID)}/retry`, { confirmSideEffects }, {
        signal: controller.signal,
        headers: { 'Idempotency-Key': idempotencyKey },
        tr: tr()
      });
      if (!completionOwnedBy(getSessionState(state.sessionID), controller)) return;
      recordAcceptedRun(state.sessionID, controller, result, idempotencyKey);
      markCompletion(state.sessionID, 'running');
      upsertSession({ id: state.sessionID, active: true, running: true });
      applyViewReducer(state.sessionID, (view) => ({
        view: { ...view, messages: [...view.messages, { role: 'assistant', content: '' }] },
        effects: { forceScroll: true }
      }));
      await waitForCompletion(state.sessionID, controller.signal);
      finalizeSubmittedRun(state.sessionID, controller, optimisticID);
    } catch (err) {
      if (!completionOwnedBy(getSessionState(state.sessionID), controller)) return;
      const canceled = err?.name === 'AbortError';
      const error = normalizeErrorInfo(err);
      const runId = String(getSessionState(state.sessionID).currentRunId || getSessionState(state.sessionID).completion?.runId || '').trim();
      finishOptimisticRunEvent(state.sessionID, canceled ? 'canceled' : 'failed', canceled ? null : error || err, optimisticID);
      if (!canceled) {
        applyViewReducer(state.sessionID, (view) => reduceStreamError(view, error || err, tr(), {
          runId: error?.runId || previousRunID,
          intentId: error?.intentId || getState().intentID || ''
        }));
      }
      markCompletion(state.sessionID, canceled ? 'canceled' : 'failed', canceled ? null : err);
      completeTaskNotification(state.sessionID, canceled ? 'canceled' : 'failed', runId);
      if (canceled) setNotice(tr()('chat.notice.stopped'));
      else if (!error?.runId) setError(errorDisplayMessage(error || err, tr(), tr()('chat.taskFailed')));
    } finally {
      clearCompletion(state.sessionID, controller);
      updateSessionState(state.sessionID, (current) => current.optimisticRunEventID === optimisticID
        ? { ...current, optimisticRunEventID: '' }
        : current);
      deps.setRetrySubmitting?.(false);
      try { await refreshSessions(); } catch {
        // opportunistic
      }
      try { await refreshStatsSummary(); } catch {
        // opportunistic
      }
      if (runLifecycle === deps.getRunLifecycle?.() && !getSessionState(state.sessionID).completion) {
        try { await loadSessionMessages(state.sessionID, runLifecycle); } catch {
          // opportunistic
        }
        try { await loadSubAgents(state.sessionID); } catch {
          // opportunistic
        }
      }
    }
  }

  async function stop() {
    const state = getState();
    if (!state.sessionID || state.stopSubmitting || !state.canStop) return;
    const id = state.sessionID;
    const stopLifecycle = deps.getRunLifecycle?.() || 0;
    const stopController = getSessionState(id).completion?.controller;
    const responseRun = state.runtime?.responsesRun;
    const activeRun = state.runtime?.execution?.activeRun || state.runtime?.activeRun;
    deps.setStopSubmitting?.(true);
    if (stopController && !completionOwnedBy(getSessionState(id), stopController)) {
      deps.setStopSubmitting?.(false);
      return;
    }
    if (activeRun || responseRun) {
      updateSessionState(id, (current) => ({
        ...current,
        runtime: {
          ...current.runtime,
          ...(activeRun
            ? { activeRun: { ...activeRun, status: 'cancelling' } }
            : { responsesRun: { ...responseRun, state: 'cancelling', cancelRequested: true } })
        }
      }));
    }
    try {
      await postJSON(`/api/sessions/${encodeURIComponent(id)}/stop`, {});
      if (stopLifecycle === deps.getRunLifecycle?.()
        && (!stopController || completionOwnedBy(getSessionState(id), stopController))) {
        abortCompletion(id);
      }
      if (stopLifecycle === deps.getRunLifecycle?.()) setNotice(tr()('chat.notice.stopped'));
      const snapshot = await getSessionRuntime(id);
      if (stopLifecycle === deps.getRunLifecycle?.()) {
        deps.setRuntimeDisplayMode?.(displayModeFromSnapshot(snapshot));
        updateSessionState(id, (current) => ({ ...current, runtime: snapshot }));
      }
    } catch (err) {
      if (stopLifecycle === deps.getRunLifecycle?.()) setError(err);
      if (stopLifecycle === deps.getRunLifecycle?.() && err?.code === 'no_active_run') {
        markCompletion(id, 'failed', err);
      }
      if (stopLifecycle === deps.getRunLifecycle?.()) {
        await loadRuntime(id, stopLifecycle);
      }
    } finally {
      deps.setStopSubmitting?.(false);
    }
  }

  return {
    sendPrompt: () => sendPrompt(),
    setEndless: (enabled) => sendPrompt(enabled ? '/endless on' : '/endless off'),
    retryRun,
    stop,
    reloadRunStatus
  };
}
