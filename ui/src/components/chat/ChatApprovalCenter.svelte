<script>
  import { Progress, ProgressIndicator, ProgressLabel, ProgressTrack } from '@ui-sdk/svelte/progress';
  import Modal from '../Modal.svelte';
  import SettingsSelect from '../UiSelect.svelte';
  import { t } from '../../lib/preferences.js';
  import { highlightedCodeToHTML } from '../../lib/markdown.js';
  import { approvalBashCommand, approvalBashWorkDir, approvalToolView } from '../../lib/approval-view.js';
  import { approvalHistoryMessage, approvalOffersTakeover } from '../../lib/approval.js';

  export let open = false;
  export let selectedApproval = null;
  export let pendingApprovals = [];
  export let selectedApprovalID = '';
  export let approvalHistory = [];
  export let runtimeMode = 'agent';
  export let submitting = false;
  export let onClose = () => {};
  export let onDismiss = () => {};
  export let onSelect = () => {};
  export let onRespond = () => {};

  $: pendingApprovalCount = (pendingApprovals || []).length;
  $: approvalToolViewValue = approvalToolView(selectedApproval, $t);
  $: approvalOptions = (pendingApprovals || []).map((approval) => ({
    value: approval.approvalId,
    label: approval.summary || approval.tool?.name
  }));
</script>

<Modal {open} title={$t('chat.approval.center')} className="subagent-overlay" on:close={onClose}>
  <div class="subagent-modal approval-center">
    <header>
      <div>
        <strong>{$t('chat.approval.center')}</strong>
        <span>{$t('chat.approval.pending', { pending: pendingApprovalCount, recorded: approvalHistory.length })}</span>
      </div>
      <button type="button" class="ghost sm" on:click={onDismiss}>{$t('chat.approval.close')}</button>
    </header>
    <div class="approval-list" aria-live="polite">
      {#if selectedApproval}
        <article class="approval-card" aria-labelledby="approval-title-{selectedApproval.approvalId}">
          <div class="approval-card-head">
            <div class="approval-title-group">
              <div class="approval-kicker"><span class="approval-risk {selectedApproval.risk || 'medium'}">{selectedApproval.risk || 'medium'} risk</span><span>{selectedApproval.mode || runtimeMode} mode</span></div>
              <strong id="approval-title-{selectedApproval.approvalId}">{selectedApproval.summary || selectedApproval.tool?.name}</strong>
              <p>{selectedApproval.reason || $t('chat.approval.reason')}</p>
            </div>
            {#if pendingApprovalCount > 1}
              <label class="approval-picker">{$t('chat.approval.request')}
                <SettingsSelect
                  value={selectedApprovalID}
                  onValueChange={(value) => onSelect(value)}
                  ariaLabel={$t('chat.approval.select')}
                  options={approvalOptions}
                />
              </label>
            {/if}
          </div>
          {#if selectedApproval.reviewing}
            <Progress value={null} class="approval-review">
              <ProgressLabel>{$t('chat.approval.reviewing')}</ProgressLabel>
              <ProgressTrack class="approval-review-track">
                <ProgressIndicator class="approval-review-indicator" />
              </ProgressTrack>
            </Progress>
          {/if}
          {#if selectedApproval.tool?.name === 'bash'}
            <div class="approval-bash tool-call-body embedded">
              <div class="tool-title">
                <span class="dot running"></span>
                <strong>Bash</strong>
                {#if approvalBashWorkDir(selectedApproval)}<span class="tool-target">{approvalBashWorkDir(selectedApproval)}</span>{/if}
              </div>
              <div class="bash-block">
                <span>command</span>
                <pre>{approvalBashCommand(selectedApproval)}</pre>
              </div>
            </div>
          {:else}
            <div class="approval-tool tool-call-body embedded">
              <div class="tool-title">
                <span class="dot running"></span>
                <strong>{approvalToolViewValue.label || selectedApproval.tool?.label || selectedApproval.tool?.name}</strong>
                {#if approvalToolViewValue.target}<span class="tool-target">{approvalToolViewValue.target}</span>{/if}
              </div>
              {#if approvalToolViewValue.details?.length}
                <div class="tool-call-tags">
                  {#each approvalToolViewValue.details as detail}<span>{detail}</span>{/each}
                </div>
              {/if}
              {#if approvalToolViewValue.kind === 'edit' && approvalToolViewValue.edits?.length}
                <div class="edit-call">
                  {#each approvalToolViewValue.edits as edit}
                    <section class="edit-block">
                      <div class="edit-block-head"><strong>{$t('chat.tool.edit.editNumber', { number: edit.index })}</strong><span>{$t('chat.tool.edit.lineChange', { old: edit.oldLines, next: edit.newLines })}</span></div>
                      <div class="edit-columns"><div class="edit-pane old"><span>{$t('chat.tool.edit.oldText')}</span><pre class:empty={edit.oldText === ''}><code>{@html edit.oldText ? highlightedCodeToHTML(edit.oldText, approvalToolViewValue.target) : $t('chat.tool.edit.empty')}</code></pre></div><div class="edit-pane new"><span>{$t('chat.tool.edit.newText')}</span><pre class:empty={edit.newText === ''}><code>{@html edit.newText ? highlightedCodeToHTML(edit.newText, approvalToolViewValue.target) : $t('chat.tool.edit.empty')}</code></pre></div></div>
                    </section>
                  {/each}
                </div>
              {:else if approvalToolViewValue.kind === 'write'}
                <div class="write-call"><div class="write-call-head"><strong>{$t('chat.tool.write.preview')}</strong><span>{$t('chat.tool.write.summary', { lines: approvalToolViewValue.lines, chars: approvalToolViewValue.chars })}</span></div><span>{$t('chat.tool.write.content')}</span><pre class:empty={approvalToolViewValue.content === ''}>{approvalToolViewValue.content || $t('chat.tool.edit.empty')}</pre></div>
              {:else if approvalToolViewValue.kind === 'insert'}
                <div class="write-call"><div class="write-call-head"><strong>{$t('chat.tool.insert.preview')}</strong><span>{$t('chat.tool.insert.summary', { lines: approvalToolViewValue.lines, chars: approvalToolViewValue.chars })}</span></div><span>{$t('chat.tool.insert.content')}</span><pre class:empty={approvalToolViewValue.content === ''}>{approvalToolViewValue.content || $t('chat.tool.edit.empty')}</pre></div>
              {:else if approvalToolViewValue.kind === 'find'}
                <div class="find-call"><div class="find-row"><span>{$t('chat.tool.find.pattern')}</span><code>{approvalToolViewValue.pattern || $t('chat.tool.find.missing')}</code></div><div class="find-row"><span>{$t('chat.tool.find.searchPath')}</span><code>{approvalToolViewValue.path}</code></div></div>
              {:else if approvalToolViewValue.kind === 'browser'}
                <div class="browser-call"><div class="find-row"><span>{$t('chat.tool.browser.action')}</span><code>{approvalToolViewValue.action || $t('chat.tool.browser.missing')}</code></div>{#if approvalToolViewValue.url}<div class="find-row"><span>{$t('chat.tool.browser.url')}</span><code>{approvalToolViewValue.url}</code></div>{/if}{#if approvalToolViewValue.selector}<div class="find-row"><span>{$t('chat.tool.browser.selectorLabel')}</span><code>{approvalToolViewValue.selector}</code></div>{/if}</div>
              {:else if approvalToolViewValue.kind === 'skill-ref'}
                <div class="skill-ref-call"><div class="find-row"><span>{$t('chat.tool.skillRef.skillLabel')}</span><code>{approvalToolViewValue.skill || $t('chat.tool.skillRef.missing')}</code></div><div class="find-row"><span>{$t('chat.tool.skillRef.refLabel')}</span><code>{approvalToolViewValue.ref || $t('chat.tool.skillRef.missing')}</code></div></div>
              {:else}
                <div class="approval-tool-summary"><span>{selectedApproval.tool?.details?.path || selectedApproval.context?.workDir || 'This action requires permission.'}</span></div>
              {/if}
            </div>
          {/if}
          <div class="approval-actions">
            {#if approvalOffersTakeover(selectedApproval)}
              <button class="ghost sm approval-takeover" disabled={submitting} on:click={() => onRespond(selectedApproval, 'take_over')}>{$t('chat.approval.takeOver')}</button>
            {/if}
            <button class="primary" disabled={submitting} on:click={() => onRespond(selectedApproval, 'approve_once')}>{$t('chat.approval.approveOnce')}</button>
            <button class="ghost approval-deny" disabled={submitting} on:click={() => onRespond(selectedApproval, 'deny_once')}>{$t('chat.approval.deny')}</button>
            {#if selectedApproval.actions?.includes('remember_command')}<span class="approval-action-divider"></span><button class="ghost sm" disabled={submitting} on:click={() => onRespond(selectedApproval, 'remember_command')}>{$t('chat.approval.alwaysAllowCommand')}</button><button class="ghost sm" disabled={submitting} on:click={() => onRespond(selectedApproval, 'remember_prefix')}>{$t('chat.approval.alwaysAllowPrefix')}</button>{/if}
            {#if selectedApproval.actions?.includes('allow_edit_path')}<button class="ghost sm" disabled={submitting} on:click={() => onRespond(selectedApproval, 'allow_edit_path')}>{$t('chat.approval.allowPath')}</button>{/if}
          </div>
          <details class="approval-raw"><summary>{$t('chat.approval.requestJson')}</summary><pre>{JSON.stringify(selectedApproval, null, 2)}</pre></details>
        </article>
      {:else}
        <div class="approval-empty"><strong>{$t('chat.approval.none')}</strong><span>{$t('chat.approval.noneHint')}</span></div>
      {/if}
      {#if approvalHistory.length}
        <section class="approval-history" aria-label={$t('chat.approval.history')}>
          <div class="approval-history-head"><h4>{$t('chat.approval.auditHistory')}</h4><span>{$t('chat.approval.decisions', { count: approvalHistory.length })}</span></div>
          <div class="approval-history-list">
            {#each approvalHistory as item}
              <article class="approval-history-item">
                <strong>{item.action === 'deny_once' ? $t('chat.approval.denied') : $t('chat.approval.approved')}</strong>
                <span>{approvalHistoryMessage(item, $t)}</span>
              </article>
            {/each}
          </div>
        </section>
      {/if}
    </div>
  </div>
</Modal>
