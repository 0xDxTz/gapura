<script lang="ts">
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import type { FileEntry } from '$lib/api'
  import { fmt, t } from '$lib/i18n'
  import Checkbox from '$ui/Checkbox.svelte'
  import Time from '$ui/Time.svelte'
  import type { HTMLAttributes } from 'svelte/elements'
  import Glyph from './Glyph.svelte'
  import NameInput from './NameInput.svelte'

  interface Props
    extends Pick<
      HTMLAttributes<HTMLElement>,
      'onclick' | 'ondblclick' | 'oncontextmenu' | 'onfocus' | 'ondragstart' | 'ondragover' | 'ondragleave' | 'ondrop' | 'draggable'
    > {
    entry: FileEntry
    /** From 1, for screen readers: most rows are not in the document. */
    index: number
    href: string
    picked: boolean
    /** The keyboard stands here. */
    cursor: boolean
    /** Something is picked, so every row offers its box. */
    picking: boolean
    over: boolean
    renaming: boolean
    rename: (name: string) => Promise<boolean>
    stopRenaming: () => void
    onpick: (range: boolean) => void
    onmenu: (e: MouseEvent) => void
  }
  let {
    entry, index, href, picked, cursor, picking, over, renaming, rename, stopRenaming, onpick, onmenu, ...rest
  }: Props = $props()

  const folder = $derived(entry.type === 'dir')
</script>

<div
  {...rest}
  class={['row', { picked, picking, over }]}
  role="row"
  aria-rowindex={index}
  aria-selected={picked}
  tabindex={cursor ? 0 : -1}
  data-path={entry.path}
>
  <!-- svelte-ignore a11y_click_events_have_key_events -->
  <span class="box" role="gridcell" tabindex="-1" onclick={(e) => e.stopPropagation()} ondblclick={(e) => e.stopPropagation()}>
    <Checkbox
      bare
      tabindex={-1}
      label={t('files.row.select', { name: entry.name })}
      bind:checked={() => picked, () => {}}
      onclick={(e) => onpick(e.shiftKey)}
    />
  </span>
  <Glyph {entry} />
  <span class="name" role="gridcell">
    {#if renaming}
      <NameInput label={t('files.rename.of', { name: entry.name })} value={entry.name} save={rename} cancel={stopRenaming} />
    {:else}
      <a class="clip" {href} tabindex="-1" draggable="false">{entry.name}</a>
      <small class="num">{#if !folder}{fmt.bytes(entry.size)}{' · '}{/if}<Time at={entry.modified} /></small>
    {/if}
  </span>
  <span class="size num" role="gridcell">{folder ? '' : fmt.bytes(entry.size)}</span>
  <span class="time clip" role="gridcell"><Time at={entry.modified} /></span>
  <span class="mode mono" role="gridcell">{entry.mode.slice(-3)}</span>
  <span role="gridcell"><button type="button" class="menu" tabindex="-1" aria-haspopup="menu" aria-label={t('files.row.menu', { name: entry.name })} onclick={onmenu}>
    <Ellipsis size={18} />
  </button></span>
</div>

<style>
  .row {
    position: relative;
    display: grid;
    grid-template-columns: var(--files);
    align-items: center;
    gap: 0 12px;
    height: var(--row);
    padding: 0 8px 0 14px;
    border-bottom: 1px solid var(--line);
    outline-offset: -2px !important;
    cursor: default;
    user-select: none;
    -webkit-touch-callout: none;
  }
  @media (hover: hover) {
    .row:hover {
      background: var(--raised);
    }
    .row:not(:hover, .picking, .picked, :focus-within) .box {
      opacity: 0;
    }
    a:hover {
      text-decoration: underline;
    }
  }
  .picked,
  .row.picked:hover {
    background: color-mix(in oklab, var(--gold) 11%, var(--surface));
  }
  .over {
    background: var(--press);
    box-shadow: inset 0 0 0 2px var(--gold-ink);
  }
  .box {
    position: relative;
    display: grid;
  }
  .name {
    display: flex;
    min-width: 0;
  }
  a {
    color: var(--ink);
    font-weight: 500;
    text-decoration: none;
  }
  .size,
  .time,
  .mode {
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  .size {
    text-align: right;
  }
  .time {
    padding-left: 24px;
  }
  .mode {
    color: var(--ink-3);
  }
  small {
    display: none;
  }
  .menu {
    display: grid;
    place-items: center;
    width: 32px;
    height: 32px;
    border-radius: var(--r-small);
    color: var(--ink-3);
  }
  .menu:hover {
    background: var(--press);
    color: var(--ink);
  }
  @media (max-width: 719px) {
    .row {
      padding: 0 4px 0 12px;
    }
    .name {
      display: grid;
      line-height: 1.35;
    }
    small {
      display: block;
      font-size: var(--t-12);
      color: var(--ink-3);
    }
    .size,
    .time,
    .mode {
      display: none;
    }
    .menu {
      width: 44px;
      height: 44px;
    }
    .box {
      /* The box is small, the place to hit it is not. */
      margin: 0 -12px 0 -12px;
      place-items: center;
    }
    .box > :global(label) {
      padding: 13px 12px;
    }
  }
</style>
