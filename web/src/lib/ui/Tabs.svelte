<script lang="ts">
  import type { Attachment } from 'svelte/attachments'

  /** Navigation between sibling pages. To switch something inside a page use Segmented. */
  interface Props {
    label: string
    tabs: { href: string; label: string; current: boolean; badge?: string | number }[]
  }
  let { label, tabs }: Props = $props()

  const reveal = (current: boolean): Attachment<HTMLElement> => (el) => {
    // On a phone the row scrolls; keep the open tab in sight without moving the page.
    const row = el.parentElement!
    if (current) row.scrollLeft = el.offsetLeft - (row.clientWidth - el.offsetWidth) / 2
  }
</script>

<nav aria-label={label}>
  {#each tabs as tab (tab.href)}
    <a href={tab.href} aria-current={tab.current ? 'page' : undefined} {@attach reveal(tab.current)}>
      {tab.label}
      {#if tab.badge !== undefined}<span class="num">{tab.badge}</span>{/if}
    </a>
  {/each}
</nav>

<style>
  nav {
    position: relative;
    display: flex;
    gap: 4px;
    overflow-x: auto;
    scrollbar-width: none;
    border-bottom: 1px solid var(--line);
  }
  a {
    position: relative;
    display: flex;
    align-items: center;
    gap: 6px;
    height: 44px;
    padding: 0 12px;
    font-weight: 600;
    color: var(--ink-2);
    text-decoration: none;
    white-space: nowrap;
  }
  a:hover {
    color: var(--ink);
  }
  a:focus-visible {
    outline-offset: -4px;
    border-radius: var(--r-control);
  }
  [aria-current] {
    color: var(--ink);
  }
  [aria-current]::after {
    content: '';
    position: absolute;
    inset: auto 12px 0;
    height: 2px;
    background: var(--gold);
  }
  span {
    font-size: var(--t-12);
    color: var(--ink-3);
  }
</style>
