<script lang="ts">
  import type { HTMLInputAttributes } from 'svelte/elements'

  /** For settings that apply at once. Inside a form with a save button use Checkbox. */
  interface Props extends Omit<HTMLInputAttributes, 'checked' | 'type'> {
    checked: boolean
    label: string
    hint?: string
    bare?: boolean
  }
  let { checked = $bindable(), label, hint, bare = false, ...rest }: Props = $props()
</script>

<label class={{ bare }}>
  {#if !bare}<span>{label}{#if hint}<small>{hint}</small>{/if}</span>{/if}
  <input {...rest} type="checkbox" role="switch" bind:checked aria-label={bare ? label : undefined} />
  <i></i>
</label>

<style>
  label {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    min-height: var(--control);
    cursor: pointer;
  }
  .bare {
    display: inline-flex;
  }
  span {
    font-weight: 600;
  }
  small {
    display: block;
    font-weight: 400;
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  input {
    position: absolute;
    opacity: 0;
  }
  i {
    flex: none;
    position: relative;
    width: 38px;
    height: 22px;
    border-radius: 11px;
    background: var(--raised);
    box-shadow: inset 0 0 0 1.5px var(--edge);
    transition: background-color var(--calm);
  }
  i::after {
    content: '';
    position: absolute;
    top: 5px;
    left: 5px;
    width: 12px;
    height: 12px;
    border-radius: 6px;
    background: var(--ink-3);
    transition:
      transform var(--calm) var(--ease),
      background-color var(--calm);
  }
  input:checked + i {
    background: var(--gold);
    box-shadow: none;
  }
  input:checked + i::after {
    transform: translateX(16px) scale(1.17);
    background: var(--on-gold);
  }
  /* One in every row: on is plain to see without a column of solid gold beside the one gold button. */
  .bare input:checked + i {
    background: color-mix(in srgb, var(--gold-ink) 16%, transparent);
    box-shadow: inset 0 0 0 1.5px var(--gold-ink);
  }
  .bare input:checked + i::after {
    background: var(--gold-ink);
  }
  input:focus-visible + i {
    outline: 2px solid var(--gold-ink);
    outline-offset: 2px;
  }
  label:has(:disabled) {
    cursor: not-allowed;
    opacity: 0.6;
  }
</style>
