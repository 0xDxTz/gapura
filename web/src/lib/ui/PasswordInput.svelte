<script lang="ts">
  import Eye from '@lucide/svelte/icons/eye'
  import EyeOff from '@lucide/svelte/icons/eye-off'
  import { t } from '$lib/i18n'
  import type { HTMLInputAttributes } from 'svelte/elements'
  import { fieldAttrs } from './field'

  interface Props extends Omit<HTMLInputAttributes, 'value' | 'size' | 'type'> {
    value: string
    autocomplete: 'current-password' | 'new-password' | 'off'
  }
  let { value = $bindable(), ...rest }: Props = $props()
  const attrs = fieldAttrs()
  let shown = $state(false)
</script>

<div>
  <input {...attrs()} {...rest} type={shown ? 'text' : 'password'} class="control" bind:value />
  <button type="button" aria-label={t('ui.password.show')} aria-pressed={shown} onclick={() => (shown = !shown)}>
    {#if shown}<EyeOff size={18} />{:else}<Eye size={18} />{/if}
  </button>
</div>

<style>
  div {
    position: relative;
  }
  input {
    padding-right: var(--control);
  }
  button {
    position: absolute;
    inset: 0 0 0 auto;
    width: var(--control);
    display: grid;
    place-items: center;
    border-radius: var(--r-control);
    color: var(--ink-3);
  }
  button:hover {
    color: var(--ink);
  }
  button:focus-visible {
    outline-offset: -3px;
  }
</style>
