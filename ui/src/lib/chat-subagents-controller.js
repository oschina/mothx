// Sub-agent list/modal loading for a ChatPane. The pane keeps the Svelte
// state variables and supplies accessors; this controller owns the async
// fetch ordering, debounced refresh, and modal projection rules.

import { updateSessionState } from './session-runs.js';
import { mergeMessageLists, mergeSubAgents } from './chat-session-summary.js';
import { normalizeSessionMessage } from './session-view.js';
import { errorDisplayMessage, normalizeErrorInfo } from './run-error.js';

export function createChatSubAgentsController(deps = {}) {
  let refreshTimer = 0;

  const currentSession = () => deps.currentSession?.() || '';
  const tr = () => deps.tr?.() || ((key) => key);
  const getSubAgents = () => deps.getSubAgents?.() || [];
  const getTranscripts = () => deps.getTranscripts?.() || {};
  const isModalOpen = () => Boolean(deps.isModalOpen?.());
  const getSelectedAgentID = () => deps.getSelectedAgentID?.() || '';
  const setSelectedAgentID = (id) => deps.setSelectedAgentID?.(id);
  const setModalOpen = (open) => deps.setModalOpen?.(open);
  const setModalMessages = (messages) => deps.setModalMessages?.(messages);
  const setModalLoading = (loading) => deps.setModalLoading?.(loading);
  const setModalError = (error) => deps.setModalError?.(error);
  const modalErrorText = (err) => errorDisplayMessage(
    normalizeErrorInfo(err) || err,
    tr(),
    tr()('chat.subagents.loadFailed')
  );

  async function loadSubAgentMessages(agentID) {
    const sessionId = currentSession();
    if (!sessionId || !agentID) {
      setModalMessages([]);
      return;
    }
    setModalLoading(true);
    setModalError('');
    try {
      const msgs = await deps.loadMessages(sessionId, agentID);
      if (agentID !== getSelectedAgentID()) return;
      const normalized = (msgs || []).map((msg) => normalizeSessionMessage(msg, tr())).filter(Boolean);
      const live = getTranscripts()[agentID] || [];
      setModalMessages(mergeMessageLists(normalized, live));
    } catch (err) {
      setModalError(modalErrorText(err));
      setModalMessages(getTranscripts()[agentID] || []);
    } finally {
      setModalLoading(false);
    }
  }

  async function loadSubAgents(id) {
    if (!id) return;
    const sessionId = currentSession();
    try {
      const agents = await deps.loadAgents(id);
      if (id !== sessionId) return;
      let merged = [];
      updateSessionState(id, (state) => {
        merged = mergeSubAgents(state.subAgents, agents || []);
        return { ...state, subAgents: merged };
      });
      if (isModalOpen()) {
        if (!getSelectedAgentID() && merged.length > 0) {
          setSelectedAgentID(merged[0].id);
        }
        if (getSelectedAgentID()) {
          await loadSubAgentMessages(getSelectedAgentID());
        }
      }
    } catch (err) {
      if (id === sessionId && isModalOpen()) {
        setModalError(modalErrorText(err));
      }
      throw err;
    }
  }

  function scheduleSubAgentRefresh(delay = 250) {
    const sessionId = currentSession();
    if (!sessionId) return;
    if (refreshTimer) clearTimeout(refreshTimer);
    refreshTimer = setTimeout(() => {
      refreshTimer = 0;
      if (sessionId === currentSession()) {
        loadSubAgents(sessionId).catch(() => {});
      }
    }, delay);
  }

  function openSubAgentModal(agentID = '') {
    const sessionId = currentSession();
    const selected = agentID || getSelectedAgentID() || getSubAgents()[0]?.id || '';
    setSelectedAgentID(selected);
    setModalOpen(true);
    if (sessionId) {
      loadSubAgents(sessionId).catch(() => {});
    }
    if (selected) {
      loadSubAgentMessages(selected).catch(() => {});
    }
  }

  function closeSubAgentModal() {
    setModalOpen(false);
    setModalError('');
  }

  function selectSubAgent(agentID) {
    setSelectedAgentID(agentID);
    setModalMessages(getTranscripts()[agentID] || []);
    loadSubAgentMessages(agentID).catch(() => {});
  }

  function handleSubAgentEffects(effects = {}) {
    if (effects.subAgentRefresh) scheduleSubAgentRefresh();
    if (isModalOpen() && getSelectedAgentID() && effects.subAgentTranscriptAgent === getSelectedAgentID()) {
      setModalMessages(getTranscripts()[getSelectedAgentID()] || []);
    }
  }

  function dispose() {
    if (refreshTimer) clearTimeout(refreshTimer);
    refreshTimer = 0;
  }

  return {
    loadSubAgents,
    loadSubAgentMessages,
    scheduleSubAgentRefresh,
    openSubAgentModal,
    closeSubAgentModal,
    selectSubAgent,
    handleSubAgentEffects,
    dispose
  };
}
