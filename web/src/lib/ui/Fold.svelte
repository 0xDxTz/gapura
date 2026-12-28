<script lang="ts">
  import ChevronDown from '@lucide/svelte/icons/chevron-down'
  import type { Snippet } from 'svelte'

  /** Hides what most people never need. `text` says what is inside, so nobody has to open it to know. */
  interface Props {
    title: string
    text?: string
    open?: boolean
    children: Snippet
  }
  let { title, text, open = $bindable(false), children }: Props = $props()
</script>

<details bind:open>
  <summary>
    <ChevronDown size={16} strokeWidth={2} />
    <span><b>{title}</b>{#if text}<small>{text}</small>{/if}</span>
  </summary>
  <div>{@render children()}</div>
</details>

<style>
  summary {
    display: flex;
    gap: 10px;
    align-items: flex-start;
    width: fit-content;
    max-width: 100%;
    padding: 4px 6px 4px 0;
    border-radius: var(--r-small);
    list-style: none;
    cursor: pointer;
  }
  summary::-webkit-details-marker {
    display: none;
  }
  summary > :global(svg) {
    margin-top: 2px;
    color: var(--ink-3);
    rotate: -90deg;
    transition: rotate var(--calm) var(--ease);
  }
  [open] > summary > :global(svg) {
    rotate: 0deg;
  }
  summary:hover > :global(svg) {
    color: var(--ink);
  }
  b {
    font-weight: 600;
  }
  small {
    display: block;
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  div {
    padding-top: 18px;
  }
  @media (pointer: coarse) {
    summary {
      padding-block: 10px;
    }
  }
</style>
