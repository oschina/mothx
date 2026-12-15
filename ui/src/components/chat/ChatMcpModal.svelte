<script>
  import Modal from '../Modal.svelte';
  import MCPConfigEditor from '../MCPConfigEditor.svelte';
  import { Button } from '@ui-sdk/svelte/button';
  import { X } from '@lucide/svelte';
  import { t } from '../../lib/preferences.js';

  export let open = false;
  export let sessionID = '';
  export let workDir = '';
  export let onClose = () => {};
</script>

<Modal open={open && Boolean(sessionID)} title={$t('chat.mcp.sessionTitle')} className="mcp-session-overlay" on:close={onClose}>
  <div class="mcp-session-dialog">
    <div class="mcp-session-head">
      <div><strong>{$t('chat.mcp.sessionTitle')}</strong><span>{$t('chat.mcp.sessionHint')}</span></div>
      <Button type="button" data-variant="ghost" data-size="icon" onclick={onClose} title={$t('common.close')} aria-label={$t('common.close')}>
        <X size={16} />
      </Button>
    </div>
    {#key sessionID}
      <MCPConfigEditor
        endpoint={`/api/sessions/${encodeURIComponent(sessionID)}/mcp`}
        title={$t('chat.mcp.projectTitle')}
        hint={$t('chat.mcp.projectHint', { workDir })}
      />
    {/key}
  </div>
</Modal>
