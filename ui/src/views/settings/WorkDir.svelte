<script>
  import { serveConfig, refreshAll, setError, setNotice, clearBanners } from '../../lib/stores.js';
  import { putJSON } from '../../lib/api.js';
  import { t } from '../../lib/preferences.js';
  import { Button } from '@ui-sdk/svelte/button';
  import { Input } from '@ui-sdk/svelte/input';
  import { Switch, SwitchThumb } from '@ui-sdk/svelte/switch';
  import { Card, CardContent } from '$lib/components/ui/card/index.js';
  import { Plus, Save, Trash2 } from '@lucide/svelte';
  import SettingsSection from './SettingsSection.svelte';
  import SettingsField from './SettingsField.svelte';
  import { buildWorkdirConfig, workdirFormFromConfig } from '../../lib/workdir-config-form.js';

  let defaultWorkDir = '';
  let restrictWorkDirs = false;
  let allowedWorkDirs = [];
  let loaded = false;

  $: parseConfig($serveConfig);

  function parseConfig(raw) {
    if (typeof raw !== 'string' || raw.trim() === '') {
      loaded = false;
      defaultWorkDir = '';
      restrictWorkDirs = false;
      allowedWorkDirs = [];
      return;
    }
    try {
      const config = JSON.parse(raw);
      if (!config || typeof config !== 'object' || Array.isArray(config)) throw new Error('serve config is not an object');
      const form = workdirFormFromConfig(config);
      defaultWorkDir = form.defaultWorkDir;
      restrictWorkDirs = form.restrictWorkDirs;
      allowedWorkDirs = form.allowedWorkDirs;
      loaded = true;
    } catch {
      loaded = false;
      defaultWorkDir = '';
      restrictWorkDirs = false;
      allowedWorkDirs = [];
    }
  }

  function addAllowed() {
    restrictWorkDirs = true;
    allowedWorkDirs = [...allowedWorkDirs, ''];
  }

  function removeAllowed(index) {
    allowedWorkDirs = allowedWorkDirs.filter((_, i) => i !== index);
  }

  async function save() {
    clearBanners();
    try {
      if (!loaded) throw new Error($t('settings.serve.notLoaded'));
      const cfg = buildWorkdirConfig(JSON.parse($serveConfig), {
        defaultWorkDir,
        restrictWorkDirs,
        allowedWorkDirs
      });
      const saved = await putJSON('/api/serve/config', cfg);
      serveConfig.set(JSON.stringify(saved, null, 2));
      await refreshAll();
      setNotice($t('settings.workdir.saved'));
    } catch (err) {
      setError(err);
    }
  }

  function handleKeydown(event) {
    if (event.key === 'Enter') {
      event.preventDefault();
      if (loaded) save();
    }
  }
</script>

<Card class="settings-card settings-save-card">
  <CardContent class="settings-save-content">
    <div class="settings-save-lead">
      <h2 class="settings-save-title">{$t('settings.workdir.title')}</h2>
      <p class="settings-save-hint">{$t('settings.workdir.mainHint')}</p>
    </div>
    <Button type="button" data-variant="outline" data-size="sm" onclick={save} disabled={!loaded}>
      <Save size={14} aria-hidden="true" />
      <span>{$t('common.save')}</span>
    </Button>
  </CardContent>
</Card>

<SettingsSection title={$t('settings.workdir.default')} description={$t('settings.workdir.defaultHint')}>
  <div class="settings-form-grid">
    <SettingsField label="" className="full">
      <Input bind:value={defaultWorkDir} onkeydown={handleKeydown} placeholder="/home/user/projects" />
    </SettingsField>
  </div>
</SettingsSection>

<SettingsSection title={$t('settings.workdir.allowed')} description={$t('settings.workdir.allowedHint')}>
  <SettingsField label="" className="full">
    <label class="workdir-restrict-row">
      <span class="settings-switch-title">{$t('settings.workdir.restrict')}</span>
      <Switch bind:checked={restrictWorkDirs} aria-label={$t('settings.workdir.restrict')}><SwitchThumb /></Switch>
    </label>
    <p class="settings-field-hint">{$t('settings.workdir.restrictHint')}</p>
  </SettingsField>

  {#if !restrictWorkDirs}
    <p class="settings-empty-hint">{$t('settings.workdir.noWhitelist')}</p>
  {:else if allowedWorkDirs.length === 0}
    <p class="settings-empty-hint">{$t('settings.workdir.denyAll')}</p>
  {:else}
    <ul class="workdir-list">
      {#each allowedWorkDirs as dir, i (i)}
        <li class="workdir-list-item">
          <Input bind:value={allowedWorkDirs[i]} placeholder="/home/user/projects" />
          <Button type="button" data-variant="ghost" data-size="icon-xs" onclick={() => removeAllowed(i)} title={$t('common.remove')} aria-label={$t('common.remove')}>
            <Trash2 size={14} aria-hidden="true" />
          </Button>
        </li>
      {/each}
    </ul>
  {/if}
  <div class="settings-form-actions">
    <Button type="button" data-variant="outline" data-size="sm" onclick={addAllowed}>
      <Plus size={14} aria-hidden="true" />
      <span>{$t('common.add')}</span>
    </Button>
  </div>
</SettingsSection>

<style>
  .workdir-restrict-row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    min-height: 32px;
  }
  .workdir-list {
    display: grid;
    gap: 8px;
    list-style: none;
    margin: 0;
    padding: 0;
  }
  .workdir-list-item {
    display: grid;
    grid-template-columns: 1fr auto;
    gap: 8px;
    align-items: center;
  }
  .settings-empty-hint {
    margin: 0;
    padding: 12px;
    border-radius: 8px;
    background: var(--bg-secondary);
    color: var(--text-muted);
    font-size: 13px;
    line-height: 1.5;
  }
  .settings-form-actions {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-top: 12px;
  }
</style>
