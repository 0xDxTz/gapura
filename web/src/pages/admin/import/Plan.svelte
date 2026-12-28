<script lang="ts">
  import ShieldCheck from '@lucide/svelte/icons/shield-check'
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert'
  import { api, type Import, type ImportServer, type Node, type TemplateSummary } from '$lib/api'
  import { Form } from '$lib/form.svelte'
  import { fmt, i18n, t } from '$lib/i18n'
  import { freeMemory } from '$lib/server/limits'
  import Button from '$ui/Button.svelte'
  import Checkbox from '$ui/Checkbox.svelte'
  import EmptyState from '$ui/EmptyState.svelte'
  import FormError from '$ui/FormError.svelte'
  import Notice from '$ui/Notice.svelte'
  import Rows from '$ui/Rows.svelte'
  import Select from '$ui/Select.svelte'
  import { untrack } from 'svelte'

  /** What was found on the other panel, to choose from. Nothing has happened yet. */
  let { job, onstarted }: { job: Import; onstarted: () => unknown } = $props()

  interface Choice {
    on: boolean
    template: string
    node: string
    files: boolean
  }
  /** What an earlier import already brought here cannot come twice. */
  const open = (s: ImportServer) => s.state !== 'done'

  let choices = $state<Record<string, Choice>>(
    untrack(() => Object.fromEntries(job.servers.map((s) => [s.source_id, { on: open(s) && !!s.template_id, template: s.template_id, node: '', files: job.can_files }]))),
  )
  /** People ticked by hand; owners of chosen servers come along in any case. */
  let people = $state<Record<string, boolean>>(untrack(() => Object.fromEntries(job.users.map((u) => [u.source_id, u.state === 'new']))))

  let templates = $state.raw<TemplateSummary[]>([])
  let nodes = $state.raw<Node[]>([])
  // Without them the proposals and "automatic" still work.
  void api.templates.list().then((list) => (templates = list), () => {})
  void api.nodes.list().then((list) => (nodes = list.filter((n) => n.online)), () => {})

  const available = $derived(job.servers.filter(open))
  const chosen = $derived(available.filter((s) => choices[s.source_id]!.on))
  const owners = $derived(new Set(chosen.map((s) => s.owner)))
  const newcomers = $derived(job.users.filter((u) => u.state === 'new'))
  const known = $derived(job.users.filter((u) => u.state !== 'new'))
  const coming = $derived(newcomers.filter((u) => people[u.source_id] || owners.has(u.username)))
  const memory = $derived(chosen.reduce((n, s) => n + Math.max(0, s.memory_mb), 0))
  const free = $derived(nodes.reduce((n, node) => n + freeMemory(node), 0))
  const short = $derived(nodes.length > 0 && memory > free)

  const all = $derived(chosen.length === available.length)
  const setAll = (change: Partial<Choice>) => available.forEach((s) => Object.assign(choices[s.source_id]!, change))
  const same = <K extends keyof Choice>(key: K) => {
    const values = new Set(chosen.map((s) => choices[s.source_id]![key]))
    return values.size === 1 ? [...values][0] : undefined
  }

  /** The proposal may be the old egg, converted: then it is in no list yet. */
  const optionsFor = (s: ImportServer) => [
    // An egg that could not be converted leaves the choice to a person.
    ...(!s.template_id ? [{ value: '', label: t('import.template.choose') }] : []),
    ...(!s.template_id || templates.some((x) => x.id === s.template_id)
      ? []
      : [{ value: s.template_id, label: s.converted ? t('import.converted', { name: s.template_name }) : s.template_name }]),
    ...templates.map((x) => ({ value: x.id, label: x.name === x.game ? x.name : `${x.game}: ${x.name}` })).sort((a, b) => a.label.localeCompare(b.label)),
  ]
  const nodeOptions = $derived([{ value: '', label: t('create.automatic') }, ...nodes.map((n) => ({ value: n.id, label: n.name }))])

  const form = new Form()
  const start = form.submit(async () => {
    await api.imports.run(job.id, {
      users: coming.map((u) => u.source_id),
      servers: chosen.map((s) => {
        const c = choices[s.source_id]!
        return { source_id: s.source_id, template_id: c.template === s.template_id ? undefined : c.template, node_id: c.node || undefined, files: c.files }
      }),
    })
    await onstarted()
  })
</script>

<form novalidate onsubmit={start}>
  <Notice icon={ShieldCheck} title={t('import.nothing')}>
    <ul class="notes">
      {#each job.warnings as warning (warning)}<li>{i18n.server(warning)}</li>{/each}
    </ul>
  </Notice>

  <section>
    <div class="head">
      <h2>{t('home.title')} <span class="num">{fmt.count(chosen.length)}/{fmt.count(available.length)}</span></h2>
      {#if available.length > 1}
        <div class="bulk">
          <Checkbox label={t('import.all')} indeterminate={!all && chosen.length > 0} bind:checked={() => all, (on) => setAll({ on })} />
          {#if job.can_files}
            <Checkbox
              label={t('import.files.all')}
              indeterminate={same('files') === undefined && chosen.length > 0}
              bind:checked={() => same('files') === true, (files) => setAll({ files })}
            />
          {/if}
          {#if nodes.length > 1}
            <Select
              inline
              aria-label={t('import.node.all')}
              bind:value={() => (same('node') ?? '*') as string, (node) => node !== '*' && setAll({ node })}
              options={[...(same('node') === undefined ? [{ value: '*', label: t('import.node.mixed') }] : []), ...nodeOptions.map((o) => ({ ...o, label: t('import.node.on', { node: o.label }) }))]}
            />
          {/if}
        </div>
      {/if}
    </div>
    {#if !job.servers.length}
      <EmptyState text={t('import.no_servers')} />
    {:else}
      <Rows label={t('home.title')} rows={job.servers} rowKey={(s) => s.source_id}>
        {#snippet row(s)}
          {const c = $derived(choices[s.source_id]!)}
          <article class={{ off: !c.on }}>
            <div class="tick"><Checkbox bare label={s.name} bind:checked={c.on} disabled={!open(s)} /></div>
            <div class="name">
              <h3 class="clip">{s.name}</h3>
              <p>
                <span>{s.owner}</span><span>{s.egg}</span>
                <span class="num">{s.memory_mb > 0 ? fmt.megabytes(s.memory_mb) : t('limits.none')}</span>
                {#if s.running}<span class="live">{t('state.running')}</span>{/if}
              </p>
            </div>
            {#if open(s)}
              <div class="set">
                <Select aria-label={t('import.template.for', { name: s.name })} bind:value={c.template} options={optionsFor(s)} disabled={!c.on} />
                {#if nodes.length > 1}
                  <Select aria-label={t('import.node.for', { name: s.name })} bind:value={c.node} options={nodeOptions} disabled={!c.on} />
                {/if}
                {#if job.can_files}<Checkbox label={t('tab.files')} bind:checked={c.files} disabled={!c.on} />{/if}
              </div>
            {/if}
            {#if form.fields[`servers.${s.source_id}`]}<p class="error" role="alert">{form.fields[`servers.${s.source_id}`]}</p>{/if}
            {#if s.warnings.length && (c.on || !open(s))}
              <ul class="warnings">
                {#each s.warnings as warning (warning)}<li><TriangleAlert size={14} />{i18n.server(warning)}</li>{/each}
              </ul>
            {/if}
          </article>
        {/snippet}
      </Rows>
    {/if}
  </section>

  {#if job.users.length}
    <section>
      <div class="head"><h2>{t('nav.users')} <span class="num">{fmt.count(coming.length)}/{fmt.count(newcomers.length)}</span></h2></div>
      {#if newcomers.length}
        <div class="people">
          {#each newcomers as u (u.source_id)}
            {const owner = $derived(owners.has(u.username))}
            <Checkbox
              label={u.username}
              hint={owner ? t('import.owner', { email: u.email }) : u.email}
              disabled={owner}
              bind:checked={() => owner || people[u.source_id]!, (on) => (people[u.source_id] = on)}
            />
          {/each}
        </div>
      {/if}
      {#if known.length}<p class="known">{t('import.known', { names: known.map((u) => u.username).join(', ') })}</p>{/if}
    </section>
  {/if}

  <footer>
    <FormError message={form.message || (Object.keys(form.fields).length ? t('create.check') : '')} />
    <div>
      <p class="num">
        <b>{t('import.count', { n: chosen.length })}</b>, {t('import.people', { n: coming.length })}, {t('import.memory', { size: fmt.megabytes(memory) })}
        {#if short}<span class="warn">{t('import.short', { free: fmt.megabytes(free) })}</span>{/if}
      </p>
      <Button type="submit" variant="primary" busy={form.busy} disabled={!chosen.length && !coming.length}>{t('import.start')}</Button>
    </div>
  </footer>
</form>

<style>
  form {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 32px;
  }
  .notes {
    display: grid;
    gap: 4px;
    margin-top: 6px;
  }
  .notes li,
  .known {
    font-size: var(--t-13);
  }
  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 6px 24px;
    min-height: 36px;
    margin-bottom: 8px;
  }
  h2 {
    font-size: var(--t-16);
    font-weight: 650;
  }
  h2 span {
    margin-left: 6px;
    font-weight: 500;
    font-size: var(--t-14);
    color: var(--ink-3);
  }
  .bulk {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px 20px;
  }
  article {
    display: grid;
    grid-template-columns: 18px minmax(0, 1fr) minmax(0, 1.35fr);
    align-items: center;
    gap: 8px 16px;
    padding: 14px 18px;
  }
  .tick {
    display: grid;
    align-items: center;
  }
  h3 {
    font-size: var(--t-16);
    font-weight: 600;
    letter-spacing: -0.01em;
  }
  .name p {
    display: flex;
    flex-wrap: wrap;
    gap: 0 14px;
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  .live {
    color: var(--ok);
  }
  .off .name {
    opacity: 0.6;
  }
  .set {
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .set > :global(div) {
    flex: 1 1 0;
    min-width: 0;
  }
  .error {
    grid-column: 2 / -1;
    font-size: var(--t-13);
    color: var(--bad);
  }
  .warnings {
    grid-column: 2 / -1;
    display: grid;
    gap: 3px;
  }
  .warnings li {
    display: grid;
    grid-template-columns: 14px 1fr;
    gap: 8px;
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  .warnings :global(svg) {
    margin-top: 3px;
    color: var(--warn);
  }
  .people {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(230px, 1fr));
    gap: 8px 24px;
    padding: 16px 18px;
    border: 1px solid var(--line);
    border-radius: var(--r-panel);
    background: var(--surface);
  }
  .known {
    margin-top: 10px;
    color: var(--ink-2);
  }
  footer {
    position: sticky;
    bottom: 0;
    z-index: 2;
    display: grid;
    gap: 10px;
    margin-inline: calc(var(--gutter) * -1);
    padding: 12px var(--gutter) calc(12px + env(safe-area-inset-bottom));
    border-top: 1px solid var(--line);
    background: var(--bg);
  }
  footer div {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 10px 24px;
  }
  footer p {
    color: var(--ink-2);
  }
  footer b {
    font-weight: 600;
    color: var(--ink);
  }
  .warn {
    display: block;
    font-size: var(--t-13);
    color: var(--warn);
  }
  @media (max-width: 899px) {
    article {
      grid-template-columns: 18px minmax(0, 1fr);
      padding: 14px 16px;
    }
    .set {
      grid-column: 2;
      flex-wrap: wrap;
    }
    .set > :global(div) {
      flex: 1 1 180px;
    }
    footer div > :global(button) {
      width: 100%;
    }
  }
</style>
