<script lang="ts">
  import House from '@lucide/svelte/icons/house'
  import { t } from '$lib/i18n'
  import type { Attachment } from 'svelte/attachments'
  import type { DropTarget } from './drop'
  import { crumbs } from './paths'

  /** Where one is, every step a way back. With `href` steps are links, with `go` they are buttons. */
  interface Props {
    path: string
    href?: (path: string) => string
    go?: (path: string) => void
    /** Handlers that let things be dropped on a step. */
    drop?: (path: string) => DropTarget
    /** The step something is being dragged over. */
    over?: string | null
  }
  let { path, href, go, drop, over = null }: Props = $props()

  const steps = $derived([{ name: '', path: '/' }, ...crumbs(path)])

  /** In a narrow place the end matters most. */
  const toEnd = (_: string): Attachment<HTMLElement> => (el) => {
    el.scrollLeft = el.scrollWidth
  }
</script>

<nav aria-label={t('files.path')} {@attach toEnd(path)}>
  {#each steps as step, i (step.path)}
    {const here = $derived(i === steps.length - 1)}
    {#if i > 1}<span class="slash" aria-hidden="true">/</span>{/if}
    <svelte:element
      this={href ? 'a' : 'button'}
      {...drop?.(step.path)}
      href={href?.(step.path)}
      type={href ? undefined : 'button'}
      role={href ? undefined : 'button'}
      draggable="false"
      class={{ root: i === 0, over: over === step.path }}
      aria-current={here ? 'page' : undefined}
      aria-label={i === 0 ? t('files.home') : undefined}
      title={i === 0 ? t('files.home') : undefined}
      onclick={go && (() => go(step.path))}
    >
      {#if i === 0}<House size={17} strokeWidth={1.9} />{#if here}{t('files.home')}{/if}{:else}{step.name}{/if}
    </svelte:element>
  {/each}
</nav>

<style>
  nav {
    display: flex;
    align-items: center;
    min-width: 0;
    overflow-x: auto;
    scrollbar-width: none;
    font-size: var(--t-16);
    white-space: nowrap;
  }
  a,
  button {
    flex: none;
    display: inline-flex;
    align-items: center;
    gap: 9px;
    height: 32px;
    padding: 0 7px;
    border-radius: var(--r-small);
    font-weight: 500;
    color: var(--ink-2);
    text-decoration: none;
  }
  .root {
    margin-left: -7px;
  }
  a:hover,
  button:hover {
    background: var(--raised);
    color: var(--ink);
  }
  [aria-current] {
    font-weight: 650;
    color: var(--ink);
  }
  .over {
    background: var(--press);
    color: var(--ink);
    box-shadow: inset 0 0 0 2px var(--gold-ink);
  }
  a:focus-visible,
  button:focus-visible {
    outline-offset: -2px;
  }
  .slash {
    color: var(--ink-3);
  }
  @media (pointer: coarse) {
    a,
    button {
      height: 40px;
    }
  }
</style>
