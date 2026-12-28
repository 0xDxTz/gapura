<script lang="ts" generics="R">
  import type { Snippet } from 'svelte'

  /** A list of free-form rows on one panel, for content that does not fit a table. */
  interface Props {
    label?: string
    rows: readonly R[]
    rowKey: (row: R) => string
    row: Snippet<[row: R]>
  }
  let { label, rows, rowKey, row }: Props = $props()
</script>

<ul aria-label={label}>
  {#each rows as item (rowKey(item))}
    <li>{@render row(item)}</li>
  {/each}
</ul>

<style>
  ul {
    border: 1px solid var(--line);
    border-radius: var(--r-panel);
    background: var(--surface);
  }
  li + li {
    border-top: 1px solid var(--line);
  }
  /* Long lists stay cheap: rows off screen are neither laid out nor painted. */
  li {
    content-visibility: auto;
    contain-intrinsic-size: auto 72px;
  }
  li:first-child {
    border-radius: 9px 9px 0 0;
  }
  li:last-child {
    border-radius: 0 0 9px 9px;
  }
  li:only-child {
    border-radius: 9px;
  }
</style>
