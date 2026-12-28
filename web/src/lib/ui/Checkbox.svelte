<script lang="ts">
  import type { HTMLInputAttributes } from 'svelte/elements'

  interface Props extends Omit<HTMLInputAttributes, 'checked' | 'type'> {
    checked: boolean
    label: string
    hint?: string
    /** Only the box; the label is read aloud (table rows). */
    bare?: boolean
    indeterminate?: boolean
  }
  let { checked = $bindable(), indeterminate = false, label, hint, bare = false, ...rest }: Props = $props()
</script>

<label class={{ bare }}>
  <input {...rest} type="checkbox" bind:checked {indeterminate} aria-label={bare ? label : undefined} />
  <svg width="18" height="18" viewBox="0 0 18 18" aria-hidden="true">
    {#if indeterminate}<path d="M5 9h8" />{:else}<path d="M4.5 9.3l3 3 6-6.4" />{/if}
  </svg>
  {#if !bare}
    <span>{label}{#if hint}<small>{hint}</small>{/if}</span>
  {/if}
</label>

<style>
  label {
    display: grid;
    grid-template-columns: 18px 1fr;
    gap: 10px;
    align-items: start;
    cursor: pointer;
    padding: 4px 0;
  }
  .bare {
    display: inline-grid;
    grid-template-columns: 18px;
    padding: 0;
  }
  input {
    position: absolute;
    opacity: 0;
    width: 18px;
    height: 18px;
    margin: 0;
    cursor: inherit;
  }
  svg {
    margin-top: 1px;
    border-radius: 5px;
    box-shadow: inset 0 0 0 1.5px var(--edge);
    background: var(--raised);
    fill: none;
    stroke: transparent;
    stroke-width: 2.4;
    stroke-linecap: round;
    stroke-linejoin: round;
    transition: background-color var(--quick);
  }
  .bare svg {
    margin: 0;
  }
  input:is(:checked, :indeterminate) + svg {
    background: var(--gold);
    box-shadow: none;
    stroke: var(--on-gold);
  }
  input[aria-invalid='true']:not(:checked) + svg {
    box-shadow: inset 0 0 0 1.5px var(--bad);
  }
  input:focus-visible + svg {
    outline: 2px solid var(--gold-ink);
    outline-offset: 2px;
  }
  label:has(:disabled) {
    cursor: not-allowed;
    color: var(--ink-3);
  }
  small {
    display: block;
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  @media (pointer: coarse) {
    label:not(.bare) {
      padding: 10px 0;
    }
  }
</style>
