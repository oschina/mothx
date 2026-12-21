<script>
  import { t } from '../../lib/preferences.js';
  import { Button } from '@ui-sdk/svelte/button';
  import { Collapsible, CollapsibleTrigger, CollapsiblePanel } from '@ui-sdk/svelte/collapsible';
  import { GitFork, RefreshCw, AlertCircle, RotateCcw, Brain, Wrench, ChevronDown } from '@lucide/svelte';
  import { markdownToHTML, highlightedCodeToHTML } from '../../lib/markdown.js';
  import { codeBlockControls } from '../../lib/code-blocks.js';
  import { shortID, formatArgs, formatFileSize } from '../../lib/format.js';
  import { planStatusLabel } from '../../lib/chat-session-summary.js';
  import { safeAttachmentURL } from '../../lib/attachments.js';
  import { canRetryError, requiresRetryConfirmation, retryProgressLabel } from '../../lib/run-error.js';
  import { shouldRenderAssistantMessage, canForkAssistantMessage } from '../../lib/session-view.js';
  import { activityDefaultOpen, activitySummary, buildTranscriptRows, completedAssistantEntryIDs, isFinalAssistantMessage } from '../../lib/chat-activity.js';
  import SessionEventStrip from './SessionEventStrip.svelte';

  export let messages = [];
  export let busy = false;
  export let retryProgress = null;
  export let retrySubmitting = false;
  export let runtimeDisplayMode = 'work';
  export let sessionKey = '';
  export let runEvents = [];
  export let persistentRunError = null;
  export let persistentRunErrorMessage = '';
  export let hostedItems = [];
  export let sessionEventSummary = null;
  export let attachmentDownloadURL = () => '';
  export let onOpenLightbox = () => {};
  export let onScrollBottom = () => {};
  export let onOpenAttachmentPreview = () => {};
  export let onForkMessage = () => {};
  export let onRetryRun = () => {};
  export let onReloadRunStatus = () => {};
  export let onLoadToolResultDetail = () => {};

  // Activity groups are keyed by the first entry's stable identity (plus the
  // session key), so token updates never reset a manual expand/collapse
  // choice and a session switch cannot reuse another session's state.
  let activityOpenOverrides = {};
  let previousSessionKey = sessionKey;
  $: if (sessionKey !== previousSessionKey) {
    previousSessionKey = sessionKey;
    activityOpenOverrides = {};
  }
  $: completedIDs = completedAssistantEntryIDs(runEvents);
  $: rows = buildTranscriptRows(messages, { busy, sessionKey }).map((row) => {
    if (row.kind === 'activity') {
      return {
        ...row,
        label: activitySummary(row, $t),
        open: activityDefaultOpen(row, runtimeDisplayMode, activityOpenOverrides)
      };
    }
    if (row.message?.role === 'assistant') return { ...row, final: isFinalAssistantMessage(row.message, completedIDs) };
    return row;
  });

  function setActivityOpen(key, open) {
    activityOpenOverrides = { ...activityOpenOverrides, [key]: Boolean(open) };
  }

  // Expanded streaming reasoning scrolls itself only while the reader is near
  // the bottom, so inspecting an earlier part does not get yanked away.
  function followStreaming(node) {
    const follow = () => {
      const distance = node.scrollHeight - node.scrollTop - node.clientHeight;
      if (distance < 48) node.scrollTop = node.scrollHeight;
    };
    requestAnimationFrame(follow);
    return {
      update() {
        requestAnimationFrame(follow);
      }
    };
  }
</script>

{#snippet toolActivity(item)}
  {#if item.message.role === 'toolCall'}
    <article class="activity-tool tool-call">
      <div class="tool-call-body">
        <div class="tool-title">
          <span class="dot" class:running={item.running}></span>
          <strong>{item.message.callView?.label || item.message.toolName}</strong>
          {#if item.message.callView?.kind === 'bash' && item.message.callView.description}
            <span class="bash-description">{item.message.callView.description}</span>
          {:else if item.message.callView?.target}
            <span class="tool-target">{item.message.callView.target}</span>
          {/if}
          {#if item.message.toolCallId}<em>{shortID(item.message.toolCallId)}</em>{/if}
        </div>
        {#if item.message.callView?.kind === 'bash' && item.message.callView.description}
          <div class="bash-block"><pre>{item.message.callView.target}</pre></div>
        {/if}
        {#if item.message.callView?.details?.length}
          <div class="tool-call-tags">
            {#each item.message.callView.details as detail}
              <span>{detail}</span>
            {/each}
          </div>
        {/if}
        {#if item.message.callView?.kind === 'edit' && item.message.callView.edits?.length}
          <div class="edit-call">
            {#each item.message.callView.edits as edit}
              <section class="edit-block">
                <div class="edit-block-head">
                  <strong>{$t('chat.tool.edit.editNumber', { number: edit.index })}</strong>
                  <span>{$t('chat.tool.edit.lineChange', { old: edit.oldLines, next: edit.newLines })}</span>
                </div>
                <div class="edit-columns">
                  <div class="edit-pane old">
                    <span>{$t('chat.tool.edit.oldText')}</span>
                    <pre class:empty={edit.oldText === ''}><code>{@html edit.oldText ? highlightedCodeToHTML(edit.oldText, item.message.callView.target) : $t('chat.tool.edit.empty')}</code></pre>
                  </div>
                  <div class="edit-pane new">
                    <span>{$t('chat.tool.edit.newText')}</span>
                    <pre class:empty={edit.newText === ''}><code>{@html edit.newText ? highlightedCodeToHTML(edit.newText, item.message.callView.target) : $t('chat.tool.edit.empty')}</code></pre>
                  </div>
                </div>
              </section>
            {/each}
          </div>
        {:else if item.message.callView?.kind === 'write'}
          <div class="write-call">
            <div class="write-call-head">
              <strong>{$t('chat.tool.write.preview')}</strong>
              <span>{$t('chat.tool.write.summary', { lines: item.message.callView.lines, chars: item.message.callView.chars })}</span>
            </div>
            <span>{$t('chat.tool.write.content')}</span>
            <pre class:empty={item.message.callView.content === ''}>{item.message.callView.content || $t('chat.tool.edit.empty')}</pre>
          </div>
        {:else if item.message.callView?.kind === 'insert'}
          <div class="write-call">
            <div class="write-call-head">
              <strong>{$t('chat.tool.insert.preview')}</strong>
              <span>{$t('chat.tool.insert.summary', { lines: item.message.callView.lines, chars: item.message.callView.chars })}</span>
            </div>
            <span>{$t('chat.tool.insert.content')}</span>
            <pre class:empty={item.message.callView.content === ''}>{item.message.callView.content || $t('chat.tool.edit.empty')}</pre>
          </div>
        {:else if item.message.callView?.kind === 'find'}
          <div class="find-call">
            <div class="find-row">
              <span>{$t('chat.tool.find.pattern')}</span>
              <code>{item.message.callView.pattern || $t('chat.tool.find.missing')}</code>
            </div>
            <div class="find-row">
              <span>{$t('chat.tool.find.searchPath')}</span>
              <code>{item.message.callView.path}</code>
            </div>
            {#if item.message.callView.maxDepth !== ''}
              <div class="find-row">
                <span>{$t('chat.tool.find.depth')}</span>
                <code>{item.message.callView.maxDepth}</code>
              </div>
            {/if}
            {#if item.message.callView.maxResults !== ''}
              <div class="find-row">
                <span>{$t('chat.tool.find.resultLimit')}</span>
                <code>{item.message.callView.maxResults}</code>
              </div>
            {/if}
          </div>
        {:else if item.message.callView?.kind === 'browser'}
          <div class="browser-call">
            <div class="find-row">
              <span>{$t('chat.tool.browser.action')}</span>
              <code>{item.message.callView.action || $t('chat.tool.browser.missing')}</code>
            </div>
            {#if item.message.callView.url}
              <div class="find-row">
                <span>{$t('chat.tool.browser.url')}</span>
                <code>{item.message.callView.url}</code>
              </div>
            {/if}
            {#if item.message.callView.selector}
              <div class="find-row">
                <span>{$t('chat.tool.browser.selectorLabel')}</span>
                <code>{item.message.callView.selector}</code>
              </div>
            {/if}
            {#if item.message.callView.value}
              <div class="find-row">
                <span>{$t('chat.tool.browser.value')}</span>
                <code>{item.message.callView.value}</code>
              </div>
            {/if}
            {#if item.message.callView.expression}
              <div class="find-row">
                <span>{$t('chat.tool.browser.expression')}</span>
                <code>{item.message.callView.expression}</code>
              </div>
            {/if}
          </div>
        {:else if item.message.callView?.kind === 'skill-ref'}
          <div class="skill-ref-call">
            <div class="find-row">
              <span>{$t('chat.tool.skillRef.skillLabel')}</span>
              <code>{item.message.callView.skill || $t('chat.tool.skillRef.missing')}</code>
            </div>
            <div class="find-row">
              <span>{$t('chat.tool.skillRef.refLabel')}</span>
              <code>{item.message.callView.ref || $t('chat.tool.skillRef.missing')}</code>
            </div>
          </div>
        {:else if item.message.callView?.kind === 'workflow-lint'}
          <div class="workflow-lint-call">
            <div class="write-call-head">
              <strong>{$t('chat.tool.workflowLint.source')}</strong>
              <span>{$t('chat.tool.write.summary', { lines: item.message.callView.lines, chars: item.message.callView.chars })}</span>
            </div>
            <pre class:empty={item.message.callView.source === ''}>{item.message.callView.source || $t('chat.tool.workflowLint.missing')}</pre>
          </div>
        {:else if item.message.callView?.kind === 'subagent-task'}
          <div class="subagent-call">
            <span>{$t('chat.tool.subagent.task')}</span>
            <p>{item.message.callView.task || item.message.callView.target}</p>
          </div>
        {:else if item.message.callView?.kind === 'subagent-handle'}
          <div class="subagent-call compact">
            <div class="find-row">
              <span>{$t('chat.tool.subagent.handle')}</span>
              <code>{item.message.callView.handle || $t('chat.tool.subagent.handleMissing')}</code>
            </div>
            {#if item.message.callView.message}
              <div class="find-row">
                <span>{$t('chat.tool.subagent.message')}</span>
                <code>{item.message.callView.message}</code>
              </div>
            {/if}
          </div>
        {/if}
        {#if item.message.callView?.kind !== 'generic' && item.message.arguments}
          <details class="tool-raw">
            <summary>{$t('chat.argsJson')}</summary>
            <pre>{formatArgs(item.message.arguments)}</pre>
          </details>
        {:else if item.message.arguments}
          <pre>{formatArgs(item.message.arguments)}</pre>
        {:else if item.message.invalidArguments}
          <pre>{item.message.invalidArguments}</pre>
        {/if}
      </div>
    </article>
  {:else if item.message.role === 'toolResult'}
    <article class="activity-tool tool-result">
      <details on:toggle={(event) => onLoadToolResultDetail(item.message, event)}>
        <summary>
          <span class="dot {item.message.isError ? 'error' : 'done'}"></span>
          <strong>{item.message.toolName}</strong>
          <span>{item.message.isError ? $t('common.failed') : $t('common.completed')}</span>
          <em>{item.message.summary}</em>
        </summary>
        {#if item.message.detailLoading}
          <p class="pending-text">{$t('chat.loadingToolResult')}</p>
        {:else if item.message.detailError}
          <p class="error-text">{item.message.detailError}</p>
        {:else if item.message.detailLoaded}
          {#if item.message.detail?.kind === 'browser' && item.message.detail.browserResult}
            <div class="browser-result">
              <div class="browser-result-head">
                <strong>{item.message.detail.browserResult.status}</strong>
                {#if item.message.detail.browserResult.title}<span>{item.message.detail.browserResult.title}</span>{/if}
              </div>
              {#if item.message.detail.browserResult.url}
                <code>{item.message.detail.browserResult.url}</code>
              {/if}
              {#if !item.message.detail.browserResult.title && !item.message.detail.browserResult.url && item.message.detail.browserResult.content}
                <pre>{item.message.detail.browserResult.content}</pre>
              {/if}
            </div>
          {:else if item.message.detail?.kind === 'subagent' && item.message.detail.subAgentResult}
            <div class="subagent-result">
              {#if item.message.detail.subAgentResult.handle}
                <div><span>{$t('chat.tool.subagent.handle')}</span><code>{item.message.detail.subAgentResult.handle}</code></div>
              {/if}
              {#if item.message.detail.subAgentResult.status}
                <div><span>{$t('chat.tool.subagent.statusLabel')}</span><strong>{item.message.detail.subAgentResult.status}</strong></div>
              {/if}
              {#if item.message.detail.subAgentResult.duration}
                <div><span>{$t('chat.tool.subagent.duration')}</span><code>{item.message.detail.subAgentResult.duration}</code></div>
              {/if}
              {#if item.message.detail.subAgentResult.tool_calls !== undefined}
                <div><span>{$t('chat.tool.subagent.toolCalls')}</span><code>{item.message.detail.subAgentResult.tool_calls}</code></div>
              {/if}
              {#if item.message.detail.subAgentResult.error}
                <p class="error-text">{item.message.detail.subAgentResult.error}</p>
              {/if}
              {#if item.message.detail.subAgentResult.result || item.message.detail.subAgentResult.last_response || item.message.detail.subAgentResult.partial_result}
                <pre>{item.message.detail.subAgentResult.result || item.message.detail.subAgentResult.last_response || item.message.detail.subAgentResult.partial_result}</pre>
              {/if}
            </div>
          {:else if item.message.detail?.kind === 'skill-ref' && item.message.detail.content}
            <div class="skill-ref-result">
              <div class="markdown" use:codeBlockControls>{@html markdownToHTML(item.message.detail.content)}</div>
            </div>
          {:else if item.message.detail?.kind === 'workflow-lint' && item.message.detail.workflowLintResult}
            <div class="workflow-lint-result">
              <div class="workflow-lint-head">
                <strong class:failed={!item.message.detail.workflowLintResult.valid}>
                  {item.message.detail.workflowLintResult.valid ? $t('chat.tool.workflowLint.valid') : $t('chat.tool.workflowLint.invalid')}
                </strong>
                {#if item.message.detail.workflowLintResult.status}
                  <span>{item.message.detail.workflowLintResult.status}</span>
                {/if}
              </div>
              {#if item.message.detail.workflowLintResult.error}
                <p class="error-text">{item.message.detail.workflowLintResult.error}</p>
              {/if}
              {#if item.message.detail.workflowLintResult.tasks.length}
                <section>
                  <strong>{$t('chat.tool.workflowLint.tasks')}</strong>
                  <div class="workflow-chip-row">
                    {#each item.message.detail.workflowLintResult.tasks as task}
                      <code>{task}</code>
                    {/each}
                  </div>
                </section>
              {/if}
              {#if item.message.detail.workflowLintResult.results.length}
                <section>
                  <strong>{$t('chat.tool.workflowLint.results')}</strong>
                  <div class="workflow-chip-row">
                    {#each item.message.detail.workflowLintResult.results as result}
                      <code>{result}</code>
                    {/each}
                  </div>
                </section>
              {/if}
            </div>
          {:else if item.message.detail?.kind === 'bash' && item.message.detail.bashResult}
            <div class="bash-result">
              <div class="bash-meta">
                {#if item.message.detail.bashResult.runtime}<span>{item.message.detail.bashResult.runtime}</span>{/if}
                {#if item.message.detail.bashResult.cwd}<span>{item.message.detail.bashResult.cwd}</span>{/if}
                {#if item.message.detail.bashResult.exitCode}
                  <strong class:failed={item.message.detail.bashResult.exitCode !== '0'}>exit {item.message.detail.bashResult.exitCode}</strong>
                {/if}
              </div>
              {#if item.message.detail.bashResult.prefix}
                <p class="bash-note">{item.message.detail.bashResult.prefix}</p>
              {/if}
              {#if item.message.detail.bashResult.command}
                <div class="bash-block">
                  <span>command</span>
                  <pre>{item.message.detail.bashResult.command}</pre>
                </div>
              {/if}
              {#if item.message.detail.bashResult.stdout}
                <div class="bash-block">
                  <span>stdout</span>
                  <pre class:empty={item.message.detail.bashResult.stdout === '(no output)'}>{item.message.detail.bashResult.stdout}</pre>
                </div>
              {/if}
              {#if item.message.detail.bashResult.stderr}
                <div class="bash-block">
                  <span>stderr</span>
                  <pre class:empty={item.message.detail.bashResult.stderr === '(no output)'}>{item.message.detail.bashResult.stderr}</pre>
                </div>
              {/if}
              {#if item.message.detail.bashResult.note}
                <p class="bash-note">{item.message.detail.bashResult.note}</p>
              {/if}
            </div>
          {:else if item.message.detail?.kind === 'read' && item.message.detail.readLines?.length}
            <div class="read-result">
              {#each item.message.detail.readLines as line}
                <div class="code-line">
                  <span>{line.number}</span>
                  <code>{line.text}</code>
                </div>
              {/each}
            </div>
          {:else if item.message.detail?.kind === 'ls' && item.message.detail.lsEntries?.length}
            <div class="ls-result">
              {#each item.message.detail.lsEntries as entry}
                <div class="ls-entry {entry.type}">
                  <span>{entry.type === 'dir' ? 'dir' : 'file'}</span>
                  <strong>{entry.name}</strong>
                  {#if entry.size}<em>{entry.size}</em>{/if}
                </div>
              {/each}
            </div>
          {:else if item.message.detail?.kind === 'grep' && item.message.detail.grepMatches?.matches?.length}
            <div class="grep-result">
              {#each item.message.detail.grepMatches.matches as match}
                <div class="grep-match">
                  <div><strong>{match.path}</strong><span>:{match.line}</span></div>
                  <code>{match.text}</code>
                </div>
              {/each}
              {#if item.message.detail.grepMatches.note}
                <p>{item.message.detail.grepMatches.note}</p>
              {/if}
            </div>
          {:else if item.message.detail?.content}
            <pre>{item.message.detail.content}</pre>
          {/if}
          {#if item.message.detail?.images?.length}
            <div class="msg-images">
              {#each item.message.detail.images as image, imageIndex}
                <button type="button" class="msg-image-button" aria-label={image.name || $t('chat.imagePreview')} on:click={() => onOpenLightbox(item.message.detail.images.map((img) => ({ src: img.dataUrl, name: img.name })), imageIndex)}>
                  <img src={image.dataUrl} alt={image.name} on:load={() => onScrollBottom()} />
                </button>
              {/each}
            </div>
          {/if}
        {/if}
      </details>
    </article>
  {/if}
{/snippet}

<div class="transcript">
  {#each rows as row (row.kind === 'activity' ? row.key : row.message?.id || `msg-${row.index}`)}
    {#if row.kind === 'activity'}
      <article class="msg activity-group" class:running={row.running} class:failed={row.failed}>
        <Collapsible
          class="activity-collapsible"
          open={row.open}
          onOpenChange={(open) => setActivityOpen(row.key, open)}
        >
          <CollapsibleTrigger class="activity-trigger" aria-label={row.label || $t('chat.activity.label')}>
            <span class="activity-icons" aria-hidden="true">
              <span class="activity-status" class:running={row.running} class:failed={row.failed}></span>
              {#if row.thinkingItems.length}<Brain size={14} />{/if}
              {#if row.toolCount}<Wrench size={14} />{/if}
            </span>
            <span class="activity-summary">
              <strong>{row.label}</strong>
              {#if row.live && row.thinkingPreview && !row.open}
                <span class="activity-preview">{row.thinkingPreview}</span>
              {/if}
            </span>
            {#if row.toolNames.length}
              <span class="activity-tool-names">{row.toolNames.join(' · ')}</span>
            {/if}
            <ChevronDown size={14} class="activity-chevron" aria-hidden="true" />
          </CollapsibleTrigger>
          <CollapsiblePanel>
            <div class="activity-tool-list">
              {#each row.items as item (item.key)}
                {#if item.message?.role === 'thinking'}
                  <div class="markdown activity-thinking" class:streaming={row.live} use:codeBlockControls use:followStreaming={item.message.content}>{@html markdownToHTML(item.message.content)}</div>
                {:else}
                  {@render toolActivity(item)}
                {/if}
              {/each}
            </div>
          </CollapsiblePanel>
        </Collapsible>
      </article>
    {:else}
      {#if row.message.role === 'user'}
        <article class="msg user">
          <div class="meta">
            <strong>{$t('chat.you')}</strong>
          </div>
          <p>{row.message.content}</p>
          {#if row.message.images?.length}
            <div class="msg-images">
              {#each row.message.images as image, imageIndex}
                <button type="button" class="msg-image-button" aria-label={image.name || $t('chat.imagePreview')} on:click={() => onOpenLightbox(row.message.images.map((img) => ({ src: img.dataUrl, name: img.name })), imageIndex)}>
                  <img src={image.dataUrl} alt={image.name} on:load={() => onScrollBottom()} />
                </button>
              {/each}
            </div>
          {/if}
          {#if row.message.files?.length}
            <div class="msg-files">
              {#each row.message.files as file}
                <span class="msg-file">
                  <span class="file-icon">📄</span>
                  <span class="file-name" title={file.filename}>{file.filename}</span>
                  <span class="file-meta">{file.mediaType}</span>
                  <span class="file-meta">{formatFileSize(file.size)}</span>
                </span>
              {/each}
            </div>
          {/if}
        </article>
      {:else if shouldRenderAssistantMessage(row.message, row.index, messages.length, busy)}
        <article class="msg assistant" class:error={row.message.isError} data-final-response={row.final ? 'true' : undefined}>
          <div class="meta">
            <strong>MothX</strong>
            {#if row.message.isError}
              <span>{$t('common.failed')}</span>
            {:else if busy && row.index === messages.length - 1}
              <span>{$t('chat.generating')}</span>
            {:else if row.final}
              <span>{$t('common.completed')}</span>
            {/if}
            {#if row.final}
              <span class="sr-only" role="status" aria-live="polite">{$t('chat.finalResponse')}</span>
            {/if}
            {#if canForkAssistantMessage(messages, row.index, busy)}
              <Button type="button" data-variant="ghost" data-size="xs" onclick={() => onForkMessage(row.message)} title={$t('chat.forkFromMessage')}>
                <GitFork size={14} />
                <span>{$t('chat.forkFromMessage')}</span>
              </Button>
            {/if}
          </div>
          {#if row.message.content}
            <div class="markdown" use:codeBlockControls>{@html markdownToHTML(row.message.content)}</div>
          {:else if busy && row.index === messages.length - 1}
            <p class="pending-text">{retryProgress ? retryProgressLabel(retryProgress, $t) : $t('chat.waitingModel')}</p>
          {/if}
          {#if row.message.content && retryProgress && busy && row.index === messages.length - 1 && !row.message.isError}
            <p class="pending-text">{retryProgressLabel(retryProgress, $t)}</p>
          {/if}
          {#if row.message.isError && (row.message.retryable || requiresRetryConfirmation(row.message.error))}
            <div class="msg-retry">
              {#if row.message.retryable && row.message.runId}
                <Button type="button" data-variant="ghost" data-size="sm" disabled={busy || retrySubmitting} onclick={() => onRetryRun(row.message)}>
                  <RotateCcw size={14} />
                  <span>{$t('chat.retry')}</span>
                </Button>
              {/if}
              {#if requiresRetryConfirmation(row.message.error)}
                <Button type="button" data-variant="destructive" data-size="sm" disabled={busy || retrySubmitting} onclick={() => onRetryRun(row.message, true)}>
                  <AlertCircle size={14} />
                  <span>{$t('chat.retry.confirm')}</span>
                </Button>
              {/if}
            </div>
          {/if}
          {#if row.message.attachments?.length}
            <div class="response-attachments" aria-label={$t('chat.attachments')}>
              {#each row.message.attachments as attachment}
                {#if safeAttachmentURL(attachment.url)}
                  <a href={safeAttachmentURL(attachment.url)} target="_blank" rel="noreferrer" class="response-attachment" on:click={(event) => onOpenAttachmentPreview(event, attachment, row.message.attachments)}>
                    {#if attachment.kind === 'image'}
                      <img class="response-attachment-preview" src={safeAttachmentURL(attachment.url)} alt={attachment.name || attachment.kind} loading="lazy" />
                    {/if}
                    <span>{attachment.name || attachment.kind}</span>
                    <span class="response-attachment-kind">{attachment.kind}</span>
                  </a>
                {:else if attachmentDownloadURL(attachment)}
                  <a href={attachmentDownloadURL(attachment)} download class="response-attachment" on:click={(event) => onOpenAttachmentPreview(event, attachment, row.message.attachments)}>
                    {#if attachment.mediaType?.startsWith('image/')}
                      <img class="response-attachment-preview" src={attachmentDownloadURL(attachment)} alt={attachment.name || attachment.kind} loading="lazy" />
                    {/if}
                    <span>{attachment.name || attachment.kind}</span>
                    <span class="response-attachment-kind">{attachment.providerRef}</span>
                  </a>
                {:else}
                  <span class="response-attachment"><span>{attachment.name || attachment.kind}</span><span class="response-attachment-kind">{attachment.providerRef}</span></span>
                {/if}
              {/each}
            </div>
          {/if}
        </article>
      {:else if row.message.role === 'plan'}
        <article class="msg plan-card">
          <div class="meta">
            <strong>{$t('chat.plan')}</strong>
            {#if row.message.toolCallId}<span>{shortID(row.message.toolCallId)}</span>{/if}
          </div>
          <section class="todo-plan">
            {#if row.message.plan.title}
              <h3>{row.message.plan.title}</h3>
            {/if}
            <ol>
              {#each row.message.plan.steps as step}
                <li class:done={step.status === 'done'} class:running={step.status === 'running'} class:failed={step.status === 'failed'}>
                  <span class="todo-mark" aria-hidden="true"></span>
                  <span class="todo-title">{step.title}</span>
                  <em>{planStatusLabel(step.status, $t)}</em>
                </li>
              {/each}
            </ol>
            {#if row.message.plan.note}
              <p>{row.message.plan.note}</p>
            {/if}
          </section>
        </article>
      {/if}
    {/if}
  {/each}
  {#if persistentRunError && persistentRunErrorMessage}
    <article class="msg assistant error run-error">
      <div class="meta">
        <strong>MothX</strong>
        <span>{$t('common.failed')}</span>
      </div>
      <p>{persistentRunErrorMessage}</p>
      {#if persistentRunError.retryMode === 'reconcile' || canRetryError(persistentRunError) || requiresRetryConfirmation(persistentRunError)}
        <div class="msg-retry">
          {#if persistentRunError.retryMode === 'reconcile'}
            <Button type="button" data-variant="ghost" data-size="sm" disabled={busy || retrySubmitting} onclick={() => onReloadRunStatus(persistentRunError)}>
              <RefreshCw size={14} />
              <span>{$t('chat.run.reloadStatus')}</span>
            </Button>
          {/if}
          {#if canRetryError(persistentRunError)}
            <Button type="button" data-variant="ghost" data-size="sm" disabled={busy || retrySubmitting} onclick={() => onRetryRun({ runId: persistentRunError.runId, error: persistentRunError })}>
              <RotateCcw size={14} />
              <span>{$t('chat.retry')}</span>
            </Button>
          {/if}
          {#if requiresRetryConfirmation(persistentRunError)}
            <Button type="button" data-variant="destructive" data-size="sm" disabled={busy || retrySubmitting} onclick={() => onRetryRun({ runId: persistentRunError.runId, error: persistentRunError }, true)}>
              <AlertCircle size={14} />
              <span>{$t('chat.retry.confirm')}</span>
            </Button>
          {/if}
        </div>
      {/if}
    </article>
  {/if}
  {#if hostedItems.length}
    <div class="hosted-items" aria-label={$t('chat.hostedActivity')} aria-live="polite">
      {#each hostedItems as item}
        <span class="hosted-item-status">
          <span>{item.type || 'hosted'}</span>
          <span class="hosted-item-state">{item.status || 'updated'}</span>
        </span>
      {/each}
    </div>
  {/if}
  <SessionEventStrip summary={sessionEventSummary} />
</div>
