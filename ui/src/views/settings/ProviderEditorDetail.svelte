<script>
  import ProviderOAuth from './ProviderOAuth.svelte';
  import { Input } from '@ui-sdk/svelte/input';
  import { Button } from '@ui-sdk/svelte/button';
  import SettingsField from './SettingsField.svelte';
  import SettingsSelect from '../../components/UiSelect.svelte';
  import SettingsSwitch from './SettingsSwitch.svelte';
  import { t } from '../../lib/preferences.js';
  import { ChevronDown, Plus, Trash2 } from '@lucide/svelte';

  export let provider;
  export let hasEdits;
  export let modelTestStates = {};
  export let inheritedModels = [];
  export let loadingDiscoveredModels = false;
  export let isMobileDetail = false;
  export let onRename = () => {};
  export let onAddHeader = () => {};
  export let onRemoveHeader = () => {};
  export let onAddModel = () => {};
  export let onModelIDCommit = () => {};
  export let onRemoveModel = () => {};
  export let onFetchModels = () => {};
  export let onTestModel = () => {};
  export let onRemoveProvider = () => {};
  export let apiTypeOptionsForProvider = () => [];
</script>

<section class="provider-detail" class:provider-detail-mobile={isMobileDetail}>
  <div class="settings-form-grid">
    <SettingsField label={$t('settings.app.providerID')}>
      <Input value={provider.id} oninput={(event) => onRename(provider, event.currentTarget.value)} />
    </SettingsField>
    <SettingsField label={$t('settings.app.providerVendor')}>
      <Input bind:value={provider.vendor} />
    </SettingsField>
    <SettingsField label={$t('settings.app.providerAPI')}>
      <SettingsSelect
        bind:value={provider.api}
        options={apiTypeOptionsForProvider(provider, provider.api).map((apiType) => ({ value: apiType, label: apiType }))}
      />
    </SettingsField>
    <SettingsField label={$t('settings.app.providerThinkingFormat')}>
      <SettingsSelect
        bind:value={provider.thinkingFormat}
        options={[
          { value: '', label: $t('common.uninitialized') },
          { value: 'anthropic', label: 'anthropic' },
          { value: 'deepseek', label: 'deepseek' },
          { value: 'openai', label: 'openai' },
          { value: 'xiaomi', label: 'xiaomi' },
          { value: 'zai', label: 'zai' },
          { value: 'kimi', label: 'kimi' },
          { value: 'qwen', label: 'qwen' }
        ]}
      />
    </SettingsField>
    <SettingsField label={$t('settings.app.providerBaseURL')} className="full">
      <Input bind:value={provider.baseUrl} />
    </SettingsField>
    {#if provider.id === 'moark'}
      <ProviderOAuth {hasEdits} />
    {/if}
    <SettingsField label={$t('settings.app.providerAPIKey')} className="full">
      <Input type="password" autocomplete="off" bind:value={provider.apiKey} />
    </SettingsField>
    <SettingsField label={$t('settings.app.httpProxy')}>
      <Input bind:value={provider.httpProxy} />
    </SettingsField>
    <SettingsField label={$t('settings.app.maxImagesPerRequest')}>
      <Input type="number" min="-1" step="1" bind:value={provider.maxImagesPerRequest} />
    </SettingsField>
    <SettingsSwitch title={$t('settings.app.forceHTTP11')} bind:checked={provider.forceHTTP11} />
    <SettingsField label={$t('settings.app.cacheControl')}>
      <SettingsSelect
        bind:value={provider.cacheControl}
        options={[
          { value: '', label: $t('common.uninitialized') },
          { value: 'true', label: $t('common.enabled') },
          { value: 'false', label: $t('common.disabled') }
        ]}
      />
    </SettingsField>
    <SettingsField label={$t('settings.app.reasoningSummary')}>
      <SettingsSelect
        bind:value={provider.responses.reasoningSummary}
        options={[
          { value: '', label: $t('common.uninitialized') },
          { value: 'auto', label: 'auto' },
          { value: 'concise', label: 'concise' },
          { value: 'detailed', label: 'detailed' },
          { value: 'none', label: 'none' }
        ]}
      />
    </SettingsField>
    <SettingsField label={$t('settings.app.promptCacheKey')}>
      <Input bind:value={provider.responses.promptCacheKey} />
    </SettingsField>
    <SettingsField label={$t('settings.app.promptCacheRetention')}>
      <Input bind:value={provider.responses.promptCacheRetention} />
    </SettingsField>
    <SettingsField label={$t('settings.app.toolChoice')} className="full">
      <Input bind:value={provider.responses.toolChoice} placeholder={$t('settings.app.toolChoiceHint')} />
    </SettingsField>
    <SettingsField label={$t('settings.app.toolParallel')}>
      <SettingsSelect
        bind:value={provider.responses.toolParallel}
        options={[
          { value: '', label: $t('common.defaultEnabled') },
          { value: 'true', label: $t('common.enabled') },
          { value: 'false', label: $t('common.disabled') }
        ]}
      />
    </SettingsField>
    <SettingsField label={$t('settings.app.toolMaxCalls')}>
      <Input type="number" min="0" step="1" bind:value={provider.responses.toolMaxCalls} placeholder={$t('settings.app.toolMaxCallsHint')} />
    </SettingsField>
  </div>
  <div class="provider-actions">
    <Button data-variant="outline" data-size="sm" type="button" onclick={() => onAddHeader(provider)}>
      <Plus size={14} aria-hidden="true" />
      <span>{$t('settings.app.addHeader')}</span>
    </Button>
    <Button data-variant="outline" data-size="sm" type="button" onclick={() => onAddModel(provider)}>
      <Plus size={14} aria-hidden="true" />
      <span>{$t('settings.app.addModel')}</span>
    </Button>
    <Button data-variant="destructive" data-size="sm" type="button" onclick={() => onRemoveProvider(provider)}>
      <Trash2 size={14} aria-hidden="true" />
      <span>{$t('common.remove')}</span>
    </Button>
  </div>
  {#if provider.headers.length > 0}
    <div class="model-list">
      <div class="list-head"><span>{$t('settings.app.headers')}</span></div>
      {#each provider.headers as header, i (i)}
        <div class="provider-header-row">
          <Input bind:value={header.key} placeholder="Header" />
          <Input bind:value={header.value} placeholder="Value" />
          <Button data-variant="ghost" data-size="icon-xs" type="button" onclick={() => onRemoveHeader(provider, i)} aria-label={$t('common.remove')}>
            <Trash2 size={14} aria-hidden="true" />
          </Button>
        </div>
      {/each}
    </div>
  {/if}
  <div class="model-list">
    <div class="list-head">
      <span>{$t('settings.app.models')}</span>
      <div class="model-list-actions">
        <Button data-variant="outline" data-size="sm" type="button" disabled={loadingDiscoveredModels} onclick={() => onFetchModels(provider)}>
          {$t('settings.app.fetchModels')}
        </Button>
        <Button data-variant="outline" data-size="sm" type="button" onclick={() => onAddModel(provider)}>
          <Plus size={14} aria-hidden="true" />
          <span>{$t('common.add')}</span>
        </Button>
      </div>
    </div>
    {#each provider.models as model, i (i)}
      {@const testKey = `${provider.id}:${i}`}
      <details class="model-detail">
        <summary class="model-detail-summary">
          <span class="model-summary-main">
            <strong>{model.id || $t('settings.app.unnamedModel')}</strong>
            {#if model.name}
              <span class="model-summary-name">{model.name}</span>
            {/if}
          </span>
          <span class="model-summary-side">
            {#if model.contextWindow || model.maxTokens}
              <span class="model-summary-meta">
                {[
                  model.contextWindow ? `${$t('settings.app.modelContext')}: ${model.contextWindow}` : '',
                  model.maxTokens ? `${$t('settings.app.modelMaxTokens')}: ${model.maxTokens}` : ''
                ].filter(Boolean).join(' · ')}
              </span>
            {/if}
            <ChevronDown size={16} aria-hidden="true" class="model-detail-chevron" />
          </span>
        </summary>
        <div class="model-detail-body">
          <SettingsField label={$t('settings.app.modelID')}>
            <Input bind:value={model.id} onblur={() => onModelIDCommit(provider, model)} placeholder={$t('settings.app.modelID')} />
          </SettingsField>
          <SettingsField label={$t('settings.app.modelName')}>
            <Input bind:value={model.name} placeholder={$t('settings.app.modelName')} />
          </SettingsField>
          <SettingsField label={$t('settings.app.modelContext')}>
            <Input type="number" min="0" bind:value={model.contextWindow} placeholder={$t('settings.app.modelContext')} />
          </SettingsField>
          <SettingsField label={$t('settings.app.modelMaxTokens')}>
            <Input type="number" min="0" bind:value={model.maxTokens} placeholder={$t('settings.app.modelMaxTokens')} />
          </SettingsField>
          <SettingsField label={$t('settings.app.modelTemperature')}>
            <Input type="number" step="0.1" bind:value={model.temperature} placeholder={$t('settings.app.modelTemperature')} />
          </SettingsField>
          <SettingsField label={$t('settings.app.modelTopP')}>
            <Input type="number" step="0.1" bind:value={model.topP} placeholder={$t('settings.app.modelTopP')} />
          </SettingsField>
          <SettingsField label={$t('settings.app.modelInput')}>
            <Input bind:value={model.input} placeholder={$t('settings.app.modelInput')} />
          </SettingsField>
          <SettingsSwitch title={$t('settings.app.modelReasoning')} bind:checked={model.reasoning} />
          <SettingsSwitch title={$t('settings.app.modelAllowSampling')} bind:checked={model.allowSampling} />
          <SettingsField label={$t('settings.app.modelSupportsToolChoice')}>
            <SettingsSelect
              bind:value={model.supportsToolChoice}
              options={[
                { value: '', label: $t('common.uninitialized') },
                { value: 'true', label: $t('common.enabled') },
                { value: 'false', label: $t('common.disabled') }
              ]}
            />
          </SettingsField>
          <SettingsField label={$t('settings.app.modelSupportsParallelToolCalls')}>
            <SettingsSelect
              bind:value={model.supportsParallelToolCalls}
              options={[
                { value: '', label: $t('common.uninitialized') },
                { value: 'true', label: $t('common.enabled') },
                { value: 'false', label: $t('common.disabled') }
              ]}
            />
          </SettingsField>
          <div class="model-detail-actions">
            <Button
              data-variant="outline"
              data-size="sm"
              type="button"
              disabled={!model.id.trim() || modelTestStates[testKey]?.loading}
              onclick={(event) => { event.stopPropagation(); onTestModel(provider, model, i); }}
            >
              {$t('settings.app.testModel')}
            </Button>
            <Button
              data-variant="ghost"
              data-size="icon-xs"
              type="button"
              onclick={(event) => { event.stopPropagation(); onRemoveModel(provider, i); }}
              aria-label={$t('common.remove')}
            >
              <Trash2 size={14} aria-hidden="true" />
            </Button>
          </div>
          {#if modelTestStates[testKey]}
            <span class:success-text={modelTestStates[testKey].ok === true} class:error-text={modelTestStates[testKey].ok === false} class="model-test-status">
              {modelTestStates[testKey].loading ? $t('common.loading') : modelTestStates[testKey].message}
            </span>
          {/if}
        </div>
      </details>
    {/each}
    {#if inheritedModels.length > 0}
      <div class="model-list-subhead">
        <span>{$t('settings.app.inheritedModels')}</span>
      </div>
      {#each inheritedModels as model (model.id)}
        <details class="model-detail model-detail-inherited">
          <summary class="model-detail-summary">
            <span class="model-summary-main">
              <strong>{model.id}</strong>
              {#if model.name}
                <span class="model-summary-name">{model.name}</span>
              {/if}
            </span>
            <span class="model-summary-side">
              <span class="model-inherited-tag">{$t('settings.app.inheritedModel')}</span>
              <ChevronDown size={16} aria-hidden="true" class="model-detail-chevron" />
            </span>
          </summary>
          <div class="model-detail-body">
            <p class="model-inherited-hint">{$t('settings.app.inheritedModelsHint')}</p>
            <SettingsField label={$t('settings.app.modelID')}>
              <Input value={model.id} disabled />
            </SettingsField>
            <SettingsField label={$t('settings.app.modelName')}>
              <Input value={model.name} disabled />
            </SettingsField>
            {#if model.input}
              <SettingsField label={$t('settings.app.modelInput')}>
                <Input value={model.input} disabled />
              </SettingsField>
            {/if}
          </div>
        </details>
      {/each}
    {/if}
  </div>
</section>
