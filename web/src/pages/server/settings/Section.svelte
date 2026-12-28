<script lang="ts">
  import type { Snippet } from 'svelte'

  /** A part of the settings sheet: what it is about on the left, the controls on the right. */
  let { title, text, children }: { title: string; text?: string; children: Snippet } = $props()
</script>

<section>
  <div class="about">
    <h2>{title}</h2>
    {#if text}<p>{text}</p>{/if}
  </div>
  <div class="controls">{@render children()}</div>
</section>

<style>
  section {
    display: grid;
    grid-template-columns: 220px minmax(0, 1fr);
    gap: 16px 40px;
    padding: 24px 28px 28px;
  }
  section:not(:first-child) {
    border-top: 1px solid var(--line);
  }
  h2 {
    font-size: var(--t-16);
    font-weight: 650;
  }
  p {
    margin-top: 4px;
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  .controls {
    min-width: 0;
    max-width: 720px;
  }
  @media (max-width: 899px) {
    section {
      grid-template-columns: minmax(0, 1fr);
      padding: 18px 16px 22px;
    }
  }
</style>
