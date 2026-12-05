<script>
  import { Field, FieldDescription, FieldLabel } from '@ui-sdk/svelte/field';
  import { Switch, SwitchThumb } from '@ui-sdk/svelte/switch';

  export let title = '';
  export let description = '';
  export let checked = false;
  export let disabled = false;
</script>

<Field class="settings-switch-row">
  <span class="settings-switch-text">
    {#if title}<FieldLabel class="settings-switch-title">{title}</FieldLabel>{/if}
    {#if description}<FieldDescription class="settings-switch-desc">{description}</FieldDescription>{/if}
  </span>
  <span class="settings-switch-control">
    <Switch bind:checked {disabled} aria-label={title || undefined}><SwitchThumb /></Switch>
  </span>
</Field>
