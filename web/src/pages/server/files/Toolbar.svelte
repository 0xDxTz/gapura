<script lang="ts">
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import FilePlus from '@lucide/svelte/icons/file-plus'
  import FileUp from '@lucide/svelte/icons/file-up'
  import FolderPlus from '@lucide/svelte/icons/folder-plus'
  import FolderSync from '@lucide/svelte/icons/folder-sync'
  import FolderUp from '@lucide/svelte/icons/folder-up'
  import Plus from '@lucide/svelte/icons/plus'
  import Upload from '@lucide/svelte/icons/upload'
  import { t } from '$lib/i18n'
  import Button from '$ui/Button.svelte'
  import IconButton from '$ui/IconButton.svelte'
  import Menu, { type MenuItem } from '$ui/Menu.svelte'
  import SearchInput from '$ui/SearchInput.svelte'
  import Crumbs from './Crumbs.svelte'
  import type { DropTarget } from './drop'

  /** Where one is, a filter, and what can be added here. */
  interface Props {
    path: string
    href: (path: string) => string
    drop: (path: string) => DropTarget
    over: string | null
    query: string
    onquery: (query: string) => void
    write: boolean
    /** The folder is there, so something can be put in it. */
    ready: boolean
    onnew: (kind: 'file' | 'dir') => void
    onupload: (folder: boolean) => void
    onsftp: () => void
  }
  let { path, href, drop, over, query, onquery, write, ready, onnew, onupload, onsftp }: Props = $props()

  const create = $derived<MenuItem[]>([
    { label: t('files.new.file'), icon: FilePlus, run: () => onnew('file') },
    { label: t('files.new.dir'), icon: FolderPlus, run: () => onnew('dir') },
  ])

  /** Ctrl+F filters: with most rows not in the document the browser could not find them. Twice opens its search. */
  function shortcut(e: KeyboardEvent) {
    if (e.key !== 'f' || !(e.ctrlKey || e.metaKey) || e.shiftKey || document.querySelector('dialog[open]')) return
    const input = document.getElementById('files-filter')
    if (!input || document.activeElement === input) return
    e.preventDefault()
    input.focus()
  }
</script>

<svelte:window onkeydown={shortcut} />

<div class="bar">
  <Crumbs {path} {href} {drop} {over} />
  <div class="filter">
    <SearchInput id="files-filter" value={query} label={t('files.filter')} onsearch={onquery} onkeydown={(e) => e.key === 'Escape' && onquery('')} />
  </div>
  <div class="buttons">
    <span class="wide"><Button icon={FolderSync} onclick={onsftp}>{t('files.sftp')}</Button></span>
    {#if write}
      <span class="wide">
        <Menu items={create}>
          {#snippet trigger(props)}<Button {...props} icon={Plus} disabled={!ready}>{t('files.new')}</Button>{/snippet}
        </Menu>
      </span>
    {/if}
    <span class="slim">
      <Menu items={[...(write && ready ? [...create, 'line' as const] : []), { label: t('files.sftp.title'), icon: FolderSync, run: onsftp }]}>
        {#snippet trigger(props)}<IconButton {...props} icon={Ellipsis} variant="plain" label={t('ui.actions')} />{/snippet}
      </Menu>
    </span>
    {#if write}
      <Menu
        items={[
          { label: t('files.upload.files'), icon: FileUp, run: () => onupload(false) },
          { label: t('files.upload.dir'), icon: FolderUp, run: () => onupload(true) },
        ]}
      >
        {#snippet trigger(props)}<Button {...props} variant="primary" icon={Upload} disabled={!ready}>{t('files.upload')}</Button>{/snippet}
      </Menu>
    {/if}
  </div>
</div>

<style>
  .bar {
    display: flex;
    align-items: center;
    gap: 10px 16px;
    margin-bottom: 16px;
  }
  .bar > :global(nav) {
    flex: 1;
  }
  .filter {
    flex: 0 1 220px;
    min-width: 0;
  }
  .buttons {
    display: flex;
    gap: 8px;
  }
  .slim {
    display: none;
  }
  @media (max-width: 719px) {
    .bar {
      flex-wrap: wrap;
      gap: 8px;
      margin-bottom: 12px;
    }
    .bar > :global(nav) {
      flex: 1 1 100%;
    }
    .filter {
      flex: 1;
    }
    .wide {
      display: none;
    }
    .slim {
      display: block;
    }
  }
</style>
