<script>
  import { t } from '../../lib/preferences.js';
  import SettingsSelect from '../../components/UiSelect.svelte';
  import SettingsField from './SettingsField.svelte';

  export let sandbox;
  $: selection = !sandbox.enabled ? 'auto' : sandbox.level === 'strict' ? 'strict' : 'standard';

  function selectLevel(level) {
    sandbox = { ...sandbox, enabled: level !== 'auto', level: level === 'auto' ? 'none' : level };
  }
</script>

<SettingsField label={$t('settings.app.sandboxLevel')} hint={$t('settings.app.sandboxHint')}>
  <SettingsSelect
    ariaLabel={$t('settings.app.sandboxLevel')}
    value={selection}
    onValueChange={selectLevel}
    options={[
      { value: 'auto', label: $t('settings.app.followMode') },
      { value: 'standard', label: 'Standard' },
      { value: 'strict', label: 'Strict' }
    ]}
  />
</SettingsField>
