<script>
  import { tick } from 'svelte';
  import Modal from '../Modal.svelte';
  import { t } from '../../lib/preferences.js';
  import { shortID, formatArgs } from '../../lib/format.js';
  import { markdownToHTML, highlightedCodeToHTML } from '../../lib/markdown.js';
  import { codeBlockControls } from '../../lib/code-blocks.js';
  import { subAgentStateClass, subAgentStatusLabel } from '../../lib/chat-session-summary.js';

  export let open = false;
  export let subAgents = [];
  export let selectedSubAgentID = '';
  export let selectedSubAgent = null;
  export let messages = [];
  export let loading = false;
  export let error = '';
  export let onClose = () => {};
  export let onSelect = () => {};
  export let onRetry = () => {};

  let historyEl;
  let scrollFrame = 0;

  // The history view is a live stream. Keep the newest event visible after the
  // modal opens and whenever the selected sub-agent receives another event.
  $: if (open && messages) scrollHistoryToBottom();

  async function scrollHistoryToBottom() {
    await tick();
    if (!historyEl) return;
    if (scrollFrame) cancelAnimationFrame(scrollFrame);
    scrollFrame = requestAnimationFrame(() => {
      scrollFrame = 0;
      if (historyEl) historyEl.scrollTop = historyEl.scrollHeight;
    });
  }
</script>

<Modal {open} title={$t('chat.subagents.history')} className="subagent-overlay" on:close={onClose}>
  <div class="subagent-modal">
    <header>
      <div>
        <strong>{$t('chat.subagents.history')}</strong>
        <span>{$t('chat.subagents.subtitle', { count: subAgents.length })}</span>
      </div>
      <button type="button" class="ghost sm" on:click={onClose}>{$t('common.close')}</button>
    </header>
    <div class="subagent-modal-body">
      <aside class="subagent-list">
        {#each subAgents as agent}
          <button
            type="button"
            class:active={agent.id === selectedSubAgentID}
            on:click={() => onSelect(agent.id)}
          >
            <span class="dot {subAgentStateClass(agent)}"></span>
            <strong>{shortID(agent.id)}</strong>
            <em>{subAgentStatusLabel(agent.status, $t)}</em>
            {#if agent.messageCount}<small>{agent.messageCount}</small>{/if}
          </button>
        {/each}
      </aside>
      <section class="subagent-history" bind:this={historyEl}>
        {#if selectedSubAgent?.error}
          <div class="subagent-error" role="status">
            <strong>{$t('chat.subagents.error')}</strong>
            <p>{selectedSubAgent.error}</p>
          </div>
        {/if}
        {#if loading}
          <p class="pending-text">{$t('chat.subagents.loading')}</p>
        {:else if error}
          <div class="error-text">
            <p>{error}</p>
            <button type="button" class="ghost sm" on:click={onRetry}>{$t('chat.subagents.retryLoad')}</button>
          </div>
        {:else if messages.length === 0}
          <p class="pending-text">{$t('chat.subagents.empty')}</p>
        {:else}
          {#each messages as item}
            <article class="subagent-msg {item.role}">
              <div class="meta">
                <strong>{item.role === 'assistant' ? 'assistant' : item.role}</strong>
                {#if item.toolName}<span>{item.toolName}</span>{/if}
              </div>
              {#if item.role === 'assistant' || item.role === 'thinking'}
                <div class="markdown" use:codeBlockControls>{@html markdownToHTML(item.content || '')}</div>
              {:else if item.role === 'user'}
                <p>{item.content}</p>
              {:else if item.role === 'toolCall'}
                <div class="tool-call-body embedded">
                  <div class="tool-title">
                    <span class="dot running"></span>
                    <strong>{item.callView?.label || item.toolName}</strong>
                    {#if item.callView?.target}<span class="tool-target">{item.callView.target}</span>{/if}
                  </div>
                  {#if item.callView?.details?.length}
                    <div class="tool-call-tags">
                      {#each item.callView.details as detail}
                        <span>{detail}</span>
                      {/each}
                    </div>
                  {/if}
                  {#if item.callView?.kind === 'edit' && item.callView.edits?.length}
                    <div class="edit-call">
                      {#each item.callView.edits as edit}
                        <section class="edit-block">
                          <div class="edit-block-head">
                            <strong>{$t('chat.tool.edit.editNumber', { number: edit.index })}</strong>
                            <span>{$t('chat.tool.edit.lineChange', { old: edit.oldLines, next: edit.newLines })}</span>
                          </div>
                          <div class="edit-columns">
                            <div class="edit-pane old">
                              <span>{$t('chat.tool.edit.oldText')}</span>
                              <pre class:empty={edit.oldText === ''}><code>{@html edit.oldText ? highlightedCodeToHTML(edit.oldText, item.callView.target) : $t('chat.tool.edit.empty')}</code></pre>
                            </div>
                            <div class="edit-pane new">
                              <span>{$t('chat.tool.edit.newText')}</span>
                              <pre class:empty={edit.newText === ''}><code>{@html edit.newText ? highlightedCodeToHTML(edit.newText, item.callView.target) : $t('chat.tool.edit.empty')}</code></pre>
                            </div>
                          </div>
                        </section>
                      {/each}
                    </div>
                  {:else if item.callView?.kind === 'write'}
                    <div class="write-call">
                      <div class="write-call-head">
                        <strong>{$t('chat.tool.write.preview')}</strong>
                        <span>{$t('chat.tool.write.summary', { lines: item.callView.lines, chars: item.callView.chars })}</span>
                      </div>
                      <span>{$t('chat.tool.write.content')}</span>
                      <pre class:empty={item.callView.content === ''}>{item.callView.content || $t('chat.tool.edit.empty')}</pre>
                    </div>
                  {:else if item.callView?.kind === 'insert'}
                    <div class="write-call">
                      <div class="write-call-head">
                        <strong>{$t('chat.tool.insert.preview')}</strong>
                        <span>{$t('chat.tool.insert.summary', { lines: item.callView.lines, chars: item.callView.chars })}</span>
                      </div>
                      <span>{$t('chat.tool.insert.content')}</span>
                      <pre class:empty={item.callView.content === ''}>{item.callView.content || $t('chat.tool.edit.empty')}</pre>
                    </div>
                  {:else if item.callView?.kind === 'find'}
                    <div class="find-call">
                      <div class="find-row">
                        <span>{$t('chat.tool.find.pattern')}</span>
                        <code>{item.callView.pattern || $t('chat.tool.find.missing')}</code>
                      </div>
                      <div class="find-row">
                        <span>{$t('chat.tool.find.searchPath')}</span>
                        <code>{item.callView.path}</code>
                      </div>
                      {#if item.callView.maxDepth !== ''}
                        <div class="find-row">
                          <span>{$t('chat.tool.find.depth')}</span>
                          <code>{item.callView.maxDepth}</code>
                        </div>
                      {/if}
                      {#if item.callView.maxResults !== ''}
                        <div class="find-row">
                          <span>{$t('chat.tool.find.resultLimit')}</span>
                          <code>{item.callView.maxResults}</code>
                        </div>
                      {/if}
                    </div>
                  {:else if item.callView?.kind === 'browser'}
                    <div class="browser-call">
                      <div class="find-row">
                        <span>{$t('chat.tool.browser.action')}</span>
                        <code>{item.callView.action || $t('chat.tool.browser.missing')}</code>
                      </div>
                      {#if item.callView.url}
                        <div class="find-row">
                          <span>{$t('chat.tool.browser.url')}</span>
                          <code>{item.callView.url}</code>
                        </div>
                      {/if}
                      {#if item.callView.selector}
                        <div class="find-row">
                          <span>{$t('chat.tool.browser.selectorLabel')}</span>
                          <code>{item.callView.selector}</code>
                        </div>
                      {/if}
                    </div>
                  {:else if item.callView?.kind === 'skill-ref'}
                    <div class="skill-ref-call">
                      <div class="find-row">
                        <span>{$t('chat.tool.skillRef.skillLabel')}</span>
                        <code>{item.callView.skill || $t('chat.tool.skillRef.missing')}</code>
                      </div>
                      <div class="find-row">
                        <span>{$t('chat.tool.skillRef.refLabel')}</span>
                        <code>{item.callView.ref || $t('chat.tool.skillRef.missing')}</code>
                      </div>
                    </div>
                  {:else if item.callView?.kind === 'workflow-lint'}
                    <div class="workflow-lint-call">
                      <div class="write-call-head">
                        <strong>{$t('chat.tool.workflowLint.source')}</strong>
                        <span>{$t('chat.tool.write.summary', { lines: item.callView.lines, chars: item.callView.chars })}</span>
                      </div>
                      <pre class:empty={item.callView.source === ''}>{item.callView.source || $t('chat.tool.workflowLint.missing')}</pre>
                    </div>
                  {:else if item.callView?.kind === 'subagent-task'}
                    <div class="subagent-call">
                      <span>{$t('chat.tool.subagent.task')}</span>
                      <p>{item.callView.task || item.callView.target}</p>
                    </div>
                  {:else if item.callView?.kind === 'subagent-handle'}
                    <div class="subagent-call compact">
                      <div class="find-row">
                        <span>{$t('chat.tool.subagent.handle')}</span>
                        <code>{item.callView.handle || $t('chat.tool.subagent.handleMissing')}</code>
                      </div>
                    </div>
                  {/if}
                  {#if item.callView?.kind !== 'generic' && item.arguments}
                    <details class="tool-raw">
                      <summary>{$t('chat.argsJson')}</summary>
                      <pre>{formatArgs(item.arguments)}</pre>
                    </details>
                  {:else if item.arguments}
                    <pre>{formatArgs(item.arguments)}</pre>
                  {:else if item.invalidArguments}
                    <pre>{item.invalidArguments}</pre>
                  {/if}
                </div>
              {:else if item.role === 'toolResult'}
                <div class="tool-mini">
                  <span class="dot {item.isError ? 'error' : 'done'}"></span>
                  <strong>{item.toolName}</strong>
                  <span>{item.summary}</span>
                </div>
              {:else if item.role === 'status'}
                <div class="tool-mini">
                  <span class="dot {item.isError ? 'error' : 'done'}"></span>
                  <strong>{subAgentStatusLabel(item.content, $t)}</strong>
                  {#if item.summary}<span>{item.summary}</span>{/if}
                </div>
              {:else}
                <pre>{item.content || formatArgs(item.arguments)}</pre>
              {/if}
            </article>
          {/each}
        {/if}
      </section>
    </div>
  </div>
</Modal>
