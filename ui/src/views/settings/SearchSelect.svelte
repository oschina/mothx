<script>
  import { createEventDispatcher } from 'svelte';
  import { ChevronsUpDown } from '@lucide/svelte';
  import {
    Combobox,
    ComboboxContent,
    ComboboxEmpty,
    ComboboxInput,
    ComboboxList,
    ComboboxTrigger
  } from '@ui-sdk/svelte/combobox';
  import { t } from '../../lib/preferences.js';

  export let value = '';
  export let options = [];
  export let placeholder = '';
  export let ariaLabel = '';
  export let disabled = false;
  export let className = '';
  export let menuClassName = '';
  export let menuSide = 'bottom';
  export let closeLabel = '';
  export let openLabel = '';
  export let noOptionsLabel = '';

  const dispatch = createEventDispatcher();

  $: items = options.map((option) => ({
    value: option.value,
    label: option.label ?? String(option.value ?? ''),
    disabled: Boolean(option.disabled)
  }));

  function handleValueChange(next) {
    const selected = next ?? '';
    if (selected === value) return;
    value = selected;
    dispatch('change', selected);
  }
</script>

<div class="search-select {className}" class:disabled>
  <Combobox
    {items}
    value={value || null}
    onValueChange={handleValueChange}
    {disabled}
    {placeholder}
    autoHighlight="always"
  >
    <ComboboxInput {placeholder} aria-label={ariaLabel} autocomplete="off" />
    <ComboboxTrigger aria-label={openLabel || $t('common.open')}>
      <ChevronsUpDown size={14} aria-hidden="true" />
    </ComboboxTrigger>
    <ComboboxContent class={menuClassName} side={menuSide}>
      <ComboboxEmpty>{noOptionsLabel || $t('common.noMatchingOptions')}</ComboboxEmpty>
      <ComboboxList />
    </ComboboxContent>
  </Combobox>
</div>
