<script>
  import { serveConfig, setError, setNotice, clearBanners, refreshAll } from '../../lib/stores.js';
  import { postJSON, putJSON } from '../../lib/api.js';
  import { t } from '../../lib/preferences.js';
  import { Button } from '@ui-sdk/svelte/button';
  import { Input } from '@ui-sdk/svelte/input';
  import { Card, CardContent } from '$lib/components/ui/card/index.js';
  import { Save } from '@lucide/svelte';
  import SettingsSection from './SettingsSection.svelte';
  import SettingsField from './SettingsField.svelte';
  import SettingsSelect from '../../components/UiSelect.svelte';
  import SettingsSwitch from './SettingsSwitch.svelte';
  import SandboxSelect from './SandboxSelect.svelte';
  import ListEditor from './ListEditor.svelte';
  import {
    SERVE_TOKEN_MASK_PREFIX,
    buildServeConfigPayload,
    parseServeConfig,
    serveConfigDefaults,
    serveFormFromConfig
  } from '../../lib/serve-config-form.js';

  let form = serveConfigDefaults();
  let parseError = '';
  let lastRaw = '';
  let loaded = false;

  $: syncFromStore($serveConfig);

  function syncFromStore(raw) {
    if (raw === lastRaw) return;
    lastRaw = raw;
    if (typeof raw !== 'string' || raw.trim() === '') {
      loaded = false;
      parseError = '';
      form = serveConfigDefaults();
      return;
    }
    const parsed = parseServeConfig(raw);
    if (!parsed.ok) {
      loaded = false;
      parseError = parsed.error;
      form = serveConfigDefaults();
      return;
    }
    loaded = true;
    parseError = '';
    form = serveFormFromConfig(parsed.config);
  }

  function cleanList(values = []) {
    return values.map((item) => String(item ?? '').trim()).filter(Boolean);
  }

  async function save() {
    clearBanners();
    try {
      if (!loaded) throw new Error($t('settings.serve.notLoaded'));
      const next = buildServeConfigPayload(form, lastRaw);
      const authTokens = cleanList(next.auth?.tokens);
      if (next.auth?.enabled && authTokens.length === 0) {
        throw new Error($t('settings.serve.authTokenRequired'));
      }
      const saved = await putJSON('/api/serve/config', next);
      const newToken = authTokens.find(token => !token.startsWith(SERVE_TOKEN_MASK_PREFIX));
      if (saved?.auth?.enabled && newToken) {
        await postJSON('/api/auth/login', { password: newToken });
      }
      const text = JSON.stringify(saved, null, 2);
      lastRaw = text;
      serveConfig.set(text);
      const parsedSaved = parseServeConfig(text);
      loaded = parsedSaved.ok;
      parseError = parsedSaved.ok ? '' : parsedSaved.error;
      form = parsedSaved.ok ? serveFormFromConfig(parsedSaved.config) : serveConfigDefaults();
      // Refresh status so feature flags reflect the new serve config.
      await refreshAll();
      setNotice($t('settings.serve.saved'));
    } catch (err) {
      setError(err);
    }
  }

  function addList(path) {
    if (path === 'tokens') {
      form = { ...form, api: { ...form.api, auth: { ...form.api.auth, tokens: [...form.api.auth.tokens, ''] } } };
      return;
    }
    if (path === 'origins') {
      form = { ...form, api: { ...form.api, cors: { ...form.api.cors, allowOrigins: [...form.api.cors.allowOrigins, ''] } } };
    }
  }

  function removeList(path, index) {
    if (path === 'tokens') {
      form = { ...form, api: { ...form.api, auth: { ...form.api.auth, tokens: form.api.auth.tokens.filter((_, i) => i !== index) } } };
      return;
    }
    if (path === 'origins') {
      form = { ...form, api: { ...form.api, cors: { ...form.api.cors, allowOrigins: form.api.cors.allowOrigins.filter((_, i) => i !== index) } } };
    }
  }
</script>

{#if parseError}
  <p class="settings-parse-error">{$t('settings.app.parseError', { error: parseError })}</p>
{/if}

<Card class="settings-card settings-save-card">
  <CardContent class="settings-save-content">
    <div class="settings-save-lead">
      <h2 class="settings-save-title">{$t('settings.tabs.serve')}</h2>
      <p class="settings-save-hint">{$t('settings.serve.runtimeHint')}</p>
    </div>
    <Button type="button" data-variant="outline" data-size="sm" onclick={save} disabled={!loaded || Boolean(parseError)}>
      <Save size={14} aria-hidden="true" />
      <span>{$t('common.save')}</span>
    </Button>
  </CardContent>
</Card>

<SettingsSection title={$t('settings.serve.sections.runtime')}>
  <div class="settings-form-grid">
    <SettingsField label={$t('settings.serve.listen')}>
      <Input bind:value={form.api.listen} placeholder="127.0.0.1:7872" />
    </SettingsField>
    <SettingsField label={$t('settings.serve.webuiDir')}>
      <Input bind:value={form.webUI.dir} placeholder="ui/dist" />
    </SettingsField>
    <SettingsField label={$t('settings.serve.timeout')}>
      <Input type="number" min="1" bind:value={form.api.requestTimeoutSeconds} />
    </SettingsField>
    <SettingsField label={$t('settings.serve.maxConcurrent')}>
      <Input type="number" min="0" bind:value={form.api.maxConcurrentRequests} placeholder={$t('settings.serve.zeroUnlimited')} />
    </SettingsField>
  </div>
</SettingsSection>

<SettingsSection title={$t('settings.serve.sections.features')} description={$t('settings.serve.featuresHint')}>
  <div class="settings-form-grid">
    <SettingsSwitch title="Web UI" bind:checked={form.features.webUI} />
    <SettingsSwitch title="OpenAI API" bind:checked={form.features.openaiAPI} />
    <SettingsSwitch title="Subagent" bind:checked={form.features.multiAgent} />
    <SettingsSwitch title="Web Search" bind:checked={form.features.webSearch} />
    <SettingsSwitch title="Browser" bind:checked={form.features.browser} />
    <SettingsSwitch title={$t('settings.serve.artifact')} bind:checked={form.features.artifact} />
    <SettingsSwitch title="A2A Master" bind:checked={form.features.a2aMaster} />
    <SettingsSwitch title="Workflows" bind:checked={form.features.workflows} />
  </div>
</SettingsSection>

{#if form.lobsterConfigured}
  <SettingsSection title={$t('settings.serve.lobster')} description={$t('settings.serve.lobsterHint')}>
    <div class="settings-form-grid">
      <SettingsSwitch title={$t('settings.serve.lobster')} bind:checked={form.lobsterMode} />
    </div>
  </SettingsSection>
{/if}

<SettingsSection title={$t('settings.serve.sections.output')} description={$t('settings.serve.outputHint')}>
  <div class="settings-form-grid">
    <SettingsField label={$t('settings.serve.toolMode')}>
      <SettingsSelect
        bind:value={form.api.toolVisibility.mode}
        options={[
          { value: 'content', label: 'content' },
          { value: 'sse_event', label: 'sse_event' },
          { value: 'none', label: 'none' }
        ]}
      />
    </SettingsField>
    {#if form.api.toolVisibility.mode === 'content'}
      <SettingsField label={$t('settings.serve.toolDetail')}>
        <SettingsSelect
          bind:value={form.api.toolVisibility.detail}
          options={[
            { value: 'collapsed', label: 'collapsed' },
            { value: 'expanded', label: 'expanded' }
          ]}
        />
      </SettingsField>
    {/if}
    <SettingsField label={$t('settings.serve.systemPromptMode')}>
      <SettingsSelect
        bind:value={form.api.systemPromptMode}
        options={[
          { value: 'append', label: 'append' },
          { value: 'ignore', label: 'ignore' }
        ]}
      />
    </SettingsField>
  </div>
</SettingsSection>

<SettingsSection title={$t('settings.serve.sections.security')} description={$t('settings.serve.securityHint')}>
  <div class="settings-form-grid">
    <SettingsSwitch title={$t('settings.serve.auth')} bind:checked={form.api.auth.enabled} />
    <SandboxSelect bind:sandbox={form.api.sandbox} />
    <SettingsSwitch title={$t('settings.serve.smartApprovals')} bind:checked={form.security.smartApprovals} />
    <SettingsSwitch title="CORS" bind:checked={form.api.cors.enabled} />
  </div>
  <div class="settings-lists-grid">
    <ListEditor
      title={$t('settings.serve.tokens')}
      list={form.api.auth.tokens}
      type="password"
      onAdd={() => addList('tokens')}
      onRemove={(i) => removeList('tokens', i)}
    />
    {#if form.api.cors.enabled}
      <ListEditor
        title={$t('settings.serve.corsOrigins')}
        list={form.api.cors.allowOrigins}
        onAdd={() => addList('origins')}
        onRemove={(i) => removeList('origins', i)}
      />
    {/if}
  </div>
</SettingsSection>

<SettingsSection title={$t('settings.serve.sections.sessions')} description={$t('settings.serve.sessionsHint')}>
  <div class="settings-form-grid">
    <SettingsField label={$t('settings.serve.idleTimeout')}>
      <Input type="number" min="1" bind:value={form.api.session.idleTimeoutSeconds} />
    </SettingsField>
    <SettingsField label={$t('settings.serve.maxSessions')}>
      <Input type="number" min="0" bind:value={form.api.session.maxSessions} placeholder={$t('settings.serve.zeroUnlimited')} />
    </SettingsField>
  </div>
</SettingsSection>

<SettingsSection title={$t('settings.serve.sections.automation')} description={$t('settings.serve.automationHint')}>
  <div class="settings-form-grid">
    <SettingsSwitch title="Cron" bind:checked={form.cron.enabled} />
    {#if form.cron.enabled}
      <SettingsField label={$t('settings.serve.cronInterval')}>
        <Input type="number" min="1" bind:value={form.cron.interval} />
      </SettingsField>
    {/if}
    <SettingsSwitch title="Memory" bind:checked={form.memory.enabled} />
    {#if form.memory.enabled}
      <SettingsField label={$t('settings.serve.memoryPath')}>
        <Input bind:value={form.memory.path} placeholder=".mothx/memory.md" />
      </SettingsField>
    {/if}
  </div>
</SettingsSection>

<SettingsSection title={$t('settings.serve.sections.agent')} description={$t('settings.serve.agentHint')}>
  <div class="settings-form-grid">
    <SettingsField label={$t('settings.serve.maxTurns')}>
      <Input type="number" min="1" bind:value={form.agent.maxTurns} />
    </SettingsField>
    <SettingsField label={$t('settings.serve.budgetThreshold')}>
      <Input type="number" min="0" max="1" step="0.01" bind:value={form.agent.budgetPressureThreshold} />
    </SettingsField>
    <SettingsField label={$t('settings.serve.contextThreshold')}>
      <Input type="number" min="0" max="1" step="0.01" bind:value={form.agent.contextPressureThreshold} />
    </SettingsField>
  </div>
</SettingsSection>

<SettingsSection title={$t('settings.serve.sections.channels')} description={$t('settings.serve.channelsHint')}>
  <div class="settings-form-grid">
    <SettingsSwitch title={$t('settings.serve.channelArtifact')} bind:checked={form.channels.artifact} />
  </div>
</SettingsSection>

<SettingsSection title={$t('settings.serve.sections.hooks')} description={$t('settings.serve.hooksHint')}>
  <div class="settings-form-grid">
    <SettingsField label={$t('settings.serve.preToolCall')}>
      <Input bind:value={form.hooks.preToolCall} placeholder="/path/to/pre-hook.sh" />
    </SettingsField>
    <SettingsField label={$t('settings.serve.postToolCall')}>
      <Input bind:value={form.hooks.postToolCall} placeholder="/path/to/post-hook.sh" />
    </SettingsField>
  </div>
</SettingsSection>
