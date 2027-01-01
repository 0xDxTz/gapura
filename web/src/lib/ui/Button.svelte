<script lang="ts">
  import type { Snippet } from 'svelte'
  import type { HTMLButtonAttributes } from 'svelte/elements'
  import type { Icon } from './icon'
  import Spinner from './Spinner.svelte'

  interface Props extends HTMLButtonAttributes {
    /** One primary per view. `quiet` has no border; `danger` is for destructive actions. */
    variant?: 'primary' | 'plain' | 'quiet' | 'danger' | 'danger-fill'
    size?: 'small' | 'normal'
    icon?: Icon
    /** Shows progress and ignores clicks, but keeps focus. */
    busy?: boolean
    /** Renders a link that looks like a button. */
    href?: string
    /** The link leaves the panel: it opens in a new tab and does not tell where from. */
    away?: boolean
    /** Fills its container. */
    wide?: boolean
    children: Snippet
  }
  let {
    variant = 'plain',
    size = 'normal',
    icon: Glyph,
    busy = false,
    href,
    away = false,
    wide = false,
    type = 'button',
    disabled = false,
    onclick,
    children,
    ...rest
  }: Props = $props()

  const cls = $derived(['button', variant, size, wide && 'wide'])
</script>

{#snippet content()}
  {#if busy}<Spinner size={16} />{:else if Glyph}<Glyph size={16} strokeWidth={2} />{/if}
  <span>{@render children()}</span>
{/snippet}

{#if href && !disabled}
  <a class={cls} {href} target={away ? '_blank' : undefined} rel={away ? 'noopener noreferrer' : undefined} aria-label={rest['aria-label']} title={rest.title}>{@render content()}</a>
{:else}
  <button
    {...rest}
    class={cls}
    {type}
    {disabled}
    aria-busy={busy || undefined}
    onclick={busy ? (e) => e.preventDefault() : onclick}
  >
    {@render content()}
  </button>
{/if}

<style>
  .button {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    gap: 8px;
    height: var(--control);
    padding: 0 14px;
    border: 1px solid transparent;
    border-radius: var(--r-control);
    font-weight: 600;
    font-size: var(--t-14);
    line-height: 1;
    white-space: nowrap;
    text-decoration: none;
    color: var(--ink);
    transition:
      background-color var(--quick),
      border-color var(--quick),
      color var(--quick);
  }
  .small {
    height: calc(var(--control) - 6px);
    padding: 0 10px;
    font-size: var(--t-13);
  }
  .wide {
    width: 100%;
  }
  .button:has(:global(svg)) {
    padding-left: 11px;
  }
  .small:has(:global(svg)) {
    padding-left: 8px;
  }

  .primary {
    background: var(--gold);
    color: var(--on-gold);
  }
  .plain {
    background: var(--surface);
    border-color: var(--line);
  }
  .quiet {
    color: var(--ink-2);
  }
  .danger {
    background: var(--surface);
    border-color: var(--line);
    color: var(--bad);
  }
  .danger-fill {
    background: var(--bad-fill);
    color: #fff;
  }

  @media (hover: hover) {
    .primary:hover:not(:disabled) {
      background: var(--gold-hover);
    }
    .plain:hover:not(:disabled),
    .danger:hover:not(:disabled) {
      background: var(--raised);
      border-color: var(--edge);
    }
    .quiet:hover:not(:disabled) {
      background: var(--raised);
      color: var(--ink);
    }
    .danger-fill:hover:not(:disabled) {
      background: color-mix(in oklab, var(--bad-fill), #000 12%);
    }
  }
  .plain:active:not(:disabled),
  .quiet:active:not(:disabled),
  .danger:active:not(:disabled) {
    background: var(--press);
  }
  .button:disabled {
    background: var(--raised);
    border-color: var(--line);
    color: var(--ink-3);
  }
  [aria-busy='true'] {
    cursor: progress;
  }
</style>
