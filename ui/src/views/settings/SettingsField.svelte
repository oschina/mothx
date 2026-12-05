<script>
  import { Field, FieldDescription, FieldLabel } from '@ui-sdk/svelte/field';

  export let label = '';
  export let hint = '';
  export let className = '';
  let classProp = '';
  export { classProp as class };
</script>

<Field class="settings-field {className || classProp}">
  <FieldLabel class="settings-field-label">{label}</FieldLabel>
  <slot />
  {#if hint}<FieldDescription class="settings-field-hint">{hint}</FieldDescription>{/if}
</Field>
