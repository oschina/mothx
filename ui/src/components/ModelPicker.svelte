<script>
  import { createEventDispatcher } from 'svelte';
  import { ChevronsUpDown, FileText, Image as ImageIcon, Mic, Type, Video } from '@lucide/svelte';
  import {
    Combobox,
    ComboboxContent,
    ComboboxEmpty,
    ComboboxInput,
    ComboboxItem,
    ComboboxList,
    ComboboxTrigger
  } from '@ui-sdk/svelte/combobox';
  import { t } from '../lib/preferences.js';

  export let value = '';
  export let options = [];
  export let placeholder = '';
  export let ariaLabel = '';
  export let disabled = false;
  export let className = '';
  export let noOptionsLabel = '';

  const dispatch = createEventDispatcher();

  function modelLabel(model) {
    return model?.name || model?.id || '';
  }

  $: items = options.map((option) => ({
    value: option.id,
    label: modelLabel(option),
    keywords: [option.id, option.name, option.provider].filter(Boolean)
  }));
  $: modelsByID = new Map(options.map((option) => [option.id, option]));

  function handleValueChange(next) {
    const selected = next ?? '';
    if (selected === value) return;
    value = selected;
    dispatch('change', selected);
  }

  function modalityIcon(kind) {
    if (kind === 'image') return ImageIcon;
    if (kind === 'text') return Type;
    if (kind === 'audio') return Mic;
    if (kind === 'video') return Video;
    if (kind === 'file') return FileText;
    return null;
  }

  function modalityClass(kind) {
    if (kind === 'text') return 'modality-text';
    if (kind === 'image') return 'modality-image';
    return 'modality-other';
  }

  function modalityLabel(kind) {
    const key = `chat.modality.${kind}`;
    const translated = $t(key);
    if (translated !== key) return translated;
    if (typeof kind !== 'string') return String(kind ?? '');
    return kind.replace(/_/g, ' ').replace(/\b\w/g, (c) => c.toUpperCase());
  }
</script>

<div class="model-search-select {className}" class:disabled>
  <Combobox
    {items}
    value={value || null}
    onValueChange={handleValueChange}
    {disabled}
    {placeholder}
    autoHighlight="always"
  >
    <ComboboxInput {placeholder} aria-label={ariaLabel} autocomplete="off" />
    <ComboboxTrigger aria-label={$t('common.open')}>
      <ChevronsUpDown size={14} aria-hidden="true" />
    </ComboboxTrigger>
    <ComboboxContent class="model-search-select-menu" side="top">
      <ComboboxEmpty>{noOptionsLabel || $t('common.noMatchingOptions')}</ComboboxEmpty>
      <ComboboxList>
        {#snippet children(state)}
          {#each state.items as item (item.value)}
            <ComboboxItem value={item.value} label={item.label}>
              <span class="model-search-select-label">{item.label}</span>
              <span class="model-search-select-badges">
                {#each modelsByID.get(item.value)?.input || [] as kind}
                  <span class={`model-modality-badge ${modalityClass(kind)}`} title={kind}>
                    {#if modalityIcon(kind)}
                      <svelte:component this={modalityIcon(kind)} size={10} aria-hidden="true" />
                    {/if}
                    <span>{modalityLabel(kind)}</span>
                  </span>
                {/each}
              </span>
            </ComboboxItem>
          {/each}
        {/snippet}
      </ComboboxList>
    </ComboboxContent>
  </Combobox>
</div>
