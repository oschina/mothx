<script>
  // Workbench Files panel: a lazy directory tree of the focused tab's working
  // directory with an in-panel text preview (same rail mode as the plan and
  // changes panels) and per-row "open externally" actions. Tree listing and
  // content are read-only /api/files projections; the open actions only accept
  // allowlisted targets inside the same root. Git badges reuse /api/git/changes.
  import { onDestroy } from 'svelte';
  import { request, postJSON } from '../../lib/api.js';
  import RailPanel from './RailPanel.svelte';
  import { isSessionRuntimeBusy, sessionRunStates } from '../../lib/session-runs.js';
  import { t } from '../../lib/preferences.js';
  import { createRequestGate } from '../../lib/request-gate.js';
  import { buildChangeMarks } from '../../lib/workbench/changes-model.js';
  import { statusName } from '../../lib/workbench/changes-model.js';
  import {
    baseName,
    formatSize,
    parentRel,
    readExpanded,
    writeExpanded
  } from '../../lib/workbench/files-tree.js';
  import { Menu, MenuContent, MenuItem } from '@ui-sdk/svelte/menu';
  import { Tree, TreeGroup, TreeItem, TreeItemIndicator, TreeItemLabel } from '@ui-sdk/svelte/tree';
  import { ChevronRight } from '@lucide/svelte';

  export let sessionId = '';
  export let workDir = '';
  export let mobile = false;
  export let width = 320;
  export let onClose = () => {};
  export let terminalAvailable = false;
  export let onOpenWebTerminal = null;

  let nodes = {};
  let expanded = [];
  let rootName = '';
  let treeError = '';
  let loadingRoot = false;
  let marks = { byFile: new Map(), dirs: new Set() };
  let openers = { reveal: false, systemTerminal: false, editorCandidates: [] };
  // /api/files/open* share the terminal's transport gate. When the gate is
  // closed (non-loopback without auth, or --unsafe), the menu must not offer
  // local launches; only the web-terminal action stays available because it
  // reuses the already-gated dock.
  let openersGated = false;
  let menu = null;
  let menuOpen = false;
  let preview = null;
  let refreshTimer = 0;
  // Every list/preview/refresh request carries a generation captured before it
  // was sent. Results from a previous target (or a closed/superseded preview)
  // are dropped instead of overwriting current state.
  const requestGate = createRequestGate();

  $: state = sessionId ? $sessionRunStates?.[sessionId] : null;
  $: running = isSessionRuntimeBusy(state?.runtime);
  $: queryKey = sessionId
    ? `sessionId=${encodeURIComponent(sessionId)}`
    : `path=${encodeURIComponent(workDir || '')}`;
  $: targetRoot = sessionId || workDir;
  $: treeItems = buildTreeItems(nodes, '');
  $: entryByPath = new Map(
    Object.values(nodes).flatMap((node) => (node?.entries || []).map((entry) => [entry.path, entry]))
  );

  function buildTreeItems(cache, dirRel) {
    return (cache[dirRel]?.entries || []).map((entry) => {
      const item = {
        value: entry.path,
        label: entry.name,
        dir: Boolean(entry.dir),
        size: entry.size || 0
      };
      if (entry.dir) {
        item.branch = true;
        item.children = cache[entry.path]?.entries ? buildTreeItems(cache, entry.path) : [];
      }
      return item;
    });
  }

  function handleExpandedChange(next) {
    expanded = next;
    writeExpanded(storage(), targetRoot, next);
  }

  function handleTreeAction(value) {
    const entry = entryByPath.get(value);
    if (entry && !entry.dir) openPreview(entry);
  }

  function storage() {
    try {
      return globalThis.localStorage;
    } catch {
      return null;
    }
  }

  async function ensureLoaded(dirRel, stillWanted = null) {
    const targetToken = requestGate.current('target') || requestGate.begin('target');
    const isCurrent = () => requestGate.isCurrent('target', targetToken)
      && (!stillWanted || stillWanted());
    if (nodes[dirRel]?.loading || nodes[dirRel]?.entries) return nodes[dirRel];
    nodes = { ...nodes, [dirRel]: { ...(nodes[dirRel] || {}), loading: true, error: '' } };
    try {
      const params = dirRel ? `${queryKey}&dir=${encodeURIComponent(dirRel)}` : queryKey;
      const data = await request(`/api/files/list?${params}`);
      if (!isCurrent()) return nodes[dirRel];
      nodes = {
        ...nodes,
        [dirRel]: { loading: false, entries: data?.entries || [], error: '', truncated: Boolean(data?.truncated) }
      };
      if (dirRel === '') rootName = baseName((data?.root || '').replace(/\/+$/, '')) || data?.root || '';
    } catch (err) {
      if (!isCurrent()) return nodes[dirRel];
      nodes = { ...nodes, [dirRel]: { loading: false, entries: [], error: err?.message || String(err) } };
    }
    return nodes[dirRel];
  }

  async function refresh() {
    const targetToken = requestGate.current('target') || requestGate.begin('target');
    const refreshToken = requestGate.begin('refresh');
    const stillCurrent = () => requestGate.isCurrent('target', targetToken)
      && requestGate.isCurrent('refresh', refreshToken);
    if (!sessionId && !workDir) {
      nodes = {};
      marks = { byFile: new Map(), dirs: new Set() };
      preview = null;
      loadingRoot = false;
      return;
    }
    loadingRoot = true;
    treeError = '';
    try {
      const reload = new Set(['', ...(expanded || [])]);
      const next = {};
      for (const key of Object.keys(nodes)) {
        if (!reload.has(key)) next[key] = nodes[key];
      }
      nodes = next;
      await ensureLoaded('', stillCurrent);
      if (!stillCurrent()) return;
      if (nodes['']?.error) treeError = nodes[''].error;
      const pending = [...reload].filter((key) => key !== '' && !(nodes[key]?.entries?.length));
      for (const key of pending) {
        if (expanded.includes(key)) await ensureLoaded(key, stillCurrent);
        if (!stillCurrent()) return;
      }
      const changes = await request(`/api/git/changes?${queryKey}`).catch(() => null);
      if (!stillCurrent()) return;
      marks = buildChangeMarks(changes?.files);
    } finally {
      if (stillCurrent()) loadingRoot = false;
    }
  }

  async function openPreview(file) {
    const targetToken = requestGate.current('target') || requestGate.begin('target');
    const previewToken = requestGate.begin('preview');
    preview = { rel: file.path, loading: true };
    try {
      const params = `${queryKey}&file=${encodeURIComponent(file.path)}`;
      const data = await request(`/api/files/content?${params}`);
      if (!requestGate.isCurrent('target', targetToken) || !requestGate.isCurrent('preview', previewToken)) return;
      preview = { rel: file.path, loading: false, ...data };
    } catch (err) {
      if (!requestGate.isCurrent('target', targetToken) || !requestGate.isCurrent('preview', previewToken)) return;
      preview = { rel: file.path, loading: false, error: err?.message || String(err) };
    }
  }

  function closePreview() {
    // Invalidate a content request that has not landed yet.
    requestGate.begin('preview');
    preview = null;
  }

  async function loadOpeners() {
    try {
      const data = await request('/api/files/openers');
      if (data) openers = data;
      openersGated = false;
    } catch (err) {
      openers = { reveal: false, systemTerminal: false, editorCandidates: [] };
      // A gated host reports the same codes as the terminal dock; remember it
      // so the menu explains why local launches are missing.
      openersGated = ['terminal_unsafe', 'terminal_disabled', 'terminal_unsupported'].includes(String(err?.code || ''));
    }
  }

  function menuItems(target) {
    const items = [];
    if (!openersGated && openers.reveal) items.push({ action: 'reveal', label: $t('workbench.files.open.reveal') });
    if (!openersGated && openers.systemTerminal) items.push({ action: 'terminal', label: $t('workbench.files.open.systemTerminal') });
    if (!openersGated) {
      for (const editor of openers.editorCandidates || []) {
        items.push({ action: 'editor', editor, label: $t(`workbench.files.open.editor.${editor}`) });
      }
    }
    if (terminalAvailable && sessionId && onOpenWebTerminal) {
      items.push({ action: 'webterminal', label: $t('workbench.files.open.webTerminal') });
    }
    return items.filter((item) => item.label);
  }

  function openMenu(event, target, isDir) {
    event.preventDefault();
    event.stopPropagation();
    menu = { rel: target, dir: Boolean(isDir), x: Math.min(event.clientX, (globalThis.innerWidth || 800) - 220), y: Math.min(event.clientY, (globalThis.innerHeight || 600) - 200) };
    menuOpen = true;
  }

  async function runOpen(item) {
    const target = menu?.rel || '';
    const isDir = Boolean(menu?.dir);
    menuOpen = false;
    if (item.action === 'webterminal') {
      // The dock shell starts in a directory; a file row targets its parent.
      onOpenWebTerminal?.(isDir ? target : parentRel(target));
      return;
    }
    try {
      const body = { target: target || '', action: item.action };
      if (sessionId) body.sessionId = sessionId;
      else body.path = workDir;
      if (item.editor) body.editor = item.editor;
      await postJSON('/api/files/open', body);
    } catch (err) {
      treeError = err?.message || String(err);
    }
  }

  onDestroy(() => {
    if (refreshTimer) clearTimeout(refreshTimer);
  });

  // Re-read on target changes and when a run reaches its terminal state,
  // debounced so a burst of run events costs one listing.
  let lastRefreshKey = '';
  let wasRunning = false;
  $: if (lastRefreshKey !== `${queryKey}` || (wasRunning && !running)) {
    const targetChanged = lastRefreshKey !== `${queryKey}`;
    lastRefreshKey = `${queryKey}`;
    if (targetChanged) {
      // A new target invalidates every request started for the old one. The
      // Workbench also remounts this panel per target, so old promises can
      // never write into the replacement panel's state.
      requestGate.begin('target');
      requestGate.begin('preview');
      requestGate.begin('refresh');
      nodes = {};
      preview = null;
      treeError = '';
      loadingRoot = false;
      expanded = readExpanded(storage(), targetRoot);
    }
    if (refreshTimer) clearTimeout(refreshTimer);
    refreshTimer = setTimeout(() => {
      refreshTimer = 0;
      refresh();
    }, 150);
  }
  $: wasRunning = running;

  loadOpeners();
  $: previewLines = preview?.content ? preview.content.split('\n') : [];
</script>

{#snippet fileRows(items)}
  {#each items as item (item.value)}
    <TreeItem value={item.value} branch={item.branch}>
      <TreeItemLabel>
        <span
          class={`wb-files-row${item.dir ? ' wb-files-dir' : ''}`}
          oncontextmenu={(event) => openMenu(event, item.value, item.dir)}
        >
          {#if item.dir}
            <TreeItemIndicator><ChevronRight size={12} aria-hidden="true" /></TreeItemIndicator>
          {:else}
            <span class="wb-files-caret placeholder" aria-hidden="true"></span>
          {/if}
          <span class="wb-files-name">{item.label}</span>
          {#if item.dir && nodes[item.value]?.loading}
            <span class="wb-files-meta loading">…</span>
          {:else if !item.dir}
            <span class="wb-files-meta">{formatSize(item.size)}</span>
          {/if}
          {#if item.dir && marks.dirs.has(item.value)}
            <span class="wb-files-dir-mark" aria-hidden="true" title={$t('workbench.files.hasChanges')}></span>
          {:else if marks.byFile.get(item.value)}
            <span class={`wb-files-status status-${statusName(marks.byFile.get(item.value))}`}>{marks.byFile.get(item.value)}</span>
          {/if}
          <button type="button" class="wb-files-openin" onclick={(event) => openMenu(event, item.value, item.dir)} title={$t('workbench.files.openIn')} aria-label={$t('workbench.files.openIn')}>
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><circle cx="5" cy="12" r="1"/><circle cx="12" cy="12" r="1"/><circle cx="19" cy="12" r="1"/></svg>
          </button>
        </span>
      </TreeItemLabel>
      {#if item.children}
        <TreeGroup>{@render fileRows(item.children)}</TreeGroup>
      {/if}
    </TreeItem>
  {/each}
{/snippet}

<RailPanel titleKey="workbench.files" ariaLabelKey="workbench.files" {width} {mobile} onClose={onClose}>
  <svelte:fragment slot="head">
    {#if rootName}
      <span class="wb-files-root" title={targetRoot}>{rootName}</span>
    {/if}
    <button type="button" class="wb-rail-icon" onclick={refresh} disabled={loadingRoot} title={$t('workbench.files.refresh')} aria-label={$t('workbench.files.refresh')}>
      <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" class={loadingRoot ? 'spinning' : ''} aria-hidden="true"><path d="M4 4v5h5"/><path d="M5.3 9a8 8 0 1 1 .7 5"/></svg>
    </button>
  </svelte:fragment>

  {#if preview}
    <div class="wb-files-preview-head">
      <button type="button" class="wb-files-back" onclick={closePreview} title={$t('workbench.files.back')} aria-label={$t('workbench.files.back')}>
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M19 12H5"/><path d="m11 6-6 6 6 6"/></svg>
      </button>
      <code class="wb-files-preview-path" title={preview.rel}>{preview.rel}</code>
      {#if marks.byFile.get(preview.rel)}
        <span class={`wb-files-status status-${statusName(marks.byFile.get(preview.rel))}`}>{marks.byFile.get(preview.rel)}</span>
      {/if}
      <button type="button" class="wb-files-icon wb-files-openin" onclick={(event) => openMenu(event, preview.rel, false)} title={$t('workbench.files.openIn')} aria-label={$t('workbench.files.openIn')}>
        <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><circle cx="5" cy="12" r="1"/><circle cx="12" cy="12" r="1"/><circle cx="19" cy="12" r="1"/></svg>
      </button>
    </div>
    <div class="wb-files-body wb-files-preview-body">
      {#if preview.loading}
        <p class="wb-files-note">{$t('common.loading')}</p>
      {:else if preview.error}
        <p class="wb-files-note wb-files-error" role="alert">{preview.error}</p>
      {:else if preview.binary}
        <p class="wb-files-note">{$t('workbench.files.binary')}</p>
      {:else if preview.tooLarge}
        <p class="wb-files-note">{$t('workbench.files.tooLarge', { size: formatSize(preview.size) })}</p>
      {:else if previewLines.length && !(previewLines.length === 1 && previewLines[0] === '')}
        <ol class="wb-files-lines">
          {#each previewLines as line, index (index)}
            <li><span class="wb-files-ln">{index + 1}</span><span class="wb-files-line">{line || ' '}</span></li>
          {/each}
        </ol>
      {:else}
        <p class="wb-files-note">{$t('workbench.files.emptyFile')}</p>
      {/if}
    </div>
  {:else}
    <div class="wb-files-body">
      {#if treeError}
        <p class="wb-files-note wb-files-error" role="alert">{treeError}</p>
      {:else if loadingRoot && !nodes['']}
        <p class="wb-files-note">{$t('common.loading')}</p>
      {:else if nodes[''] && treeItems.length === 0}
        <p class="wb-files-note">{$t('workbench.files.empty')}</p>
      {/if}
      <div class="wb-files-tree-scope">
        <Tree
          class="wb-files-tree"
          aria-label={$t('workbench.files')}
          mode="none"
          bind:expanded
          onExpandedChange={handleExpandedChange}
          loadChildren={(value) => ensureLoaded(value)}
          onAction={handleTreeAction}
        >
          {@render fileRows(treeItems)}
        </Tree>
      </div>
      {#if nodes['']?.truncated}
        <p class="wb-files-note">{$t('workbench.files.truncated')}</p>
      {/if}
    </div>
  {/if}
</RailPanel>

<Menu open={menuOpen} onOpenChange={(open) => { if (!open) menuOpen = false; }}>
  <MenuContent class="wb-files-menu" anchor={menu ? { x: menu.x, y: menu.y } : undefined}>
    {#each menuItems(menu?.rel || '') as item (item.action + (item.editor || ''))}
      <MenuItem value={item.action + (item.editor || '')} onSelect={() => runOpen(item)}>{item.label}</MenuItem>
    {:else}
      <p class="wb-files-note">{openersGated ? $t('workbench.files.openersGated') : $t('workbench.files.noOpeners')}</p>
    {/each}
  </MenuContent>
</Menu>

<style>
  .wb-files-panel header strong { flex: 0 0 auto; font-size: 12px; font-weight: 600; }
  .wb-files-root {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    margin-left: 6px;
    color: var(--moth-text-secondary);
    font-family: var(--font-mono);
    font-size: 11px;
  }
  .wb-files-body { flex: 1; min-height: 0; overflow-y: auto; padding: 4px 4px 10px; }
  .wb-files-note {
    margin: 10px 6px;
    color: var(--moth-text-muted);
    font-size: 11.5px;
    line-height: 1.5;
  }
  .wb-files-error { color: var(--moth-state-danger); }
  .wb-files-row {
    display: flex;
    align-items: center;
    gap: 5px;
    min-height: 26px;
    padding-right: 4px;
    border-radius: 6px;
    color: var(--moth-text-primary);
    font-size: 11.5px;
    cursor: pointer;
    user-select: none;
  }
  .wb-files-row:hover { background: var(--moth-surface-hover); }
  .wb-files-row:focus-visible { outline: 2px solid var(--moth-selection-indicator); outline-offset: -2px; }
  .wb-files-caret {
    flex: 0 0 auto;
    width: 12px;
    color: var(--moth-text-muted);
    font-size: 12px;
    line-height: 1;
    text-align: center;
    transition: transform var(--moth-motion-fast) ease;
  }
  .wb-files-caret.open { transform: rotate(90deg); }
  .wb-files-name {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .wb-files-dir .wb-files-name { font-weight: 500; }
  .wb-files-meta { margin-left: auto; flex: 0 0 auto; color: var(--moth-text-muted); font-size: 10px; font-variant-numeric: tabular-nums; }
  .wb-files-meta.loading { opacity: .6; }
  .wb-files-dir-mark {
    flex: 0 0 auto;
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: color-mix(in srgb, #d97706 60%, transparent);
  }
  .wb-files-status {
    flex: 0 0 auto;
    width: 15px;
    height: 15px;
    border-radius: 4px;
    background: var(--moth-surface-hover);
    color: var(--moth-text-secondary);
    font-family: var(--font-mono);
    font-size: 9.5px;
    font-weight: 700;
    line-height: 15px;
    text-align: center;
  }
  .status-added, .status-untracked { background: color-mix(in srgb, var(--moth-state-success) 14%, transparent); color: var(--moth-state-success); }
  .status-deleted { background: color-mix(in srgb, var(--moth-state-danger) 12%, transparent); color: var(--moth-state-danger); }
  .status-renamed, .status-copied { background: color-mix(in srgb, var(--moth-state-running) 12%, transparent); color: var(--moth-state-running); }
  .status-modified, .status-updated { background: color-mix(in srgb, #d97706 14%, transparent); color: #b45309; }
  .wb-files-openin {
    opacity: 0;
    pointer-events: none;
    flex: 0 0 auto;
    width: 20px;
    height: 20px;
    padding: 0;
    border: 0;
    border-radius: 5px;
    background: transparent;
    color: var(--moth-text-muted);
    cursor: pointer;
    transition: opacity var(--moth-motion-fast) ease;
  }
  .wb-files-row:hover .wb-files-openin,
  .wb-files-row:focus-within .wb-files-openin,
  .wb-files-openin:focus-visible,
  .wb-files-preview-head .wb-files-openin { opacity: 1; pointer-events: auto; }
  .wb-files-openin:focus-visible { outline: 2px solid var(--moth-selection-indicator); outline-offset: -1px; }
  .wb-files-openin:hover { background: var(--moth-surface-active); color: var(--moth-text-primary); }
  .wb-files-preview-head {
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 7px 8px;
    border-bottom: 1px solid var(--moth-border-subtle);
  }
  .wb-files-back {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 24px;
    height: 24px;
    padding: 0;
    border: 0;
    border-radius: 6px;
    background: transparent;
    color: var(--moth-text-secondary);
    cursor: pointer;
  }
  .wb-files-back:hover { background: var(--moth-surface-hover); color: var(--moth-text-primary); }
  .wb-files-preview-path {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    color: var(--moth-text-secondary);
    font-family: var(--font-mono);
    font-size: 11px;
  }
  .wb-files-preview-head .wb-files-status,
  .wb-files-preview-head .wb-files-openin { margin-left: auto; }
  .wb-files-preview-head .wb-files-status { margin-left: 0; }
  .wb-files-preview-body { padding: 0; }
  .wb-files-lines {
    margin: 0;
    padding: 6px 0 10px;
    list-style: none;
    font-family: var(--font-mono);
    font-size: 11px;
    line-height: 1.5;
  }
  .wb-files-lines li { display: flex; align-items: flex-start; }
  .wb-files-lines li:hover { background: var(--moth-surface-hover); }
  .wb-files-ln {
    flex: 0 0 40px;
    padding-right: 9px;
    color: var(--moth-text-muted);
    text-align: right;
    user-select: none;
  }
  .wb-files-line {
    min-width: 0;
    flex: 1;
    padding-right: 10px;
    white-space: pre-wrap;
    overflow-wrap: anywhere;
    color: var(--moth-text-primary);
  }
  .wb-files-menu {
    min-width: 200px;
    padding: 4px;
    border: 1px solid var(--moth-border-strong);
    border-radius: 8px;
    background: var(--popover, var(--moth-surface-page));
    box-shadow: var(--shadow-md, 0 8px 24px rgba(0, 0, 0, 0.16));
  }
  .wb-files-menu :global([data-slot="menu-item"]) {
    display: block;
    width: 100%;
    padding: 6px 9px;
    border: none;
    border-radius: 6px;
    background: transparent;
    color: var(--moth-text-primary);
    font-size: 12px;
    text-align: left;
  }
  .wb-files-menu :global([data-slot="menu-item"][data-highlighted]) { background: var(--moth-surface-hover); }
  .wb-files-tree-scope { max-width: none; }
  .wb-files-tree-scope :global([data-slot="tree-label"]) {
    display: block;
    min-height: 26px;
    padding-top: 0;
    padding-bottom: 0;
    border-radius: 6px;
    color: var(--moth-text-primary);
    font-size: 11.5px;
  }
  .wb-files-tree-scope :global([data-slot="tree-item"]:focus-within .wb-files-openin) {
    opacity: 1;
    pointer-events: auto;
  }
  .wb-files-tree-scope :global([data-slot="tree-item"]:focus-visible > [data-slot="tree-label"]) {
    outline: 2px solid var(--moth-selection-indicator);
    outline-offset: -2px;
  }
</style>
