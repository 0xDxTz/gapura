<script lang="ts">
  import ArrowDown from '@lucide/svelte/icons/arrow-down'
  import type { ConsoleLine } from '$lib/api'
  import type { Change, ConsoleBuffer } from '$lib/console/buffer'
  import { parse, plain } from '$lib/console/sgr'
  import { fmt, t } from '$lib/i18n'
  import { untrack } from 'svelte'

  /**
   * The log itself. Lines are plain DOM, built by hand in batches once per frame,
   * so that selecting, copying and the browser's own search keep working. They
   * sit in blocks that the browser skips while off screen.
   */
  interface Props {
    buffer: ConsoleBuffer
    /** False while it is still unknown whether there are lines. */
    heard: boolean
    wrap: boolean
    times: boolean
    query: string
    /** Reports the search result: which match is current, and how many there are. */
    onmatches: (current: number, total: number) => void
  }
  let { buffer, heard, wrap, times, query, onmatches }: Props = $props()

  const BLOCK = 100
  const MAX_MATCHES = 1000

  let box: HTMLElement
  let body: HTMLElement
  let stuck = $state(true)
  /** Lines that arrived while the reader was looking further up. */
  let unread = $state(0)
  let empty = $state(true)

  let rows: { el: HTMLElement; text: string }[] = []
  let queue: Change[] = []
  let frame = 0

  function render(line: ConsoleLine): HTMLElement {
    const el = document.createElement('div')
    el.className = `line ${line.stream}`
    const time = document.createElement('time')
    time.textContent = `${fmt.clock(line.at)} `
    el.append(time)
    for (const run of parse(line.text)) {
      if (!run.cls) el.append(run.text)
      else {
        const span = document.createElement('span')
        span.className = run.cls
        if (run.style) span.style.cssText = run.style
        span.textContent = run.text
        el.append(span)
      }
    }
    return el
  }

  function append(el: HTMLElement) {
    let block = body.lastElementChild
    if (!block || block.childElementCount >= BLOCK) {
      block = document.createElement('div')
      block.className = 'block'
      body.append(block)
    }
    block.append(el)
  }

  function drop(count: number) {
    for (const row of rows.splice(0, count)) {
      const block = row.el.parentElement!
      row.el.remove()
      if (!block.querySelector('.line')) block.remove()
    }
  }

  function flush() {
    frame = 0
    const changes = queue
    queue = []
    let added = 0
    let dropped = 0
    const before = body.offsetHeight
    // After a long absence rebuilding is cheaper than replaying.
    if (changes.reduce((n, c) => n + c.added.length, 0) >= buffer.lines.length) {
      drop(rows.length)
      for (const line of buffer.lines) add(line)
      added = buffer.lines.length
    } else {
      for (const change of changes) {
        if (change.missed) {
          const gap = document.createElement('div')
          gap.className = 'gap'
          gap.textContent = t('console.missed', { n: change.missed })
          append(gap)
        }
        for (const line of change.added) add(line)
        added += change.added.length
        dropped += change.dropped
      }
      drop(Math.min(dropped, rows.length - buffer.lines.length))
    }
    if (stuck) toEnd()
    else {
      unread += added
      // Safari does not hold the view still when content above it goes away.
      if (dropped && !CSS.supports('overflow-anchor', 'auto')) box.scrollTop -= Math.max(0, before - body.offsetHeight)
    }
    empty = !rows.length
    if (query) find()
  }

  function add(line: ConsoleLine) {
    const el = render(line)
    rows.push({ el, text: plain(line.text).toLowerCase() })
    append(el)
  }

  function toEnd() {
    box.scrollTop = box.scrollHeight
  }

  export function latest() {
    stuck = true
    unread = 0
    toEnd()
  }

  function scrolled() {
    stuck = box.scrollHeight - box.scrollTop - box.clientHeight < 32
    if (stuck) unread = 0
  }

  $effect(() => {
    untrack(() => {
      queue.push({ added: buffer.lines, dropped: 0, missed: 0 })
      if (buffer.lines.length) flush()
      else queue = []
    })
    const off = buffer.on((change) => {
      queue.push(change)
      frame ||= requestAnimationFrame(flush)
    })
    // A keyboard sliding in, a notice appearing, a block whose real height becomes known: stay at the end.
    const resize = new ResizeObserver(() => stuck && toEnd())
    resize.observe(box)
    resize.observe(body)
    return () => {
      off()
      resize.disconnect()
      cancelAnimationFrame(frame)
      CSS.highlights?.delete('found')
      CSS.highlights?.delete('found-current')
    }
  })

  $effect(() => {
    void wrap
    void times
    if (untrack(() => stuck)) toEnd()
  })

  // ---- search ----

  let matches: { row: { el: HTMLElement; text: string }; from: number; range: Range }[] = []
  let current = -1

  function find() {
    const needle = query.toLowerCase()
    const at = matches[current]
    matches = []
    if (needle) {
      // Newest first: that is what people look for, and where the limit should not bite.
      search: for (let i = rows.length - 1; i >= 0; i--) {
        const row = rows[i]!
        for (let from = row.text.lastIndexOf(needle); from >= 0; from = from ? row.text.lastIndexOf(needle, from - 1) : -1) {
          matches.push({ row, from, range: range(row.el, from, needle.length) })
          if (matches.length >= MAX_MATCHES) break search
        }
      }
    }
    current = at ? matches.findIndex((m) => m.row === at.row && m.from === at.from) : -1
    if (current < 0 && matches.length) current = 0
    paint()
  }

  /** The DOM range of `length` characters from `from`, across colour runs and past the timestamp. */
  function range(el: HTMLElement, from: number, length: number): Range {
    const result = document.createRange()
    const walker = document.createTreeWalker(el, NodeFilter.SHOW_TEXT)
    walker.nextNode() // the timestamp
    let offset = 0
    let started = false
    while (walker.nextNode()) {
      const node = walker.currentNode as Text
      const end = offset + node.length
      if (!started && from < end) {
        result.setStart(node, from - offset)
        started = true
      }
      if (started && from + length <= end) {
        result.setEnd(node, from + length - offset)
        break
      }
      offset = end
    }
    return result
  }

  function paint() {
    onmatches(matches.length ? current + 1 : 0, matches.length)
    if (!CSS.highlights) return
    CSS.highlights.set('found', new Highlight(...matches.map((m) => m.range)))
    const focus = matches[current]
    const top = focus ? new Highlight(focus.range) : new Highlight()
    top.priority = 1
    CSS.highlights.set('found-current', top)
  }

  /** Moves to the next older (1) or newer (-1) match. */
  export function step(by: 1 | -1) {
    if (!matches.length) return
    current = (current + by + matches.length) % matches.length
    paint()
    reveal()
  }

  function reveal() {
    matches[current]?.row.el.scrollIntoView({ block: 'center' })
  }

  $effect(() => {
    void query
    const timer = setTimeout(() => {
      current = -1
      matches = []
      find()
      if (query) reveal()
    }, 80)
    return () => clearTimeout(timer)
  })
</script>

<div class="log">
  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <div class="box" bind:this={box} onscroll={scrolled} tabindex="0" role="log" aria-live="off" aria-label={t('console.log')}>
    <div class={['body', { wrap, times }]} bind:this={body}></div>
  </div>
  {#if empty}<p>{t(heard ? 'console.empty' : 'console.loading')}</p>{/if}
  {#if !stuck}
    <button type="button" onclick={latest}>
      <ArrowDown size={15} strokeWidth={2.2} />
      {unread ? t('console.unread', { n: unread }) : t('console.latest')}
    </button>
  {/if}
</div>

<style>
  .log {
    position: relative;
    flex: 1;
    min-height: 0;
  }
  .box {
    height: 100%;
    overflow: auto;
    overscroll-behavior: contain;
  }
  .box:focus-visible {
    outline-offset: -2px;
  }
  .body {
    padding: 12px 0;
    min-width: 100%;
    width: max-content;
    font: 400 var(--t-13) / 1.62 var(--mono);
    font-feature-settings: 'calt' 0;
    tab-size: 4;
  }
  .wrap {
    width: auto;
  }
  p {
    position: absolute;
    inset: 0;
    display: grid;
    place-items: center;
    color: var(--ink-3);
    pointer-events: none;
  }
  button {
    position: absolute;
    bottom: 14px;
    left: 50%;
    translate: -50% 0;
    display: flex;
    align-items: center;
    gap: 7px;
    height: 34px;
    padding: 0 14px 0 11px;
    border: 1px solid var(--line);
    border-radius: 17px;
    background: var(--surface);
    box-shadow: var(--shadow);
    font-weight: 600;
    font-size: var(--t-13);
    white-space: nowrap;
  }
  button:hover {
    border-color: var(--edge);
  }

  /* Lines are created outside Svelte, hence :global. */
  .body :global {
    .block {
      content-visibility: auto;
      contain-intrinsic-size: auto 2100px;
    }
    .line {
      padding: 0 16px;
      white-space: pre;
      min-height: 1.62em;
    }
    time {
      display: none;
      color: var(--ink-3);
    }
    /* What the panel says about the server, in the panel's own voice. */
    .sys {
      font-family: var(--sans);
      font-weight: 600;
      color: var(--ink-2);
      padding-block: 3px;
    }
    .sys time {
      font-family: var(--mono);
      font-weight: 400;
    }
    /* What people typed. */
    .in {
      color: var(--gold-ink);
    }
    .in::before {
      content: '› ';
      font-weight: 700;
    }
    /* Many games log everything to stderr: mark it, do not shout. */
    .err {
      box-shadow: inset 3px 0 color-mix(in oklab, var(--bad) 55%, transparent);
    }
    .gap {
      margin: 8px 16px;
      padding: 4px 0;
      border-block: 1px dashed var(--line);
      font-family: var(--sans);
      color: var(--ink-3);
    }

    .b {
      font-weight: 700;
    }
    .dim {
      opacity: 0.72;
    }
    .i {
      font-style: italic;
    }
    .u {
      text-decoration: underline;
    }
    .s {
      text-decoration: line-through;
    }
    .fg-0 { color: var(--ansi-black); }
    .fg-1 { color: var(--ansi-red); }
    .fg-2 { color: var(--ansi-green); }
    .fg-3 { color: var(--ansi-yellow); }
    .fg-4 { color: var(--ansi-blue); }
    .fg-5 { color: var(--ansi-magenta); }
    .fg-6 { color: var(--ansi-cyan); }
    .fg-7 { color: var(--ansi-white); }
    .fg-8 { color: var(--ansi-bright-black); }
    .fg-9 { color: var(--ansi-bright-red); }
    .fg-10 { color: var(--ansi-bright-green); }
    .fg-11 { color: var(--ansi-bright-yellow); }
    .fg-12 { color: var(--ansi-bright-blue); }
    .fg-13 { color: var(--ansi-bright-magenta); }
    .fg-14 { color: var(--ansi-bright-cyan); }
    .fg-15 { color: var(--ansi-bright-white); }
    .fg-x {
      color: light-dark(oklch(from var(--fg) min(l, 0.5) c h), oklch(from var(--fg) max(l, 0.72) c h));
    }
    /* Backgrounds become a tint: the text on them keeps its contrast. */
    [class*='bg-'] {
      border-radius: 3px;
      background: color-mix(in oklab, var(--bg-c) 22%, transparent);
    }
    .bg-0, .bg-8 { --bg-c: var(--ansi-black); }
    .bg-1, .bg-9 { --bg-c: var(--ansi-red); }
    .bg-2, .bg-10 { --bg-c: var(--ansi-green); }
    .bg-3, .bg-11 { --bg-c: var(--ansi-yellow); }
    .bg-4, .bg-12 { --bg-c: var(--ansi-blue); }
    .bg-5, .bg-13 { --bg-c: var(--ansi-magenta); }
    .bg-6, .bg-14 { --bg-c: var(--ansi-cyan); }
    .bg-7, .bg-15 { --bg-c: var(--ansi-white); }
    .bg-x { --bg-c: var(--bg); }
    .inv {
      background: var(--ink-2);
      color: var(--surface);
      border-radius: 3px;
    }
  }
  .wrap :global(.line) {
    white-space: pre-wrap;
    overflow-wrap: anywhere;
  }
  .times :global(time) {
    display: inline;
  }
  :global(::highlight(found)) {
    background-color: color-mix(in oklab, var(--gold) 34%, transparent);
  }
  :global(::highlight(found-current)) {
    background-color: var(--gold);
    color: var(--on-gold);
  }
  @media (max-width: 719px) {
    .body {
      font-size: var(--t-12);
    }
    .body :global(.line) {
      padding: 0 12px;
    }
  }
</style>
