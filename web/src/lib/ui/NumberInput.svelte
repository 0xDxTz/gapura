<script lang="ts">
  import type { HTMLInputAttributes } from 'svelte/elements'
  import { fieldAttrs } from './field'

  interface Props extends Omit<HTMLInputAttributes, 'value' | 'size' | 'type'> {
    /** null while empty. */
    value: number | null
    /** "MB", "%", "seconds". */
    unit?: string
  }
  let { value = $bindable(), unit, ...rest }: Props = $props()
  const attrs = fieldAttrs()
</script>

<div class="control">
  <input
    {...attrs()}
    {...rest}
    type="number"
    inputmode="numeric"
    bind:value
    onwheel={(e) => e.currentTarget.blur()}
  />
  {#if unit}<span aria-hidden="true">{unit}</span>{/if}
</div>

<style>
  div {
    display: flex;
    align-items: center;
    padding: 0;
  }
  div:focus-within {
    outline: 2px solid var(--gold-ink);
    outline-offset: -1px;
    border-color: var(--gold-ink);
  }
  div:has([aria-invalid='true']) {
    border-color: var(--bad);
  }
  div:has(:disabled) {
    border-color: var(--line);
    color: var(--ink-3);
  }
  input {
    flex: 1;
    min-width: 0;
    height: 100%;
    padding: 0 12px;
    border: 0;
    background: none;
    outline: none;
    font-variant-numeric: tabular-nums;
    appearance: textfield;
  }
  input::-webkit-inner-spin-button {
    display: none;
  }
  span {
    padding-right: 12px;
    color: var(--ink-3);
    font-size: var(--t-13);
  }
</style>
