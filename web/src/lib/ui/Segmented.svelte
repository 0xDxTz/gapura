<script lang="ts" generics="V extends string">
  import type { Icon } from './icon'

  interface Props {
    /** Read aloud as the group's name. */
    label: string
    value: V
    options: readonly { value: V; label: string; count?: number; icon?: Icon; iconOnly?: boolean }[]
    onchange?: (value: V) => void
  }
  let { label, value = $bindable(), options, onchange }: Props = $props()
  const name = $props.id()
</script>

<div role="radiogroup" aria-label={label}>
  {#each options as option (option.value)}
    <label title={option.iconOnly ? option.label : undefined}>
      <input
        type="radio"
        {name}
        value={option.value}
        checked={option.value === value}
        aria-label={option.iconOnly ? option.label : undefined}
        onchange={() => {
          value = option.value
          onchange?.(option.value)
        }}
      />
      {#if option.icon}<option.icon size={16} />{/if}
      {#if !option.iconOnly}{option.label}{/if}
      {#if option.count !== undefined}<span class="num">{option.count}</span>{/if}
    </label>
  {/each}
</div>

<style>
  div {
    display: inline-flex;
    width: fit-content;
    max-width: 100%;
    overflow-x: auto;
    scrollbar-width: none;
    height: var(--control);
    padding: 3px;
    border: 1px solid var(--line);
    border-radius: var(--r-control);
    background: var(--surface);
  }
  label {
    position: relative;
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 0 11px;
    border-radius: var(--r-small);
    font-weight: 600;
    font-size: var(--t-13);
    color: var(--ink-2);
    white-space: nowrap;
    cursor: pointer;
    transition: background-color var(--quick);
  }
  label:hover {
    color: var(--ink);
  }
  label:has(:checked) {
    background: var(--press);
    color: var(--ink);
  }
  label:has(:focus-visible) {
    outline: 2px solid var(--gold-ink);
    outline-offset: -1px;
  }
  input {
    position: absolute;
    inset: 0;
    opacity: 0;
    margin: 0;
    cursor: inherit;
  }
  span {
    font-weight: 500;
    color: var(--ink-3);
  }
  :checked ~ span {
    color: var(--ink-2);
  }
</style>
