// Session transcript/event-history loading for a ChatPane. All Svelte/DOM
// concerns (current session, scroll element, runtime manager, error slot) are
// injected so the fetch ordering, staleness checks, and pagination rules stay
// unit-testable.

import {
  getSessionState,
  updateSessionState
} from './session-runs.js';
import {
  viewFromSessionState,
  sessionStateWithView,
  normalizeSessionMessages,
  mergeLoadedSessionMessages,
  reduceRunEvent,
  maxSeq
} from './session-view.js';
import { normalizeErrorInfo } from './run-error.js';

export function createChatHistoryController(deps = {}) {
  let historyLoadVersion = 0;

  const currentSession = () => deps.currentSession?.() || '';
  const runLifecycle = () => Number(deps.runLifecycle?.() || 0);
  const tr = () => deps.tr?.() || ((key) => key);
  const getState = (id) => (deps.getState ? deps.getState(id) : getSessionState(id));
  const setLoadError = (error) => deps.setLoadError?.(error);

  function isStale(id, requestRunLifecycleVersion, loadVersion = historyLoadVersion) {
    return id !== currentSession()
      || requestRunLifecycleVersion !== runLifecycle()
      || loadVersion !== historyLoadVersion;
  }

  function historyError(err) {
    return normalizeErrorInfo(err) || { message: tr()('chat.history.loadFailed') };
  }

  async function loadSessionEvents(id, expectedRunLifecycleVersion = null) {
    if (!id) return;
    const requestRunLifecycleVersion = expectedRunLifecycleVersion == null
      ? runLifecycle()
      : expectedRunLifecycleVersion;
    try {
      const [runs, caps] = await Promise.all([
        deps.loadRunEvents(id),
        deps.loadCapabilityEvents(id)
      ]);
      if (id !== currentSession()
        || requestRunLifecycleVersion !== runLifecycle()) return;
      updateSessionState(id, (state) => {
        let next = {
          ...viewFromSessionState(state),
          runEvents: [],
          capabilityEvents: caps || [],
          cursor: { ...state.cursor, runSeq: 0 },
          currentRunId: '',
          intentId: '',
          attempt: 0,
          retry: null,
          lastError: null
        };
        for (const event of runs || []) next = reduceRunEvent(next, event);
        return sessionStateWithView(state, next);
      });
    } catch (err) {
      if (id !== currentSession()
        || requestRunLifecycleVersion !== runLifecycle()) return;
      updateSessionState(id, (state) => ({ ...state, runEvents: [], capabilityEvents: [] }));
      throw err;
    }
  }

  async function loadSessionMessages(id, expectedRunLifecycleVersion = null) {
    const loadVersion = ++historyLoadVersion;
    const requestRunLifecycleVersion = expectedRunLifecycleVersion == null
      ? runLifecycle()
      : expectedRunLifecycleVersion;
    deps.onLoadingStart?.();
    setLoadError(null);
    try {
      const { messages: msgs, hasMore } = await deps.loadLatest(id, 50);
      if (isStale(id, requestRunLifecycleVersion, loadVersion)) return;
      const normalized = (msgs || []).flatMap((msg) => normalizeSessionMessages(msg, tr()));
      const restEntrySeq = maxSeq(normalized);
      updateSessionState(id, (state) => ({
        ...state,
        messages: mergeLoadedSessionMessages(normalized, state.messages),
        earliestSeq: msgs && msgs.length > 0 ? msgs[0].seq : null,
        hasMore: Boolean(hasMore),
        toolEvents: []
      }));
      await loadSessionEvents(id, expectedRunLifecycleVersion);
      if (isStale(id, requestRunLifecycleVersion, loadVersion)) return;
      await deps.loadRuntime(id, expectedRunLifecycleVersion);
      if (isStale(id, requestRunLifecycleVersion, loadVersion)) return;
      updateSessionState(id, (state) => ({
        ...state,
        historyLoaded: true,
        cursor: {
          entrySeq: Math.max(restEntrySeq, Number(state.cursor?.entrySeq || 0)),
          runSeq: maxSeq(state.runEvents),
          capabilitySeq: maxSeq(state.capabilityEvents)
        }
      }));
      await deps.restoreScroll?.(id);
      deps.markAutoLoad?.(id);
    } catch (err) {
      if (isStale(id, requestRunLifecycleVersion, loadVersion)) return;
      // Keep the last known transcript and make the failed load actionable;
      // an unavailable history endpoint must not look like an empty session.
      setLoadError(historyError(err));
      updateSessionState(id, (state) => ({ ...state, historyLoaded: false }));
    }
    deps.setSessionCreated?.(); // existing session, not "new"
  }

  async function loadMoreHistory() {
    const id = currentSession();
    if (!id) return;
    const state = getState(id);
    if (state?.loading || !state?.hasMore || state.earliestSeq == null) return;
    const requestedEarliestSeq = state.earliestSeq;
    updateSessionState(id, (current) => ({ ...current, loading: true }));
    try {
      const { messages: older, hasMore } = await deps.loadBefore(id, requestedEarliestSeq, 50);
      if (id !== currentSession()) return;
      const scrollEl = deps.scrollElement?.();
      const beforeScrollHeight = scrollEl?.scrollHeight || 0;
      const beforeScrollTop = scrollEl?.scrollTop || 0;
      const normalized = (older || []).flatMap((msg) => normalizeSessionMessages(msg, tr()));
      let prepended = 0;
      updateSessionState(id, (current) => {
        // The runs WebSocket replays persisted transcripts on subscribe and may
        // have already merged some of these older entries into the view.
        // Prepending them again would duplicate blocks, so skip entries whose
        // id is already rendered.
        const known = new Set(current.messages.map((m) => m.id).filter(Boolean));
        const fresh = normalized.filter((m) => !m.id || !known.has(m.id));
        prepended = fresh.length;
        return {
          ...current,
          earliestSeq: older && older.length > 0 ? older[0].seq : current.earliestSeq,
          hasMore: Boolean(hasMore),
          messages: fresh.length > 0 ? [...fresh, ...current.messages] : current.messages
        };
      });
      if (prepended > 0) {
        // Preserve scroll position after prepending, keeping the offset the
        // user had within the top zone when the load was triggered.
        await deps.nextTick?.();
        const el = deps.scrollElement?.();
        if (el) {
          el.scrollTop = el.scrollHeight - beforeScrollHeight + beforeScrollTop;
          deps.onScrollAdjusted?.(el.scrollTop);
        }
      }
    } catch (err) {
      if (id === currentSession()) setLoadError(historyError(err));
    } finally {
      updateSessionState(id, (current) => (current.loading ? { ...current, loading: false } : current));
    }
  }

  function invalidate() {
    historyLoadVersion += 1;
    setLoadError(null);
  }

  return {
    loadSessionMessages,
    loadMoreHistory,
    loadSessionEvents,
    invalidate
  };
}
