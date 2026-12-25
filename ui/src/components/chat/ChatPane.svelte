<script>
  import { onDestroy, onMount, tick } from 'svelte';
  import { get } from 'svelte/store';
  import { postJSON } from '../../lib/api.js';
  import { createChatScrollController } from '../../lib/chat-scroll-controller.js';
  import { createChatHistoryController } from '../../lib/chat-history-controller.js';
  import { createChatSubAgentsController } from '../../lib/chat-subagents-controller.js';
  import { createChatRunController } from '../../lib/chat-run-controller.js';
  import { createChatTeamController } from '../../lib/chat-team-controller.js';
  import { createChatModelController } from '../../lib/chat-model-controller.js';
  import { createChatApprovalsController } from '../../lib/chat-approvals-controller.js';
  import { buildTeamExpertOptions } from '../../lib/chat-experts.js';
  import { attachmentDownloadURL as buildAttachmentDownloadURL, attachmentPreviewTarget } from '../../lib/chat-attachments.js';
  import { filterHiddenSessionTools, isToolToggleVisible } from '../../lib/chat-tools.js';
  import { approvalSessionID, approvalHistoryFromRunEvents } from '../../lib/approval.js';
  import {
    sessions,
    capabilities,
    upsertSession,
    currentSession,
    selectedModel,
    modelCatalog,
    features,
    setError,
    setNotice,
    clearBanners,
    refreshSessions,
    resetSelectedModelToDefault,
    getSessionMessagesLatest,
    getSessionMessagesBefore,
    getSessionToolResult,
    getSessionSubAgents,
    getSessionSubAgentMessages,
    getSessionRunEvents,
    getSessionCapabilityEvents,
    getSessionRuntime,
    patchSessionRuntime,
    activeApproval,
    sessionToolOptions,
    sessionToolsFor,
    setSessionTools,
    moveSessionTools
  } from '../../lib/stores.js';
  import { shortID } from '../../lib/format.js';
  import {
    buildSessionEventSummary,
    buildSubAgentSummary
  } from '../../lib/chat-session-summary.js';
  import { resolveEffectiveProvider } from '../../lib/chat-models.js';
  import {
    canForkAssistantMessage,
    mergeLoadedSessionMessages,
    emptySessionView,
    isContextCompacting,
    viewFromSessionState,
    sessionStateWithView,
    normalizeToolResultDetail
  } from '../../lib/session-view.js';
  import {
    sessionRunStates,
    getSessionState,
    updateSessionState,
    isCompletionActive,
    isSessionRuntimeBusy,
    canStopSessionRuntime,
    setCompletionRun
  } from '../../lib/session-runs.js';
  import DirBrowser from '../DirBrowser.svelte';
  import { language, t } from '../../lib/preferences.js';
  import { errorDisplayMessage, normalizeErrorInfo } from '../../lib/run-error.js';
  import { route, navigate } from '../../lib/router.js';
  import { createSessionRuntimeManager, displayModeFromSnapshot } from '../../lib/chat-runtime-state.js';
  import { projectRunPermissions } from '../../lib/run-permissions.js';
  import { clearComposerDraft, readComposerDraft, writeComposerDraft } from '../../lib/composer-drafts.js';
  import { getScrollPosition, saveScrollPosition } from '../../lib/scroll-positions.js';
  import { sessionStateStore, forgetSessionStateStore } from '../../lib/session-store.js';
  import TrajectoryView from "./TrajectoryView.svelte";
  import SessionHeader from "./SessionHeader.svelte";
  import ChatLightbox from './ChatLightbox.svelte';
  import ChatTranscript from './ChatTranscript.svelte';
  import ChatComposer from './ChatComposer.svelte';
  import ChatApprovalCenter from './ChatApprovalCenter.svelte';
  import ChatQuestionModal from './ChatQuestionModal.svelte';
  import ChatMcpModal from './ChatMcpModal.svelte';
  import SubAgentModal from './SubAgentModal.svelte';
  import { Button } from '@ui-sdk/svelte/button';
  import { RefreshCw, BookOpen, ScanSearch, FlaskConical, Bug, Wand2, SlidersHorizontal, FileText, Network, ChevronDown, FolderOpen } from '@lucide/svelte';

  // A ChatPane renders exactly one session. The workbench passes an explicit
  // sessionId; the legacy single-chat wrapper passes the focused session (or
  // '' for a not-yet-created chat).
  export let sessionId = '';
  // Draft tabs have no session id yet. Their composer state is keyed by the
  // draft id so switching tabs (or refreshing) does not lose the text and
  // attachments the user already staged.
  export let draftKey = '';
  export let active = true;
  export let viewMode = '';
  export let initialWorkDir = '';
  export let onModeChange = null;
  export let onFocusSession = null;
  export let onSessionAllocated = null;

  let sessionID = sessionId || '';
  $: sessionID = sessionId || '';
  // Existing drafts are stored under the bare session id; drafts use a
  // separate namespace so a draft id can never collide with a session id.
  $: composerKey = draftKey ? `draft:${draftKey}` : sessionID;
  let selectedModelID = '';
  let paneStateStore = sessionStateStore(sessionID);
  $: paneStateStore = sessionStateStore(sessionID);
  $: paneState = $paneStateStore;
  // The canonical session view lives in sessionRunStates. This pane only
  // mirrors it: every transcript/run/runtime mutation goes through the shared
  // reducers or updateSessionState, so no local copy has to be "persisted"
  // back into the store when the pane switches tabs or unmounts.
  $: view = paneState ? viewFromSessionState(paneState) : emptySessionView();
  $: messages = view.messages;
  $: chatEvents = view.toolEvents;
  $: sessionRunEvents = view.runEvents;
  $: sessionCapabilityEvents = view.capabilityEvents;
  $: sessionRuntimeValue = view.runtime;
  $: sessionStreamCursor = view.cursor;
  $: streamUsesTranscript = Boolean(paneState?.streamUsesTranscript);
  $: optimisticRunEventID = paneState?.optimisticRunEventID || '';
  $: currentRunID = view.currentRunId;
  $: currentIntentID = view.intentId;
  $: currentRunAttempt = view.attempt;
  $: retryProgress = view.retry;
  $: lastRunError = view.lastError;
  $: subAgents = view.subAgents;
  $: subAgentTranscripts = view.subAgentTranscripts;
  $: hostedItems = view.hostedItems;
  $: earliestSeq = paneState?.earliestSeq ?? null;
  $: hasMoreHistory = Boolean(paneState?.hasMore);
  $: loadingHistory = Boolean(paneState?.loading);
  $: sessionHistoryLoadedFor = paneState?.historyLoaded ? sessionID : '';
  $: sessionStreamCompletedFor = view.streamCompleted ? sessionID : '';
  $: approvalHistory = approvalHistoryFromRunEvents(sessionRunEvents);
  $: syncSessionModel(sessionID, $selectedModel);
  // Hydrate the composer from its local draft whenever the pane switches to
  // another session/draft. dataUrl-only attachments are still in memory; after
  // a page reload only providerRef attachments remain and the rest are listed
  // as needing to be selected again.
  let prevComposerKey = null;
  $: if (composerKey !== prevComposerKey) {
    // Legacy single-chat can switch sessions without unmounting this pane;
    // save the outgoing composer before hydrating the next one.
    if (prevComposerKey && composerDirty) flushComposerDraft(prevComposerKey);
    prevComposerKey = composerKey;
    const saved = composerKey ? readComposerDraft(composerKey) : { text: '', attachments: [], missingAttachments: [] };
    prompt = saved.text;
    pendingAttachments = saved.attachments;
    preprocessMedia = false;
    composerDirty = false;
    composerHydrated = true;
    if (saved.missingAttachments.length > 0) {
      setNotice($t('chat.notice.attachmentsNeedReselect', { count: saved.missingAttachments.length }));
    }
  }
  // The catalog can resolve after the pane mounts (especially after a reload),
  // so a session without an explicit preference must adopt the settings default
  // instead of staying on the 'default' placeholder forever.
  $: if (selectedModelID === 'default' && $selectedModel && $selectedModel !== 'default') {
    selectedModelID = $selectedModel;
  }

  let prompt = '';
  let draftTimer = 0;
  let composerHydrated = false;
  let composerDirty = false;
  $: if (composerKey && composerHydrated && composerDirty) scheduleComposerDraft(composerKey, prompt, pendingAttachments);
  function scheduleComposerDraft(id, text, attachments) {
    if (!id) return;
    if (draftTimer) clearTimeout(draftTimer);
    draftTimer = setTimeout(() => {
      draftTimer = 0;
      writeComposerDraft(id, { text, attachments });
    }, 300);
  }
  function flushComposerDraft(key = composerKey) {
    if (!key || !composerDirty) return;
    if (draftTimer) clearTimeout(draftTimer);
    draftTimer = 0;
    writeComposerDraft(key, { text: prompt, attachments: pendingAttachments });
    composerDirty = false;
  }
  function discardComposerDraft() {
    if (draftTimer) clearTimeout(draftTimer);
    draftTimer = 0;
    if (composerKey) clearComposerDraft(composerKey);
    composerDirty = false;
  }
  let availableSkills = [];
  let activeSkills = [];
  let loadedSkillsKey = '';
  let historyLoadError = null;
  // Scroll-top auto-load gating: only user scrolls that enter the top zone
  // after the initial scroll-to-bottom may trigger history loading.
  // Programmatic scroll resets (refresh, session switch, content replacement
  // after a run) must not trigger it — one spurious event would cascade into
  // loading the entire history.
  let workDir = '';
  let dirBrowserOpen = false;
  let sessionCreated = false;
  let pendingAttachments = [];
  let preprocessMedia = false;
  $: if (!pendingAttachments.some((item) => /^(audio|video)\//i.test(item.mediaType))) preprocessMedia = false;
  let chatScroll;
  let retrySubmitting = false;
  let sessionToolKey = '__new__';
  let sessionTools = sessionToolsFor({}, sessionToolKey);
  let showSubAgentModal = false;
  let selectedSubAgentID = '';
  let subAgentModalMessages = [];
  let subAgentModalLoading = false;
  let subAgentModalError = '';
  let newSessionMode = '';
  let newSessionEndless = false;
  let runtimeDisplayMode = 'work';
  let runtimeUpdating = false;
  let approvalHistory = [];
  let runEventCursor = 0;
  let selectedProviderID = '';
  let providerID = '';
  let teamExperts = [];
  let selectedTeamID = '';
  let boundExpertID = '';
  let boundExpertType = '';
  let teamLoading = false;
  let teamApplying = false;
  let teamCatalogKey = '';
  let showApprovalCenter = false;
  // Approvals the user explicitly closed. A closed request stays pending (the
  // agent is still waiting for it) but must not keep re-opening the center; any
  // newer, not-dismissed request re-opens it so permission prompts are never
  // stranded inside the mode/runtime panel.
  let dismissedApprovalIDs = [];
  let showMCPConfig = false;
  let selectedApprovalID = '';
  let approvalSubmitting = false;
  let questionSubmitting = false;
  let selectedQuestionID = '';
  let selectedQuestionAnswers = {};
  // Full-size image preview (lightbox) over the transcript. urls is the gallery
  // opened from a thumbnail (message images, attachment previews, tool detail
  // images); index points at the currently displayed entry.
  let lightbox = null;
  let stopSubmitting = false;
  let runLifecycleVersion = 0;
  // Session runtime state (loading, PATCH updates, mode/display-mode, tool
  // capability sync) lives in the injected manager; it writes canonical
  // snapshots straight into sessionRunStates so every projection agrees.
  const runtimeManager = createSessionRuntimeManager({
    store: {
      get: () => (sessionID ? getSessionState(sessionID).runtime : null),
      set: (next) => {
        if (!sessionID) return;
        updateSessionState(sessionID, (state) => ({ ...state, runtime: next }));
      }
    },
    currentSession: () => sessionID,
    runLifecycle: () => runLifecycleVersion,
    isBusy: () => busy,
    getSessionRuntime,
    patchSessionRuntime,
    getSessionTools: () => sessionTools,
    setSessionTools,
    upsertSession,
    refreshSessions,
    onError: (err) => setError(err),
    onSnapshot: (next) => { runtimeDisplayMode = displayModeFromSnapshot(next); },
    onDisplayMode: (next) => { runtimeDisplayMode = next; },
    onNewSessionMode: (mode) => { newSessionMode = mode; },
    onUpdatingChange: (flag) => { runtimeUpdating = flag; }
  });

  const scrollController = createChatScrollController({
    currentSession: () => sessionID,
    scrollElement: () => chatScroll,
    nextTick: () => tick(),
    getScrollPosition,
    saveScrollPosition,
    canLoadMore: () => hasMoreHistory && !loadingHistory,
    onLoadMore: () => loadMoreHistory(),
    requestAnimationFrame: (cb) => requestAnimationFrame(cb),
    cancelAnimationFrame: (id) => cancelAnimationFrame(id)
  });
  const {
    handleChatScroll,
    restoreChatScroll,
    scrollChatToBottom,
    markHistoryAutoLoadWhenScrolled
  } = scrollController;

  // Session history loading/pagination lives in an injected controller; the
  // pane supplies its reactive identity, scroll element, and error slot.
  const historyController = createChatHistoryController({
    currentSession: () => sessionID,
    runLifecycle: () => runLifecycleVersion,
    tr: () => $t,
    loadLatest: getSessionMessagesLatest,
    loadBefore: getSessionMessagesBefore,
    loadRunEvents: getSessionRunEvents,
    loadCapabilityEvents: getSessionCapabilityEvents,
    loadRuntime: (id, version) => runtimeManager.load(id, version),
    getState: getSessionState,
    restoreScroll: (id) => restoreChatScroll(id),
    markAutoLoad: (id) => markHistoryAutoLoadWhenScrolled(id),
    setLoadError: (error) => { historyLoadError = error; },
    onLoadingStart: () => scrollController.clearAutoLoadReady(),
    scrollElement: () => chatScroll,
    nextTick: () => tick(),
    onScrollAdjusted: (top) => scrollController.onScrollAdjusted(top),
    setSessionCreated: () => { sessionCreated = true; }
  });
  const {
    loadSessionMessages,
    loadMoreHistory,
    loadSessionEvents,
    invalidate: invalidateHistoryLoads
  } = historyController;

  const subAgentController = createChatSubAgentsController({
    currentSession: () => sessionID,
    tr: () => $t,
    getSubAgents: () => subAgents,
    getTranscripts: () => subAgentTranscripts,
    isModalOpen: () => showSubAgentModal,
    getSelectedAgentID: () => selectedSubAgentID,
    setSelectedAgentID: (id) => { selectedSubAgentID = id; },
    setModalOpen: (open) => { showSubAgentModal = open; },
    setModalMessages: (messages) => { subAgentModalMessages = messages; },
    setModalLoading: (loading) => { subAgentModalLoading = loading; },
    setModalError: (error) => { subAgentModalError = error; },
    loadAgents: getSessionSubAgents,
    loadMessages: getSessionSubAgentMessages
  });
  const {
    loadSubAgents,
    loadSubAgentMessages,
    scheduleSubAgentRefresh,
    openSubAgentModal,
    closeSubAgentModal,
    selectSubAgent,
    handleSubAgentEffects
  } = subAgentController;

  const runController = createChatRunController({
    tr: () => $t,
    getState: () => ({
      sessionID,
      runtime: sessionRuntimeValue,
      runID: currentRunID,
      intentID: currentIntentID,
      optimisticRunEventID,
      prompt,
      pendingAttachments,
      preprocessMedia,
      maxRunRequestBytes: $capabilities?.maxRunRequestBytes,
      apiEnabled,
      selectedModelSupportsImages,
      isNewSession,
      selectedModelID,
      providerID,
      newSessionMode,
      newSessionEndless,
      selectedTeamID,
      selectedTeamInvalid,
      activeSkills,
      visibleSessionTools,
      workDir,
      activeSession,
      activeSessionWorkDir,
      runtimeMode,
      messagesLength: messages.length,
      busy,
      canStop,
      stopSubmitting,
      retrySubmitting,
      persistentRunError
    }),
    getRunLifecycle: () => runLifecycleVersion,
    bumpRunLifecycle: () => ++runLifecycleVersion,
    allocateSession,
    applyViewReducer: applySessionViewReducer,
    loadRuntime: (id, lifecycle) => runtimeManager.load(id, lifecycle),
    loadSessionMessages,
    loadSubAgents,
    scrollChatToBottom,
    clearComposerInput: () => {
      prompt = '';
      pendingAttachments = [];
      discardComposerDraft();
    },
    setSessionCreated: () => { sessionCreated = true; },
    setRuntimeDisplayMode: (mode) => { runtimeDisplayMode = mode; },
    setStopSubmitting: (flag) => { stopSubmitting = flag; },
    setRetrySubmitting: (flag) => { retrySubmitting = flag; }
  });
  const {
    sendPrompt,
    retryRun,
    stop,
    reloadRunStatus
  } = runController;

  const teamController = createChatTeamController({
    tr: () => $t,
    currentSession: () => sessionID,
    currentWorkDir: () => activeSessionWorkDir || workDir.trim(),
    isNewSession: () => isNewSession,
    isBusy: () => busy,
    apiEnabled: () => apiEnabled,
    getAvailableSkills: () => availableSkills,
    setAvailableSkills: (skills) => { availableSkills = skills; },
    getActiveSkills: () => activeSkills,
    setActiveSkills: (skills) => { activeSkills = skills; },
    getTeamExperts: () => teamExperts,
    setTeamExperts: (experts) => { teamExperts = experts; },
    getSelectedTeamID: () => selectedTeamID,
    setSelectedTeamID: (id) => { selectedTeamID = id; },
    getBoundExpertID: () => boundExpertID,
    setBoundExpertID: (id) => { boundExpertID = id; },
    setBoundExpertType: (type) => { boundExpertType = type; },
    setTeamLoading: (loading) => { teamLoading = loading; },
    getTeamApplying: () => teamApplying,
    setTeamApplying: (applying) => { teamApplying = applying; },
    getTeamCatalogKey: () => teamCatalogKey
  });
  const {
    loadSkills,
    loadTeamExperts,
    selectTeamExpert,
    applyTeamSelection,
    toggleSkill
  } = teamController;

  const modelController = createChatModelController({
    currentSession: () => sessionID,
    getSelectedModelID: () => selectedModelID,
    setSelectedModelID: (id) => { selectedModelID = id; },
    getSelectedProviderID: () => selectedProviderID,
    setSelectedProviderID: (id) => { selectedProviderID = id; },
    getCatalog: () => $modelCatalog
  });
  const {
    syncSession: syncSessionModel,
    selectModel,
    handleProviderChange
  } = modelController;

  const approvalsController = createChatApprovalsController({
    currentSession: () => sessionID,
    applyViewReducer: applySessionViewReducer,
    isApprovalSubmitting: () => approvalSubmitting,
    setApprovalSubmitting: (flag) => { approvalSubmitting = flag; },
    isQuestionSubmitting: () => questionSubmitting,
    setQuestionSubmitting: (flag) => { questionSubmitting = flag; },
    setSelectedApprovalID: (id) => { selectedApprovalID = id; },
    setShowApprovalCenter: (open) => { showApprovalCenter = open; },
    setSelectedQuestionID: (id) => { selectedQuestionID = id; },
    clearQuestionAnswer: (questionId) => { delete selectedQuestionAnswers[questionId]; }
  });
  const {
    respondApproval,
    respondQuestion
  } = approvalsController;

  $: chatView = viewMode || ($route.query?.view === 'trajectory' ? 'trajectory' : 'chat');
  $: activeSession = ($sessions || []).find((item) => item?.id === sessionID);
  $: channelBadge = activeSession?.channelLabel || $t('sessions.local');

  function focusSession(id) {
    if (!id) return;
    if (onFocusSession) onFocusSession(id);
    else currentSession.set(id);
  }

  function allocateSession(id) {
    if (!id) return;
    if (onSessionAllocated) onSessionAllocated(id);
    else currentSession.set(id);
  }

  function setChatView(view) {
    if (onModeChange) {
      onModeChange(view === 'trajectory' ? 'trajectory' : 'chat');
      return;
    }
    const params = new URLSearchParams();
    if (sessionID) params.set('session', sessionID);
    if (view === 'trajectory') params.set('view', 'trajectory');
    const query = params.toString();
    navigate(query ? `/chat?${query}` : '/chat');
  }

  const suggestions = [
    { key: 'projectSummary', icon: BookOpen },
    { key: 'reviewChanges', icon: ScanSearch },
    { key: 'addTests', icon: FlaskConical },
    { key: 'fixTests', icon: Bug },
    { key: 'refactor', icon: Wand2 },
    { key: 'configAudit', icon: SlidersHorizontal },
    { key: 'readme', icon: FileText },
    { key: 'multiAgent', icon: Network }
  ];

  // webSearch is MothX's configured local search capability. Provider-native
  // hosted tools are intentionally not listed here because they are enabled by
  // their provider/API rather than a WebUI session switch.
  const toolToggles = [
    { key: 'webSearch', label: 'web_search' },
    { key: 'browser', label: 'browser' },
    { key: 'a2aMaster', label: 'a2aMaster' },
    { key: 'multiAgent', label: 'subagent' },
    { key: 'workflows', label: 'workflow' }
  ];

  function resolveAttachmentDownloadURL(attachment) {
    return buildAttachmentDownloadURL(attachment, sessionID, $capabilities);
  }

  // Reset or load state when the selected session changes.
  let prevSession = sessionID;
  onMount(() => {
    if (sessionID) {
      loadSessionMessages(sessionID);
    } else if (initialWorkDir && !workDir) {
      workDir = initialWorkDir;
    }
    loadSkills();
  });
  onDestroy(() => {
    flushComposerDraft();
    scrollController.saveCurrentScrollPosition();
    if (sessionID) forgetSessionStateStore(sessionID);
    subAgentController.dispose();
    scrollController.dispose();
  });

  $: {
    const nextSession = sessionID;
    if (nextSession !== prevSession) {
      newSessionEndless = false;
      if (prevSession) forgetSessionStateStore(prevSession);
      invalidateHistoryLoads();
      scrollController.resetSessionState();
      closeSubAgentModal();
      activeApproval.set(null);
      selectedApprovalID = '';
      if (nextSession === '') {
        runtimeDisplayMode = 'work';
        sessionCreated = false;
        workDir = '';
        selectedTeamID = '';
        boundExpertID = '';
        boundExpertType = '';
        resetSelectedModelToDefault();
        scrollController.setFollowOutput(true);
      } else {
        const cached = getSessionState(nextSession);
        if (cached.historyLoaded || isCompletionActive(cached)) {
          // The pane renders from sessionRunStates, so a session that is still
          // cached is immediately visible; only scroll/pagination UI resets.
          sessionCreated = true;
          runtimeDisplayMode = displayModeFromSnapshot(cached.runtime);
          void restoreChatScroll(nextSession);
          markHistoryAutoLoadWhenScrolled(nextSession);
        } else {
          loadSessionMessages(nextSession);
        }
      }
      prevSession = nextSession;
    }
  }

  // applySessionViewReducer runs a pure view reducer for session `id` and
  // writes the result back into the canonical sessionRunStates entry. Every
  // pane renders from the same store, so this is the only write path for
  // optimistic submissions and protocol resolutions.
  function applySessionViewReducer(id, reduce, { scroll = false } = {}) {
    if (!id || typeof reduce !== 'function') return { effects: {} };
    let effects = {};
    let previousMessages = null;
    updateSessionState(id, (state) => {
      previousMessages = state.messages;
      const result = reduce(viewFromSessionState(state));
      effects = result.effects || {};
      return sessionStateWithView(state, result.view);
    });
    if (id === sessionID) {
      if (effects.forceScroll) scrollChatToBottom({ force: true });
      else if ((scroll || effects.scroll) && previousMessages !== getSessionState(id).messages) scrollChatToBottom();
    }
    return { effects };
  }

  // Enable scroll-top auto-loading only after the initial scroll-to-bottom
  // completed. The double rAF runs after scrollChatToBottom's own rAF, so
  // scroll events fired by programmatic resets during loading are ignored.
  // isOlderThanLoadedHistory reports whether a replayed transcript frame is
  // older than the session's loaded history window. Such frames belong to the
  // paginated region and are fetched on demand via REST instead.
  $: selectedRunState = sessionID ? $sessionRunStates[sessionID] : null;
  $: effectiveSessionRuntime = sessionRuntimeValue || selectedRunState?.runtime || null;
  // The local completion covers the short interval before admission returns;
  // after that, Runtime's execution snapshot is the single source of truth.
  $: busy = isCompletionActive(selectedRunState) || isSessionRuntimeBusy(effectiveSessionRuntime);
  $: canStop = isCompletionActive(selectedRunState) || canStopSessionRuntime(effectiveSessionRuntime);
  $: serverDefaultMode = String($modelCatalog.defaultMode || '').trim() || 'agent';
  $: effectiveNewSessionMode = newSessionMode || serverDefaultMode;
  $: runtimeMode = sessionRuntimeValue?.mode || activeSession?.mode || (!sessionID ? effectiveNewSessionMode : serverDefaultMode);
  $: activeRunPermissions = projectRunPermissions(effectiveSessionRuntime, selectedRunState, runtimeMode);
  $: pendingApprovalCount = (sessionRuntimeValue?.pendingApprovals || []).length;
  $: pendingQuestions = sessionRuntimeValue?.pendingQuestions || [];
  $: pendingQuestionCount = pendingQuestions.length;
  $: selectedQuestion = pendingQuestions.find((question) => question?.questionId === selectedQuestionID) || pendingQuestions[0] || null;
  $: {
    // Auto-pop the approval center from state, not only from the transient
    // approval_request event: a request can arrive while this session is not
    // the visible one (replay after refresh, background observer, session
    // switch) and would otherwise stay hidden behind the mode/runtime badge.
    const pending = sessionRuntimeValue?.pendingApprovals || [];
    if (pending.length === 0) {
      if (selectedApprovalID) {
        selectedApprovalID = '';
        if (active) activeApproval.set(null);
      }
      if (dismissedApprovalIDs.length) dismissedApprovalIDs = [];
    } else {
      let next = pending.find((approval) => approval.approvalId === selectedApprovalID);
      if (!next) {
        // A request the user has not explicitly closed is selected. A newer
        // request replaces the previous selection.
        next = pending.find((approval) => !dismissedApprovalIDs.includes(approval.approvalId)) || pending[0];
        selectedApprovalID = next.approvalId;
      }
      // Selecting the owning pane (attention bell, tab click, initial mount)
      // must reveal an approval that arrived while the pane was in the
      // background. A dismissed request stays suppressed until it resolves.
      if (active && !dismissedApprovalIDs.includes(next.approvalId)) {
        activeApproval.set(next);
        showApprovalCenter = true;
      }
    }
  }
  $: selectedApproval = (sessionRuntimeValue?.pendingApprovals || []).find((approval) => approval.approvalId === selectedApprovalID)
    || (approvalSessionID($activeApproval, '') === sessionID ? $activeApproval : null)
    || null;
  $: sessionToolKey = sessionID || '__new__';
  $: sessionTools = sessionToolsFor($sessionToolOptions, sessionToolKey, activeSession || $features);
  $: availableToolToggles = toolToggles.filter((item) => isToolToggleVisible(item, $features));
  $: visibleSessionTools = filterHiddenSessionTools(sessionTools, $features);
  $: sessionEventSummary = buildSessionEventSummary(sessionRunEvents, sessionCapabilityEvents, activeSessionWorkDir, selectedModelID);
  $: subAgentSummary = buildSubAgentSummary(subAgents, $t);
  // The model catalog is resolved server-side with the same provider-factory
  // logic the TUI uses; the picker only projects it.
  $: catalogModels = $modelCatalog.models || [];
  $: providerOptions = ($modelCatalog.providers || []).map((id) => ({ value: id, label: id, id }));
  $: providerID = resolveEffectiveProvider(selectedProviderID, selectedModelID, $modelCatalog, providerOptions);
  $: providerModels = providerID
    ? catalogModels.filter((m) => m.provider === providerID)
    : catalogModels;
  $: activeModel = catalogModels.find((m) => m.id === selectedModelID && m.provider === providerID);
  $: selectedModelSupportsImages = (activeModel?.input || []).includes('image');
  $: apiEnabled = $features.api;
  $: persistentRunError = lastRunError && !messages.some((message) => message?.transientError && message?.runId === lastRunError?.runId)
    ? lastRunError
    : null;
  $: persistentRunErrorMessage = persistentRunError
    ? errorDisplayMessage(persistentRunError, $t, $t('chat.taskFailed'))
    : '';
  $: skillNames = activeSkills;
  $: skillsWorkDir = activeSessionWorkDir || workDir.trim();
  $: skillsContextKey = `${sessionID || ''}:${skillsWorkDir}`;
  $: if (apiEnabled && skillsContextKey && skillsContextKey !== loadedSkillsKey) {
    loadedSkillsKey = skillsContextKey;
    loadSkills();
  }
  $: isNewSession = !sessionID && !sessionCreated;
  $: activeToolCount = availableToolToggles.filter(i => sessionTools[i.key]).length;
  $: activeSessionWorkDir = activeSession?.workDir || workDir.trim();
  $: teamExpertOptions = buildTeamExpertOptions(teamExperts, $t, $language);
  $: teamSelectionBound = boundExpertID;
  $: teamSelectionChanged = selectedTeamID !== teamSelectionBound;
  $: teamMustFork = boundExpertID && selectedTeamID && boundExpertID !== selectedTeamID;
  $: selectedTeamInvalid = Boolean(teamExperts.find((expert) => expert.id === selectedTeamID)?.invalid);
  $: teamCanApply = !isNewSession && !busy && !teamApplying && teamSelectionChanged && !teamMustFork && !selectedTeamInvalid;
  // An allocated ID is not a durable session until its first run has been
  // accepted. Keep using the new-chat catalog during that short interval so
  // the selector never queries a not-yet-materialized session.
  $: teamExpertSessionID = sessionID && sessionCreated ? sessionID : '';
  $: teamExpertCatalogContext = `${teamExpertSessionID || '__new__'}:${isNewSession ? workDir.trim() : activeSessionWorkDir}`;
  $: if (apiEnabled && teamExpertCatalogContext !== teamCatalogKey) {
    teamCatalogKey = teamExpertCatalogContext;
    void loadTeamExperts(teamExpertCatalogContext, teamExpertSessionID);
  }
  $: if (sessionID && activeSession?.workDir && workDir !== activeSession.workDir) {
    workDir = activeSession.workDir;
  }
  $: if (!selectedModelSupportsImages && pendingAttachments.some((a) => a.kind === 'image')) {
    pendingAttachments = pendingAttachments.filter((a) => a.kind !== 'image');
    composerDirty = true;
  }
  // The session-stream dispatcher is the only consumer of /ws/runs. Each
  // pane renders its own session's canonical state from sessionRunStates and
  // writes optimistic view changes back through the same reducer/store path.
  let lastHistoryReloadEpoch = 0;
  let lastSubAgentEpoch = 0;
  $: if (paneState?.effects) {
    const effects = paneState.effects;
    const historyEpoch = Number(effects.historyReloadEpoch || 0);
    if (historyEpoch !== lastHistoryReloadEpoch) {
      lastHistoryReloadEpoch = historyEpoch;
      if (historyEpoch > 0 && sessionID) loadSessionMessages(sessionID).catch(() => {});
    }
    const subAgentEpoch = Number(effects.subAgentEpoch || 0);
    if (subAgentEpoch !== lastSubAgentEpoch) {
      lastSubAgentEpoch = subAgentEpoch;
      if (subAgentEpoch > 0 && sessionID) loadSubAgents(sessionID).catch(() => {});
    }
  }

  function pick(text) {
    if (busy) return;
    prompt = text;
    sendPrompt();
  }

  // A POST can be accepted while its HTTP response is lost. Re-submit the
  // exact same body with the same idempotency key a bounded number of times so
  // Serve can return the existing Run instead of creating a second one. A
  // final failure is explicitly transport-unknown and never replays the
  // prompt through a new key.
  async function forkFromAssistantMessage(message) {
    if (!sessionID || !canForkAssistantMessage(messages, messages.indexOf(message), busy)) return;
    clearBanners();
    const key = globalThis.crypto?.randomUUID
      ? globalThis.crypto.randomUUID()
      : `webui-message-fork-${Date.now()}-${Math.random().toString(16).slice(2)}`;
    try {
      const result = await postJSON(`/api/sessions/${encodeURIComponent(sessionID)}/fork`, { atSeq: message.seq }, {
        headers: { 'Idempotency-Key': key }
      });
      if (!result?.sessionId) return;
      focusSession(result.sessionId);
      if (!onFocusSession) navigate(`/chat?session=${encodeURIComponent(result.sessionId)}`);
    } catch (err) {
      setError(err);
    }
  }

  // waitForRunCompletion uses local events for responsiveness, then queries
  // the canonical Run snapshot to converge after WS/SSE loss. Long-running
  // tasks are normal: an unconfirmed reconcile never fabricates a failed
  // terminal state. Polling backs off and keeps following the durable Run
  // until a terminal event/snapshot lands or the user cancels.
  // restoreChatScroll restores the per-session position saved before the pane
  // was unmounted. A pane that was following the output goes back to the
  // bottom (new content may have arrived while hidden); a pane the user had
  // scrolled up keeps its exact offset.
  async function updateToolOption(key, event) {
    const targetSession = sessionID;
    const previousTools = sessionTools;
    const nextTools = filterHiddenSessionTools({
      ...sessionTools,
      [key]: Boolean(event.currentTarget.checked)
    }, $features);
    setSessionTools(sessionToolKey, nextTools);
    if (!targetSession) return;
    try {
      const updated = await patchSessionRuntime(
        targetSession,
        { capabilities: { [key]: Boolean(event.currentTarget.checked) } }
      );
      if (targetSession === sessionID) {
        updateSessionState(targetSession, (state) => ({ ...state, runtime: updated }));
        setSessionTools(targetSession, { ...nextTools, [key]: Boolean(updated?.capabilities?.[key]?.enabled) });
        await loadSessionEvents(targetSession);
      }
      await refreshSessions();
    } catch (err) {
      setSessionTools(targetSession, previousTools);
      setError(err);
    }
  }

  async function chooseWorkDir() {
    const desktop = globalThis.__MOTHX_DESKTOP__;
    if (desktop?.chooseDirectory) {
      try {
        const selected = await desktop.chooseDirectory(workDir.trim());
        if (selected) workDir = selected;
      } catch (err) {
        setError(err);
      }
      return;
    }
    try {
      const result = await postJSON('/api/select-directory', { defaultPath: workDir.trim() }, { timeoutMs: 0 });
      if (result?.canceled === false && result?.path) {
        workDir = result.path;
      }
    } catch (err) {
      // The native OS picker can be unavailable (e.g. headless servers)
      // or fail to open (500/501). Fall back to the built-in web directory
      // browser so any directory stays selectable by default.
      if (err?.status === 501 || err?.status === 500) {
        dirBrowserOpen = true;
        return;
      }
      setError(err);
    }
  }

  // --- Image lightbox ---
  // All transcript image thumbnails (message images, attachment previews, tool
  // detail images) open the same full-size overlay so previews never send users
  // to a separate tab just to see the image.

  function openLightbox(urls, index = 0) {
    if (!urls?.length) return;
    lightbox = { urls, index: Math.min(Math.max(0, index), urls.length - 1) };
  }

  function closeLightbox() {
    lightbox = null;
  }

  function stepLightbox(dir) {
    if (!lightbox?.urls?.length) return;
    const count = lightbox.urls.length;
    lightbox = { ...lightbox, index: (lightbox.index + dir + count) % count };
  }

  // Intercept clicks on image attachments: preview in the lightbox instead of
  // navigating away. Non-image attachments keep their normal link behavior.
  function openAttachmentPreview(event, attachment, attachments = []) {
    const target = attachmentPreviewTarget(attachment, attachments, resolveAttachmentDownloadURL);
    if (!target) return;
    event.preventDefault();
    openLightbox(target.gallery, target.index);
  }


  // handleSubAgentEffects applies view-only side effects reported by reducers
  // (sub-agent list refresh, open modal sync). Visible session only.
  // The history view is a live stream. Keep the newest event visible after the
  // modal opens and whenever the selected sub-agent receives another event.

  $: selectedSubAgent = subAgents.find((item) => item.id === selectedSubAgentID) || null;

  async function loadToolResultDetail(msg, event) {
    if (!event.currentTarget.open || !msg.hasDetail || msg.detailLoaded || msg.detailLoading) return;
    if (!sessionID || !msg.toolCallId) return;
    msg.detailLoading = true;
    msg.detailError = '';
    touchMessages();
    try {
      const detail = await getSessionToolResult(sessionID, msg.toolCallId);
      msg.detail = normalizeToolResultDetail(detail);
      msg.detailLoaded = true;
    } catch (err) {
      msg.detailError = err instanceof Error ? err.message : String(err || $t('chat.tool.detailLoadFailed'));
    } finally {
      msg.detailLoading = false;
      touchMessages();
    }
  }

  // Tool detail is mutated in place on a renderer-owned message object; cloning
  // the array is the minimal store write needed to re-render the pane.
  function touchMessages() {
    if (!sessionID) return;
    updateSessionState(sessionID, (state) => ({ ...state, messages: [...state.messages] }));
  }

</script>

<section class="chat-view">
  <SessionHeader
    title={activeSession?.title && activeSession.title !== sessionID
      ? activeSession.title
      : (activeSession?.preview || (sessionID ? shortID(sessionID) : ''))}
    channelLabel={activeSession?.channelLabel || ''}
    sessionID={sessionID}
    workDir={sessionID ? activeSessionWorkDir : ''}
    view={chatView}
    {busy}
    compacting={busy && isContextCompacting(view, optimisticRunEventID)}
    runPermissions={activeRunPermissions}
    onViewChange={setChatView}
  />
  {#if chatView === 'trajectory'}
    <TrajectoryView
      sessionID={sessionID}
      messages={messages}
      runEvents={sessionRunEvents}
      capabilityEvents={sessionCapabilityEvents}
      toolEvents={chatEvents}
      busy={busy}
    />
  {:else}
  {#if subAgentSummary.visible}
    <button type="button" class="subagent-strip" on:click={() => openSubAgentModal()}>
      <span class="dot {subAgentSummary.failed > 0 ? 'error' : subAgentSummary.running > 0 ? 'running' : 'done'}"></span>
      <strong>{$t('chat.subagents.title')}</strong>
      <span>{subAgentSummary.label}</span>
      <em>{$t('chat.subagents.open')}</em>
    </button>
  {/if}
  <div class="chat-scroll" bind:this={chatScroll} on:scroll={handleChatScroll}>
    {#if loadingHistory}
      <div class="chat-history-loading">{$t('common.loading')}</div>
    {/if}
    {#if historyLoadError}
      <div class="chat-history-error" role="alert">
        <span>{errorDisplayMessage(historyLoadError, $t, $t('chat.history.loadFailed'))}</span>
        <Button type="button" data-variant="ghost" data-size="sm" onclick={() => loadSessionMessages(sessionID)}>
          <RefreshCw size={14} />
          <span>{$t('chat.history.retryLoad')}</span>
        </Button>
      </div>
    {/if}
    {#if messages.length === 0 && !busy}
      <div class="welcome">
        <h2>{$t('chat.welcome')}</h2>
        {#if isNewSession && !workDir.trim()}
          <p class="welcome-workdir-hint">
            <FolderOpen size={16} strokeWidth={1.8} aria-hidden="true" />
            <span>{$t('chat.workDirPrompt')}</span>
          </p>
        {:else}
          <p class="welcome-hint">{$t('chat.welcomeHint')}</p>
          <div class="suggestions suggestions-primary">
            {#each suggestions.slice(0, 4) as item (item.key)}
              <button
                type="button"
                class="chip suggestion-chip"
                disabled={!apiEnabled}
                title={$t(`chat.suggestion.${item.key}`)}
                on:click={() => pick($t(`chat.suggestion.${item.key}`))}
              >
                <svelte:component this={item.icon} size={15} strokeWidth={1.8} aria-hidden="true" />
                <span>{$t(`chat.suggestionLabel.${item.key}`)}</span>
              </button>
            {/each}
          </div>
          <details class="suggestion-more">
            <summary>
              <span>{$t('chat.suggestion.more')}</span>
              <ChevronDown size={14} strokeWidth={1.8} aria-hidden="true" />
            </summary>
            <div class="suggestions suggestions-secondary">
              {#each suggestions.slice(4) as item (item.key)}
                <button
                  type="button"
                  class="chip suggestion-chip"
                  disabled={!apiEnabled}
                  title={$t(`chat.suggestion.${item.key}`)}
                  on:click={() => pick($t(`chat.suggestion.${item.key}`))}
                >
                  <svelte:component this={item.icon} size={15} strokeWidth={1.8} aria-hidden="true" />
                  <span>{$t(`chat.suggestionLabel.${item.key}`)}</span>
                </button>
              {/each}
            </div>
          </details>
        {/if}
      </div>
    {:else}
      <ChatTranscript
        {messages}
              {busy}
              {retryProgress}
              {retrySubmitting}
              {runtimeDisplayMode}
              sessionKey={sessionID || draftKey || ''}
              runEvents={sessionRunEvents}
              {persistentRunError}
              {persistentRunErrorMessage}
              {hostedItems}
              {sessionEventSummary}
              attachmentDownloadURL={resolveAttachmentDownloadURL}
              onOpenLightbox={openLightbox}
              onScrollBottom={() => scrollChatToBottom()}
              onOpenAttachmentPreview={openAttachmentPreview}
              onForkMessage={forkFromAssistantMessage}
              onRetryRun={retryRun}
              onReloadRunStatus={reloadRunStatus}
              onLoadToolResultDetail={loadToolResultDetail}
      />
      {#if sessionRuntimeValue?.planVersion && !busy && !loadingHistory}
        <div class="suggestions" role="group" aria-label={$t('chat.command.plan')}>
          {#each [['execute', `/plan execute ${sessionRuntimeValue.planVersion}`], ['continue', '/plan continue'], ['end', '/plan end']] as action}
            <Button type="button" data-variant="ghost" data-size="sm"
              disabled={!apiEnabled || !!prompt || pendingAttachments.length > 0}
              onclick={() => pick(action[1])}>{$t(`chat.plan.${action[0]}`)}</Button>
          {/each}
        </div>
      {/if}
    {/if}
  </div>
  {/if}

  <ChatComposer
    bind:prompt
    bind:pendingAttachments
    bind:preprocessMedia
    {apiEnabled}
    {busy}
    {canStop}
    {stopSubmitting}
    {isNewSession}
    {workDir}
    {sessionID}
    modelSupportsImages={selectedModelSupportsImages}
    modelInputs={activeModel?.input}
    mediaLimits={activeModel?.mediaLimits}
    {activeSkills}
    {availableSkills}
    {sessionTools}
    {availableToolToggles}
    {activeToolCount}
    {providerID}
    {providerOptions}
    {providerModels}
    {selectedModelID}
    activeModelName={activeModel?.name || ''}
    {selectedTeamID}
    {teamExpertOptions}
    {teamLoading}
    {teamApplying}
    {teamSelectionChanged}
    {teamMustFork}
    {teamCanApply}
    {runtimeMode}
    {runtimeDisplayMode}
    {runtimeUpdating}
    {pendingApprovalCount}
    runPermissions={activeRunPermissions}
    onSend={sendPrompt}
    endless={isNewSession ? newSessionEndless : !!effectiveSessionRuntime?.endless}
    onEndlessChange={(enabled) => {
      if (isNewSession) newSessionEndless = enabled;
      else runController.setEndless(enabled);
    }}
    onStop={stop}
    onDirty={() => { composerDirty = true; }}
    onSelectModel={selectModel}
    onProviderChange={handleProviderChange}
    onSelectTeamExpert={selectTeamExpert}
    onApplyTeam={applyTeamSelection}
    onModeChange={(mode) => runtimeManager.setMode(mode)}
    onDisplayModeChange={(mode) => {
      if (mode === 'code' || mode === 'work') runtimeDisplayMode = mode;
      runtimeManager.setDisplayMode(mode);
    }}
    onOpenApprovalCenter={() => (showApprovalCenter = true)}
    onChooseWorkDir={chooseWorkDir}
    onToggleSkill={toggleSkill}
    onToolOptionChange={updateToolOption}
    onOpenMcp={() => (showMCPConfig = true)}
  />
</section>

<DirBrowser
  bind:open={dirBrowserOpen}
  initialPath={workDir.trim()}
  on:select={(e) => { if (e.detail?.path) workDir = e.detail.path; }}
/>

<ChatLightbox lightbox={lightbox} {active} onClose={closeLightbox} onStep={stepLightbox} />

<ChatApprovalCenter
  open={showApprovalCenter}
  {selectedApproval}
  pendingApprovals={sessionRuntimeValue?.pendingApprovals || []}
  {selectedApprovalID}
  {approvalHistory}
  {runtimeMode}
  submitting={approvalSubmitting}
  onClose={() => (showApprovalCenter = false)}
  onDismiss={() => {
    dismissedApprovalIDs = selectedApprovalID ? [...dismissedApprovalIDs, selectedApprovalID] : dismissedApprovalIDs;
    showApprovalCenter = false;
  }}
  onSelect={(value) => {
    selectedApprovalID = value;
    activeApproval.set((sessionRuntimeValue?.pendingApprovals || []).find((approval) => approval.approvalId === selectedApprovalID) || null);
  }}
  onRespond={respondApproval}
/>

<ChatQuestionModal
  open={active && Boolean(selectedQuestion)}
  question={selectedQuestion}
  pendingCount={pendingQuestionCount}
  submitting={questionSubmitting}
  onAnswer={respondQuestion}
/>

<ChatMcpModal
  open={showMCPConfig}
  {sessionID}
  workDir={activeSession?.workDir || ''}
  onClose={() => (showMCPConfig = false)}
/>

<SubAgentModal
  open={showSubAgentModal}
  {subAgents}
  {selectedSubAgentID}
  {selectedSubAgent}
  messages={subAgentModalMessages}
  loading={subAgentModalLoading}
  error={subAgentModalError}
  onClose={closeSubAgentModal}
  onSelect={selectSubAgent}
  onRetry={() => selectedSubAgentID ? loadSubAgentMessages(selectedSubAgentID) : loadSubAgents(sessionID)}
/>
