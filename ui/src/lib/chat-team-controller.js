// Skills and Expert/Team binding controller for a ChatPane. Reactive state
// remains in the pane; this module owns the async catalog/binding rules.

import { patchJSON, postJSON, request } from './api.js';
import { navigate } from './router.js';
import {
  clearBanners as defaultClearBanners,
  refreshSessions as defaultRefreshSessions,
  setError as defaultSetError,
  setNotice as defaultSetNotice
} from './stores.js';

export function createChatTeamController(deps = {}) {
  const tr = () => deps.tr?.() || ((key) => key);
  const currentSession = () => deps.currentSession?.() || '';
  const isNewSession = () => Boolean(deps.isNewSession?.());
  const isBusy = () => Boolean(deps.isBusy?.());
  const apiEnabled = typeof deps.apiEnabled === 'function' ? deps.apiEnabled : () => deps.apiEnabled !== false;
  const setError = deps.setError || defaultSetError;
  const setNotice = deps.setNotice || defaultSetNotice;
  const clearBanners = deps.clearBanners || defaultClearBanners;
  const refreshSessions = deps.refreshSessions || defaultRefreshSessions;
  const apiRequest = deps.request || request;
  const apiPostJSON = deps.postJSON || postJSON;
  const apiPatchJSON = deps.patchJSON || patchJSON;
  const navigateTo = deps.navigate || navigate;

  const getAvailableSkills = () => deps.getAvailableSkills?.() || [];
  const getActiveSkills = () => deps.getActiveSkills?.() || [];
  const setAvailableSkills = (skills) => deps.setAvailableSkills?.(skills);
  const setActiveSkills = (skills) => deps.setActiveSkills?.(skills);
  const getTeamExperts = () => deps.getTeamExperts?.() || [];
  const setTeamExperts = (experts) => deps.setTeamExperts?.(experts);
  const getSelectedTeamID = () => deps.getSelectedTeamID?.() || '';
  const setSelectedTeamID = (id) => deps.setSelectedTeamID?.(id);
  const getBoundExpertID = () => deps.getBoundExpertID?.() || '';
  const setBoundExpertID = (id) => deps.setBoundExpertID?.(id);
  const setBoundExpertType = (type) => deps.setBoundExpertType?.(type);
  const setTeamLoading = (loading) => deps.setTeamLoading?.(loading);
  const getTeamApplying = () => Boolean(deps.getTeamApplying?.());
  const setTeamApplying = (applying) => deps.setTeamApplying?.(applying);
  const getTeamCatalogKey = () => deps.getTeamCatalogKey?.() || '';

  async function loadSkills() {
    if (!apiEnabled()) return;
    try {
      const params = new URLSearchParams();
      const sessionId = currentSession();
      if (sessionId) params.set('sessionId', sessionId);
      const requestedWorkDir = deps.currentWorkDir?.() || '';
      // A newly selected WebUI session ID is still only optimistic here. Carry
      // its chosen workDir so this SkillHub preflight cannot materialize the
      // session under the serve-level default before the first run is submitted.
      if (requestedWorkDir) params.set('workDir', requestedWorkDir);
      const data = await apiRequest(`/api/skillhub/installed?${params}`);
      const available = (data?.installed || [])
        .filter((item) => item?.name)
        .map((item) => ({ name: item.name, description: item.name, active: Boolean(item.active) }));
      setAvailableSkills(available);
      const serverActive = data?.session?.activeSkills;
      setActiveSkills(Array.isArray(serverActive) ? serverActive : available.filter((item) => item.active).map((item) => item.name));
    } catch {
      setAvailableSkills([]);
      setActiveSkills([]);
    }
  }

  async function loadTeamExperts(key, sessionId) {
    setTeamLoading(true);
    try {
      const suffix = sessionId ? `?sessionId=${encodeURIComponent(sessionId)}` : '';
      const [catalog, state] = await Promise.all([
        apiRequest(`/api/experts${suffix}`),
        sessionId ? apiRequest(`/api/sessions/${encodeURIComponent(sessionId)}/expert`) : Promise.resolve(null)
      ]);
      if (key !== getTeamCatalogKey()) return;
      const experts = (catalog?.experts || []).filter((expert) => expert?.expertType === 'team' || expert?.expertType === 'agent');
      setTeamExperts(experts);
      const bound = state?.expert?.id || '';
      setBoundExpertID(bound);
      setBoundExpertType(state?.expert?.expertType || '');
      if (sessionId) {
        setSelectedTeamID(bound);
      } else if (getSelectedTeamID() && !experts.some((expert) => expert.id === getSelectedTeamID())) {
        setSelectedTeamID('');
      }
    } catch (err) {
      if (key === getTeamCatalogKey()) {
        setTeamExperts([]);
        setBoundExpertID('');
        setBoundExpertType('');
        setError(err);
      }
    } finally {
      if (key === getTeamCatalogKey()) setTeamLoading(false);
    }
  }

  function selectTeamExpert(nextID) {
    const expert = getTeamExperts().find((item) => item.id === nextID);
    if (expert?.invalid) return;
    if (isNewSession()) {
      setSelectedTeamID(String(nextID || ''));
      return;
    }
    if (!currentSession() || isBusy()) return;
    setSelectedTeamID(String(nextID || ''));
  }

  async function applyTeamSelection() {
    const sessionId = currentSession();
    if (isNewSession() || !sessionId || getTeamApplying() || isBusy()) return;
    const expertID = getSelectedTeamID();
    const boundID = getBoundExpertID();
    if (expertID === boundID) return;
    const expert = getTeamExperts().find((item) => item.id === expertID);
    if (expert?.invalid) return;
    if (boundID && expertID && boundID !== expertID) {
      setNotice(tr()('chat.expertTeam.switchInExperts'));
      navigateTo('/experts');
      return;
    }
    clearBanners();
    setTeamApplying(true);
    try {
      const next = await apiPatchJSON(`/api/sessions/${encodeURIComponent(sessionId)}/expert`, { expertId: expertID });
      const bound = next?.expert?.id || '';
      setBoundExpertID(bound);
      setBoundExpertType(next?.expert?.expertType || '');
      setSelectedTeamID(bound);
      setNotice(bound ? tr()('chat.expertTeam.bound', { id: bound }) : tr()('chat.expertTeam.unbound'));
      await refreshSessions();
    } catch (err) {
      setError(err);
    } finally {
      setTeamApplying(false);
    }
  }

  async function toggleSkill(name, event) {
    const next = event.currentTarget.checked
      ? [...getActiveSkills(), name]
      : getActiveSkills().filter((item) => item !== name);
    const active = [...new Set(next)];
    setActiveSkills(active);
    const sessionId = currentSession();
    if (!sessionId) return;
    try {
      await apiPostJSON('/api/skillhub/set-active', { sessionId, names: active });
    } catch (err) {
      setError(err);
      await loadSkills();
    }
  }

  return {
    loadSkills,
    loadTeamExperts,
    selectTeamExpert,
    applyTeamSelection,
    toggleSkill
  };
}
