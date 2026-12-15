<script>
  import { t } from '../../lib/preferences.js';
  import { Button } from '@ui-sdk/svelte/button';
  import { GitFork, RefreshCw, AlertCircle, RotateCcw } from '@lucide/svelte';
  import { markdownToHTML, highlightedCodeToHTML } from '../../lib/markdown.js';
  import { codeBlockControls } from '../../lib/code-blocks.js';
  import { shortID, formatArgs, formatFileSize } from '../../lib/format.js';
  import { planStatusLabel } from '../../lib/chat-session-summary.js';
  import { safeAttachmentURL } from '../../lib/attachments.js';
  import { canRetryError, requiresRetryConfirmation, retryProgressLabel } from '../../lib/run-error.js';
  import { shouldRenderAssistantMessage, canForkAssistantMessage } from '../../lib/session-view.js';
  import SessionEventStrip from './SessionEventStrip.svelte';

  export let messages = [];
  export let busy = false;
  export let retryProgress = null;
  export let retrySubmitting = false;
  export let runtimeDisplayMode = 'work';
  export let workToolsExpanded = false;
  export let workToolNames = [];
  export let toolMessageCount = 0;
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
  export let onWorkToolsToggle = () => {};
</script>

<div class="transcript">
  {#each messages as msg, idx}
    {#if msg.role === 'user'}
      <article class="msg user">
        <div class="meta">
          <strong>{$t('chat.you')}</strong>
        </div>
        <p>{msg.content}</p>
        {#if msg.images?.length}
          <div class="msg-images">
            {#each msg.images as image, imageIndex}
              <button type="button" class="msg-image-button" aria-label={image.name || $t('chat.imagePreview')} on:click={() => onOpenLightbox(msg.images.map((img) => ({ src: img.dataUrl, name: img.name })), imageIndex)}>
                <img src={image.dataUrl} alt={image.name} on:load={() => onScrollBottom()} />
              </button>
            {/each}
          </div>
        {/if}
        {#if msg.files?.length}
          <div class="msg-files">
            {#each msg.files as file}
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
    {:else if shouldRenderAssistantMessage(msg, idx, messages.length, busy)}
      <article class="msg assistant" class:error={msg.isError}>
        <div class="meta">
          <strong>MothX</strong>
          <span>{msg.isError ? $t('common.failed') : busy && idx === messages.length - 1 ? $t('chat.generating') : $t('common.completed')}</span>
          {#if canForkAssistantMessage(messages, idx, busy)}
            <Button type="button" data-variant="ghost" data-size="xs" onclick={() => onForkMessage(msg)} title={$t('chat.forkFromMessage')}>
              <GitFork size={14} />
              <span>{$t('chat.forkFromMessage')}</span>
            </Button>
          {/if}
        </div>
        {#if msg.content}
          <div class="markdown" use:codeBlockControls>{@html markdownToHTML(msg.content)}</div>
        {:else if busy && idx === messages.length - 1}
          <p class="pending-text">{retryProgress ? retryProgressLabel(retryProgress, $t) : $t('chat.waitingModel')}</p>
        {/if}
        {#if msg.content && retryProgress && busy && idx === messages.length - 1 && !msg.isError}
          <p class="pending-text">{retryProgressLabel(retryProgress, $t)}</p>
        {/if}
        {#if msg.isError && (msg.retryable || requiresRetryConfirmation(msg.error))}
          <div class="msg-retry">
            {#if msg.retryable && msg.runId}
              <Button type="button" data-variant="ghost" data-size="sm" disabled={busy || retrySubmitting} onclick={() => onRetryRun(msg)}>
                <RotateCcw size={14} />
                <span>{$t('chat.retry')}</span>
              </Button>
            {/if}
            {#if requiresRetryConfirmation(msg.error)}
              <Button type="button" data-variant="destructive" data-size="sm" disabled={busy || retrySubmitting} onclick={() => onRetryRun(msg, true)}>
                <AlertCircle size={14} />
                <span>{$t('chat.retry.confirm')}</span>
              </Button>
            {/if}
          </div>
        {/if}
        {#if msg.attachments?.length}
          <div class="response-attachments" aria-label={$t('chat.attachments')}>
            {#each msg.attachments as attachment}
              {#if safeAttachmentURL(attachment.url)}
                <a href={safeAttachmentURL(attachment.url)} target="_blank" rel="noreferrer" class="response-attachment" on:click={(event) => onOpenAttachmentPreview(event, attachment, msg.attachments)}>
                  {#if attachment.kind === 'image'}
                    <img class="response-attachment-preview" src={safeAttachmentURL(attachment.url)} alt={attachment.name || attachment.kind} loading="lazy" />
                  {/if}
                  <span>{attachment.name || attachment.kind}</span>
                  <span class="response-attachment-kind">{attachment.kind}</span>
                </a>
              {:else if attachmentDownloadURL(attachment)}
                <a href={attachmentDownloadURL(attachment)} download class="response-attachment" on:click={(event) => onOpenAttachmentPreview(event, attachment, msg.attachments)}>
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
    {:else if msg.role === 'plan'}
      <article class="msg plan-card">
        <div class="meta">
          <strong>{$t('chat.plan')}</strong>
          {#if msg.toolCallId}<span>{shortID(msg.toolCallId)}</span>{/if}
        </div>
        <section class="todo-plan">
          {#if msg.plan.title}
            <h3>{msg.plan.title}</h3>
          {/if}
          <ol>
            {#each msg.plan.steps as step}
              <li class:done={step.status === 'done'} class:running={step.status === 'running'} class:failed={step.status === 'failed'}>
                <span class="todo-mark" aria-hidden="true"></span>
                <span class="todo-title">{step.title}</span>
                <em>{planStatusLabel(step.status, $t)}</em>
              </li>
            {/each}
          </ol>
          {#if msg.plan.note}
            <p>{msg.plan.note}</p>
          {/if}
        </section>
      </article>
    {:else if msg.role === 'toolCall'}
      <article class="msg tool-call" class:work-tool-hidden={runtimeDisplayMode === 'work' && !workToolsExpanded}>
        <div class="meta">
          <strong>{$t('chat.toolCall')}</strong>
          <span>{msg.toolName}</span>
        </div>
        <div class="tool-call-body">
          <div class="tool-title">
            <span class="dot running"></span>
            <strong>{msg.callView?.label || msg.toolName}</strong>
            {#if msg.callView?.target}
              <span class="tool-target">{msg.callView.target}</span>
            {/if}
            {#if msg.toolCallId}<em>{shortID(msg.toolCallId)}</em>{/if}
          </div>
          {#if msg.callView?.details?.length}
            <div class="tool-call-tags">
              {#each msg.callView.details as item}
                <span>{item}</span>
              {/each}
            </div>
          {/if}
          {#if msg.callView?.kind === 'edit' && msg.callView.edits?.length}
            <div class="edit-call">
              {#each msg.callView.edits as edit}
                <section class="edit-block">
                  <div class="edit-block-head">
                    <strong>{$t('chat.tool.edit.editNumber', { number: edit.index })}</strong>
                    <span>{$t('chat.tool.edit.lineChange', { old: edit.oldLines, next: edit.newLines })}</span>
                  </div>
                  <div class="edit-columns">
                    <div class="edit-pane old">
                      <span>{$t('chat.tool.edit.oldText')}</span>
                      <pre class:empty={edit.oldText === ''}><code>{@html edit.oldText ? highlightedCodeToHTML(edit.oldText, msg.callView.target) : $t('chat.tool.edit.empty')}</code></pre>
                    </div>
                    <div class="edit-pane new">
                      <span>{$t('chat.tool.edit.newText')}</span>
                      <pre class:empty={edit.newText === ''}><code>{@html edit.newText ? highlightedCodeToHTML(edit.newText, msg.callView.target) : $t('chat.tool.edit.empty')}</code></pre>
                    </div>
                  </div>
                </section>
              {/each}
            </div>
          {:else if msg.callView?.kind === 'write'}
            <div class="write-call">
              <div class="write-call-head">
                <strong>{$t('chat.tool.write.preview')}</strong>
                <span>{$t('chat.tool.write.summary', { lines: msg.callView.lines, chars: msg.callView.chars })}</span>
              </div>
              <span>{$t('chat.tool.write.content')}</span>
              <pre class:empty={msg.callView.content === ''}>{msg.callView.content || $t('chat.tool.edit.empty')}</pre>
            </div>
          {:else if msg.callView?.kind === 'insert'}
            <div class="write-call">
              <div class="write-call-head">
                <strong>{$t('chat.tool.insert.preview')}</strong>
                <span>{$t('chat.tool.insert.summary', { lines: msg.callView.lines, chars: msg.callView.chars })}</span>
              </div>
              <span>{$t('chat.tool.insert.content')}</span>
              <pre class:empty={msg.callView.content === ''}>{msg.callView.content || $t('chat.tool.edit.empty')}</pre>
            </div>
          {:else if msg.callView?.kind === 'find'}
            <div class="find-call">
              <div class="find-row">
                <span>{$t('chat.tool.find.pattern')}</span>
                <code>{msg.callView.pattern || $t('chat.tool.find.missing')}</code>
              </div>
              <div class="find-row">
                <span>{$t('chat.tool.find.searchPath')}</span>
                <code>{msg.callView.path}</code>
              </div>
              {#if msg.callView.maxDepth !== ''}
                <div class="find-row">
                  <span>{$t('chat.tool.find.depth')}</span>
                  <code>{msg.callView.maxDepth}</code>
                </div>
              {/if}
              {#if msg.callView.maxResults !== ''}
                <div class="find-row">
                  <span>{$t('chat.tool.find.resultLimit')}</span>
                <code>{msg.callView.maxResults}</code>
              </div>
            {/if}
            </div>
          {:else if msg.callView?.kind === 'browser'}
            <div class="browser-call">
              <div class="find-row">
                <span>{$t('chat.tool.browser.action')}</span>
                <code>{msg.callView.action || $t('chat.tool.browser.missing')}</code>
              </div>
              {#if msg.callView.url}
                <div class="find-row">
                  <span>{$t('chat.tool.browser.url')}</span>
                  <code>{msg.callView.url}</code>
                </div>
              {/if}
              {#if msg.callView.selector}
                <div class="find-row">
                  <span>{$t('chat.tool.browser.selectorLabel')}</span>
                  <code>{msg.callView.selector}</code>
                </div>
              {/if}
              {#if msg.callView.value}
                <div class="find-row">
                  <span>{$t('chat.tool.browser.value')}</span>
                  <code>{msg.callView.value}</code>
                </div>
              {/if}
              {#if msg.callView.expression}
                <div class="find-row">
                  <span>{$t('chat.tool.browser.expression')}</span>
                  <code>{msg.callView.expression}</code>
                </div>
              {/if}
            </div>
          {:else if msg.callView?.kind === 'skill-ref'}
            <div class="skill-ref-call">
              <div class="find-row">
                <span>{$t('chat.tool.skillRef.skillLabel')}</span>
                <code>{msg.callView.skill || $t('chat.tool.skillRef.missing')}</code>
              </div>
              <div class="find-row">
                <span>{$t('chat.tool.skillRef.refLabel')}</span>
                <code>{msg.callView.ref || $t('chat.tool.skillRef.missing')}</code>
              </div>
            </div>
          {:else if msg.callView?.kind === 'workflow-lint'}
            <div class="workflow-lint-call">
              <div class="write-call-head">
                <strong>{$t('chat.tool.workflowLint.source')}</strong>
                <span>{$t('chat.tool.write.summary', { lines: msg.callView.lines, chars: msg.callView.chars })}</span>
              </div>
              <pre class:empty={msg.callView.source === ''}>{msg.callView.source || $t('chat.tool.workflowLint.missing')}</pre>
            </div>
          {:else if msg.callView?.kind === 'subagent-task'}
            <div class="subagent-call">
              <span>{$t('chat.tool.subagent.task')}</span>
              <p>{msg.callView.task || msg.callView.target}</p>
            </div>
          {:else if msg.callView?.kind === 'subagent-handle'}
            <div class="subagent-call compact">
              <div class="find-row">
                <span>{$t('chat.tool.subagent.handle')}</span>
                <code>{msg.callView.handle || $t('chat.tool.subagent.handleMissing')}</code>
              </div>
              {#if msg.callView.message}
                <div class="find-row">
                  <span>{$t('chat.tool.subagent.message')}</span>
                  <code>{msg.callView.message}</code>
                </div>
              {/if}
            </div>
          {/if}
          {#if msg.callView?.kind !== 'generic' && msg.arguments}
            <details class="tool-raw">
              <summary>{$t('chat.argsJson')}</summary>
              <pre>{formatArgs(msg.arguments)}</pre>
            </details>
          {:else if msg.arguments}
            <pre>{formatArgs(msg.arguments)}</pre>
          {:else if msg.invalidArguments}
            <pre>{msg.invalidArguments}</pre>
          {/if}
        </div>
      </article>
    {:else if msg.role === 'toolResult'}
      <article class="msg tool-result" class:work-tool-hidden={runtimeDisplayMode === 'work' && !workToolsExpanded}>
        <details on:toggle={(event) => onLoadToolResultDetail(msg, event)}>
          <summary>
            <span class="dot {msg.isError ? 'error' : 'done'}"></span>
            <strong>{msg.toolName}</strong>
            <span>{msg.isError ? $t('common.failed') : $t('common.completed')}</span>
            <em>{msg.summary}</em>
          </summary>
          {#if msg.detailLoading}
            <p class="pending-text">{$t('chat.loadingToolResult')}</p>
          {:else if msg.detailError}
            <p class="error-text">{msg.detailError}</p>
          {:else if msg.detailLoaded}
            {#if msg.detail?.kind === 'browser' && msg.detail.browserResult}
              <div class="browser-result">
                <div class="browser-result-head">
                  <strong>{msg.detail.browserResult.status}</strong>
                  {#if msg.detail.browserResult.title}<span>{msg.detail.browserResult.title}</span>{/if}
                </div>
                {#if msg.detail.browserResult.url}
                  <code>{msg.detail.browserResult.url}</code>
                {/if}
                {#if !msg.detail.browserResult.title && !msg.detail.browserResult.url && msg.detail.browserResult.content}
                  <pre>{msg.detail.browserResult.content}</pre>
                {/if}
              </div>
            {:else if msg.detail?.kind === 'subagent' && msg.detail.subAgentResult}
              <div class="subagent-result">
                {#if msg.detail.subAgentResult.handle}
                  <div><span>{$t('chat.tool.subagent.handle')}</span><code>{msg.detail.subAgentResult.handle}</code></div>
                {/if}
                {#if msg.detail.subAgentResult.status}
                  <div><span>{$t('chat.tool.subagent.statusLabel')}</span><strong>{msg.detail.subAgentResult.status}</strong></div>
                {/if}
                {#if msg.detail.subAgentResult.duration}
                  <div><span>{$t('chat.tool.subagent.duration')}</span><code>{msg.detail.subAgentResult.duration}</code></div>
                {/if}
                {#if msg.detail.subAgentResult.tool_calls !== undefined}
                  <div><span>{$t('chat.tool.subagent.toolCalls')}</span><code>{msg.detail.subAgentResult.tool_calls}</code></div>
                {/if}
                {#if msg.detail.subAgentResult.error}
                  <p class="error-text">{msg.detail.subAgentResult.error}</p>
                {/if}
                {#if msg.detail.subAgentResult.result || msg.detail.subAgentResult.last_response || msg.detail.subAgentResult.partial_result}
                  <pre>{msg.detail.subAgentResult.result || msg.detail.subAgentResult.last_response || msg.detail.subAgentResult.partial_result}</pre>
                {/if}
              </div>
            {:else if msg.detail?.kind === 'skill-ref' && msg.detail.content}
              <div class="skill-ref-result">
                <div class="markdown" use:codeBlockControls>{@html markdownToHTML(msg.detail.content)}</div>
              </div>
            {:else if msg.detail?.kind === 'workflow-lint' && msg.detail.workflowLintResult}
              <div class="workflow-lint-result">
                <div class="workflow-lint-head">
                  <strong class:failed={!msg.detail.workflowLintResult.valid}>
                    {msg.detail.workflowLintResult.valid ? $t('chat.tool.workflowLint.valid') : $t('chat.tool.workflowLint.invalid')}
                  </strong>
                  {#if msg.detail.workflowLintResult.status}
                    <span>{msg.detail.workflowLintResult.status}</span>
                  {/if}
                </div>
                {#if msg.detail.workflowLintResult.error}
                  <p class="error-text">{msg.detail.workflowLintResult.error}</p>
                {/if}
                {#if msg.detail.workflowLintResult.tasks.length}
                  <section>
                    <strong>{$t('chat.tool.workflowLint.tasks')}</strong>
                    <div class="workflow-chip-row">
                      {#each msg.detail.workflowLintResult.tasks as task}
                        <code>{task}</code>
                      {/each}
                    </div>
                  </section>
                {/if}
                {#if msg.detail.workflowLintResult.results.length}
                  <section>
                    <strong>{$t('chat.tool.workflowLint.results')}</strong>
                    <div class="workflow-chip-row">
                      {#each msg.detail.workflowLintResult.results as result}
                        <code>{result}</code>
                      {/each}
                    </div>
                  </section>
                {/if}
              </div>
            {:else if msg.detail?.kind === 'bash' && msg.detail.bashResult}
              <div class="bash-result">
                <div class="bash-meta">
                  {#if msg.detail.bashResult.runtime}<span>{msg.detail.bashResult.runtime}</span>{/if}
                  {#if msg.detail.bashResult.cwd}<span>{msg.detail.bashResult.cwd}</span>{/if}
                  {#if msg.detail.bashResult.exitCode}
                    <strong class:failed={msg.detail.bashResult.exitCode !== '0'}>exit {msg.detail.bashResult.exitCode}</strong>
                  {/if}
                </div>
                {#if msg.detail.bashResult.prefix}
                  <p class="bash-note">{msg.detail.bashResult.prefix}</p>
                {/if}
                {#if msg.detail.bashResult.command}
                  <div class="bash-block">
                    <span>command</span>
                    <pre>{msg.detail.bashResult.command}</pre>
                  </div>
                {/if}
                {#if msg.detail.bashResult.stdout}
                  <div class="bash-block">
                    <span>stdout</span>
                    <pre class:empty={msg.detail.bashResult.stdout === '(no output)'}>{msg.detail.bashResult.stdout}</pre>
                  </div>
                {/if}
                {#if msg.detail.bashResult.stderr}
                  <div class="bash-block">
                    <span>stderr</span>
                    <pre class:empty={msg.detail.bashResult.stderr === '(no output)'}>{msg.detail.bashResult.stderr}</pre>
                  </div>
                {/if}
                {#if msg.detail.bashResult.note}
                  <p class="bash-note">{msg.detail.bashResult.note}</p>
                {/if}
              </div>
            {:else if msg.detail?.kind === 'read' && msg.detail.readLines?.length}
              <div class="read-result">
                {#each msg.detail.readLines as line}
                  <div class="code-line">
                    <span>{line.number}</span>
                    <code>{line.text}</code>
                  </div>
                {/each}
              </div>
            {:else if msg.detail?.kind === 'ls' && msg.detail.lsEntries?.length}
              <div class="ls-result">
                {#each msg.detail.lsEntries as entry}
                  <div class="ls-entry {entry.type}">
                    <span>{entry.type === 'dir' ? 'dir' : 'file'}</span>
                    <strong>{entry.name}</strong>
                    {#if entry.size}<em>{entry.size}</em>{/if}
                  </div>
                {/each}
              </div>
            {:else if msg.detail?.kind === 'grep' && msg.detail.grepMatches?.matches?.length}
              <div class="grep-result">
                {#each msg.detail.grepMatches.matches as match}
                  <div class="grep-match">
                    <div><strong>{match.path}</strong><span>:{match.line}</span></div>
                    <code>{match.text}</code>
                  </div>
                {/each}
                {#if msg.detail.grepMatches.note}
                  <p>{msg.detail.grepMatches.note}</p>
                {/if}
              </div>
            {:else if msg.detail?.content}
              <pre>{msg.detail.content}</pre>
            {/if}
            {#if msg.detail?.images?.length}
              <div class="msg-images">
                {#each msg.detail.images as image, imageIndex}
                  <button type="button" class="msg-image-button" aria-label={image.name || $t('chat.imagePreview')} on:click={() => onOpenLightbox(msg.detail.images.map((img) => ({ src: img.dataUrl, name: img.name })), imageIndex)}>
                    <img src={image.dataUrl} alt={image.name} on:load={() => onScrollBottom()} />
                  </button>
                {/each}
              </div>
            {/if}
          {/if}
        </details>
      </article>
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
  {#if runtimeDisplayMode === 'work' && (busy || toolMessageCount > 0)}
    <details class="work-tool-group" class:active={busy} class:running={busy} open={workToolsExpanded} on:toggle={(event) => (onWorkToolsToggle(event.currentTarget.open))}>
      <summary>
        <span class="work-tool-progress" aria-hidden="true"><span></span></span>
        <strong>{workToolNames.join(' · ') || $t('chat.runtime.workTools')}</strong>
      </summary>
    </details>
  {/if}
  <SessionEventStrip summary={sessionEventSummary} />
</div>
