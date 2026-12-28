<script lang="ts">
  import ChevronLeft from '@lucide/svelte/icons/chevron-left'
  import Plus from '@lucide/svelte/icons/plus'
  import Trash from '@lucide/svelte/icons/trash-2'
  import { api, ApiError, type Template, type TemplateSummary, type Variable } from '$lib/api'
  import { confirm } from '$lib/confirm.svelte'
  import { fmt, t } from '$lib/i18n'
  import { href, router } from '$lib/router/router.svelte'
  import { categoryKey } from '$lib/server/categories'
  import Cloth from '$lib/server/Cloth.svelte'
  import { toasts } from '$lib/toasts.svelte'
  import Button from '$ui/Button.svelte'
  import EmptyState from '$ui/EmptyState.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import Fold from '$ui/Fold.svelte'
  import Linked from '$ui/Linked.svelte'
  import Panel from '$ui/Panel.svelte'
  import Skeleton from '$ui/Skeleton.svelte'
  import ServerList from './ServerList.svelte'
  import Code from './templates/Code.svelte'

  let { id }: { id: string } = $props()

  let template = $state.raw<Template | null>(null)
  let summary = $state.raw<TemplateSummary | null>(null)
  let error = $state.raw<ApiError | null>(null)

  async function load() {
    error = null
    try {
      const list = await api.templates.list()
      summary = list.find((x) => x.id === id) ?? null
      template = await api.templates.get(id)
    } catch (e) {
      if (!(e instanceof ApiError)) throw e
      error = e
    }
  }
  $effect(() => {
    void id
    template = null
    void load()
  })

  async function remove() {
    const name = summary!.name
    const yes = await confirm({
      title: t('templates.delete.title', { name }),
      body: t('templates.delete.text'),
      action: t('templates.delete'),
      danger: true,
      run: () => api.templates.remove(id),
    })
    if (!yes) return
    toasts.ok(t('templates.deleted', { name }))
    void router.go(href('admin.templates'))
  }

  const traits = (v: Variable) =>
    [v.required && t('templates.required'), v.admin_only && t('templates.admin_only'), v.reinstall && t('templates.reinstall')].filter(Boolean).join(', ')
  const protocol = (p: string) => (p === 'both' ? 'TCP + UDP' : p.toUpperCase())
</script>

<svelte:head><title>{summary?.name ?? t('nav.templates')}</title></svelte:head>

<a class="back" href={href('admin.templates')}><ChevronLeft size={16} />{t('nav.templates')}</a>

{#if !summary}
  <h1 class="sr">{t('nav.templates')}</h1>
  {#if error && error.code !== 'not_found'}
    <ErrorState message={error.message} retry={load} />
  {:else if error || template}
    <EmptyState text={t('templates.missing')}><Button href={href('admin.templates')}>{t('templates.show_all')}</Button></EmptyState>
  {:else}
    <Skeleton height={132} count={3} gap={24} />
  {/if}
{:else}
  <Cloth seed={summary.id} color={summary.color}>
    <h1>{summary.name}</h1>
    {#if summary.game !== summary.name}<p>{summary.game}</p>{/if}
    {#snippet actions()}
      {#if template}<Button icon={Plus} href={href('server.create', undefined, { template: id })}>{t('home.create')}</Button>{/if}
    {/snippet}
  </Cloth>

  <div class="stack">
    {#if error}
      <!-- An imported template that this version no longer understands can still be deleted. -->
      <ErrorState message={error.message} retry={load} />
      {#if !summary.builtin}<div><Button variant="danger" icon={Trash} onclick={remove}>{t('templates.delete')}</Button></div>{/if}
    {:else if !template}
      <Skeleton height={200} count={2} gap={20} />
    {:else}
      <div class="split">
        <div class="main">
          <p class="about">{template.description}</p>
          {#each template.notices ?? [] as notice (notice)}<p class="notice"><Linked text={notice} /></p>{/each}

          <Panel title={t('create.settings')} text={template.variables.length ? undefined : t('templates.no_settings')}>
            {#if template.variables.length}
              <ul>
                {#each template.variables as v (v.key)}
                  <li>
                    <div>
                      <b>{v.name}</b> <code>{v.key}</code>
                      {#if v.description}<p>{v.description}</p>{/if}
                      {#if traits(v)}<p class="traits">{traits(v)}</p>{/if}
                    </div>
                    <span class="mono">{v.type === 'secret' ? t('templates.secret') : (v.labels?.[v.default] ?? v.default) || '–'}</span>
                  </li>
                {/each}
              </ul>
            {/if}
          </Panel>

          <Panel title={t('templates.runs')}>
            <div class="runs">
              <div>
                <h3>{t('templates.start')}</h3>
                <Code text={template.start} />
              </div>
              <div>
                <h3>{t('templates.stop')}</h3>
                <p>
                  {template.stop.command
                    ? t('templates.stop.command', { command: template.stop.command, n: template.stop.timeout_seconds })
                    : t('templates.stop.signal', { signal: template.stop.signal ?? 'SIGTERM', n: template.stop.timeout_seconds })}
                </p>
              </div>
              {#if template.files.length}
                <div>
                  <h3>{t('templates.files')}</h3>
                  {#each template.files as file (file.path)}
                    <p><span class="mono">{file.path}</span>: {Object.keys(file.set).join(', ')}</p>
                  {/each}
                </div>
              {/if}
              <Fold title={t('templates.script')} text={t('templates.script.text')}><Code text={template.install.script} /></Fold>
            </div>
          </Panel>
        </div>

        <div class="side">
          <dl>
            <dt>{t('templates.source')}</dt>
            <dd>{t(summary.builtin ? 'templates.builtin' : 'templates.imported')}, {t(summary.verified ? 'template.verified' : 'template.unverified').toLowerCase()}</dd>
            <dt>{t('templates.category')}</dt>
            <dd>{t(categoryKey(template.category))}</dd>
            <dt>{t('templates.id')}</dt>
            <dd class="mono">{template.id}</dd>
            <dt>{t('templates.recommended')}</dt>
            <dd>
              {fmt.megabytes(template.limits.memory_mb)}, {template.limits.cpu_percent
                ? t('limits.cores.n', { n: fmt.decimal(template.limits.cpu_percent / 100) })
                : t('templates.any_cpu')}{#if template.limits.disk_mb}, {t('templates.disk', { size: fmt.megabytes(template.limits.disk_mb) })}{/if}
            </dd>
            <dt>{t('create.ports')}</dt>
            <dd>{#each template.ports as port (port.name)}<div>{port.name} <span class="mono">{port.offset ? `+${port.offset}` : port.default}</span> {protocol(port.protocol)}</div>{/each}</dd>
            {#if template.runtime?.java || template.runtime?.steamcmd || template.runtime?.wine}
              <dt>{t('templates.needs')}</dt>
              <dd>
                {[
                  template.runtime.java && (/^\d+$/.test(template.runtime.java) ? `Java ${template.runtime.java}` : 'Java'),
                  template.runtime.steamcmd && 'SteamCMD',
                  template.runtime.wine && t('templates.wine'),
                ]
                  .filter(Boolean)
                  .join(', ')}
              </dd>
            {/if}
            {#if template.author}<dt>{t('templates.author')}</dt><dd>{template.author}</dd>{/if}
            {#if template.website}<dt>{t('templates.website')}</dt><dd><Linked text={template.website} /></dd>{/if}
          </dl>
          {#if !summary.builtin}
            <div class="delete">
              <Button variant="danger" icon={Trash} onclick={remove} wide>{t('templates.delete')}</Button>
              <p>{t('templates.replace')}</p>
            </div>
          {/if}
        </div>
      </div>
      <ServerList only={(s) => s.template_id === id} empty={t('templates.no_servers')} owner />
    {/if}
  </div>
{/if}

<style>
  .back {
    display: inline-flex;
    align-items: center;
    gap: 4px;
    margin: 0 0 14px -4px;
    font-weight: 600;
    font-size: var(--t-13);
    color: var(--ink-2);
    text-decoration: none;
  }
  .back:hover {
    color: var(--ink);
  }
  h1 {
    font-size: var(--t-28);
    font-weight: 650;
    letter-spacing: -0.02em;
    line-height: 1.25;
  }
  p {
    color: var(--ink-2);
  }
  /* A long start command scrolls in its box instead of widening the page. */
  .stack,
  .main,
  .runs {
    grid-template-columns: minmax(0, 1fr);
  }
  .stack {
    display: grid;
    gap: 28px;
  }
  .split {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 264px;
    align-items: start;
    gap: 48px;
  }
  .main {
    display: grid;
    gap: 20px;
  }
  .about {
    max-width: 70ch;
    font-size: var(--t-16);
    color: var(--ink);
  }
  .notice {
    margin-top: -12px;
    max-width: 78ch;
  }
  li {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 38%);
    gap: 24px;
    padding: 12px 0;
    border-top: 1px solid var(--line);
  }
  li:first-child {
    padding-top: 0;
    border-top: 0;
  }
  li:last-child {
    padding-bottom: 0;
  }
  li > span {
    text-align: right;
    overflow-wrap: anywhere;
  }
  b {
    margin-right: 6px;
    font-weight: 600;
  }
  code {
    font: 400 var(--t-12) var(--mono);
    color: var(--ink-3);
  }
  li p {
    font-size: var(--t-13);
  }
  .traits {
    color: var(--ink-3);
  }
  .runs {
    display: grid;
    gap: 20px;
  }
  h3 {
    margin-bottom: 6px;
    font-weight: 600;
    font-size: var(--t-13);
  }
  .side {
    display: grid;
    gap: 24px;
  }
  dt {
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  dd {
    margin-bottom: 14px;
    overflow-wrap: anywhere;
  }
  .delete {
    display: grid;
    gap: 8px;
  }
  .delete p {
    font-size: var(--t-13);
  }
  @media (max-width: 999px) {
    .split {
      grid-template-columns: minmax(0, 1fr);
      gap: 28px;
    }
  }
</style>
