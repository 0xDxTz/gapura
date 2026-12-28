<script lang="ts">
  import CloudOff from '@lucide/svelte/icons/cloud-off'
  import Copy from '@lucide/svelte/icons/copy'
  import Download from '@lucide/svelte/icons/download'
  import FileArchive from '@lucide/svelte/icons/file-archive'
  import FileUp from '@lucide/svelte/icons/file-up'
  import FolderInput from '@lucide/svelte/icons/folder-input'
  import FolderOpen from '@lucide/svelte/icons/folder-open'
  import KeyRound from '@lucide/svelte/icons/key-round'
  import Link from '@lucide/svelte/icons/link'
  import PackageOpen from '@lucide/svelte/icons/package-open'
  import Pencil from '@lucide/svelte/icons/pencil'
  import SquarePen from '@lucide/svelte/icons/square-pen'
  import Trash from '@lucide/svelte/icons/trash-2'
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert'
  import Upload from '@lucide/svelte/icons/upload'
  import { api, ApiError, type FileEntry, type FileList } from '$lib/api'
  import { copy } from '$lib/clipboard'
  import { confirm } from '$lib/confirm.svelte'
  import { t } from '$lib/i18n'
  import { events } from '$lib/live/events.svelte'
  import { useServer } from '$lib/live/server.svelte'
  import { href, router } from '$lib/router/router.svelte'
  import { load as recall, save as remember } from '$lib/storage'
  import { toasts } from '$lib/toasts.svelte'
  import Button from '$ui/Button.svelte'
  import EmptyState from '$ui/EmptyState.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import Menu, { type MenuItem } from '$ui/Menu.svelte'
  import Notice from '$ui/Notice.svelte'
  import Skeleton from '$ui/Skeleton.svelte'
  import { tick, untrack } from 'svelte'
  import CompressDialog from './files/CompressDialog.svelte'
  import type { DropTarget } from './files/drop'
  import EntryList, { boxOf, type Spot } from './files/EntryList.svelte'
  import ExistsDialog from './files/ExistsDialog.svelte'
  import FolderPicker from './files/FolderPicker.svelte'
  import { alreadyThere, fromDrop, fromInput, type Gathered } from './files/gather'
  import ListHead from './files/ListHead.svelte'
  import ModeDialog from './files/ModeDialog.svelte'
  import { base, clean, extractable, freeName, join, kindOf, parent, sorted, split, stepTowards, within, type Sort, type SortKey } from './files/paths'
  import { Selection } from './files/selection.svelte'
  import SftpDialog from './files/SftpDialog.svelte'
  import Toolbar from './files/Toolbar.svelte'
  import WorkPanel from './files/WorkPanel.svelte'
  import { workOf } from './files/work.svelte'

  const server = useServer()
  const { id } = server
  const live = $derived(server.live!)
  const write = $derived(live.can('files.write'))
  const work = workOf(id)

  const path = $derived(clean(router.query.get('path') ?? '/'))
  const at = (to: string) => href('server.files', { id }, { path: to === '/' ? undefined : to })
  const open = (entry: FileEntry) =>
    // A link that is no text is most likely one to a folder.
    entry.type === 'dir' || (entry.type === 'symlink' && !entry.editable)
      ? at(entry.path)
      : href('server.files.edit', { id }, { path: entry.path })

  // ---- the list ----

  /** What was seen last of each folder, so that going back is instant. */
  let seen = $state.raw<Record<string, FileList>>({})
  let error = $state.raw<ApiError | null>(null)
  let query = $state('')
  let sort = $state.raw<Sort>(recall('files.sort', { key: 'name', down: false }))
  let turn = 0

  const list = $derived(seen[path])
  const all = $derived(sorted(list?.entries ?? [], sort))
  const shown = $derived(query ? all.filter((e) => e.name.toLowerCase().includes(query.trim().toLowerCase())) : all)
  const order = $derived(shown.map((e) => e.path))
  const taken = $derived(new Set(all.map((e) => e.name)))

  async function load(dir = path) {
    const mine = ++turn
    try {
      const fresh = await api.files.list(id, dir)
      // An answer that was overtaken is still worth keeping, unless it is about the folder on screen.
      if (mine === turn || dir !== path) seen = { ...seen, [dir]: fresh }
      if (mine !== turn) return
      error = null
      selection.prune(fresh.entries.map((e) => e.path))
    } catch (e) {
      if (!(e instanceof ApiError)) throw e
      if (e.code === 'not_found') {
        const { [dir]: _, ...rest } = seen
        seen = rest
      }
      if (mine === turn) error = e
    }
  }

  const selection = new Selection()
  const picked = $derived(shown.filter((e) => selection.has(e.path)))

  let before = ''
  $effect(() => {
    const dir = path
    untrack(() => {
      const came = before
      before = dir
      query = ''
      error = null
      renaming = naming = null
      // Coming out of a folder one stands on it, to go on with the next.
      const child = came ? stepTowards(came, dir) : null
      selection.stand(child)
      void load(dir)
      if (child) void tick().then(() => rows?.reveal(child))
      else if (came && head && head.getBoundingClientRect().top <= 0) head.scrollIntoView()
    })
  })

  // Nobody tells when a game writes a file, so look again whenever that is likely.
  $effect(() => {
    void live.state
    untrack(() => void load())
  })
  $effect(() => {
    const look = () => document.hidden || void load()
    document.addEventListener('visibilitychange', look)
    const off = events.onResync(look)
    let timer: ReturnType<typeof setTimeout> | undefined
    const written = work.onChange((file) => {
      if (within(file, path)) timer ??= setTimeout(() => ((timer = undefined), load()), 300)
    })
    return () => {
      document.removeEventListener('visibilitychange', look)
      off()
      written()
      clearTimeout(timer)
    }
  })

  function sortBy(key: SortKey) {
    // Names from A, sizes and dates from the largest and latest: what one usually looks for.
    sort = sort.key === key ? { key, down: !sort.down } : { key, down: key !== 'name' }
    remember('files.sort', sort)
  }

  let rows = $state<EntryList>()
  let head = $state<HTMLElement>()

  // ---- changing things ----

  let renaming = $state<string | null>(null)
  let naming = $state<'file' | 'dir' | null>(null)
  let dialog = $state.raw<
    { kind: 'move' | 'copy' | 'extract' | 'mode' | 'compress'; entries: FileEntry[] } | { kind: 'sftp' } | null
  >(null)
  let exists = $state.raw<{ paths: string[]; answer: (what: 'overwrite' | 'skip' | null) => void } | null>(null)

  const message = (e: unknown) => {
    if (e instanceof ApiError) return e.message
    throw e
  }
  async function attempt(run: () => Promise<unknown>): Promise<boolean> {
    try {
      await run()
      return true
    } catch (e) {
      toasts.error(message(e))
      return false
    } finally {
      void load()
    }
  }

  /** Runs one request per item and says how far it got when one of them fails. */
  async function each(entries: readonly FileEntry[], run: (entry: FileEntry) => Promise<unknown>): Promise<FileEntry[]> {
    const done: FileEntry[] = []
    let problem = ''
    for (const entry of entries) {
      try {
        await run(entry)
        done.push(entry)
      } catch (e) {
        problem ||= message(e)
      }
    }
    if (problem) toasts.error(entries.length > 1 ? t('files.partial', { n: done.length, total: entries.length, error: problem }) : problem)
    void load()
    return done
  }

  async function rename(entry: FileEntry, name: string) {
    const to = join(parent(entry.path), name)
    if (!(await attempt(() => api.files.op(id, { op: 'rename', path: entry.path, to })))) return false
    renaming = null
    await load()
    selection.only(to)
    void rows?.stand(to)
    return true
  }

  async function create(name: string) {
    const to = join(path, name)
    const file = naming === 'file'
    if (file && taken.has(name)) {
      toasts.error(t('files.exists', { n: 1 }))
      return false
    }
    if (!(await attempt(() => (file ? api.files.write(id, to, '') : api.files.op(id, { op: 'mkdir', path: to }))))) return false
    naming = null
    if (file) void router.go(href('server.files.edit', { id }, { path: to }))
    else {
      await load()
      selection.only(to)
      void rows?.stand(to)
    }
    return true
  }

  async function move(entries: readonly FileEntry[], to: string) {
    const moved = await each(entries, (e) => api.files.op(id, { op: 'rename', path: e.path, to: join(to, e.name) }))
    if (!moved.length) return
    selection.clear()
    toasts.ok(t('files.moved', { n: moved.length }), {
      label: t('files.undo'),
      run: () => void each(moved, (e) => api.files.op(id, { op: 'rename', path: join(to, e.name), to: e.path })),
    })
  }

  async function copyTo(entries: readonly FileEntry[], to: string) {
    const names = to === path ? new Set(taken) : new Set<string>()
    const copied = await each(entries, (e) => {
      // Copying into the same folder means wanting a second one.
      const name = to === path ? freeName(e.name, names) : e.name
      names.add(name)
      return work.run('copy', join(to, name), () => api.files.op(id, { op: 'copy', path: e.path, to: join(to, name) }))
    })
    if (copied.length) toasts.ok(t('files.copied', { n: copied.length }))
  }

  async function compress(entries: readonly FileEntry[], name: string) {
    const to = join(path, name)
    selection.clear()
    const paths = entries.map((e) => e.path)
    if (await attempt(() => work.run('compress', to, () => api.files.op(id, { op: 'compress', paths, to })))) {
      toasts.ok(t('files.compress.done', { name }))
    }
  }

  async function extract(entry: FileEntry, to: string) {
    if (await attempt(() => work.run('extract', entry.path, () => api.files.op(id, { op: 'extract', path: entry.path, to })))) {
      toasts.ok(t('files.extract.done', { name: entry.name }))
    }
  }

  async function remove(entries: readonly FileEntry[]) {
    const [one] = entries
    if (!one) return
    const many = entries.length > 1
    const body = t(many ? 'files.delete.many' : one.type === 'dir' ? 'files.delete.dir' : 'files.delete.body')
    const yes = await confirm({
      title: many ? t('files.delete.title.many', { n: entries.length }) : t('files.delete.title', { name: one.name }),
      body: live.up ? `${body} ${t('files.delete.live')}` : body,
      action: t('files.delete'),
      danger: true,
      run: () => api.files.op(id, { op: 'delete', paths: entries.map((e) => e.path) }),
    })
    void load()
    if (!yes) return
    selection.clear()
    toasts.ok(t('files.deleted', { n: entries.length }))
  }

  async function copyPath(entry: FileEntry) {
    if (await copy(entry.path)) toasts.ok(t('ui.copied'))
    else toasts.error(t('ui.copy.failed'))
  }

  // ---- uploads ----

  let chooser: HTMLInputElement
  function choose(folder: boolean) {
    chooser.webkitdirectory = folder
    chooser.value = ''
    chooser.click()
  }

  async function upload(found: Gathered, to: string) {
    const targets = found.files.map(({ path, file }) => ({ path: join(to, path), file }))
    let send = targets
    try {
      const old = await alreadyThere(id, targets.map((f) => f.path), to)
      if (old.size) {
        const what = await new Promise<'overwrite' | 'skip' | null>(
          (answer) => (exists = { paths: targets.map((f) => f.path).filter((p) => old.has(p)), answer }),
        )
        exists = null
        if (!what) return
        if (what === 'skip') send = targets.filter((f) => !old.has(f.path))
      }
      for (const dir of found.dirs) {
        await api.files.op(id, { op: 'mkdir', path: join(to, dir) }).catch((e: ApiError) => {
          if (e.code !== 'conflict') throw e // it exists, which is all we want
        })
      }
    } catch (e) {
      return toasts.error(message(e))
    }
    if (send.length) work.upload(send)
    else if (found.dirs.length) void load()
  }

  // ---- dragging: rows onto folders, and files from outside onto anything ----

  const OURS = 'application/x-gapura-files'
  let dragged = $state.raw<FileEntry[] | null>(null)
  let over = $state<string | null>(null)
  let outside = $state(false)
  let calm: ReturnType<typeof setTimeout>

  function drag(e: DragEvent, entry: FileEntry) {
    if (!selection.has(entry.path)) selection.only(entry.path)
    dragged = picked
    e.dataTransfer!.effectAllowed = 'move'
    e.dataTransfer!.setData(OURS, '')
    const badge = document.createElement('div')
    badge.className = 'files-drag'
    badge.textContent = dragged.length > 1 ? t('files.items', { n: dragged.length }) : entry.name
    document.body.append(badge)
    e.dataTransfer!.setDragImage(badge, -12, -8)
    setTimeout(() => badge.remove())
  }

  /** Whether what is being dragged can land in `dir`. */
  const welcome = (e: DragEvent, dir: string) =>
    write && (dragged ? dragged.every((d) => !within(dir, d.path) && parent(d.path) !== dir) : e.dataTransfer!.types.includes('Files'))

  const target = (dir: string): DropTarget => ({
    ondragover: (e) => {
      if (!welcome(e, dir)) return
      e.preventDefault()
      e.dataTransfer!.dropEffect = dragged ? 'move' : 'copy'
      over = dir
    },
    ondragleave: () => over === dir && (over = null),
    ondrop: (e) => {
      if (!welcome(e, dir)) return
      e.preventDefault()
      e.stopPropagation()
      dropped(e, dir)
    },
  })

  function hovering(e: DragEvent) {
    if (dragged || !write || !e.dataTransfer?.types.includes('Files')) return
    e.preventDefault()
    outside = true
    // There is no reliable "left the window" event; silence says it.
    clearTimeout(calm)
    calm = setTimeout(() => (outside = false), 160)
  }

  function dropped(e: DragEvent, dir: string) {
    outside = false
    over = null
    if (dragged) void move(dragged, dir)
    else void fromDrop(e.dataTransfer!).then((found) => upload(found, dir))
    dragged = null
  }

  // ---- menus ----

  let spot = $state.raw<Spot>({ x: 0, y: 0, w: 0, h: 0 })
  let chosen = $state.raw<FileEntry[]>([])
  let opener: HTMLElement | undefined

  /** Nobody presses F2 on a phone. */
  const keyboard = matchMedia('(hover: hover)').matches
  const oneOf = $derived(chosen.length === 1 ? chosen[0] : undefined)
  const menu = $derived<(MenuItem | 'line' | false | undefined)[]>([
    oneOf && {
      label: t(kindOf(oneOf) === 'dir' || !oneOf.editable || !write ? 'files.open' : 'files.edit'),
      icon: oneOf.type === 'dir' ? FolderOpen : SquarePen,
      href: open(oneOf),
    },
    oneOf && { label: t('files.download'), icon: Download, href: api.files.downloadUrl(id, oneOf.path) },
    oneOf && { label: t('files.path'), icon: Link, run: () => void copyPath(oneOf) },
    ...(write
      ? ([
          oneOf && 'line',
          oneOf && { label: t('files.rename'), icon: Pencil, hint: keyboard ? 'F2' : undefined, run: () => (renaming = oneOf.path) },
          { label: t('files.move'), icon: FolderInput, run: () => (dialog = { kind: 'move', entries: chosen }) },
          { label: t('files.copy'), icon: Copy, run: () => (dialog = { kind: 'copy', entries: chosen }) },
          oneOf && { label: t('files.duplicate'), icon: Copy, run: () => void copyTo([oneOf], path) },
          'line',
          oneOf && extractable(oneOf) && { label: t('files.extract.here'), icon: PackageOpen, run: () => void extract(oneOf, path) },
          oneOf && extractable(oneOf) && { label: t('files.extract.to'), icon: PackageOpen, run: () => (dialog = { kind: 'extract', entries: [oneOf] }) },
          { label: t('files.compress'), icon: FileArchive, run: () => (dialog = { kind: 'compress', entries: chosen }) },
          { label: t('files.chmod'), icon: KeyRound, run: () => (dialog = { kind: 'mode', entries: chosen }) },
          'line',
          { label: t('files.delete'), icon: Trash, danger: true, hint: keyboard ? 'Del' : undefined, run: () => void remove(chosen) },
        ] as const)
      : []),
  ])

  /** One menu for all rows. It hangs on an invisible button that goes where it is needed. */
  async function openMenu(entry: FileEntry, at: Spot) {
    if (selection.has(entry.path) && picked.length > 1) chosen = picked
    else {
      chosen = [entry]
      if (selection.size) selection.only(entry.path)
      else selection.cursor = entry.path
    }
    spot = at
    await tick()
    opener?.click()
  }

  const suggested = $derived(
    dialog?.kind === 'compress' ? (dialog.entries.length === 1 ? split(dialog.entries[0]!.name)[0] : base(path) || 'files') : '',
  )
  const freeStem = (stem: string) => {
    const [free] = split(freeName(`${stem}.zip`, taken, ''))
    return free
  }

</script>

<svelte:window ondragend={() => ((dragged = null), (over = null))} />

<input bind:this={chooser} type="file" multiple hidden onchange={() => chooser.files?.length && upload(fromInput(chooser.files), path)} />

{#if live.phase === 'unknown' || (error?.code === 'node_offline' && !list)}
  <Notice icon={CloudOff} title={t('files.away', { node: live.info.node_name })}><p>{t('files.away.body')}</p></Notice>
{:else}
  <!-- svelte-ignore a11y_no_static_element_interactions -->
  <div class="page" ondragover={hovering} ondrop={(e) => outside && (e.preventDefault(), dropped(e, path))}>
    <Toolbar
      {path}
      href={at}
      drop={target}
      {over}
      {query}
      onquery={(q) => (query = q)}
      {write}
      ready={!!list}
      onnew={(kind) => (naming = kind)}
      onupload={choose}
      onsftp={() => (dialog = { kind: 'sftp' })}
    />

    <WorkPanel {work} />
    {#if list?.truncated}
      <div class="notice">
        <Notice icon={TriangleAlert} title={t('files.truncated', { n: list.entries.length })}><p>{t('files.truncated.body')}</p></Notice>
      </div>
    {/if}

    {#if error && !list}
      {#if error.code === 'not_found'}
        <EmptyState text={error.message}><a href={at('/')}>{t('files.home')}</a></EmptyState>
      {:else}
        <ErrorState message={error.message} retry={() => load()} />
      {/if}
    {:else if !list}
      <Skeleton height={43} count={8} gap={1} />
    {:else if !all.length && !naming}
      <div class={['nothing', { outside }]}>
        <EmptyState icon={FolderOpen} text={outside ? t('files.drop', { path }) : t(write ? 'files.empty' : 'files.empty.read')}>
          {#if write && !outside}
            <Button icon={FileUp} onclick={() => choose(false)}>{t('files.upload.files')}</Button>
          {:else if path !== '/' && !write}
            <a href={at(parent(path))}>{t('files.parent')}</a>
          {/if}
        </EmptyState>
      </div>
    {:else}
      <div class={['list', { outside: outside && !over }]}>
        <div class="head" bind:this={head}>
          <ListHead
            {sort}
            {sortBy}
            total={shown.length}
            {picked}
            {write}
            onall={(on) => (on ? selection.all(order) : selection.clear())}
            onmove={() => (dialog = { kind: 'move', entries: picked })}
            oncopy={() => (dialog = { kind: 'copy', entries: picked })}
            oncompress={() => (dialog = { kind: 'compress', entries: picked })}
            ondelete={() => remove(picked)}
            onmore={(e) => openMenu(picked[0]!, boxOf(e.currentTarget as Element))}
          />
        </div>

        <EntryList
          bind:this={rows}
          entries={shown}
          {selection}
          {write}
          {path}
          href={open}
          ceiling={() => head!.getBoundingClientRect().bottom}
          {over}
          {target}
          {naming}
          {create}
          stopNaming={() => (naming = null)}
          bind:renaming
          {rename}
          ondrag={drag}
          ondelete={(entry) => remove(picked.length ? picked : [entry])}
          onup={() => path !== '/' && void router.go(at(parent(path)))}
          onmenu={openMenu}
        />
        {#if !shown.length && query}
          <p class="none">{t('files.nomatch', { query })} <button type="button" onclick={() => (query = '')}>{t('files.clear')}</button></p>
        {/if}
        {#if outside}<p class="drop" aria-live="polite"><Upload size={16} />{t('files.drop', { path: over ?? path })}</p>{/if}
      </div>
    {/if}
    {#if !write && list}<p class="footnote">{t('files.readonly')}</p>{/if}
  </div>
{/if}

<div class="anchor" style:left="{spot.x}px" style:top="{spot.y}px" style:width="{spot.w}px" style:height="{spot.h}px">
  <Menu items={menu} align={spot.w ? 'end' : 'start'}>
    {#snippet trigger(props)}<button {...props} type="button" tabindex="-1" aria-label={t('ui.actions')} {@attach (el: HTMLElement) => void (opener = el)}></button>{/snippet}
  </Menu>
</div>

{#if exists}<ExistsDialog {...exists} />{/if}
{#if dialog?.kind === 'move' || dialog?.kind === 'copy'}
  {const { kind, entries } = $derived(dialog)}
  <FolderPicker
    server={id}
    title={entries.length > 1
      ? t(kind === 'move' ? 'files.move.title.many' : 'files.copy.title.many', { n: entries.length })
      : t(kind === 'move' ? 'files.move.title' : 'files.copy.title', { name: entries[0]!.name })}
    action={t(kind === 'move' ? 'files.move.action' : 'files.copy.action')}
    start={path}
    closed={kind === 'move' ? entries.map((e) => e.path) : []}
    not={kind === 'move' ? path : undefined}
    onpick={(to) => (void (kind === 'move' ? move : copyTo)(entries, to), (dialog = null))}
    onclose={() => (dialog = null)}
  />
{:else if dialog?.kind === 'extract'}
  {const entry = $derived(dialog.entries[0]!)}
  <FolderPicker
    server={id}
    title={t('files.extract.title', { name: entry.name })}
    action={t('files.extract.here')}
    start={path}
    onpick={(to) => (void extract(entry, to), (dialog = null))}
    onclose={() => (dialog = null)}
  />
{:else if dialog?.kind === 'compress'}
  {const { entries } = $derived(dialog)}
  <CompressDialog
    n={entries.length}
    name={freeStem(suggested)}
    {taken}
    onpick={(name) => (void compress(entries, name), (dialog = null))}
    onclose={() => (dialog = null)}
  />
{:else if dialog?.kind === 'mode'}
  {const { entries } = $derived(dialog)}
  <ModeDialog
    mode={entries[0]!.mode}
    save={async (mode) => {
      for (const e of entries) await api.files.op(id, { op: 'chmod', path: e.path, mode })
      dialog = null
      toasts.ok(t('files.chmod.done'))
      void load()
    }}
    onclose={() => (dialog = null)}
  />
{:else if dialog?.kind === 'sftp' && server.detail}
  <SftpDialog sftp={server.detail.sftp} readOnly={!write} onclose={() => (dialog = null)} />
{/if}

<style>
  .page {
    /* box, icon, name, size, changed, mode, menu */
    --files: 18px 18px minmax(0, 1fr) 84px 168px 32px 32px;
  }
  .notice {
    margin-bottom: 16px;
  }

  .head {
    position: sticky;
    top: 0;
    z-index: 2;
    background: var(--bg);
  }
  .none {
    padding: 40px 16px;
    border: 1px solid var(--line);
    border-top: 0;
    border-radius: 0 0 var(--r-panel) var(--r-panel);
    background: var(--surface);
    text-align: center;
    color: var(--ink-2);
  }
  .none button {
    font-weight: 600;
    color: var(--gold-ink);
  }

  /* Files from outside are above the page. */
  .list {
    position: relative;
  }
  .outside > :global(.rows),
  .outside .head > :global(div) {
    border-color: var(--gold-ink);
  }
  .nothing.outside > :global(div) {
    border-color: var(--gold-ink);
    background: var(--surface);
  }
  .drop {
    position: sticky;
    bottom: 24px;
    z-index: 3;
    display: flex;
    align-items: center;
    gap: 9px;
    width: fit-content;
    max-width: calc(100% - 32px);
    margin: -58px auto 14px;
    padding: 0 16px 0 13px;
    min-height: 44px;
    border: 1px solid var(--gold-ink);
    border-radius: 22px;
    background: var(--surface);
    box-shadow: var(--shadow);
    font-weight: 600;
    overflow-wrap: anywhere;
    pointer-events: none;
  }
  .footnote {
    margin-top: 14px;
    font-size: var(--t-13);
    color: var(--ink-3);
  }
  .anchor {
    position: fixed;
    pointer-events: none;
  }
  .anchor > :global(button) {
    display: block;
    width: 100%;
    height: 100%;
    outline: none;
  }
  .anchor > :global([popover]) {
    pointer-events: auto;
  }
  :global(.files-drag) {
    position: fixed;
    top: -100px;
    left: 0;
    padding: 8px 14px;
    border-radius: 8px;
    background: var(--ink);
    color: var(--bg);
    font-weight: 600;
  }

  @media (max-width: 899px) {
    .head {
      top: calc(56px + env(safe-area-inset-top));
    }
  }
  @media (max-width: 1099px) {
    .page {
      --files: 18px 18px minmax(0, 1fr) 76px 134px 32px 32px;
    }
  }
  @media (max-width: 719px) {
    .page {
      --files: 18px 20px minmax(0, 1fr) 44px;
    }
  }
</style>
