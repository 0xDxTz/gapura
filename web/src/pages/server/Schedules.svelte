<script lang="ts">
  import CalendarClock from '@lucide/svelte/icons/calendar-clock'
  import CircleCheck from '@lucide/svelte/icons/circle-check'
  import CircleSlash from '@lucide/svelte/icons/circle-slash'
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import Pencil from '@lucide/svelte/icons/pencil'
  import Play from '@lucide/svelte/icons/play'
  import Plus from '@lucide/svelte/icons/plus'
  import Trash from '@lucide/svelte/icons/trash-2'
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert'
  import { api, ApiError, type Schedule } from '$lib/api'
  import { confirm } from '$lib/confirm.svelte'
  import { fmt, t } from '$lib/i18n'
  import { events } from '$lib/live/events.svelte'
  import { now } from '$lib/live/now.svelte'
  import { useServer } from '$lib/live/server.svelte'
  import { href } from '$lib/router/router.svelte'
  import { toasts } from '$lib/toasts.svelte'
  import Button from '$ui/Button.svelte'
  import EmptyState from '$ui/EmptyState.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import IconButton from '$ui/IconButton.svelte'
  import Menu from '$ui/Menu.svelte'
  import Rows from '$ui/Rows.svelte'
  import Skeleton from '$ui/Skeleton.svelte'
  import Switch from '$ui/Switch.svelte'
  import Time from '$ui/Time.svelte'
  import { describe, sameClock } from './schedules/describe'
  import Steps from './schedules/Steps.svelte'

  const server = useServer()
  const { id } = server
  const live = $derived(server.live!)
  const write = $derived(live.can('schedules.write'))
  const edit = (schedule: string, from?: string) => href('server.schedules.edit', { id, schedule }, { from })

  let list = $state.raw<Schedule[] | null>(null)
  let error = $state('')
  /** Runs asked for here, with the last_run_at they had before. */
  let running = $state.raw<Record<string, string | undefined>>({})

  async function load() {
    try {
      const fresh = await api.schedules.list(id)
      for (const s of fresh) if (s.id in running && s.last_run_at !== running[s.id]) finished(s)
      list = fresh
      error = ''
    } catch (e) {
      error = e instanceof ApiError ? e.message : t('error.internal')
    }
  }

  const waiting = $derived(Object.keys(running).length > 0)
  $effect(() => {
    void load()
    const off = events.onResync(load)
    // Results and next runs change without an event.
    const timer = setInterval(() => document.hidden || void load(), waiting ? 1500 : 20_000)
    return () => {
      off()
      clearInterval(timer)
    }
  })

  function finished(s: Schedule) {
    const { [s.id]: _, ...rest } = running
    running = rest
    const { name, last_result = '' } = s
    if (last_result === 'ok') toasts.ok(t('schedules.run.ok', { name }))
    else if (last_result === 'skipped') toasts.error(t('schedules.run.skipped', { name }))
    else toasts.error(t('schedules.run.failed', { name, error: last_result.replace(/^error: /, '') }))
  }

  const problem = (e: unknown) => toasts.error(e instanceof ApiError ? e.message : t('error.internal'))

  async function run(s: Schedule) {
    try {
      await api.schedules.run(id, s.id)
      running = { ...running, [s.id]: s.last_run_at }
    } catch (e) {
      problem(e)
    }
  }

  const put = (s: Schedule) => (list = list?.map((x) => (x.id === s.id ? s : x)) ?? null)
  async function turn(s: Schedule, enabled: boolean) {
    put({ ...s, enabled, next_run_at: undefined })
    try {
      const { name, cron, timezone, only_online, steps } = s
      put(await api.schedules.update(id, s.id, { name, cron, timezone, only_online, steps, enabled }))
    } catch (e) {
      put(s)
      problem(e)
    }
  }

  async function remove(s: Schedule) {
    const yes = await confirm({
      title: t('schedules.delete.title', { name: s.name }),
      body: t('schedules.delete.body'),
      action: t('schedules.delete'),
      danger: true,
      run: () => api.schedules.remove(id, s.id),
    })
    if (!yes) return
    list = list?.filter((x) => x.id !== s.id) ?? null
    toasts.ok(t('schedules.deleted'))
  }
</script>

{#snippet row(s: Schedule)}
  {const sentence = $derived(describe(s.cron))}
  {const failed = $derived(s.last_result?.startsWith('error'))}
  <article class={{ off: !s.enabled }}>
    <div class="what">
      <h2>{#if write}<a class="clip" href={edit(s.id)}>{s.name}</a>{:else}<span class="clip">{s.name}</span>{/if}</h2>
      <p>{#if sentence}{sentence}{:else}<span class="mono">{s.cron}</span>{/if}{#if !sameClock(s.timezone)}<span class="zone">{s.timezone}</span>{/if}</p>
      <Steps steps={s.steps} />
    </div>
    <dl class="num">
      <div>
        <dt>{t('schedules.next')}</dt>
        <dd>{#if s.id in running}<b class="busy">{t('schedules.running')}</b>{:else if s.next_run_at}<b><Time at={s.next_run_at} /></b>{:else}{t('schedules.next.off')}{/if}</dd>
      </div>
      <div>
        <dt>{t('schedules.last')}</dt>
        <dd class={['last', { failed }]} title={s.last_run_at && fmt.dateTime(s.last_run_at)}>
          {#if !s.last_run_at}{t('schedules.last.never')}
          {:else}
            {const time = $derived(now.at - Date.parse(s.last_run_at) < 10_000 ? t('schedules.last.now') : fmt.relative(s.last_run_at, now.at))}
            {#if failed}<TriangleAlert size={14} />{t('schedules.last.failed', { time })}
            {:else if s.last_result === 'skipped'}<CircleSlash size={14} />{t('schedules.last.skipped', { time })}
            {:else}<CircleCheck size={14} />{t('schedules.last.ok', { time })}{/if}
          {/if}
        </dd>
      </div>
    </dl>
    {#if write}
      <div class="actions">
        <Switch bare label={t('schedules.enabled', { name: s.name })} bind:checked={() => s.enabled, (on) => void turn(s, on)} />
        <span class="run"><IconButton icon={Play} label={t('schedules.run')} busy={s.id in running} onclick={() => run(s)} /></span>
        <Menu
          items={[
            { label: t('schedules.edit'), icon: Pencil, href: edit(s.id) },
            { label: t('schedules.run'), icon: Play, disabled: s.id in running, run: () => void run(s) },
            'line',
            { label: t('schedules.delete'), icon: Trash, danger: true, run: () => void remove(s) },
          ]}
        >
          {#snippet trigger(props)}<IconButton {...props} icon={Ellipsis} label={t('schedules.menu', { name: s.name })} />{/snippet}
        </Menu>
      </div>
    {/if}
    {#if failed}<p class="problem">{s.last_result!.replace(/^error: /, '')}</p>{/if}
  </article>
{/snippet}

{#if error && !list}
  <ErrorState message={error} retry={load} />
{:else if !list}
  <Skeleton height={96} count={3} gap={1} />
{:else if !list.length}
  <EmptyState icon={CalendarClock} text={t(write ? 'schedules.empty' : 'schedules.empty.read')}>
    {#if write}
      <div class="start">
        <Button variant="primary" href={edit('new', 'backup')}>{t('schedules.from.backup')}</Button>
        <Button href={edit('new', 'restart')}>{t('schedules.from.restart')}</Button>
        <Button href={edit('new')}>{t('schedules.from.blank')}</Button>
      </div>
    {/if}
  </EmptyState>
{:else}
  {#if write}
    <header><Button variant="primary" icon={Plus} href={edit('new')}>{t('schedules.create')}</Button></header>
  {/if}
  <Rows label={t('schedules.list')} rows={list} rowKey={(s) => s.id} {row} />
{/if}

<style>
  header {
    display: flex;
    justify-content: flex-end;
    margin-bottom: 16px;
  }
  .start {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 8px;
  }
  article {
    position: relative;
    display: grid;
    grid-template-columns: minmax(0, 1fr) 372px auto;
    align-items: center;
    gap: 4px 24px;
    padding: 15px 10px 16px 18px;
  }
  .what {
    min-width: 0;
  }
  h2 {
    display: flex;
    font-size: var(--t-16);
    font-weight: 600;
    letter-spacing: -0.01em;
  }
  a {
    color: var(--ink);
    text-decoration: none;
  }
  /* The whole row opens the schedule; the controls lie above. */
  a::after {
    content: '';
    position: absolute;
    inset: 0;
  }
  a:focus-visible {
    outline: none;
  }
  a:focus-visible::after {
    outline: 2px solid var(--gold-ink);
    outline-offset: -2px;
    border-radius: 9px;
  }
  article:has(a):hover {
    background: var(--raised);
  }
  .off h2 > *,
  .off .what p {
    color: var(--ink-2);
  }
  .zone {
    margin-left: 8px;
    font-size: var(--t-13);
    color: var(--ink-3);
  }
  dl {
    display: grid;
    grid-template-columns: 130px minmax(0, 1fr);
    gap: 20px;
    font-size: var(--t-13);
  }
  dt {
    color: var(--ink-3);
  }
  dd {
    color: var(--ink-2);
  }
  b {
    font-weight: 600;
    color: var(--ink);
  }
  .busy {
    color: var(--warn);
  }
  .last :global(svg) {
    display: inline;
    margin-right: 6px;
    vertical-align: -2px;
    color: var(--ink-3);
  }
  .failed,
  .failed :global(svg) {
    color: var(--bad);
  }
  .actions {
    position: relative;
    z-index: 1;
    display: flex;
    align-items: center;
    gap: 2px;
  }
  .run {
    margin-left: 10px;
  }
  .problem {
    grid-column: 1 / -1;
    margin-top: 6px;
    font-size: var(--t-13);
    color: var(--bad);
  }
  @media (max-width: 1099px) {
    article {
      grid-template-columns: minmax(0, 1fr) auto;
    }
    dl {
      grid-column: 1 / -1;
      grid-row: 2;
      margin-top: 8px;
    }
  }
  @media (max-width: 719px) {
    header > :global(*) {
      width: 100%;
    }
    article {
      gap: 4px 8px;
      padding: 14px 6px 14px 14px;
    }
    .actions {
      align-self: start;
      margin-top: -8px;
    }
    .run {
      display: none;
    }
    dl {
      grid-template-columns: 1fr;
      gap: 4px;
      padding-right: 10px;
    }
    dl div {
      display: flex;
      gap: 8px;
    }
    dt {
      flex: 0 0 104px;
    }
  }
</style>
