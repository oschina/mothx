<script module>
  let composerSequence = 0;
</script>

<script>
  import { onMount } from 'svelte';
  import { t } from '../../lib/preferences.js';
  import {
    TriggerMenu,
    TriggerMenuContent,
    TriggerMenuInput,
    TriggerMenuItem,
    TriggerMenuList,
    TriggerMenuStatus,
    textFieldAdapter
  } from '@ui-sdk/svelte/trigger-menu';
  import { Button } from '@ui-sdk/svelte/button';
  import { Paperclip, FolderOpen, FileText, ChevronDown } from '@lucide/svelte';
  import SearchSelect from '../../views/settings/SearchSelect.svelte';
  import ModelPicker from '../ModelPicker.svelte';
  import { buildCommandTriggerItems } from '../../lib/chat-commands.js';
  import { formatFileSize, shortID } from '../../lib/format.js';
  import { compactWorkDir } from '../../lib/chat-session-summary.js';
  import { agentModeOptionsFromCapabilities, mediaPreviews } from '../../lib/chat-runtime-state.js';
  import { capabilities, setError } from '../../lib/stores.js';

  export let prompt = '';
  export let pendingAttachments = [];
  export let preprocessMedia = false;
  export let apiEnabled = true;
  export let busy = false;
  export let canStop = false;
  export let stopSubmitting = false;
  export let isNewSession = false;
  export let workDir = '';
  export let sessionID = '';
  export let modelSupportsImages = false;
  export let modelInputs = undefined;
  export let mediaLimits = undefined;
  export let activeSkills = [];
  export let availableSkills = [];
  export let sessionTools = {};
  export let availableToolToggles = [];
  export let activeToolCount = 0;
  export let providerID = '';
  export let providerOptions = [];
  export let providerModels = [];
  export let selectedModelID = '';
  export let activeModelName = '';
  export let selectedTeamID = '';
  export let teamExpertOptions = [];
  export let teamLoading = false;
  export let teamApplying = false;
  export let teamSelectionChanged = false;
  export let teamMustFork = false;
  export let teamCanApply = false;
  export let runtimeMode = 'agent';
  export let runtimeDisplayMode = 'work';
  export let runtimeUpdating = false;
  export let pendingApprovalCount = 0;
  export let runPermissions = null;
  export let onSend = () => {};
  export let endless = false;
  export let onEndlessChange = () => {};
  export let onStop = () => {};
  export let onDirty = () => {};
  export let onSelectModel = () => {};
  export let onProviderChange = () => {};
  export let onSelectTeamExpert = () => {};
  export let onApplyTeam = () => {};
  export let onModeChange = () => {};
  export let onDisplayModeChange = () => {};
  export let onOpenApprovalCenter = () => {};
  export let onChooseWorkDir = () => {};
  export let onToggleSkill = () => {};
  export let onToolOptionChange = () => {};
  export let onOpenMcp = () => {};

  const paneId = `chat-pane-${++composerSequence}`;

  let composerTextarea;
  let attachmentInput;
  let showSkillPicker = false;
  let showToolMenu = false;
  let showComposerConfig = false;
  let skillPicker;
  let toolMenuBtn;

  $: agentModeOptions = agentModeOptionsFromCapabilities($capabilities);
  $: inlineLimit = mediaLimits?.perFile ?? $capabilities?.maxInlineMediaBytes;
  $: previews = mediaPreviews(pendingAttachments, modelInputs, inlineLimit, mediaLimits?.total);
  $: commandTriggerItems = buildCommandTriggerItems($t);
  $: commandTriggers = [{ char: '/', boundary: 'start', type: 'command', items: commandTriggerItems, insert: (item) => item.insert }];
  $: commandEditor = composerTextarea ? textFieldAdapter(composerTextarea) : undefined;

  onMount(() => {
    const handleRuntimeOutsidePointer = (event) => {
      if (showSkillPicker && skillPicker && !skillPicker.contains(event.target)) {
        showSkillPicker = false;
      }
      if (showToolMenu && toolMenuBtn && !toolMenuBtn.contains(event.target)) {
        showToolMenu = false;
      }
    };
    document.addEventListener('pointerdown', handleRuntimeOutsidePointer);
    const handleInput = () => onDirty();
    const handleKey = (event) => handleKeydown(event);
    composerTextarea?.addEventListener('input', handleInput);
    composerTextarea?.addEventListener('keydown', handleKey);
    return () => {
      document.removeEventListener('pointerdown', handleRuntimeOutsidePointer);
      composerTextarea?.removeEventListener('input', handleInput);
      composerTextarea?.removeEventListener('keydown', handleKey);
    };
  });

  function handleKeydown(event) {
    if (event.defaultPrevented) return;
    if (event.key === 'Enter' && !event.shiftKey) {
      event.preventDefault();
      onSend();
    }
  }

  async function handleFileSelect(event) {
    const files = Array.from(event.target.files || []);
    if (files.length === 0) return;
    const maxBytes = $capabilities?.maxRunRequestBytes;
    const encodedSize = files.reduce((total, file) => total + 4 * Math.ceil(file.size / 3), 0);
    if (maxBytes > 0 && encodedSize + pendingAttachments.reduce((total, file) => total + (file.dataUrl?.length || 0), 0) >= maxBytes) {
      setError($t('chat.error.requestTooLarge', { limit: maxBytes / 1048576 }));
      event.target.value = '';
      return;
    }
    let rejectedImages = false;
    try {
      const results = await Promise.all(files.map((file) => readFile(file).catch((err) => {
        if (err?.message === 'image_model_required') {
          rejectedImages = true;
          return null;
        }
        throw err;
      })));
      if (rejectedImages) {
        setError($t('chat.error.modelNoImages'));
      }
      const valid = results.filter(Boolean);
      pendingAttachments = [...pendingAttachments, ...valid];
      if (valid.length > 0) onDirty();
    } catch (err) {
      setError(err);
    } finally {
      event.target.value = '';
    }
  }

  function readFile(file) {
    const isImage = file.type.startsWith('image/');
    if (isImage && !modelSupportsImages) {
      return Promise.reject(new Error('image_model_required'));
    }
    return new Promise((resolve, reject) => {
      const reader = new FileReader();
      reader.onload = () => resolve({
        kind: isImage ? 'image' : 'file',
        name: file.name,
        filename: file.name,
        mediaType: file.type || 'application/octet-stream',
        size: file.size,
        dataUrl: String(reader.result || '')
      });
      reader.onerror = () => reject(new Error($t('chat.error.attachmentReadFailed', { name: file.name })));
      reader.readAsDataURL(file);
    });
  }

  function removeAttachment(index) {
    pendingAttachments = pendingAttachments.filter((_, i) => i !== index);
    onDirty();
  }
</script>

<div class="composer">
  <div class="composer-card">
    <div class="composer-row">
    {#if pendingAttachments.length > 0}
      <div class="composer-attachments">
        {#each pendingAttachments as attachment, idx (attachment)}
          {@const media = previews[idx]}
          {@const filename = attachment.filename || attachment.name}
          <div class="composer-attachment" class:image={attachment.kind === 'image'} class:media={media !== null}>
            {#if attachment.kind === 'image' && attachment.dataUrl}
              <img src={attachment.dataUrl} alt={attachment.filename || attachment.name} />
            {:else if !media}
              <span class="file-icon"><FileText size={18} strokeWidth={1.8} aria-hidden="true" /></span>
            {/if}
            <div class="attachment-meta">
              <span title={attachment.filename || attachment.name}>{attachment.filename || attachment.name}</span>
              <em>{attachment.mediaType}</em>
              <em>{formatFileSize(attachment.size)}</em>
            </div>
            <button type="button" aria-label={`${$t('chat.removeAttachment')}: ${filename}`} on:click={() => removeAttachment(idx)}>×</button>
            {#if media}
              {#if media.kind === 'audio'}
                <audio controls preload="metadata" src={attachment.dataUrl} aria-label={filename}></audio>
              {:else}
                <video controls muted playsinline preload="metadata" src={attachment.dataUrl} aria-label={filename}></video>
              {/if}
              <span class="media-delivery" aria-live="polite" data-status={media.status}>
                {#if preprocessMedia}
                  {$t('chat.media.tryPreprocess')}
                {:else}
                  {$t(`chat.media.${media.status}`, { limit: (media.status === 'overBudget' ? mediaLimits.total : inlineLimit) / 1048576 })}
                {/if}
              </span>
            {/if}
          </div>
        {/each}
      </div>
      {#if previews.some(Boolean)}
        <label class="composer-media-option">
          <input type="checkbox" bind:checked={preprocessMedia} disabled={busy} />
          {$t('chat.media.preprocess')}
        </label>
      {/if}
    {/if}
    <TriggerMenu editor={commandEditor} triggers={commandTriggers}>
      <TriggerMenuInput>
        {#snippet render({ props })}
          <textarea
            {...props}
            bind:this={composerTextarea}
            bind:value={prompt}
            aria-controls={`${paneId}-command-suggestions`}
            placeholder={!apiEnabled ? $t('chat.apiDisabled') : busy ? $t('chat.runningPlaceholder') : (isNewSession && !workDir.trim()) ? $t('chat.error.needWorkDir') : $t('chat.messagePlaceholder')}
            disabled={!apiEnabled || busy}
            rows="1"
          ></textarea>
        {/snippet}
      </TriggerMenuInput>
      <div class="sr-only"><TriggerMenuStatus /></div>
      <TriggerMenuContent id={`${paneId}-command-suggestions`} class="command-suggestions" side="top">
        <TriggerMenuList>
          {#snippet children(state)}
            {#each state.items as item, index (item.value)}
              <TriggerMenuItem id={`${paneId}-command-suggestion-${index}`} value={item.value} label={item.label}>
                <code>{item.value}</code>
                <span>{item.description}</span>
              </TriggerMenuItem>
            {/each}
          {/snippet}
        </TriggerMenuList>
      </TriggerMenuContent>
    </TriggerMenu>
  </div>
    {#if showComposerConfig}
      <div id={`${paneId}-composer-config`} class="composer-controls composer-config-panel">
        <div class="composer-config-modes">
          <span class="composer-config-label">{$t('chat.runtime.agentMode')}</span>
          <div class="composer-mode-group" role="group" aria-label={$t('chat.runtime.agentMode')}>
            {#each agentModeOptions as mode (mode)}
              <button type="button" class:active={runtimeMode === mode} disabled={runtimeUpdating || busy} on:click={() => onModeChange(mode)}>{mode}</button>
            {/each}
          </div>
          {#if runPermissions?.nextMode}
            <span class="composer-config-next-mode">{$t('chat.runtime.permissions.modeSelectionNext', { mode: $t(`chat.runtime.permissions.mode.${runPermissions.nextMode}`) })}</span>
          {/if}
          <span class="composer-config-label">{$t('chat.runtime.displayMode')}</span>
          <div class="composer-display-group" role="group" aria-label={$t('chat.runtime.displayMode')}>
            <button type="button" class:active={runtimeDisplayMode === 'work'} disabled={runtimeUpdating || busy} on:click={() => { onDisplayModeChange('work'); }}>{$t('chat.runtime.work')}</button>
            <button type="button" class:active={runtimeDisplayMode === 'code'} disabled={runtimeUpdating || busy} on:click={() => { onDisplayModeChange('code'); }}>{$t('chat.runtime.code')}</button>
          </div>
          {#if pendingApprovalCount}
            <button type="button" class="composer-approval-link" on:click={() => onOpenApprovalCenter()}>{$t('chat.runtime.pendingApproval', { count: pendingApprovalCount })}</button>
          {/if}
        </div>
        {#if runPermissions}
          <div class="composer-run-permissions">
            <div class="composer-run-permissions-head">
              <span class="composer-config-label">{$t('chat.runtime.permissions.title')}</span>
            </div>
            <div class="composer-run-permissions-grid">
              <span><em>{$t('chat.runtime.permissions.runId')}</em><strong title={runPermissions.runId}>{shortID(runPermissions.runId)}</strong></span>
              <span><em>{$t('chat.runtime.permissions.mode')}</em><strong>{$t(`chat.runtime.permissions.mode.${runPermissions.mode}`)}</strong></span>
              <span><em>{$t('chat.runtime.permissions.sandbox')}</em><strong>{$t(`chat.runtime.permissions.sandbox.${runPermissions.sandboxLevel}`)}</strong></span>
              {#if runPermissions.backend}<span><em>{$t('chat.runtime.permissions.backend')}</em><strong>{$t(`chat.runtime.permissions.backend.${runPermissions.backend}`)}</strong></span>{/if}
              {#if runPermissions.target}<span><em>{$t('chat.runtime.permissions.target')}</em><strong>{$t(`chat.runtime.permissions.target.${runPermissions.target}`)}</strong></span>{/if}
              {#if runPermissions.hosting}<span><em>{$t('chat.runtime.permissions.hosting')}</em><strong>{$t(`chat.runtime.permissions.hosting.${runPermissions.hosting}`)}</strong></span>{/if}
              <span><em>{$t('chat.runtime.permissions.reviewer')}</em><strong>{$t(`chat.runtime.permissions.reviewer.${runPermissions.reviewer}`)}</strong></span>
              {#if runPermissions.restrictions.length}
                <span class="composer-run-permissions-restrictions">
                  <em>{$t('chat.runtime.permissions.restrictions')}</em>
                  <strong>
                    {#each runPermissions.restrictions as restriction (restriction)}
                      <span class="composer-run-permissions-tag">{$t(`chat.runtime.permissions.restriction.${restriction}`)}</span>
                    {/each}
                  </strong>
                </span>
              {/if}
            </div>
          </div>
        {/if}
        <div class="composer-config-selects">
          <SearchSelect
            value={providerID}
            options={providerOptions}
            placeholder={$t('chat.selectProvider')}
            ariaLabel={$t('chat.selectProvider')}
            disabled={!apiEnabled || providerOptions.length === 0}
            className="provider-search-select"
            menuClassName="provider-search-select-menu"
            menuSide="top"
            on:change={(event) => onProviderChange(event.detail)}
          />
          <ModelPicker
            value={selectedModelID}
            options={providerModels}
            placeholder={$t('chat.selectModel')}
            ariaLabel={$t('chat.selectModel')}
            disabled={!apiEnabled || providerModels.length === 0}
            on:change={(event) => onSelectModel(event.detail)}
          />
          <SearchSelect
            value={selectedTeamID}
            options={teamExpertOptions}
            placeholder={$t('chat.expertTeam.placeholder')}
            ariaLabel={$t('chat.expertTeam.label')}
            noOptionsLabel={$t('chat.expertTeam.empty')}
            className="expert-team-search-select"
            menuClassName="expert-team-search-select-menu"
            menuSide="top"
            disabled={!apiEnabled || busy || teamLoading || teamApplying}
            on:change={(event) => onSelectTeamExpert(event.detail)}
          />
          {#if !isNewSession && teamSelectionChanged}
            <Button
              type="button"
              data-variant={teamMustFork ? 'outline' : 'default'}
              data-size="sm"
              disabled={!teamCanApply && !teamMustFork}
              onclick={onApplyTeam}
            >
              {teamMustFork ? $t('chat.expertTeam.switchAction') : $t('chat.expertTeam.apply')}
            </Button>
          {/if}
        </div>
      </div>
    {/if}
  <div class="composer-bar">
    <div class="left">
      <input
        bind:this={attachmentInput}
        class="file-input"
        type="file"
        multiple
        on:change={handleFileSelect}
      />
      <button
        type="button"
        class="icon-btn"
        disabled={!apiEnabled || busy}
        title={$t('chat.uploadAttachment')}
        aria-label={$t('chat.uploadAttachment')}
        on:click={() => attachmentInput?.click()}
      >
        <Paperclip size={17} strokeWidth={1.8} aria-hidden="true" />
      </button>
      <button
        type="button"
        class="composer-config-toggle"
        class:open={showComposerConfig}
        aria-expanded={showComposerConfig}
        aria-controls={showComposerConfig ? `${paneId}-composer-config` : undefined}
        title={$t('chat.composerConfig') || 'Model and expert settings'}
        on:click={() => (showComposerConfig = !showComposerConfig)}
      >
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="7" y="7" width="10" height="10" rx="2"/><path d="M9 3v4M15 3v4M9 17v4M15 17v4M3 9h4M3 15h4M17 9h4M17 15h4"/></svg>
        <span class="composer-config-model">{activeModelName || selectedModelID || $t('chat.selectModel')}</span>
        <span class="composer-config-mode">{runtimeMode}</span>
        <ChevronDown class="runtime-chevron" size={14} strokeWidth={1.8} aria-hidden="true" />
      </button>
      <button type="button" class="icon-btn endless-toggle" aria-pressed={endless}
        title={$t('chat.command.endless')} aria-label={$t('chat.command.endless')}
        disabled={!apiEnabled || busy || runtimeUpdating} on:click={() => onEndlessChange(!endless)}>∞</button>
      <div bind:this={skillPicker} class="skill-picker" aria-label={$t('chat.skills.active')}>
        <button type="button" class="skill-picker-toggle" disabled={!apiEnabled || busy} on:click={() => (showSkillPicker = !showSkillPicker)} aria-expanded={showSkillPicker}>
          <span>{$t('chat.skills.active')}</span>
          <strong>{activeSkills.length ? $t('chat.skills.activeCount', { count: activeSkills.length }) : $t('chat.skills.noneActive')}</strong>
          <ChevronDown class="runtime-chevron" size={14} strokeWidth={1.8} aria-hidden="true" />
        </button>
        {#if showSkillPicker}
          <div class="skill-picker-menu">
            <header><strong>{$t('chat.skills.project')}</strong><span>{$t('chat.skills.activeCount', { count: activeSkills.length })} · {$t('chat.skills.pending', { count: availableSkills.length - activeSkills.length })}</span></header>
            {#if availableSkills.length === 0}
              <p class="skill-picker-empty">{$t('chat.skills.none')}</p>
            {:else}
              {#each availableSkills as skill}
                <label class:active={activeSkills.includes(skill.name)}>
                  <input type="checkbox" checked={activeSkills.includes(skill.name)} disabled={busy} on:change={(event) => onToggleSkill(skill.name, event)} />
                  <span class="skill-name">{skill.name}</span>
                  <em>{activeSkills.includes(skill.name) ? $t('common.active') : $t('common.pending')}</em>
                </label>
              {/each}
            {/if}
          </div>
        {/if}
      </div>
      <div bind:this={toolMenuBtn} class="tool-menu" aria-label={$t('chat.tools')}>
        <button
          type="button"
          class="tool-menu-toggle"
          class:open={showToolMenu}
          disabled={!apiEnabled || busy}
          on:click={() => (showToolMenu = !showToolMenu)}
          aria-expanded={showToolMenu}
        >
          <span class="tool-menu-label">{$t('chat.tools')}</span>
          <strong>{activeToolCount}</strong>
          <ChevronDown class="runtime-chevron" size={14} strokeWidth={1.8} aria-hidden="true" />
        </button>
        {#if showToolMenu}
          <div class="tool-menu-popover">
            <header><strong>{$t('chat.tools')}</strong><span>{$t('chat.toolHint')}</span></header>
            {#each availableToolToggles as item}
              <label class="tool-menu-item" class:active={sessionTools[item.key]} title={$t(`chat.toolToggle.${item.key}`)}>
                <input
                  type="checkbox"
                  checked={sessionTools[item.key]}
                  disabled={!apiEnabled || busy}
                  on:change={(event) => { onToolOptionChange(item.key, event); }}
                />
                <span class="tool-item-name">{item.label}</span>
                <em>{sessionTools[item.key] ? 'on' : 'off'}</em>
              </label>
            {/each}
          </div>
        {/if}
      </div>
      {#if sessionID}
        <button
          type="button"
          class="tool-menu-toggle mcp-config-toggle"
          disabled={!apiEnabled || busy}
          on:click={() => onOpenMcp()}
        >
          <span class="tool-menu-label">{$t('chat.mcp.short')}</span>
        </button>
      {/if}
      {#if isNewSession}
        <button
          type="button"
          class="workdir-pill"
          class:has-dir={Boolean(workDir.trim())}
          class:primary={isNewSession && !workDir.trim()}
          disabled={!apiEnabled || busy}
          on:click={onChooseWorkDir}
          title={workDir || $t('chat.selectWorkDir')}
        >
          <FolderOpen size={15} strokeWidth={1.8} aria-hidden="true" />
          <span class="workdir-text">{workDir ? compactWorkDir(workDir) : $t('chat.selectWorkDir')}</span>
        </button>
      {/if}
    </div>
    <div class="right">
      {#if busy && canStop}
        <button type="button" class="stop-btn" disabled={stopSubmitting} on:click={onStop} title={stopSubmitting ? $t('common.stopping') : $t('common.stop')} aria-label={stopSubmitting ? $t('common.stopping') : $t('common.stop')}>
          <svg width="14" height="14" viewBox="0 0 24 24" fill="currentColor"><rect x="6" y="6" width="12" height="12" rx="2"/></svg>
        </button>
      {/if}
      <button
        type="button"
        class="send-btn"
        disabled={busy || (!prompt.trim() && pendingAttachments.length === 0) || !apiEnabled || (isNewSession && !workDir.trim())}
        on:click={onSend}
        title={busy ? $t('chat.sending') : $t('chat.send')}
        aria-label={busy ? $t('chat.sending') : $t('chat.send')}
      >
        {#if busy}
          <span class="spinner sm"></span>
        {:else}
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"><line x1="12" y1="19" x2="12" y2="5"/><polyline points="5 12 12 5 19 12"/></svg>
        {/if}
      </button>
    </div>
  </div>
</div>
</div>
