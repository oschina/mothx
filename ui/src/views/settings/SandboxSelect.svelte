<script>
  import { t } from '../../lib/preferences.js';
  import SettingsSelect from '../../components/UiSelect.svelte';
  import SettingsField from './SettingsField.svelte';

  export let sandbox;
  $: selection = !sandbox.enabled ? 'auto' : sandbox.level === 'strict' ? 'strict' : 'standard';
  $: options = [
    { value: 'auto', label: $t('settings.app.followMode') },
    { value: 'standard', label: 'Standard' },
    ...(selection === 'strict'
      ? [{ value: 'strict', label: $t('settings.app.legacyStrictValue'), disabled: true }]
      : [])
  ];

  function selectLevel(level) {
    if (level === 'strict') return;
    sandbox = { ...sandbox, enabled: level !== 'auto', level: level === 'auto' ? 'none' : level };
  }
</script>

<SettingsField label={$t('settings.app.sandboxLevel')} hint={$t('settings.app.sandboxHint')}>
  <SettingsSelect
    ariaLabel={$t('settings.app.sandboxLevel')}
    value={selection}
    onValueChange={selectLevel}
    {options}
  />
</SettingsField>
