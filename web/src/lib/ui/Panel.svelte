<script lang="ts">
  import type { Snippet } from 'svelte'

  /** A titled surface for settings and forms. Never put one inside another. */
  interface Props {
    title?: string
    text?: string
    children: Snippet
    /** Save buttons, on their own line under a separator. */
    footer?: Snippet
  }
  let { title, text, children, footer }: Props = $props()
</script>

<section>
  <div class="body">
    {#if title}<h2>{title}</h2>{/if}
    {#if text}<p>{text}</p>{/if}
    <div class={{ spaced: title || text }}>{@render children()}</div>
  </div>
  {#if footer}<footer>{@render footer()}</footer>{/if}
</section>

<style>
  section {
    border: 1px solid var(--line);
    border-radius: var(--r-panel);
    background: var(--surface);
  }
  .body {
    padding: 20px 24px 24px;
  }
  h2 {
    font-size: var(--t-16);
    font-weight: 650;
  }
  p {
    margin-top: 2px;
    max-width: 70ch;
    color: var(--ink-2);
  }
  .spaced {
    margin-top: 18px;
  }
  footer {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    padding: 12px 24px;
    border-top: 1px solid var(--line);
  }
  @media (max-width: 599px) {
    .body {
      padding: 16px 16px 20px;
    }
    footer {
      padding: 12px 16px;
    }
  }
</style>
