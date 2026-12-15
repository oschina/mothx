// Model/provider selection and per-session preference persistence for ChatPane.

import { defaultModelForProvider } from './chat-models.js';
import { readSessionPreferences, writeSessionPreferences } from './session-prefs.js';

export function createChatModelController(deps = {}) {
  let synced = false;
  let prevSession = null;

  const currentSession = () => deps.currentSession?.() || '';
  const getSelectedModelID = () => deps.getSelectedModelID?.() || '';
  const getSelectedProviderID = () => deps.getSelectedProviderID?.() || '';
  const setSelectedModelID = (id) => deps.setSelectedModelID?.(id);
  const setSelectedProviderID = (id) => deps.setSelectedProviderID?.(id);
  const getCatalog = () => deps.getCatalog?.() || {};

  function persist() {
    const sessionId = currentSession();
    if (!sessionId) return;
    writeSessionPreferences(sessionId, {
      model: getSelectedModelID(),
      provider: getSelectedProviderID()
    });
  }

  // syncSession hydrates the model/provider from the session's saved
  // preferences. It runs once per session-id transition (including the initial
  // empty/new-session state) so unrelated reactive updates do not reset it.
  function syncSession(sessionId, fallbackModel = '') {
    if (synced && sessionId === prevSession) return;
    synced = true;
    prevSession = sessionId;
    if (sessionId) {
      const prefs = readSessionPreferences(sessionId);
      setSelectedModelID(prefs.model || fallbackModel || 'default');
      setSelectedProviderID(prefs.provider || '');
      return;
    }
    setSelectedModelID(fallbackModel || 'default');
    setSelectedProviderID('');
  }

  function selectModel(modelID) {
    setSelectedModelID(modelID);
    persist();
  }

  function handleProviderChange(newProviderID) {
    if (!newProviderID) return;
    const current = getSelectedModelID();
    const catalog = getCatalog();
    const available = (catalog.models || []).filter((m) => m.provider === newProviderID);
    if (available.length === 0) return;
    setSelectedProviderID(newProviderID);
    if (!available.some((m) => m.id === current)) {
      setSelectedModelID(defaultModelForProvider(newProviderID, catalog));
    }
    persist();
  }

  return {
    syncSession,
    selectModel,
    handleProviderChange,
    persist
  };
}
