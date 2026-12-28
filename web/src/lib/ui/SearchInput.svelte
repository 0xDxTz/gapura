<script lang="ts">
  import Search from '@lucide/svelte/icons/search'
  import type { HTMLInputAttributes } from 'svelte/elements'

  /** Filters the list below it as you type. The label is also the placeholder. */
  interface Props extends Omit<HTMLInputAttributes, 'value' | 'type'> {
    value: string
    label: string
    onsearch: (value: string) => void
  }
  let { value, label, onsearch, ...rest }: Props = $props()
</script>

<div>
  <Search size={16} />
  <input
    {...rest}
    class="control"
    type="search"
    aria-label={label}
    placeholder={label}
    {value}
    oninput={(e) => onsearch(e.currentTarget.value)}
  />
</div>

<style>
  div {
    position: relative;
  }
  input {
    padding-left: 36px;
    background: var(--surface);
    border-color: var(--line);
  }
  div > :global(svg) {
    position: absolute;
    left: 12px;
    top: 50%;
    translate: 0 -50%;
    color: var(--ink-3);
    pointer-events: none;
  }
</style>
