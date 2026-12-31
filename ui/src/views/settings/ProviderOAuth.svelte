<script>
  import { onMount } from 'svelte';
  import { Button } from '@ui-sdk/svelte/button';
  import { postJSON } from '../../lib/api.js';
  import { t } from '../../lib/preferences.js';
  import { refreshAll, setNotice } from '../../lib/stores.js';
  import Modal from '../../components/Modal.svelte';

  export let hasEdits;
  let linked = null;
  let view = null;
  let busy = false;
  let error = '';
  let link = '';
  let timer;
  let generation = 0;

  const call = (action, attempt, choice) => postJSON('/api/provider/oauth', { provider: 'moark', action, attempt, choice });

  function cancel() {
    generation++;
    clearTimeout(timer);
    if (view?.attempt) call('cancel', view.attempt).catch(() => {});
    view = null;
    link = '';
    busy = false;
  }

  onMount(() => {
    run('status');
    return cancel;
  });

  async function run(action, choice) {
    if (busy) return;
    error = '';
    if (['begin', 'disconnect', 'select', 'create'].includes(action) && hasEdits()) {
      error = $t('oauth.saveFirst');
      return;
    }
    const id = ++generation;
    busy = true;
    try {
      const result = await call(action, view?.attempt, choice);
      if (id !== generation) {
        if (action === 'begin') call('cancel', result.attempt).catch(() => {});
        return;
      }
      if (action === 'status') {
        linked = result.stage === 'linked' ? result : null;
        return;
      }
      if (result.stage === 'done') {
        view = null;
        link = '';
        await refreshAll();
        setNotice($t('settings.providers.saved'));
        if (id === generation) {
          busy = false;
          await run('status');
        }
        return;
      }
      if (result.stage === 'failed') throw new Error(result.warning);
      if (result.url) {
        link = result.url;
        window.open(link, '_blank', 'noopener,noreferrer');
      }
      view = result;
      if (result.stage === 'ready') {
        busy = false;
        await run('finish');
      } else if (['browser', 'loading', 'saving'].includes(result.stage)) {
        timer = setTimeout(() => run('poll'), 650);
      }
    } catch (err) {
      if (id === generation) {
        cancel();
        error = err.message;
      }
    } finally {
      if (id === generation) busy = false;
    }
  }
</script>

<div class="oauth-actions">
  {#if linked}<span>OAuth · {linked.account} / {linked.space}</span>{/if}
  <Button type="button" data-variant="outline" disabled={busy} onclick={() => run('begin')}>
    {linked ? $t('oauth.switch') : $t('oauth.login')}
  </Button>
  {#if linked}
    <Button type="button" data-variant="ghost" disabled={busy} onclick={() => { view = { stage: 'disconnect' }; }}>{$t('oauth.disconnect')}</Button>
  {/if}
  {#if error && !view}<span aria-live="polite">{error}</span>{/if}
</div>

<Modal open={Boolean(view)} title="Moark OAuth" on:close={cancel} closeOnEscape={view?.stage !== 'saving'} closeOnOverlay={false}>
  {#if view}
    <div class="oauth-dialog">
      <strong>Moark {view.account || ''} {view.space ? ' / ' + view.space : ''}</strong>
      {#if view.stage === 'browser'}
        <p>{$t('oauth.browser')}</p>
        <a href={link} data-agent-hidden target="_blank" rel="noopener noreferrer">{$t('oauth.open')}</a>
      {:else if view.stage === 'spaces'}
        <p>{$t('oauth.spaces')}</p>
        {#each view.choices as item, i}
          <Button type="button" data-variant="outline" disabled={busy || item.disabled} onclick={() => run('space', item.id)}>
            {i === 0 ? $t('oauth.personal') : $t('oauth.org')} · {item.label}
          </Button>
        {/each}
      {:else if view.stage === 'keys'}
        <p>{$t('oauth.cost')}</p>
        {#each view.choices || [] as item}
          <Button type="button" data-agent-confirm={$t('oauth.cost')} disabled={busy} onclick={() => run('select', item.id)}>{$t('oauth.use')} · {item.label}</Button>
        {/each}
        <span>{view.newKey}</span>
        <Button type="button" data-agent-confirm={$t('oauth.create')} disabled={busy} onclick={() => run('create', view.newKey)}>{$t('oauth.create')}</Button>
      {:else if view.stage === 'disconnect'}
        <p>{$t('oauth.remote')}</p>
        <Button type="button" disabled={busy} data-agent-confirm={$t('oauth.remote')} onclick={() => run('disconnect')}>{$t('common.confirm')}</Button>
      {:else}
        <p aria-live="polite">{$t('common.loading')}</p>
      {/if}
      {#if view.warning || error}<p aria-live="polite">{view.warning || error}</p>{/if}
      {#if !['saving', 'ready'].includes(view.stage)}
        <Button type="button" data-variant="ghost" onclick={cancel}>{$t('common.cancel')}</Button>
      {/if}
    </div>
  {/if}
</Modal>

<style>
  .oauth-actions { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; grid-column: 1 / -1; }
  .oauth-dialog { display: grid; gap: 12px; width: min(420px, 78vw); max-height: 72dvh; overflow: auto; padding: 18px; overflow-wrap: anywhere; }
  .oauth-dialog p { margin: 0; }
  .oauth-dialog :global(button) { white-space: normal; height: auto; min-height: 36px; }
</style>
