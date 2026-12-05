<script>
  import { createEventDispatcher } from 'svelte';
  import { Eye, EyeOff } from '@lucide/svelte';
  import { Button } from '@ui-sdk/svelte/button';
  import { Field, FieldError, FieldLabel } from '@ui-sdk/svelte/field';
  import {
    PasswordInput,
    PasswordInputControl,
    PasswordInputToggle
  } from '@ui-sdk/svelte/password-input';
  import { request, jsonBody } from '../lib/api.js';
  import { t } from '../lib/preferences.js';

  const dispatch = createEventDispatcher();
  let password = '';
  let submitting = false;
  let error = '';

  async function submit() {
    if (submitting) return;
    error = '';
    if (!password) {
      error = $t('login.required');
      return;
    }
    submitting = true;
    try {
      await request('/api/auth/login', { method: 'POST', ...jsonBody({ password }) });
      password = '';
      dispatch('authenticated');
    } catch (err) {
      error = err instanceof Error ? err.message : $t('login.failed');
    } finally {
      submitting = false;
    }
  }
</script>

<main class="login-page">
  <section class="login-card" aria-labelledby="login-title">
    <div class="login-brand" aria-hidden="true">M</div>
    <p class="login-eyebrow">MothX Serve</p>
    <h1 id="login-title">{$t('login.title')}</h1>
    <p class="login-hint">{$t('login.hint')}</p>

    <form on:submit|preventDefault={submit}>
      <Field name="password" invalid={error ? true : undefined}>
        <FieldLabel>{$t('login.password')}</FieldLabel>
        <PasswordInput bind:value={password} disabled={submitting} autoComplete="current-password">
          <PasswordInputControl />
          <PasswordInputToggle aria-label={$t('login.showPassword')}>
            {#snippet children(state)}
              {#if state.visible}
                <EyeOff size={15} aria-hidden="true" />
              {:else}
                <Eye size={15} aria-hidden="true" />
              {/if}
            {/snippet}
          </PasswordInputToggle>
        </PasswordInput>
        {#if error}<FieldError match>{error}</FieldError>{/if}
      </Field>
      <Button class="login-submit" type="submit" disabled={submitting}>
        {submitting ? $t('login.submitting') : $t('login.submit')}
      </Button>
    </form>
  </section>
</main>
