<script>
  import Modal from '../Modal.svelte';
  import { t } from '../../lib/preferences.js';

  export let open = false;
  export let question = null;
  export let pendingCount = 0;
  export let submitting = false;
  export let onAnswer = () => {};
</script>

<Modal {open} title={$t('chat.question.title')} className="subagent-overlay question-overlay" closeOnOverlay={false} closeOnEscape={false}>
  <div class="subagent-modal approval-center">
    <header>
      <div>
        <strong>{$t('chat.question.title')}</strong>
        <span>{$t('chat.question.pending', { count: pendingCount })}</span>
      </div>
    </header>
    <div class="approval-list" aria-live="polite">
      {#if question}
        <article class="approval-card">
          <div class="approval-card-head">
            <div class="approval-title-group">
              <strong>{question.question}</strong>
              {#if question.context}<p>{question.context}</p>{/if}
            </div>
          </div>
          <div class="approval-actions">
            {#each question.options || [] as option}
              <button class="primary" disabled={submitting} on:click={() => onAnswer(question, option)}>{option}</button>
            {/each}
          </div>
        </article>
      {/if}
    </div>
  </div>
</Modal>
