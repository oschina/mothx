<script>
  import { onDestroy, onMount } from 'svelte';
  import SplitView from './SplitView.svelte';
  import Pane from './Pane.svelte';
  import TabStrip from './TabStrip.svelte';
  import EmptyPane from './EmptyPane.svelte';
  import PlanPanel from './PlanPanel.svelte';
  import ChangesPanel from './ChangesPanel.svelte';
  import FilesPanel from './FilesPanel.svelte';
  import { BUILTIN_PRESETS } from '../../lib/workbench/presets.js';
  import { collectLeaves, collectTabs, findTab } from '../../lib/workbench/model.js';
  import { getSessionState, isCompletionActive, isSessionRuntimeBusy } from '../../lib/session-runs.js';
  import { sessionRunStates } from '../../lib/session-runs.js';
  import { t } from '../../lib/preferences.js';
  import {
    CHANGES_SIZE_KEY,
    FILES_SIZE_KEY,
    PLAN_MAX,
    PLAN_MIN,
    PLAN_SIZE_KEY,
    TERMINAL_MIN,
    TERMINAL_SIZE_KEY,
    clampPlanWidth,
    clampTerminalHeight,
    readPanelSize,
    writePanelSize
  } from '../../lib/panel-sizes.js';

  export let state;
  export let mobile = false;
  export let width = 0;
  export let terminalOpen = false;
  export let terminalSessionId = '';
  export let terminalAvailable = false;
  export let onResize = () => {};
  export let onSelectTab = () => {};
  export let onCloseTab = () => {};
  export let onCloseOthers = () => {};
  export let onCloseRight = () => {};
  export let onFocusGroup = () => {};
  export let onNewTask = () => {};
  export let onSplit = () => {};
  export let onRemoveGroup = () => {};
  export let onDropTab = (tabId, groupId, side, index) => {};
  export let onDragStartTab = () => {};
  export let onPreset = () => {};
  export let onReset = () => {};
  export let onToggleTerminal = () => {};
  // Explicitly opens the terminal dock (not a toggle) so the Files panel's
  // "open in web terminal" action can request the dock on from the parent.
  export let onOpenTerminal = () => {};
  export let onAttention = () => {};
  export let onMenu = () => {};
  export let pane;
  let planOpen = false;
  let changesOpen = false;
  let filesOpen = false;

  // Terminal dock height and plan panel width are local presentation state.
  // They survive reloads but deliberately stay out of the shared workbench
  // layout document.
  let mainEl;
  let bodyEl;
  let mainHeight = 0;
  let bodyWidth = 0;
  let terminalHeight = readPanelSize(TERMINAL_SIZE_KEY, 320);
  let planWidth = readPanelSize(PLAN_SIZE_KEY, 320);
  let changesWidth = readPanelSize(CHANGES_SIZE_KEY, 320);
  let filesWidth = readPanelSize(FILES_SIZE_KEY, 320);
  let terminalDragging = false;
  let planDragging = false;
  let changesDragging = false;
  let filesDragging = false;
  let dragCleanup = null;

  onMount(() => {
    const measure = () => {
      if (mainEl) {
        mainHeight = mainEl.clientHeight;
        terminalHeight = clampTerminalHeight(terminalHeight, mainHeight);
      }
      if (bodyEl) {
        bodyWidth = bodyEl.clientWidth;
        planWidth = clampPlanWidth(planWidth, bodyWidth);
        changesWidth = clampPlanWidth(changesWidth, bodyWidth);
        filesWidth = clampPlanWidth(filesWidth, bodyWidth);
      }
    };
    measure();
    const observer = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(measure);
    if (observer && mainEl) observer.observe(mainEl);
    if (observer && bodyEl) observer.observe(bodyEl);
    window.addEventListener('resize', measure);
    return () => {
      observer?.disconnect();
      window.removeEventListener('resize', measure);
    };
  });

  onDestroy(() => dragCleanup?.());

  function beginDrag(axis, onMove, onEnd) {
    dragCleanup?.();
    document.body.classList.add(axis === 'row' ? 'wb-resizing-row' : 'wb-resizing-col');
    const move = (event) => {
      event.preventDefault();
      onMove(event);
    };
    const finish = () => {
      document.body.classList.remove('wb-resizing-row', 'wb-resizing-col');
      window.removeEventListener('pointermove', move);
      window.removeEventListener('pointerup', finish);
      window.removeEventListener('pointercancel', finish);
      window.removeEventListener('blur', finish);
      dragCleanup = null;
      onEnd();
    };
    window.addEventListener('pointermove', move, { passive: false });
    window.addEventListener('pointerup', finish);
    window.addEventListener('pointercancel', finish);
    window.addEventListener('blur', finish);
    dragCleanup = finish;
  }

  function startTerminalResize(event) {
    if (event.button !== 0 || !mainEl) return;
    event.preventDefault();
    const rect = mainEl.getBoundingClientRect();
    terminalDragging = true;
    beginDrag(
      'row',
      (moveEvent) => {
        terminalHeight = clampTerminalHeight(rect.bottom - moveEvent.clientY, rect.height);
      },
      () => {
        terminalDragging = false;
        writePanelSize(TERMINAL_SIZE_KEY, terminalHeight);
      }
    );
  }

  function startPlanResize(event) {
    if (event.button !== 0 || !bodyEl) return;
    event.preventDefault();
    const rect = bodyEl.getBoundingClientRect();
    planDragging = true;
    beginDrag(
      'col',
      (moveEvent) => {
        planWidth = clampPlanWidth(rect.right - moveEvent.clientX, rect.width);
      },
      () => {
        planDragging = false;
        writePanelSize(PLAN_SIZE_KEY, planWidth);
      }
    );
  }

  function startChangesResize(event) {
    if (event.button !== 0 || !bodyEl) return;
    event.preventDefault();
    const rect = bodyEl.getBoundingClientRect();
    changesDragging = true;
    beginDrag(
      'col',
      (moveEvent) => {
        changesWidth = clampPlanWidth(rect.right - moveEvent.clientX, rect.width);
      },
      () => {
        changesDragging = false;
        writePanelSize(CHANGES_SIZE_KEY, changesWidth);
      }
    );
  }

  function startFilesResize(event) {
    if (event.button !== 0 || !bodyEl) return;
    event.preventDefault();
    const rect = bodyEl.getBoundingClientRect();
    filesDragging = true;
    beginDrag(
      'col',
      (moveEvent) => {
        filesWidth = clampPlanWidth(rect.right - moveEvent.clientX, rect.width);
      },
      () => {
        filesDragging = false;
        writePanelSize(FILES_SIZE_KEY, filesWidth);
      }
    );
  }

  function terminalMax() {
    return Math.max(TERMINAL_MIN, Math.floor((mainHeight || 0) * 0.6));
  }

  function planMax() {
    return Math.max(PLAN_MIN, Math.min(PLAN_MAX, Math.floor((bodyWidth || 0) * 0.7)));
  }

  function handleTerminalResizeKey(event) {
    const step = event.shiftKey ? 48 : 16;
    if (event.key !== 'ArrowUp' && event.key !== 'ArrowDown') return;
    event.preventDefault();
    terminalHeight = clampTerminalHeight(
      terminalHeight + (event.key === 'ArrowUp' ? step : -step),
      mainHeight
    );
    writePanelSize(TERMINAL_SIZE_KEY, terminalHeight);
  }

  function handlePlanResizeKey(event) {
    const step = event.shiftKey ? 48 : 16;
    if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return;
    event.preventDefault();
    planWidth = clampPlanWidth(
      planWidth + (event.key === 'ArrowLeft' ? step : -step),
      bodyWidth
    );
    writePanelSize(PLAN_SIZE_KEY, planWidth);
  }

  function handleChangesResizeKey(event) {
    const step = event.shiftKey ? 48 : 16;
    if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return;
    event.preventDefault();
    changesWidth = clampPlanWidth(
      changesWidth + (event.key === 'ArrowLeft' ? step : -step),
      bodyWidth
    );
    writePanelSize(CHANGES_SIZE_KEY, changesWidth);
  }

  function resetTerminalHeight() {
    terminalHeight = clampTerminalHeight(Math.round((mainHeight || 0) * 0.4), mainHeight);
    writePanelSize(TERMINAL_SIZE_KEY, terminalHeight);
  }

  function resetPlanWidth() {
    planWidth = clampPlanWidth(320, bodyWidth);
    writePanelSize(PLAN_SIZE_KEY, planWidth);
  }

  function resetChangesWidth() {
    changesWidth = clampPlanWidth(320, bodyWidth);
    writePanelSize(CHANGES_SIZE_KEY, changesWidth);
  }

  function handleFilesResizeKey(event) {
    const step = event.shiftKey ? 48 : 16;
    if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return;
    event.preventDefault();
    filesWidth = clampPlanWidth(
      filesWidth + (event.key === 'ArrowLeft' ? step : -step),
      bodyWidth
    );
    writePanelSize(FILES_SIZE_KEY, filesWidth);
  }

  function resetFilesWidth() {
    filesWidth = clampPlanWidth(320, bodyWidth);
    writePanelSize(FILES_SIZE_KEY, filesWidth);
  }

  $: focusedGroupId = state?.attention?.focusedGroupId || '';
  $: leaves = state ? collectLeaves(state.frame?.center) : [];
  $: allTabs = state ? collectTabs(state) : [];
  $: focusedView = state?.view?.groups?.[focusedGroupId] || { tabs: [] };
  $: focusedTab = (focusedView.tabs || []).find((tab) => tab.id === focusedView.selectedTabId) || null;
  $: focusedSessionId = focusedTab?.kind === 'session' ? focusedTab.sessionId : '';
  $: if (!focusedSessionId) planOpen = false;
  // Git Changes targets the focused tab: a session tab resolves its persisted
  // cwd server-side; a draft tab uses its chosen work directory.
  $: changesSessionId = focusedTab?.kind === 'session' ? focusedTab.sessionId : '';
  $: changesWorkDir = focusedTab?.kind === 'draft' ? (focusedTab.workDir || '') : '';
  $: changesTargetKey = changesSessionId || changesWorkDir;
  $: if (!changesTargetKey) changesOpen = false;
  $: filesSessionId = changesSessionId;
  $: filesWorkDir = changesWorkDir;
  $: filesTargetKey = changesTargetKey;
  $: if (!filesTargetKey) filesOpen = false;
  // The terminal pane pulls in xterm (~250 kB). Load it the first time the
  // dock opens so the chat chunk stays small and sessions that never open a
  // terminal never download it.
  let TerminalPane = null;
  async function ensureTerminalPane() {
    if (TerminalPane) return;
    const module = await import('../terminal/TerminalPane.svelte');
    TerminalPane = module.default;
  }
  $: if (terminalOpen && terminalSessionId) ensureTerminalPane();

  // The Files panel can hand a browsed directory to the web terminal dock.
  // The request carries the path relative to the session cwd; switching the
  // focused session clears it so a stale subpath never leaks into a new root.
  let terminalCwd = '';
  let terminalSessionIdKey = '';
  $: if (terminalSessionIdKey !== terminalSessionId) {
    terminalSessionIdKey = terminalSessionId;
    terminalCwd = '';
  }

  function handleOpenWebTerminal(dirRel) {
    if (!terminalSessionId) return;
    terminalCwd = dirRel || '';
    onOpenTerminal();
  }
  $: splitPossible = !mobile && leaves.length > 1 && (width <= 0 || width / leaves.length >= 380);
  $: pendingCount = countPending($sessionRunStates, state);
  $: runningCount = countRunning($sessionRunStates, state);

  function countPending(states, value) {
    let total = 0;
    for (const tab of collectTabs(value || { frame: { center: { kind: 'group', id: '' } }, view: { groups: {} } })) {
      if (tab.kind !== 'session') continue;
      const runtime = states?.[tab.sessionId]?.runtime;
      total += (runtime?.pendingApprovals || []).length + (runtime?.pendingQuestions || []).length;
    }
    return total;
  }

  function countRunning(states, value) {
    let total = 0;
    for (const tab of collectTabs(value || { frame: { center: { kind: 'group', id: '' } }, view: { groups: {} } })) {
      if (tab.kind !== 'session') continue;
      const sessionState = states?.[tab.sessionId];
      if (isCompletionActive(sessionState) || isSessionRuntimeBusy(sessionState?.runtime)) total += 1;
    }
    return total;
  }

  function presetLabel(preset) {
    return $t(preset.name) || preset.id;
  }

  function presetActive(id) {
    const center = state?.frame?.center;
    if (!center) return false;
    if (id === 'single') return center.kind === 'group';
    if (center.kind !== 'split') return false;
    const children = center.children || [];
    if (id === 'two-column') return center.direction === 'horizontal' && children.length === 2 && children.every((child) => child.kind === 'group');
    if (id === 'two-row') return center.direction === 'vertical' && children.length === 2 && children.every((child) => child.kind === 'group');
    if (id === 'quad') {
      return center.direction === 'horizontal'
        && children.length === 2
        && children.every((child) => child.kind === 'split' && (child.children || []).every((leaf) => leaf.kind === 'group'));
    }
    return false;
  }

  function selectFromTabStrip(groupId, tabId) {
    onSelectTab(groupId, tabId);
  }
</script>

<div class="wb-root" class:wb-mobile={mobile}>
  <header class="wb-toolbar">
    {#if mobile}
      <button type="button" class="wb-tool wb-tool-menu" data-action="menu" onclick={onMenu} title={$t('sidebar.menu') || 'Menu'} aria-label={$t('sidebar.menu') || 'Menu'}>
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><path d="M4 7h16M4 12h16M4 17h16"/></svg>
      </button>
      <span class="wb-tool-divider"></span>
    {/if}
    <button type="button" class="wb-tool wb-tool-new" data-action="new-task" onclick={onNewTask} title={$t('workbench.newTask') || 'New task'} aria-label={$t('workbench.newTask') || 'New task'}>
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" aria-hidden="true"><path d="M12 5v14M5 12h14"/></svg>
    </button>
    {#if !mobile}
    <span class="wb-tool-divider"></span>
    <div class="wb-preset-group" role="group" aria-label={$t('workbench.layout') || 'Layout'}>
      {#each BUILTIN_PRESETS as preset (preset.id)}
        <button
          type="button"
          class="wb-tool wb-preset"
          class:active={presetActive(preset.id)}
          data-action={`preset-${preset.id}`}
          aria-pressed={presetActive(preset.id)}
          onclick={() => onPreset(preset.id)}
          title={presetLabel(preset)}
          aria-label={presetLabel(preset)}
        >
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <rect x="3.5" y="4.5" width="17" height="15" rx="2"/>
            {#if preset.id === 'two-column' || preset.id === 'quad'}<path d="M12 4.5v15"/>{/if}
            {#if preset.id === 'two-row' || preset.id === 'quad'}<path d="M3.5 12h17"/>{/if}
          </svg>
        </button>
      {/each}
    </div>
    <span class="wb-tool-divider"></span>
    <button type="button" class="wb-tool" data-action="split-horizontal" disabled={leaves.length >= 4} onclick={() => onSplit('horizontal')} title={leaves.length >= 4 ? $t('workbench.limit.pane', { limit: 4 }) : ($t('workbench.splitColumn') || 'Split right')} aria-label={$t('workbench.splitColumn') || 'Split right'}>
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3.5" y="4.5" width="17" height="15" rx="2"/><path d="M15.5 4.5v15"/><path d="M6.5 12h5m-1.8-1.8L11.5 12l-1.8 1.8"/></svg>
    </button>
    <button type="button" class="wb-tool" data-action="split-vertical" disabled={leaves.length >= 4} onclick={() => onSplit('vertical')} title={leaves.length >= 4 ? $t('workbench.limit.pane', { limit: 4 }) : ($t('workbench.splitRow') || 'Split down')} aria-label={$t('workbench.splitRow') || 'Split down'}>
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3.5" y="4.5" width="17" height="15" rx="2"/><path d="M3.5 15.5h17"/><path d="M12 6.5v5m-1.8-1.8L12 11.5l1.8-1.8"/></svg>
    </button>
    <button type="button" class="wb-tool" data-action="close-pane" disabled={leaves.length <= 1} onclick={() => onRemoveGroup(focusedGroupId)} title={$t('workbench.closePane') || 'Close pane'} aria-label={$t('workbench.closePane') || 'Close pane'}>
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3.5" y="4.5" width="17" height="15" rx="2"/><path d="m9.5 9.5 5 5m0-5-5 5"/></svg>
    </button>
    <button type="button" class="wb-tool" data-action="reset" onclick={onReset} title={$t('workbench.reset') || 'Reset layout'} aria-label={$t('workbench.reset') || 'Reset layout'}>
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 4v5h5"/><path d="M5.3 9a8 8 0 1 1 .7 5"/></svg>
    </button>
    {/if}
    <span class="wb-tool-spacer"></span>
    {#if focusedSessionId}
      <button type="button" class="wb-tool" class:active={planOpen} data-action="plan" onclick={() => (planOpen = !planOpen)} title={$t('workbench.plan') || 'Plan'} aria-label={$t('workbench.plan') || 'Plan'}>
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M9 6h11M9 12h11M9 18h11"/><path d="m3 6 1.5 1.5L7 5M3 12l1.5 1.5L7 11M3 18l1.5 1.5L7 17"/></svg>
      </button>
    {/if}
    <button type="button" class="wb-tool" class:active={changesOpen} data-action="changes" disabled={!changesTargetKey} onclick={() => (changesOpen = !changesOpen)} title={$t('workbench.changes') || 'Changes'} aria-label={$t('workbench.changes') || 'Changes'}>
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><circle cx="6" cy="6" r="2.5"/><circle cx="6" cy="18" r="2.5"/><circle cx="18" cy="6" r="2.5"/><path d="M6 8.5v7"/><path d="M15.5 6H9a3 3 0 0 0-3 3v0"/></svg>
    </button>
    <button type="button" class="wb-tool" class:active={filesOpen} data-action="files" disabled={!filesTargetKey} onclick={() => (filesOpen = !filesOpen)} title={$t('workbench.files') || 'Files'} aria-label={$t('workbench.files') || 'Files'}>
      <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M4 20h16a1 1 0 0 0 1-1V8a1 1 0 0 0-1-1h-7L11 4.5H4a1 1 0 0 0-1 1V19a1 1 0 0 0 1 1Z"/></svg>
    </button>
    {#if terminalAvailable}
      <button type="button" class="wb-tool" class:active={terminalOpen} data-action="terminal" onclick={onToggleTerminal} disabled={!terminalSessionId} title={$t('workbench.terminal') || 'Terminal'} aria-label={$t('workbench.terminal') || 'Terminal'}>
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="3" y="4" width="18" height="16" rx="2"/><path d="m7 9 3 3-3 3"/><path d="M13 15h4"/></svg>
      </button>
    {/if}
    {#if pendingCount > 0}
      <button type="button" class="wb-tool wb-attention" data-action="attention" data-count={pendingCount} onclick={onAttention} title={`${$t('workbench.attention') || 'Pending'}: ${pendingCount}`} aria-label={`${$t('workbench.attention') || 'Pending'}: ${pendingCount}`}>
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M18 8a6 6 0 0 0-12 0c0 7-3 8-3 8h18s-3-1-3-8"/><path d="M10.3 21a2 2 0 0 0 3.4 0"/></svg>
        <span class="wb-attention-count">{pendingCount}</span>
      </button>
    {/if}
  </header>

  <div class="wb-main" class:wb-terminal-open={terminalOpen && terminalSessionId} bind:this={mainEl}>
    <div class="wb-body" bind:this={bodyEl}>
      <div class="wb-panes">
      {#if mobile || !splitPossible}
        <section class="wb-single">
          {#if allTabs.length > 0}
            <TabStrip
              groupId={focusedGroupId}
              tabs={allTabs}
              selectedTabId={focusedTab?.id || ''}
              groupOfTab={(tabId) => findTab(state, tabId)?.groupId || focusedGroupId}
              onSelect={(groupId, tabId) => onSelectTab(findTab(state, tabId)?.groupId || groupId, tabId)}
              onClose={onCloseTab}
              {onCloseOthers}
              {onCloseRight}
              {onDragStartTab}
            />
          {/if}
          <div class="wb-single-body">
            {#if focusedTab}
              {@render pane(focusedGroupId, focusedTab)}
            {:else}
              <EmptyPane onNewTask={onNewTask} />
            {/if}
        </div>
      </section>
    {:else}
      {#snippet layoutPane(group)}
        <Pane
          {group}
          view={state?.view?.groups?.[group?.id] || { tabs: [] }}
          active={group?.id === focusedGroupId}
          {onSelectTab}
          {onCloseTab}
          {onCloseOthers}
          {onCloseRight}
          {onNewTask}
          {onFocusGroup}
          {onDragStartTab}
          {onDropTab}
          {pane}
        />
      {/snippet}
      <SplitView node={state?.frame?.center} {onResize} pane={layoutPane} />
    {/if}
      </div>
      {#if planOpen && focusedSessionId}
        {#if !mobile}
          <div
            class="wb-plan-resizer"
            class:dragging={planDragging}
            role="separator"
            aria-orientation="vertical"
            aria-label={$t('workbench.resize.plan')}
            aria-valuemin={PLAN_MIN}
            aria-valuemax={planMax()}
            aria-valuenow={Math.round(planWidth)}
            tabindex="0"
            title={$t('workbench.resize.hint')}
            onpointerdown={startPlanResize}
            onkeydown={handlePlanResizeKey}
            ondblclick={resetPlanWidth}
          ></div>
        {/if}
        <PlanPanel sessionId={focusedSessionId} {mobile} width={planWidth} onClose={() => (planOpen = false)} />
      {/if}
      {#if changesOpen && changesTargetKey}
        {#if !mobile}
          <div
            class="wb-plan-resizer"
            class:dragging={changesDragging}
            role="separator"
            aria-orientation="vertical"
            aria-label={$t('workbench.resize.changes')}
            aria-valuemin={PLAN_MIN}
            aria-valuemax={planMax()}
            aria-valuenow={Math.round(changesWidth)}
            tabindex="0"
            title={$t('workbench.resize.hint')}
            onpointerdown={startChangesResize}
            onkeydown={handleChangesResizeKey}
            ondblclick={resetChangesWidth}
          ></div>
        {/if}
        {#key changesTargetKey}
          <ChangesPanel sessionId={changesSessionId} workDir={changesWorkDir} {mobile} width={changesWidth} onClose={() => (changesOpen = false)} />
        {/key}
      {/if}
      {#if filesOpen && filesTargetKey}
        {#if !mobile}
          <div
            class="wb-plan-resizer"
            class:dragging={filesDragging}
            role="separator"
            aria-orientation="vertical"
            aria-label={$t('workbench.resize.files')}
            aria-valuemin={PLAN_MIN}
            aria-valuemax={planMax()}
            aria-valuenow={Math.round(filesWidth)}
            tabindex="0"
            title={$t('workbench.resize.hint')}
            onpointerdown={startFilesResize}
            onkeydown={handleFilesResizeKey}
            ondblclick={resetFilesWidth}
          ></div>
        {/if}
        {#key filesTargetKey}
          <FilesPanel
            sessionId={filesSessionId}
            workDir={filesWorkDir}
            {mobile}
            width={filesWidth}
            onClose={() => (filesOpen = false)}
            terminalAvailable={terminalAvailable && Boolean(focusedSessionId)}
            onOpenWebTerminal={handleOpenWebTerminal}
          />
        {/key}
      {/if}
    </div>

    {#if terminalOpen && terminalSessionId}
      <div
        class="wb-dock-resizer"
        class:dragging={terminalDragging}
        role="separator"
        aria-orientation="horizontal"
        aria-label={$t('workbench.resize.terminal')}
        aria-valuemin={TERMINAL_MIN}
        aria-valuemax={terminalMax()}
        aria-valuenow={Math.round(terminalHeight)}
        tabindex="0"
        title={$t('workbench.resize.hint')}
        onpointerdown={startTerminalResize}
        onkeydown={handleTerminalResizeKey}
        ondblclick={resetTerminalHeight}
      ></div>
      <div class="wb-terminal-dock" style={`height:${Math.round(terminalHeight)}px`}>
        {#if TerminalPane}
          <svelte:component this={TerminalPane} sessionId={terminalSessionId} active={true} initialCwd={terminalCwd} />
        {/if}
      </div>
    {/if}
  </div>
</div>

<style>
  .wb-root { display: flex; flex-direction: column; width: 100%; height: 100%; min-width: 0; min-height: 0; }
  .wb-toolbar { display: flex; align-items: center; gap: 2px; padding: 1px 10px; min-height: 30px; border-bottom: 1px solid var(--moth-border-subtle); background: color-mix(in srgb, var(--moth-surface-page) 92%, var(--bg-secondary)); overflow-x: auto; scrollbar-width: none; }
  .wb-toolbar::-webkit-scrollbar { display: none; }
  .wb-tool { display: inline-flex; align-items: center; justify-content: center; width: 28px; height: 28px; min-height: 0; padding: 0; border: 1px solid transparent; border-radius: 8px; background: transparent; color: var(--moth-text-secondary); cursor: pointer; flex: 0 0 auto; transition: background-color var(--moth-motion-fast) ease, color var(--moth-motion-fast) ease; }
  .wb-tool svg { width: 16px; height: 16px; }
  .wb-tool-menu { color: var(--moth-text-primary); }
  .wb-mobile .wb-toolbar { min-height: 43px; padding: 2px 10px; gap: 5px; border-bottom-color: var(--border); }
  .wb-mobile .wb-tool { width: 38px; height: 38px; border-radius: 9px; }
  .wb-mobile .wb-tool svg { width: 19px; height: 19px; }
  .wb-mobile .wb-tool-divider { margin: 0 4px; }
  .wb-tool:hover:not(:disabled) { background: var(--moth-brand-soft); color: var(--moth-text-primary); }
  .wb-tool:disabled { opacity: .35; cursor: default; }
  .wb-tool.active { background: color-mix(in srgb, var(--primary) 12%, var(--bg)); color: var(--primary-hover); box-shadow: inset 0 0 0 1px var(--moth-brand-line); }
  .wb-tool:focus-visible { outline: 2px solid var(--primary); outline-offset: 1px; }
  .wb-tool-new { color: var(--primary); }
  .wb-preset-group { display: inline-flex; align-items: center; gap: 2px; padding: 1px; border-radius: 9px; background: var(--moth-surface-secondary); flex: 0 0 auto; }
  .wb-preset { width: 26px; height: 26px; border-radius: 6px; }
  .wb-preset.active { background: var(--bg); color: var(--primary); box-shadow: var(--shadow-sm), inset 0 0 0 1px var(--moth-brand-line); }
  .wb-tool-divider { width: 1px; height: 16px; background: var(--moth-border-subtle); margin: 0 4px; flex: 0 0 auto; }
  .wb-tool-spacer { flex: 1; }
  .wb-attention { position: relative; }
  .wb-attention-count { position: absolute; top: -3px; right: -3px; display: inline-flex; align-items: center; justify-content: center; min-width: 13px; height: 13px; padding: 0 3px; border-radius: 999px; background: var(--warning-bg); color: var(--warning); border: 1px solid var(--warning-border); font-size: 9px; font-weight: 600; line-height: 1; font-variant-numeric: tabular-nums; }
  .wb-main { position: relative; flex: 1; min-height: 0; min-width: 0; display: flex; flex-direction: column; }
  .wb-body { position: relative; display: flex; flex: 1; min-width: 0; min-height: 0; }
  .wb-panes { display: flex; flex-direction: column; flex: 1; min-width: 0; min-height: 0; }
  .wb-single { display: flex; flex-direction: column; flex: 1; min-height: 0; }
  .wb-single-body { flex: 1; min-height: 0; overflow: hidden; display: flex; flex-direction: column; }
  .wb-terminal-dock { min-height: 160px; max-height: 60%; }
  .wb-dock-resizer {
    position: relative;
    flex: 0 0 8px;
    cursor: row-resize;
    touch-action: none;
    background: var(--moth-surface-page);
  }
  .wb-dock-resizer::before {
    content: '';
    position: absolute;
    right: 0;
    bottom: 3px;
    left: 0;
    height: 1px;
    background: var(--moth-border-subtle);
    transition: bottom var(--moth-motion-fast) ease, height var(--moth-motion-fast) ease, background-color var(--moth-motion-fast) ease;
  }
  .wb-dock-resizer:hover::before,
  .wb-dock-resizer.dragging::before {
    bottom: 2px;
    height: 3px;
    border-radius: 2px;
    background: color-mix(in srgb, var(--moth-brand-primary) 32%, transparent);
  }
  .wb-dock-resizer:focus-visible { outline: 2px solid var(--moth-selection-indicator); outline-offset: -2px; }
  .wb-plan-resizer {
    position: relative;
    flex: 0 0 7px;
    cursor: col-resize;
    touch-action: none;
    border-left: 1px solid var(--moth-border-subtle);
    background: var(--moth-surface-page);
  }
  .wb-plan-resizer::after {
    content: '';
    position: absolute;
    top: 0;
    bottom: 0;
    left: 3px;
    width: 1px;
    background: transparent;
    transition: background-color var(--moth-motion-fast) ease;
  }
  .wb-plan-resizer:hover::after,
  .wb-plan-resizer.dragging::after { background: color-mix(in srgb, var(--moth-brand-primary) 32%, transparent); }
  .wb-plan-resizer:focus-visible { outline: 2px solid var(--moth-selection-indicator); outline-offset: -2px; }

  @media (prefers-reduced-motion: reduce) {
    .wb-tool { transition: none; }
  }
</style>
