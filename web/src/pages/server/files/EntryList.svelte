<script lang="ts" module>
  /** Where a menu should open: at a point, or beside a box. */
  export interface Spot {
    x: number
    y: number
    w: number
    h: number
  }
  export function boxOf(element: Element): Spot {
    const { x, y, width: w, height: h } = element.getBoundingClientRect()
    return { x, y, w, h }
  }
</script>

<script lang="ts">
  import type { FileEntry } from '$lib/api'
  import { t } from '$lib/i18n'
  import { router } from '$lib/router/router.svelte'
  import { tick } from 'svelte'
  import { MediaQuery } from 'svelte/reactivity'
  import type { DropTarget } from './drop'
  import FileRow from './FileRow.svelte'
  import Glyph from './Glyph.svelte'
  import NameInput from './NameInput.svelte'
  import type { Selection } from './selection.svelte'

  /**
   * The rows of a folder. It answers mouse, finger and keyboard, and keeps only
   * the rows in sight in the document, so that ten thousand are as quick as ten.
   */
  interface Props {
    entries: readonly FileEntry[]
    selection: Selection
    write: boolean
    path: string
    href: (entry: FileEntry) => string
    /** Down to where something sticks to the top of the window and hides rows. */
    ceiling: () => number
    /** The folder something is being dragged over. */
    over: string | null
    target: (path: string) => DropTarget
    /** A new entry is being named, above the others. */
    naming: 'file' | 'dir' | null
    create: (name: string) => Promise<boolean>
    stopNaming: () => void
    renaming: string | null
    rename: (entry: FileEntry, name: string) => Promise<boolean>
    ondrag: (e: DragEvent, entry: FileEntry) => void
    ondelete: (entry: FileEntry) => void
    onup: () => void
    onmenu: (entry: FileEntry, at: Spot) => void
  }
  let {
    entries, selection, write, path, href, ceiling, over, target, naming, create, stopNaming, renaming = $bindable(), rename,
    ondrag, ondelete, onup, onmenu,
  }: Props = $props()

  const order = $derived(entries.map((e) => e.path))
  const byPath = $derived(new Map(entries.map((e) => [e.path, e])))

  // ---- the window onto the list ----

  const narrow = new MediaQuery('max-width: 719px')
  const height = $derived(narrow.current ? 60 : 44)
  const SPARE = 12
  let body: HTMLElement
  let first = $state(0)
  let last = $state(60)
  const rows = $derived(entries.slice(first, last))

  function measure() {
    const above = body.getBoundingClientRect().top
    first = Math.max(0, Math.floor(-above / height) - SPARE)
    last = Math.ceil((innerHeight - above) / height) + SPARE
  }
  $effect(() => {
    void [entries, height]
    measure()
  })

  /** Brings a row into view, whether or not it is in the document yet. */
  export function reveal(row: string) {
    const i = order.indexOf(row)
    if (i < 0) return
    const from = body.getBoundingClientRect().top + i * height
    const roof = ceiling()
    if (from < roof) scrollBy(0, from - roof)
    else if (from + height > innerHeight - 8) scrollBy(0, from + height - innerHeight + 8)
    measure()
  }

  /** Brings the keyboard to a row. */
  export async function stand(row: string) {
    reveal(row)
    await tick()
    body.querySelector<HTMLElement>(`[data-path="${CSS.escape(row)}"]`)?.focus({ preventScroll: true })
  }

  // ---- mouse and finger ----

  let pointer = $state('')
  function clicked(e: MouseEvent, entry: FileEntry) {
    const onName = (e.target as Element).closest('a')
    const touch = pointer === 'touch'
    if (touch && selection.size) selection.toggle(entry.path)
    else if (touch) return void (onName || router.go(href(entry)))
    else if (e.ctrlKey || e.metaKey) selection.toggle(entry.path)
    else if (e.shiftKey) selection.extend(order, entry.path)
    else if (onName) return // the link does its work
    else selection.only(entry.path)
    e.preventDefault()
  }

  function contextMenu(e: MouseEvent, entry: FileEntry) {
    if ((e.target as Element).closest('input')) return
    e.preventDefault()
    if (pointer === 'touch') return selection.toggle(entry.path) // a long press picks
    const row = (e.currentTarget as Element).getBoundingClientRect()
    const byKey = e.button === 0
    const place = byKey ? { x: row.x + 48, y: row.y, w: 0, h: row.height } : { x: e.clientX, y: e.clientY, w: 0, h: 0 }
    // Letting go of the button would count as a click outside and close the menu again.
    if (e.buttons) addEventListener('pointerup', () => setTimeout(onmenu, 0, entry, place), { once: true })
    else onmenu(entry, place)
  }

  // ---- keyboard ----

  let typed = ''
  let typing: ReturnType<typeof setTimeout>

  function keys(e: KeyboardEvent) {
    if (!entries.length || (e.target as Element).closest('input')) return
    const entry = selection.cursor ? byPath.get(selection.cursor) : undefined
    const from = selection.cursor ? order.indexOf(selection.cursor) : -1
    const page = Math.max(1, Math.floor(innerHeight / height) - 5)
    const to = { ArrowDown: from + 1, ArrowUp: from - 1, PageDown: from + page, PageUp: from - page, Home: 0, End: order.length }[e.key]
    if (to !== undefined && !e.altKey) {
      const next = order[Math.min(order.length - 1, Math.max(0, to))]!
      if (e.shiftKey) selection.extend(order, next)
      else if (e.ctrlKey || e.metaKey) selection.cursor = next
      else selection.only(next)
      void stand(next)
    } else if (e.key === 'a' && (e.ctrlKey || e.metaKey)) selection.all(order)
    else if (e.key === 'Escape' && selection.size) selection.clear()
    else if (e.key === 'Backspace' || (e.key === 'ArrowUp' && e.altKey)) onup()
    else if (e.key === ' ' && entry) selection.toggle(entry.path)
    else if (e.key === 'Enter' && entry) void router.go(href(entry))
    else if (e.key === 'F2' && entry && write) renaming = entry.path
    else if (e.key === 'Delete' && entry && write) ondelete(entry)
    else if (e.key.length === 1 && !e.ctrlKey && !e.metaKey && !e.altKey) {
      clearTimeout(typing)
      typing = setTimeout(() => (typed = ''), 700)
      typed += e.key.toLowerCase()
      const hit = entries.find((x) => x.name.toLowerCase().startsWith(typed))
      if (!hit) return
      selection.only(hit.path)
      void stand(hit.path)
    } else return
    e.preventDefault()
    e.stopPropagation()
  }
</script>

<svelte:window onscroll={measure} onresize={measure} />

<div class="rows" style:--row="{height}px">
  {#if naming}
    <div class="new">
      <span></span>
      <Glyph entry={{ name: '', type: naming }} />
      <span class="field"><NameInput label={t(naming === 'dir' ? 'files.new.dir' : 'files.new.file')} save={create} cancel={stopNaming} /></span>
    </div>
  {/if}
  <!-- svelte-ignore a11y_interactive_supports_focus -->
  <div
    bind:this={body}
    role="grid"
    aria-label={t('files.list', { path })}
    aria-multiselectable="true"
    aria-rowcount={entries.length}
    onkeydown={keys}
    onpointerdown={(e) => (pointer = e.pointerType)}
    style:height="{entries.length * height}px"
    style:padding-top="{first * height}px"
  >
    {#each rows as entry, i (entry.path)}
      <FileRow
        {entry}
        index={first + i + 1}
        href={href(entry)}
        picked={selection.has(entry.path)}
        picking={selection.size > 0}
        cursor={selection.cursor ? selection.cursor === entry.path : first + i === 0}
        over={over === entry.path}
        renaming={renaming === entry.path}
        rename={(name) => rename(entry, name)}
        stopRenaming={() => ((renaming = null), void stand(entry.path))}
        onpick={(range) => (range ? selection.extend(order, entry.path) : selection.toggle(entry.path))}
        onmenu={(e) => (e.stopPropagation(), onmenu(entry, boxOf(e.currentTarget as Element)))}
        onclick={(e) => clicked(e, entry)}
        ondblclick={(e) => pointer !== 'touch' && !e.ctrlKey && !e.shiftKey && router.go(href(entry))}
        oncontextmenu={(e) => contextMenu(e, entry)}
        onfocus={() => (selection.cursor = entry.path)}
        draggable={write && renaming !== entry.path && pointer !== 'touch'}
        ondragstart={(e) => ondrag(e, entry)}
        {...entry.type === 'dir' ? target(entry.path) : {}}
      />
    {/each}
  </div>
</div>

<style>
  .rows {
    border: 1px solid var(--line);
    border-top: 0;
    border-radius: 0 0 var(--r-panel) var(--r-panel);
    background: var(--surface);
    overflow: clip;
  }
  .rows:has([role='grid']:empty) {
    border: 0;
  }
  .rows :global(.row:last-child) {
    border-bottom: 0;
  }
  .new {
    display: grid;
    grid-template-columns: var(--files);
    align-items: center;
    gap: 0 12px;
    height: var(--row);
    padding: 0 8px 0 14px;
    border-bottom: 1px solid var(--line);
  }
  .field {
    grid-column: 3 / -1;
    display: flex;
  }
  @media (max-width: 719px) {
    .new {
      padding: 0 4px 0 12px;
    }
  }
</style>
