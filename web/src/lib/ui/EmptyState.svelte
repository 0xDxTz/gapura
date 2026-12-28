<script lang="ts">
  import type { Snippet } from 'svelte'
  import type { Icon } from './icon'

  /** One sentence and the action that fixes it. */
  let { icon: Glyph, text, children }: { icon?: Icon; text: string; children?: Snippet } = $props()
</script>

<div>
  {#if Glyph}<Glyph size={28} strokeWidth={1.5} />{/if}
  <p>{text}</p>
  {@render children?.()}
</div>

<style>
  div {
    display: grid;
    justify-items: center;
    gap: 16px;
    padding: 56px 24px;
    border: 1px solid var(--line);
    border-radius: var(--r-panel);
    text-align: center;
  }
  div > :global(svg) {
    color: var(--ink-3);
  }
  p {
    max-width: 44ch;
    color: var(--ink-2);
  }
</style>
