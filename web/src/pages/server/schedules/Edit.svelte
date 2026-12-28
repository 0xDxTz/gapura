<script lang="ts">
  import ChevronLeft from '@lucide/svelte/icons/chevron-left'
  import { api, ApiError, type SaveScheduleRequest } from '$lib/api'
  import { Form } from '$lib/form.svelte'
  import { fmt, i18n, t } from '$lib/i18n'
  import { now } from '$lib/live/now.svelte'
  import { useServer } from '$lib/live/server.svelte'
  import { href, router } from '$lib/router/router.svelte'
  import { toasts } from '$lib/toasts.svelte'
  import Checkbox from '$ui/Checkbox.svelte'
  import EmptyState from '$ui/EmptyState.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import Field from '$ui/Field.svelte'
  import Panel from '$ui/Panel.svelte'
  import SaveBar from '$ui/SaveBar.svelte'
  import Skeleton from '$ui/Skeleton.svelte'
  import TextInput from '$ui/TextInput.svelte'
  import { parse, upcoming } from './cron'
  import { describe } from './describe'
  import StepList, { draft, type Draft } from './StepList.svelte'
  import When from './When.svelte'

  let { schedule }: { schedule: string } = $props()

  const server = useServer()
  const { id } = server
  const live = $derived(server.live!)
  const back = href('server.schedules', { id })
  // svelte-ignore state_referenced_locally
  const fresh = schedule === 'new'
  const here = Intl.DateTimeFormat().resolvedOptions().timeZone

  type Fields = Omit<SaveScheduleRequest, 'steps'> & { steps: Draft[] }
  let fields = $state.raw<Fields | null>(null)
  let saved = ''
  let error = $state('')
  const form = new Form()

  const request = (f: Fields): SaveScheduleRequest => ({
    ...f,
    steps: f.steps.map(({ action, payload, delay_seconds }) => ({ action, payload, delay_seconds })),
  })
  const dirty = $derived(!!fields && JSON.stringify(request(fields)) !== saved)

  /** A good first guess for what most people come here for. */
  function starter(from: string | null): SaveScheduleRequest {
    const base = { cron: '0 4 * * *', timezone: here, enabled: true, only_online: false }
    if (from === 'backup') return { ...base, name: t('schedules.from.backup'), steps: [{ action: 'backup', payload: '7', delay_seconds: 0 }] }
    if (from !== 'restart') return { ...base, name: '', steps: [{ action: live.can('console.write') ? 'command' : live.can('power') ? 'power' : 'backup', payload: live.can('console.write') ? '' : live.can('power') ? 'restart' : '7', delay_seconds: 0 }] }
    // Only for games whose way to talk to players we know.
    const warn = server.detail?.template.category === 'minecraft' && live.can('console.write')
    return {
      ...base,
      cron: '0 5 * * *',
      only_online: true,
      name: t('schedules.from.restart'),
      steps: [
        ...(warn ? [{ action: 'command', payload: t('schedules.warning'), delay_seconds: 0 }] : []),
        { action: 'power', payload: 'restart', delay_seconds: warn ? 60 : 0 },
      ],
    }
  }

  function begin(s: SaveScheduleRequest) {
    const { name, cron, timezone, enabled, only_online, steps } = s
    fields = { name, cron, timezone, enabled, only_online, steps: steps.map(draft) }
    saved = JSON.stringify(request(fields))
  }

  async function load() {
    error = ''
    try {
      const found = (await api.schedules.list(id)).find((s) => s.id === schedule)
      if (!found) return void router.go(back, { replace: true })
      begin(found)
    } catch (e) {
      error = e instanceof ApiError ? e.message : t('error.internal')
    }
  }
  let begun = false
  $effect(() => {
    // A starter depends on the game, which is only known with the details.
    if (begun || !server.detail) return
    begun = true
    if (fresh) begin(starter(router.query.get('from')))
    else void load()
  })

  const set = (change: Partial<Fields>) => (fields = { ...fields!, ...change })

  const save = form.submit(async () => {
    const wanted = request(fields!)
    if (fresh) await api.schedules.create(id, wanted)
    else await api.schedules.update(id, schedule, wanted)
    saved = JSON.stringify(wanted)
    set({}) // compares again: nothing is dirty now
    toasts.ok(t(fresh ? 'schedules.created' : 'schedules.saved'))
    setTimeout(() => void router.go(back))
  })

  const sentence = $derived(fields && describe(fields.cron))
  const runs = $derived.by(() => {
    const cron = fields && parse(fields.cron)
    if (!cron) return null
    void now.at
    try {
      return upcoming(cron, fields!.timezone, 5)
    } catch {
      return null // a zone this browser does not know
    }
  })
  const format = (at: Date, zone: string, options: Intl.DateTimeFormatOptions) => new Intl.DateTimeFormat(i18n.locale, { timeZone: zone, ...options }).format(at)
  /** Further away a relative time is only the date again. */
  const WEEK = 7 * 86_400_000
  const DATE = { weekday: 'short', day: 'numeric', month: 'short' } as const
  const TIME = { hour: '2-digit', minute: '2-digit', hourCycle: 'h23' } as const
</script>

{#if !live.can('schedules.write')}
  <EmptyState text={t('server.denied')} />
{:else if error}
  <ErrorState message={error} retry={load} />
{:else if !fields}
  <Skeleton height={180} count={3} gap={20} />
{:else}
  <header>
    <a href={back}><ChevronLeft size={16} />{t('schedules.back')}</a>
    <h2>{fresh ? t('schedules.new') : fields.name || t('schedules.new')}</h2>
  </header>
  <div class="split">
    <form novalidate onsubmit={save}>
      <div class="name">
        <Field label={t('schedules.name')} error={form.fields.name}>
          <TextInput bind:value={() => fields!.name, (name) => set({ name })} maxlength={64} autocomplete="off" autofocus={fresh && !fields.name} />
        </Field>
      </div>
      <Panel title={t('schedules.when')}>
        <When bind:cron={() => fields!.cron, (cron) => set({ cron })} bind:zone={() => fields!.timezone, (timezone) => set({ timezone })} errors={form.fields} />
        <div class="online">
          <Checkbox label={t('schedules.online')} hint={t('schedules.online.hint')} bind:checked={() => fields!.only_online, (only_online) => set({ only_online })} />
          <Checkbox label={t('schedules.turn')} hint={t('schedules.turn.hint')} bind:checked={() => fields!.enabled, (enabled) => set({ enabled })} />
        </div>
      </Panel>
      <Panel title={t('schedules.steps')} text={t('schedules.steps.text')}>
        <StepList bind:steps={() => fields!.steps, (steps) => set({ steps })} server={live} errors={form.fields} onreorder={() => form.reset()} />
        {#if form.fields.steps}<p class="bad" role="alert">{form.fields.steps}</p>{/if}
      </Panel>
      <SaveBar {form} dirty={dirty} always={fresh} text={sentence ?? undefined} action={fresh ? t('schedules.create') : undefined} ondiscard={fresh ? undefined : load} />
    </form>

    <aside aria-label={t('schedules.preview')}>
      <h3>{t('schedules.preview')}</h3>
      <p class="sentence">{sentence ?? ''}{#if !sentence}<span class="mono">{fields.cron}</span>{/if}</p>
      {#if runs?.length}
        <ol class={['num', { off: !fields.enabled }]}>
          {#each runs as run (run.getTime())}
            <li>
              <b>{format(run, fields.timezone, DATE)}</b><b>{format(run, fields.timezone, TIME)}</b>
              {#if run.getTime() - now.at < WEEK}<small>{fmt.relative(run, now.at)}</small>{/if}
              {#if format(run, here, TIME) !== format(run, fields.timezone, TIME)}<small>{t('schedules.preview.yours', { time: format(run, here, TIME) })}</small>{/if}
            </li>
          {/each}
        </ol>
      {:else if runs}<p class="bad">{t('schedules.never')}</p>{/if}
      {#if !fields.enabled}<p class="note">{t('schedules.preview.off')}</p>{/if}
    </aside>
  </div>
{/if}

<style>
  header {
    margin-bottom: 20px;
  }
  a {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    margin: 0 0 4px -4px;
    font-weight: 600;
    font-size: var(--t-13);
    color: var(--ink-2);
    text-decoration: none;
  }
  a:hover {
    color: var(--ink);
  }
  h2 {
    font-size: var(--t-20);
    font-weight: 650;
    letter-spacing: -0.01em;
    overflow-wrap: anywhere;
  }
  .split {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 264px;
    align-items: start;
    gap: 40px;
  }
  form {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 20px;
  }
  form > :global(.bar) {
    margin-top: 4px;
  }
  .name {
    max-width: 420px;
  }
  .online {
    display: grid;
    gap: 8px;
    margin-top: 20px;
    padding-top: 16px;
    border-top: 1px solid var(--line);
  }
  aside {
    position: sticky;
    top: 28px;
    padding-top: 2px;
  }
  h3 {
    font-size: var(--t-13);
    font-weight: 600;
    color: var(--ink-3);
  }
  .sentence {
    margin: 4px 0 14px;
    font-size: var(--t-16);
    font-weight: 600;
  }
  ol {
    border-top: 1px solid var(--line);
  }
  li {
    display: grid;
    grid-template-columns: 1fr auto;
    gap: 0 12px;
    padding: 9px 0;
    border-bottom: 1px solid var(--line);
  }
  .off {
    opacity: 0.55;
  }
  b {
    font-weight: 600;
  }
  small {
    font-size: var(--t-13);
    color: var(--ink-3);
  }
  small + small {
    text-align: right;
  }
  .note {
    margin-top: 12px;
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  .bad {
    font-size: var(--t-13);
    color: var(--bad);
  }
  @media (max-width: 1099px) {
    .split {
      grid-template-columns: minmax(0, 1fr);
      gap: 24px;
    }
    aside {
      position: static;
      order: -1;
    }
    /* The first one tells enough when there is no room beside the form. */
    li:nth-child(n + 3) {
      display: none;
    }
  }
</style>
