<script>
  import Modal from '../Modal.svelte';
  import { t } from '../../lib/preferences.js';

  export let lightbox = null;
  export let active = true;
  export let onClose = () => {};
  export let onStep = () => {};

  function handleKeydown(event) {
    // Every pane registers the window listener; only the focused one may act.
    if (!active || !lightbox) return;
    if (event.key === 'ArrowLeft') {
      event.preventDefault();
      onStep(-1);
    } else if (event.key === 'ArrowRight') {
      event.preventDefault();
      onStep(1);
    }
  }
</script>

<svelte:window on:keydown={handleKeydown} />

<Modal open={Boolean(lightbox)} title={$t('chat.imagePreview')} className="lightbox-overlay" on:close={onClose}>
  <div class="lightbox-toolbar">
    <span class="lightbox-caption" title={lightbox.urls[lightbox.index].name}>{lightbox.urls[lightbox.index].name || $t('chat.imagePreview')}</span>
    {#if lightbox.urls.length > 1}<span class="lightbox-count">{lightbox.index + 1} / {lightbox.urls.length}</span>{/if}
    <a class="lightbox-open" href={lightbox.urls[lightbox.index].src} target="_blank" rel="noreferrer">{$t('chat.imageOpen')}</a>
    <button type="button" class="lightbox-close" aria-label={$t('chat.closePreview')} on:click={onClose}>×</button>
  </div>
  {#if lightbox.urls.length > 1}
    <button type="button" class="lightbox-nav lightbox-prev" aria-label={$t('chat.prevImage')} on:click={() => onStep(-1)}>‹</button>
    <button type="button" class="lightbox-nav lightbox-next" aria-label={$t('chat.nextImage')} on:click={() => onStep(1)}>›</button>
  {/if}
  <img class="lightbox-image" src={lightbox.urls[lightbox.index].src} alt={lightbox.urls[lightbox.index].name || $t('chat.imagePreview')} />
  <p class="lightbox-hint">{$t('chat.imageHint')}</p>
</Modal>
