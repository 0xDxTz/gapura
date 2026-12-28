<script lang="ts">
  import ChevronRight from '@lucide/svelte/icons/chevron-right'
  import FolderPlus from '@lucide/svelte/icons/folder-plus'
  import { api, ApiError, type FileEntry } from '$lib/api'
  import { t } from '$lib/i18n'
  import { toasts } from '$lib/toasts.svelte'
  import Button from '$ui/Button.svelte'
  import Dialog from '$ui/Dialog.svelte'
  import FormError from '$ui/FormError.svelte'
  import Skeleton from '$ui/Skeleton.svelte'
  import Crumbs from './Crumbs.svelte'
  import Glyph from './Glyph.svelte'
  import NameInput from './NameInput.svelte'
  import { join } from './paths'

  /** Walks through the folders of a server until one is chosen. */
  interface Props {
    server: string
    title: string
    /** The verb on the button. */
    action: string
    start: string
    /** Folders that cannot be entered, because they are what is being moved. */
    closed?: readonly string[]
    /** A folder that makes no sense as the answer. */
    not?: string
    onpick: (path: string) => void
    onclose: () => void
  }
  let { server, title, action, start, closed = [], not, onpick, onclose }: Props = $props()

  // svelte-ignore state_referenced_locally
  let path = $state(start)
  let folders = $state.raw<FileEntry[] | null>(null)
  let error = $state('')
  let naming = $state(false)
  let turn = 0

  async function open(to: string) {
    const mine = ++turn
    path = to
    folders = null
    error = ''
    naming = false
    try {
      const list = await api.files.list(server, to)
      if (mine === turn) folders = list.entries.filter((e) => e.type === 'dir')
    } catch (e) {
      if (mine === turn) error = e instanceof ApiError ? e.message : t('error.internal')
    }
  }
  // svelte-ignore state_referenced_locally
  void open(start)

  async function create(name: string) {
    try {
      await api.files.op(server, { op: 'mkdir', path: join(path, name) })
      void open(join(path, name))
      return true
    } catch (e) {
      toasts.error(e instanceof ApiError ? e.message : t('error.internal'))
      return false
    }
  }
</script>

<Dialog open {title} {onclose} width={520}>
  <div class="where"><Crumbs {path} go={open} /></div>
  <div class="list">
    {#if naming}
      <div class="folder">
        <Glyph entry={{ name: '', type: 'dir' }} />
        <NameInput label={t('files.new.dir')} save={create} cancel={() => (naming = false)} />
      </div>
    {/if}
    {#if error}
      <FormError message={error} />
    {:else if !folders}
      <Skeleton height={40} count={4} gap={4} />
    {:else}
      {#each folders as folder (folder.path)}
        <button class="folder" type="button" disabled={closed.includes(folder.path)} onclick={() => open(folder.path)}>
          <Glyph entry={folder} />
          <span class="clip">{folder.name}</span>
          <ChevronRight size={16} />
        </button>
      {:else}
        {#if !naming}<p>{t('files.pick.empty')}</p>{/if}
      {/each}
    {/if}
  </div>
  {#snippet actions()}
    <span class="new"><Button variant="quiet" icon={FolderPlus} onclick={() => (naming = true)}>{t('files.new.dir')}</Button></span>
    <Button onclick={onclose}>{t('ui.cancel')}</Button>
    <Button variant="primary" disabled={!!error || path === not} onclick={() => onpick(path)}>{action}</Button>
  {/snippet}
</Dialog>

<style>
  .where {
    margin-bottom: 8px;
  }
  .list {
    height: min(320px, 44dvh);
    margin-inline: -10px;
    overflow: auto;
  }
  .folder {
    display: grid;
    grid-template-columns: 18px minmax(0, 1fr) 16px;
    align-items: center;
    gap: 12px;
    width: 100%;
    min-height: 40px;
    padding: 0 10px;
    border-radius: var(--r-small);
    font-weight: 500;
    text-align: left;
  }
  button.folder:hover:not(:disabled) {
    background: var(--raised);
  }
  .folder:disabled {
    color: var(--ink-3);
  }
  .folder:focus-visible {
    outline-offset: -2px;
  }
  .folder > :global(svg) {
    color: var(--ink-3);
  }
  p {
    padding: 48px 16px;
    text-align: center;
    color: var(--ink-3);
  }
  .new {
    margin-right: auto;
  }
  @media (pointer: coarse) {
    .folder {
      min-height: 48px;
    }
  }
  @media (max-width: 599px) {
    .new {
      flex: 1 1 100% !important;
    }
  }
</style>
