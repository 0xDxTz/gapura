<script lang="ts">
  import ArrowDown from '@lucide/svelte/icons/arrow-down'
  import ArrowUp from '@lucide/svelte/icons/arrow-up'
  import Copy from '@lucide/svelte/icons/copy'
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import FileArchive from '@lucide/svelte/icons/file-archive'
  import FolderInput from '@lucide/svelte/icons/folder-input'
  import Trash from '@lucide/svelte/icons/trash-2'
  import X from '@lucide/svelte/icons/x'
  import type { FileEntry } from '$lib/api'
  import { fmt, t } from '$lib/i18n'
  import Checkbox from '$ui/Checkbox.svelte'
  import IconButton from '$ui/IconButton.svelte'
  import type { Sort, SortKey } from './paths'

  /** Names the columns and sorts by them; while something is picked, what can be done with it. */
  interface Props {
    sort: Sort
    sortBy: (key: SortKey) => void
    total: number
    picked: readonly FileEntry[]
    write: boolean
    onall: (on: boolean) => void
    onmove: () => void
    oncopy: () => void
    oncompress: () => void
    ondelete: () => void
    /** What has no room on a phone. */
    onmore: (e: MouseEvent) => void
  }
  let { sort, sortBy, total, picked, write, onall, onmove, oncopy, oncompress, ondelete, onmore }: Props = $props()

  const COLUMNS = [
    ['name', 'files.name'],
    ['size', 'files.size'],
    ['modified', 'files.modified'],
  ] as const
  const size = $derived(picked.reduce((n, entry) => n + entry.size, 0))
</script>

<div class="head">
  <span class="box">
    <Checkbox
      bare
      label={t('files.select.all')}
      indeterminate={picked.length > 0 && picked.length < total}
      bind:checked={() => picked.length > 0 && picked.length === total, onall}
    />
  </span>
  {#if picked.length}
    <div class="picked" role="toolbar" aria-label={t('files.selected', { n: picked.length })}>
      <b class="num" aria-live="polite">{t('files.selected', { n: picked.length })}</b>
      {#if size}<span class="num sum">{fmt.bytes(size)}</span>{/if}
      <div>
        {#if write}
          <IconButton icon={FolderInput} label={t('files.move')} onclick={onmove} />
          <span class="roomy"><IconButton icon={Copy} label={t('files.copy')} onclick={oncopy} /></span>
          <span class="roomy"><IconButton icon={FileArchive} label={t('files.compress')} onclick={oncompress} /></span>
          <IconButton icon={Trash} tone="bad" label={t('files.delete')} onclick={ondelete} />
          <span class="tight"><IconButton icon={Ellipsis} label={t('ui.actions')} onclick={onmore} /></span>
        {/if}
        <IconButton icon={X} label={t('files.selected.clear')} onclick={() => onall(false)} />
      </div>
    </div>
  {:else}
    {#each COLUMNS as [key, label] (key)}
      <button type="button" class={['sort', key, { on: sort.key === key }]} aria-label={t('files.sort', { name: t(label) })} onclick={() => sortBy(key)}>
        {t(label)}
        {#if sort.key === key}{#if sort.down}<ArrowDown size={13} />{:else}<ArrowUp size={13} />{/if}{/if}
      </button>
    {/each}
    <span class="total num">{t('files.items', { n: total })}</span>
  {/if}
</div>

<style>
  .head {
    display: grid;
    grid-template-columns: var(--files);
    align-items: center;
    gap: 0 12px;
    height: 42px;
    padding: 0 8px 0 14px;
    border: 1px solid var(--line);
    border-radius: var(--r-panel) var(--r-panel) 0 0;
    background: var(--surface);
  }
  .box {
    position: relative;
    display: grid;
  }
  .sort {
    display: flex;
    align-items: center;
    gap: 5px;
    height: 28px;
    font-size: var(--t-13);
    font-weight: 500;
    color: var(--ink-3);
    white-space: nowrap;
  }
  .sort:hover,
  .on {
    color: var(--ink);
  }
  .name {
    grid-column: 2 / 4;
  }
  .size {
    justify-content: flex-end;
  }
  .modified {
    padding-left: 24px;
  }
  .total {
    grid-column: 6 / 8;
    padding-right: 6px;
    font-size: var(--t-13);
    text-align: right;
    white-space: nowrap;
    color: var(--ink-3);
  }
  .picked {
    grid-column: 2 / -1;
    display: flex;
    align-items: center;
    gap: 14px;
    min-width: 0;
  }
  b {
    font-weight: 600;
    white-space: nowrap;
  }
  .sum {
    font-size: var(--t-13);
    color: var(--ink-3);
    white-space: nowrap;
  }
  .picked div {
    display: flex;
    margin-left: auto;
  }
  .tight {
    display: none;
  }
  @media (max-width: 719px) {
    .head {
      grid-template-columns: 18px 1fr auto auto;
      height: 46px;
      padding: 0 4px 0 12px;
    }
    .name {
      grid-column: auto;
    }
    .total,
    .roomy,
    .sum {
      display: none;
    }
    .tight {
      display: block;
    }
    .size,
    .modified {
      padding: 0 8px;
    }
  }
</style>
