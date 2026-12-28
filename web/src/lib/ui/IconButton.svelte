<script lang="ts">
  import type { HTMLButtonAttributes } from 'svelte/elements'
  import type { Icon } from './icon'
  import Spinner from './Spinner.svelte'

  interface Props extends HTMLButtonAttributes {
    icon: Icon
    /** Read aloud and shown on hover; an icon alone is never enough. */
    label: string
    variant?: 'quiet' | 'plain'
    tone?: 'bad' | 'ok'
    /** For toggles: rendered pressed and announced. */
    pressed?: boolean
    busy?: boolean
    href?: string
  }
  let { icon: Glyph, label, variant = 'quiet', tone, pressed, busy = false, href, type = 'button', onclick, ...rest }: Props =
    $props()
</script>

{#snippet content()}
  {#if busy}<Spinner size={16} />{:else}<Glyph size={18} strokeWidth={1.9} />{/if}
{/snippet}

{#if href}
  <a class={['button', variant, tone]} {href} aria-label={label} title={label}>{@render content()}</a>
{:else}
  <button
    title={label}
    {...rest}
    class={['button', variant, tone]}
    {type}
    aria-label={label}
    aria-pressed={pressed}
    aria-busy={busy || undefined}
    onclick={busy ? undefined : onclick}
  >
    {@render content()}
  </button>
{/if}

<style>
  .button {
    display: inline-grid;
    place-items: center;
    flex: none;
    width: var(--control);
    height: var(--control);
    border: 1px solid transparent;
    border-radius: var(--r-control);
    color: var(--ink-2);
    transition:
      background-color var(--quick),
      color var(--quick);
  }
  .plain {
    background: var(--surface);
    border-color: var(--line);
    color: var(--ink);
  }
  .bad {
    color: var(--bad);
  }
  .ok {
    color: var(--ok);
  }
  [aria-pressed='true'] {
    background: var(--press);
    color: var(--gold-ink);
  }
  @media (hover: hover) {
    .button:hover:not(:disabled) {
      background: var(--raised);
    }
    .button:not(.bad, .ok, [aria-pressed='true']):hover:not(:disabled) {
      color: var(--ink);
    }
    .plain:hover:not(:disabled) {
      border-color: var(--edge);
    }
  }
  .button:active:not(:disabled) {
    background: var(--press);
  }
  .button:disabled {
    color: var(--ink-3);
    opacity: 0.6;
  }
</style>
