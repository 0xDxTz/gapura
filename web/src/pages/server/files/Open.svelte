<script lang="ts">
  import ArrowLeft from '@lucide/svelte/icons/arrow-left'
  import Download from '@lucide/svelte/icons/download'
  import GitCompare from '@lucide/svelte/icons/git-compare'
  import Search from '@lucide/svelte/icons/search'
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert'
  import WrapText from '@lucide/svelte/icons/wrap-text'
  import { api, ApiError, type FileEntry } from '$lib/api'
  import { confirm } from '$lib/confirm.svelte'
  import { fmt, t } from '$lib/i18n'
  import { useServer } from '$lib/live/server.svelte'
  import { href, router } from '$lib/router/router.svelte'
  import { load as recall, save as remember } from '$lib/storage'
  import { toasts } from '$lib/toasts.svelte'
  import Button from '$ui/Button.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import IconButton from '$ui/IconButton.svelte'
  import Notice from '$ui/Notice.svelte'
  import Skeleton from '$ui/Skeleton.svelte'
  import { onDestroy } from 'svelte'
  import { MediaQuery } from 'svelte/reactivity'
  import type { Attachment } from 'svelte/attachments'
  import { Editor } from './editor'
  import Glyph from './Glyph.svelte'
  import { languageOf } from './languages'
  import { base, clean, kindOf, parent } from './paths'

  // One open file: an editor for text, a look at pictures, and an honest word about the rest.
  const server = useServer()
  const { id } = server
  const live = $derived(server.live!)
  const write = $derived(live.can('files.write'))

  const path = clean(router.query.get('path') ?? '/')
  const name = base(path)
  const folder = href('server.files', { id }, { path: parent(path) === '/' ? undefined : parent(path) })
  const language = languageOf(name)?.name
  /** Where the server's header makes room for the file, its name is the title of the page. */
  const alone = new MediaQuery('max-width: 899px')

  type Content =
    | { kind: 'text'; text: string }
    | { kind: 'picture'; url: string }
    | { kind: 'other'; why: string }

  let entry = $state.raw<FileEntry | null>(null)
  let content = $state.raw<Content | null>(null)
  let error = $state('')
  let editor = $state.raw<Editor>()

  let dirty = $state(false)
  let saving = $state(false)
  let cursor = $state.raw({ line: 1, column: 1 })
  let wrap = $state(recall('files.wrap', true))
  /** Someone else got in between: what became of the file on disk. */
  let clash = $state<'changed' | 'gone' | 'comparing' | null>(null)

  const MAX_PICTURE = 20 * 1024 * 1024

  async function find(): Promise<FileEntry | undefined> {
    const list = await api.files.list(id, parent(path))
    return list.entries.find((e) => e.path === path)
  }
  /** Null when the bytes are not UTF-8: writing them back would change them. */
  async function read(): Promise<string | null> {
    const bytes = await (await api.files.read(id, path)).arrayBuffer()
    try {
      return new TextDecoder('utf-8', { fatal: true, ignoreBOM: true }).decode(bytes)
    } catch {
      return null
    }
  }

  async function load() {
    error = ''
    try {
      const found = await find()
      if (!found) throw new ApiError(404, 'not_found', t('files.edit.gone'))
      // Before the text: if it changes in between, saving notices.
      entry = found
      if (kindOf(found) === 'picture' && found.size <= MAX_PICTURE) {
        content = { kind: 'picture', url: URL.createObjectURL(await (await api.files.read(id, path)).blob()) }
      } else if (!found.editable) {
        content = { kind: 'other', why: kindOf(found) === 'text' || kindOf(found) === 'config' || kindOf(found) === 'code' ? t('files.large', { size: fmt.bytes(found.size) }) : t('files.binary') }
      } else {
        const text = await read()
        content = text === null ? { kind: 'other', why: t('files.encoding') } : { kind: 'text', text }
      }
    } catch (e) {
      if (!(e instanceof ApiError)) throw e
      error = e.message
    }
  }
  void load()
  onDestroy(() => content?.kind === 'picture' && URL.revokeObjectURL(content.url))

  const mount = (text: string): Attachment<HTMLElement> => (el) => {
    const made = new Editor({
      parent: el,
      text,
      name,
      readOnly: !write,
      wrap,
      onsave: () => void save(),
      onchange: (d) => (dirty = d),
      oncursor: (line, column) => (cursor = { line, column }),
    })
    editor = made
    // On a phone the keyboard would cover half of what one came to read.
    if (matchMedia('(hover: hover)').matches) made.focus()
    return () => made.destroy()
  }

  async function save(force = false) {
    if (!editor || !write || saving || (!dirty && !force)) return
    if (clash && clash !== 'comparing' && !force) return
    saving = true
    const { text, doc } = editor.read()
    try {
      entry = await api.files.write(id, path, text, { unmodifiedSince: force ? undefined : entry?.modified })
      editor.saved(doc)
      clash = null
      toasts.ok(t(live.up ? 'files.edit.restart' : 'files.edit.saved', { name }))
    } catch (e) {
      if (!(e instanceof ApiError)) throw e
      if (e.code !== 'conflict') return toasts.error(e.message)
      const there = await find().catch(() => entry)
      clash = there ? 'changed' : 'gone'
    } finally {
      saving = false
    }
  }

  async function compare() {
    try {
      const [there, theirs] = [await find(), await read()]
      if (!there || theirs === null) return void (clash = 'gone')
      entry = there // from here on, saving is based on what we are looking at
      await editor?.compare(theirs)
      clash = 'comparing'
    } catch (e) {
      if (!(e instanceof ApiError)) throw e
      toasts.error(e.message)
    }
  }

  const leave = () =>
    confirm({ title: t('files.edit.ask'), body: t('files.edit.ask.body', { name }), action: t('files.edit.ask.action'), danger: true })
  $effect(() => (dirty ? router.guard(leave) : undefined))

  function toggleWrap() {
    wrap = !wrap
    remember('files.wrap', wrap)
    editor?.wrap(wrap)
  }

  /** Ctrl+S must not offer to save the web page, wherever the focus is. */
  function shortcut(e: KeyboardEvent) {
    if (e.key !== 's' || !(e.ctrlKey || e.metaKey) || e.defaultPrevented) return
    e.preventDefault()
    void save()
  }
</script>

<svelte:window onkeydown={shortcut} />

{#if clash}
  <div class="clash">
    {#if clash === 'gone'}
      <Notice icon={TriangleAlert} tone="warn" title={t('files.edit.gone')}>
        <p>{t('files.edit.gone.body')}</p>
        {#snippet actions()}<Button onclick={() => save(true)} busy={saving}>{t('files.edit.gone.action')}</Button>{/snippet}
      </Notice>
    {:else if clash === 'changed'}
      <Notice icon={TriangleAlert} tone="warn" title={t('files.edit.changed')}>
        <p>{t('files.edit.changed.body')}</p>
        {#snippet actions()}
          <Button variant="danger" onclick={() => save(true)} busy={saving}>{t('files.edit.overwrite')}</Button>
          <Button icon={GitCompare} onclick={compare}>{t('files.edit.compare')}</Button>
        {/snippet}
      </Notice>
    {:else}
      <Notice icon={GitCompare} title={t('files.edit.comparing')}><p>{t('files.edit.comparing.body')}</p></Notice>
    {/if}
  </div>
{/if}

<section class="open" aria-label={name}>
  <header>
    <IconButton icon={ArrowLeft} href={folder} label={t('files.edit.back')} />
    <div class="title">
      <Glyph entry={{ name, type: 'file' }} />
      <svelte:element this={alone.current ? 'h1' : 'h2'} class="clip file" title={path}><span>{parent(path) === '/' ? '/' : `${parent(path)}/`}</span>{name}</svelte:element>
      {#if dirty}<span class="unsaved"><i></i><span>{t('files.edit.unsaved')}</span></span>{/if}
      {#if content?.kind === 'text' && !write}<span class="unsaved">{t('files.edit.readonly')}</span>{/if}
    </div>
    <div class="tools">
      {#if content?.kind === 'text'}
        <IconButton icon={Search} label={t('files.edit.search')} onclick={() => editor?.find()} />
        <IconButton icon={WrapText} label={t('files.edit.wrap')} pressed={wrap} onclick={toggleWrap} />
      {/if}
      <span class="download"><IconButton icon={Download} label={t('files.download')} href={api.files.downloadUrl(id, path)} /></span>
      {#if content?.kind === 'text' && write}
        <Button variant="primary" size="small" onclick={() => save()} busy={saving} disabled={!dirty || clash === 'changed' || clash === 'gone'}>{t('files.edit.save')}</Button>
      {/if}
    </div>
  </header>

  {#if error}
    <div class="middle"><ErrorState message={error} retry={load} /></div>
  {:else if !content}
    <div class="wait"><Skeleton height={13} count={9} gap={10} width="58%" /></div>
  {:else if content.kind === 'text'}
    <div class="text" {@attach mount(content.text)}></div>
    <footer class="num">
      <span>{t('files.edit.line', cursor)}</span>
      {#if language}<span>{language}</span>{/if}
      {#if entry}<span class="end">{fmt.bytes(entry.size)}</span>{/if}
    </footer>
  {:else if content.kind === 'picture'}
    <div class="middle picture"><img src={content.url} alt={t('files.picture', { name })} onerror={() => (content = { kind: 'other', why: t('files.picture.bad') })} /></div>
    <footer class="num">{#if entry}<span>{fmt.bytes(entry.size)}</span>{/if}</footer>
  {:else}
    <div class="middle">
      <Glyph entry={{ name, type: 'file' }} size={36} />
      <p>{content.why}</p>
      <Button icon={Download} href={api.files.downloadUrl(id, path)}>{t('files.download')}</Button>
    </div>
  {/if}
</section>

<style>
  .clash {
    margin-bottom: 12px;
  }
  section {
    display: flex;
    flex-direction: column;
    flex: 1;
    min-width: 0;
    min-height: 0;
    overflow: hidden;
    border: 1px solid var(--line);
    border-radius: var(--r-panel);
    background: var(--surface);
  }
  header {
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 4px 7px 4px 6px;
    border-bottom: 1px solid var(--line);
  }
  .title {
    display: flex;
    flex: 1;
    align-items: center;
    gap: 10px;
    min-width: 0;
  }
  .file {
    font-weight: 600;
  }
  .file span {
    font-weight: 400;
    color: var(--ink-3);
  }
  .unsaved {
    display: flex;
    align-items: center;
    gap: 7px;
    font-size: var(--t-13);
    color: var(--ink-2);
    white-space: nowrap;
  }
  i {
    width: 7px;
    height: 7px;
    border-radius: 50%;
    background: var(--warn);
  }
  .tools {
    display: flex;
    align-items: center;
    gap: 2px;
  }
  .tools > :global(:last-child:not(.download)) {
    margin-left: 6px;
  }
  .text {
    flex: 1;
    min-height: 0;
  }
  .wait {
    padding: 18px 24px;
  }
  footer {
    display: flex;
    gap: 20px;
    padding: 6px 16px;
    border-top: 1px solid var(--line);
    font-size: var(--t-12);
    color: var(--ink-3);
  }
  .end {
    margin-left: auto;
  }
  .middle {
    flex: 1;
    display: grid;
    align-content: center;
    justify-items: center;
    gap: 16px;
    min-height: 0;
    padding: 24px;
    text-align: center;
    color: var(--ink-2);
  }
  p {
    max-width: 46ch;
  }
  /* Transparent parts show as a quiet check pattern. */
  .picture {
    padding: 20px;
    background: repeating-conic-gradient(var(--raised) 0 25%, transparent 0 50%) 0 0 / 20px 20px;
  }
  img {
    max-width: 100%;
    max-height: 100%;
    min-width: 64px;
    min-height: 0;
    object-fit: contain;
    image-rendering: auto;
  }

  @media (max-width: 899px) {
    /* A phone has no room for both the server's header and a text. */
    :global(.frame:has(.open) > :is(header, .tabs)) {
      display: none;
    }
    :global(.frame .page:has(.open)) {
      padding: 0 !important;
    }
    section {
      border-width: 0 0 1px;
      border-radius: 0;
    }
    .clash {
      margin: 8px;
    }
    .file span,
    .download,
    .unsaved span {
      display: none;
    }
  }
</style>
