<script lang="ts" generics="V extends string">
  import ChevronsUpDown from '@lucide/svelte/icons/chevrons-up-down'
  import type { HTMLSelectAttributes } from 'svelte/elements'
  import { fieldAttrs } from './field'

  // The native control: right on every phone, screen reader and keyboard already.
  interface Props extends Omit<HTMLSelectAttributes, 'value'> {
    value: V
    options: readonly { value: V; label: string; disabled?: boolean }[]
    /** Grows with its content instead of filling the field. */
    inline?: boolean
  }
  let { value = $bindable(), options, inline = false, ...rest }: Props = $props()
  const attrs = fieldAttrs()
</script>

<div class={{ inline }}>
  <select {...attrs()} {...rest} class="control" bind:value>
    {#each options as option (option.value)}
      <option value={option.value} disabled={option.disabled}>{option.label}</option>
    {/each}
  </select>
  <ChevronsUpDown size={15} />
</div>

<style>
  div {
    position: relative;
  }
  .inline {
    display: inline-block;
  }
  .inline select {
    background: var(--surface);
    border-color: var(--line);
    font-weight: 600;
    font-size: var(--t-13);
  }
  select {
    appearance: none;
    padding-right: 34px;
    text-overflow: ellipsis;
    cursor: pointer;
  }
  option {
    background: var(--surface);
    color: var(--ink);
  }
  div :global(svg) {
    position: absolute;
    right: 11px;
    top: 50%;
    translate: 0 -50%;
    color: var(--ink-3);
    pointer-events: none;
  }
</style>
