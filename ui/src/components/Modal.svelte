<script>
  import { createEventDispatcher } from 'svelte';
  import {
    Dialog,
    DialogBackdrop,
    DialogContent
  } from '@ui-sdk/svelte/dialog';

  export let open = false;
  export let title = '';
  export let labelledBy = '';
  export let closeOnOverlay = true;
  export let closeOnEscape = true;
  export let className = '';

  const dispatch = createEventDispatcher();

  function handleOpenChange(next) {
    if (!next) dispatch('close');
  }
</script>

<Dialog
  bind:open
  onOpenChange={handleOpenChange}
  dismissible={closeOnEscape}
  closeOnOutsidePress={closeOnOverlay}
>
  <DialogBackdrop />
  <DialogContent
    class="modal-surface {className}"
    aria-label={labelledBy ? undefined : title}
    aria-labelledby={labelledBy || undefined}
  >
    <slot />
  </DialogContent>
</Dialog>
