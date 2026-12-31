<script lang="ts">
  import Archive from '@lucide/svelte/icons/archive'
  import ArchiveRestore from '@lucide/svelte/icons/archive-restore'
  import Blocks from '@lucide/svelte/icons/blocks'
  import CalendarClock from '@lucide/svelte/icons/calendar-clock'
  import ChevronDown from '@lucide/svelte/icons/chevron-down'
  import Database from '@lucide/svelte/icons/database'
  import FileText from '@lucide/svelte/icons/file-text'
  import FolderSync from '@lucide/svelte/icons/folder-sync'
  import HardDrive from '@lucide/svelte/icons/hard-drive'
  import KeyRound from '@lucide/svelte/icons/key-round'
  import Power from '@lucide/svelte/icons/power'
  import Puzzle from '@lucide/svelte/icons/puzzle'
  import ServerIcon from '@lucide/svelte/icons/server'
  import SlidersHorizontal from '@lucide/svelte/icons/sliders-horizontal'
  import Terminal from '@lucide/svelte/icons/terminal'
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert'
  import Truck from '@lucide/svelte/icons/truck'
  import User from '@lucide/svelte/icons/user'
  import UsersRound from '@lucide/svelte/icons/users-round'
  import Waypoints from '@lucide/svelte/icons/waypoints'
  import Webhook from '@lucide/svelte/icons/webhook'
  import { details, fold, groupOf, isBad, sentence, sentenceForMany, type EventGroup, type Line } from '$lib/activity'
  import { ApiError, type Activity, type Page } from '$lib/api'
  import { fmt, i18n, t } from '$lib/i18n'
  import { events } from '$lib/live/events.svelte'
  import { now } from '$lib/live/now.svelte'
  import { href, router } from '$lib/router/router.svelte'
  import { toasts } from '$lib/toasts.svelte'
  import Button from '$ui/Button.svelte'
  import EmptyState from '$ui/EmptyState.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import type { Icon } from '$ui/icon'
  import Segmented from '$ui/Segmented.svelte'
  import Select from '$ui/Select.svelte'
  import Skeleton from '$ui/Skeleton.svelte'

  /** What happened, newest first, by day. The filter lives in the address as `show`. */
  interface Props {
    load: (query: { cursor?: string; limit?: number; event?: string }) => Promise<Page<Activity>>
    /** The kinds one can filter by; see SERVER_GROUPS and ALL_GROUPS. */
    groups: readonly EventGroup[]
    /** Name the server of each entry, for lists about more than one. */
    named?: boolean
  }
  let { load, groups, named = false }: Props = $props()

  const PAGE = 50
  /** Nobody announces new entries, so we look now and then. */
  const EVERY = 15_000

  const ICONS: Record<EventGroup, Icon> = {
    server: ServerIcon, file: FileText, sftp: FolderSync, backup: Archive, schedule: CalendarClock, member: UsersRound,
    auth: KeyRound, account: User, user: User, node: HardDrive, webhook: Webhook, template: Blocks, addon: Puzzle, database: Database,
    database_host: Database, backup_storage: Archive, import: Truck, relay: Waypoints,
  }

  /** Where the group alone says too little. */
  const EVENT_ICONS: Record<string, Icon> = { 'server.power': Power, 'server.command': Terminal, 'server.settings': SlidersHorizontal, 'backup.restored': ArchiveRestore }

  const shown = $derived(groups.find((g) => g === router.query.get('show')) ?? 'all')
  const options = $derived([
    { value: 'all' as const, label: t('activity.group.all') },
    ...groups.map((g) => ({ value: g, label: t(`activity.group.${g}`) })),
  ])
  const filter = (v: EventGroup | 'all') => router.setQuery({ show: v === 'all' ? undefined : v })

  let items = $state.raw<Activity[] | null>(null)
  let next = $state<string>()
  let error = $state('')
  let older = $state(false)
  let open = $state.raw(new Set<string>())
  let turn = 0

  const query = () => ({ limit: PAGE, event: shown === 'all' ? undefined : `${shown}.` })

  async function start() {
    const mine = ++turn
    try {
      const page = await load(query())
      if (mine !== turn) return
      items = page.items
      next = page.next_cursor
      error = ''
    } catch (e) {
      if (mine === turn) error = e instanceof ApiError ? e.message : t('error.internal')
    }
  }

  /** Puts what is new on top and leaves the rest alone. */
  async function refresh() {
    if (!items || document.hidden) return
    const mine = turn
    try {
      const page = await load(query())
      if (mine !== turn || !items) return
      const known = new Set(items.map((a) => a.id))
      const fresh = page.items.filter((a) => !known.has(a.id))
      // More than a page went by: the part in between is unknown, so begin again.
      if (fresh.length === page.items.length && page.next_cursor) return void start()
      if (fresh.length) items = [...fresh, ...items]
    } catch {
      // The connection bar already says so; the next round tries again.
    }
  }

  async function more() {
    const mine = turn
    older = true
    try {
      const page = await load({ ...query(), cursor: next })
      if (mine !== turn) return
      items = [...(items ?? []), ...page.items]
      next = page.next_cursor
    } catch (e) {
      toasts.error(e instanceof ApiError ? e.message : t('error.internal'))
    } finally {
      older = false
    }
  }

  $effect(() => {
    void shown
    items = null
    void start()
    const timer = setInterval(refresh, EVERY)
    const off = events.onResync(refresh)
    return () => {
      clearInterval(timer)
      off()
    }
  })

  const day = (at: string | number) => new Date(at).toDateString()
  const days = $derived.by(() => {
    const today = day(now.at)
    const yesterday = day(now.at - 86_400_000)
    const year = new Date(now.at).getFullYear()
    const name = (at: Date) =>
      new Intl.DateTimeFormat(i18n.locale, { weekday: 'long', day: 'numeric', month: 'long', year: at.getFullYear() === year ? undefined : 'numeric' }).format(at)
    return [...Map.groupBy(items ?? [], (a) => day(a.at))].map(([key, entries]) => ({
      key,
      title: key === today ? t('activity.day.today') : key === yesterday ? t('activity.day.yesterday') : name(new Date(key)),
      lines: fold(entries),
    }))
  })

  function toggle(id: string) {
    const copy = new Set(open)
    if (!copy.delete(id)) copy.add(id)
    open = copy
  }
</script>

{#snippet row(line: Line)}
  {const first = $derived(line.entries[0]!)}
  {const bad = $derived(isBad(first))}
  {const Glyph = $derived(bad ? TriangleAlert : (EVENT_ICONS[first.event] ?? ICONS[groupOf(first.event)] ?? ServerIcon))}
  {const parts = $derived(line.entries.length > 1 ? sentenceForMany(first, line.entries.length) : sentence(first))}
  {const expanded = $derived(open.has(line.id))}
  <li class={{ bad }}>
    <button type="button" aria-expanded={expanded} onclick={() => toggle(line.id)}>
      <Glyph size={17} strokeWidth={1.9} />
      <span class="words">
        {#each parts as part, i (i)}{#if part.kind === 'code'}<span class="mono code">{part.text}</span>{:else if part.kind}<b>{part.text}</b>{:else}{part.text}{/if}{/each}
        {#if named && first.server_name}<span class="where">{first.server_name}</span>{/if}
      </span>
      <time class="num" datetime={first.at} title={fmt.dateTime(first.at)}>{fmt.clock(first.at).slice(0, 5)}</time>
      <ChevronDown size={16} />
    </button>
    {#if expanded}
      <div class="details">
        {#if line.entries.length > 1}
          <ul class="mono">
            {#each line.entries as entry (entry.id)}<li><span>{entry.data?.path}</span><time class="num">{fmt.clock(entry.at)}</time></li>{/each}
          </ul>
        {:else}
          <dl>
            {#each details(first) as detail (detail.label)}
              <dt>{detail.label}</dt>
              <dd class={{ mono: detail.code }}>{#each detail.values as value, i (i)}<span>{value}</span>{/each}</dd>
            {/each}
          </dl>
          {#if named && first.server_id && first.event !== 'server.delete'}
            <a href={href('server.console', { id: first.server_id })}>{first.server_name}</a>
          {/if}
        {/if}
      </div>
    {/if}
  </li>
{/snippet}

<div class="tools">
  {#if groups.length > 8}
    <Select inline aria-label={t('activity.filter')} bind:value={() => shown, filter} {options} />
  {:else}
    <Segmented label={t('activity.filter')} value={shown} onchange={filter} {options} />
  {/if}
</div>

{#if error && !items}
  <ErrorState message={error} retry={start} />
{:else if !items}
  <Skeleton height={47} count={9} gap={1} />
{:else if !items.length}
  <EmptyState text={t(shown === 'all' ? 'activity.empty' : 'activity.empty.filter')} />
{:else}
  {#each days as { key, title, lines } (key)}
    <section>
      <h2>{title}</h2>
      <ol>{#each lines as line (line.id)}{@render row(line)}{/each}</ol>
    </section>
  {/each}
  <footer>
    {#if next}<Button onclick={more} busy={older}>{t('activity.more')}</Button>{:else}<p>{t('activity.end')}</p>{/if}
  </footer>
{/if}

<style>
  .tools {
    display: flex;
    min-width: 0;
    margin-bottom: 20px;
  }
  section + section {
    margin-top: 28px;
  }
  h2 {
    padding-bottom: 8px;
    font-size: var(--t-14);
    font-weight: 650;
  }
  ol {
    border: 1px solid var(--line);
    border-radius: var(--r-panel);
    background: var(--surface);
    overflow: hidden;
  }
  ol > li + li {
    border-top: 1px solid var(--line);
  }
  button {
    display: grid;
    grid-template-columns: 17px minmax(0, 1fr) auto 16px;
    align-items: baseline;
    gap: 14px;
    width: 100%;
    min-height: 46px;
    padding: 11px 14px 11px 16px;
    text-align: left;
    color: var(--ink-2);
    transition: background-color var(--quick);
  }
  button > :global(svg) {
    align-self: center;
    color: var(--ink-3);
  }
  button > :global(svg:last-child) {
    transition: rotate var(--calm) var(--ease);
  }
  [aria-expanded='true'] > :global(svg:last-child) {
    rotate: 180deg;
  }
  @media (hover: hover) {
    button:hover {
      background: var(--raised);
    }
  }
  button:focus-visible {
    outline-offset: -2px;
  }
  .words {
    overflow-wrap: anywhere;
  }
  b {
    font-weight: 600;
    color: var(--ink);
  }
  .code {
    color: var(--ink);
  }
  .bad button > :global(svg:first-child) {
    color: var(--bad);
  }
  .where {
    margin-left: 8px;
    color: var(--ink-3);
    white-space: nowrap;
  }
  time {
    font-size: var(--t-13);
    color: var(--ink-3);
  }
  .details {
    padding: 2px 16px 18px 47px;
    font-size: var(--t-13);
  }
  dl {
    display: grid;
    grid-template-columns: max-content minmax(0, 1fr);
    gap: 6px 20px;
  }
  dt {
    color: var(--ink-3);
  }
  dd {
    display: grid;
    overflow-wrap: anywhere;
    white-space: pre-wrap;
  }
  .details ul {
    max-height: 320px;
    overflow: auto;
  }
  .details ul li {
    display: flex;
    justify-content: space-between;
    gap: 16px;
    padding: 2px 0;
    overflow-wrap: anywhere;
  }
  .details a {
    display: inline-block;
    margin-top: 12px;
    font-weight: 600;
  }
  footer {
    display: grid;
    justify-items: center;
    margin-top: 24px;
    color: var(--ink-3);
    font-size: var(--t-13);
  }
  @media (max-width: 599px) {
    button {
      gap: 11px;
      padding: 11px 12px;
    }
    .details {
      padding: 2px 14px 16px 40px;
    }
    dl {
      grid-template-columns: 1fr;
      gap: 0;
    }
    dd {
      margin-bottom: 8px;
    }
  }
</style>
