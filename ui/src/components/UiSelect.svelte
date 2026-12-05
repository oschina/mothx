<script>
  import {
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue
  } from '@ui-sdk/svelte/select';

  export let value = '';
  export let options = [];
  export let placeholder = '';
  export let disabled = false;
  export let className = 'settings-select';
  export let ariaLabel = '';
  export let onValueChange = () => {};

  function handleValueChange(next) {
    value = next ?? '';
    onValueChange(value);
  }
</script>

<Select
  bind:value
  onValueChange={handleValueChange}
  {disabled}
  {placeholder}
>
  <SelectTrigger class={className} aria-label={ariaLabel}>
    <SelectValue />
  </SelectTrigger>
  <SelectContent>
    {#each options as option (option.value)}
      <SelectItem value={option.value} disabled={option.disabled}>{option.label}</SelectItem>
    {/each}
  </SelectContent>
</Select>
