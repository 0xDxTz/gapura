<script lang="ts">
  import type { Snippet } from 'svelte'
  import type { Icon } from './icon'

  /** A condition the page is in and what can be done about it. Not for the result of an action: that is a toast. */
  interface Props {
    tone?: 'bad' | 'warn' | 'ok' | 'idle'
    icon: Icon
    title: string
    children?: Snippet
    actions?: Snippet
  }
  let { tone = 'idle', icon: Glyph, title, children, actions }: Props = $props()
</script>

<section class={tone}>
  <Glyph size={20} strokeWidth={1.9} />
  <div class="words">
    <h2>{title}</h2>
    {#if children}<div class="body">{@render children()}</div>{/if}
  </div>
  {#if actions}<div class="actions">{@render actions()}</div>{/if}
</section>

<style>
  section {
    --tone: var(--ink-3);
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px 14px;
    padding: 14px 16px;
    border: 1px solid color-mix(in oklab, var(--tone) 38%, var(--surface));
    border-radius: var(--r-panel);
    background: color-mix(in oklab, var(--tone) 7%, var(--surface));
  }
  section > :global(svg) {
    align-self: flex-start;
    margin-top: 1px;
    color: var(--tone);
  }
  .bad {
    --tone: var(--bad);
  }
  .warn {
    --tone: var(--warn);
  }
  .ok {
    --tone: var(--ok);
  }
  .words {
    flex: 1 1 260px;
    min-width: 0;
  }
  h2 {
    font-weight: 650;
  }
  .body {
    margin-top: 2px;
    max-width: 78ch;
    color: var(--ink-2);
    overflow-wrap: anywhere;
  }
  .actions {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  @media (max-width: 599px) {
    .actions {
      margin-left: 34px;
    }
  }
</style>
