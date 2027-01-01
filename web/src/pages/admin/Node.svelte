<script lang="ts">
  import Check from '@lucide/svelte/icons/check'
  import CloudOff from '@lucide/svelte/icons/cloud-off'
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import Hourglass from '@lucide/svelte/icons/hourglass'
  import KeyRound from '@lucide/svelte/icons/key-round'
  import LifeBuoy from '@lucide/svelte/icons/life-buoy'
  import Pencil from '@lucide/svelte/icons/pencil'
  import Trash from '@lucide/svelte/icons/trash-2'
  import X from '@lucide/svelte/icons/x'
  import { api, type NodeJoin } from '$lib/api'
  import { confirm } from '$lib/confirm.svelte'
  import { fmt, t } from '$lib/i18n'
  import { href, router } from '$lib/router/router.svelte'
  import { nodeDisk, nodeMemory } from '$lib/server/limits'
  import { toasts } from '$lib/toasts.svelte'
  import Button from '$ui/Button.svelte'
  import Copy from '$ui/Copy.svelte'
  import Dialog from '$ui/Dialog.svelte'
  import EmptyState from '$ui/EmptyState.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import IconButton from '$ui/IconButton.svelte'
  import Menu from '$ui/Menu.svelte'
  import Notice from '$ui/Notice.svelte'
  import PageHeader from '$ui/PageHeader.svelte'
  import Panel from '$ui/Panel.svelte'
  import Skeleton from '$ui/Skeleton.svelte'
  import Sparkline from '$ui/Sparkline.svelte'
  import Time from '$ui/Time.svelte'
  import Capacity from './nodes/Capacity.svelte'
  import { isolationOf, promises } from './nodes/isolation'
  import Internet from './nodes/Internet.svelte'
  import Join from './nodes/Join.svelte'
  import { nodes } from './nodes/live.svelte'
  import NodeForm from './nodes/NodeForm.svelte'
  import NodeState from './nodes/NodeState.svelte'
  import Warnings from './nodes/Warnings.svelte'
  import ServerList from './ServerList.svelte'

  let { id }: { id: string } = $props()

  $effect(() => nodes.watch())
  const node = $derived(nodes.get(id))
  const info = $derived(node?.info)
  const machine = $derived(info?.info)
  const stats = $derived(node?.stats)

  let editing = $state(false)
  let join = $state.raw<NodeJoin | null>(null)
  let reporting = $state(false)

  const back = { href: href('admin.nodes'), label: t('nav.nodes') }

  /** A new token is also how a node that never connected gets its command back. */
  async function newToken() {
    const name = info!.name
    const waiting = node!.awaited
    let made: NodeJoin | undefined
    const run = async () => {
      made = await api.nodes.rotateToken(id)
      await nodes.load()
    }
    const yes = await confirm({
      title: t(waiting ? 'nodes.token.first' : 'nodes.token.title', { name }),
      body: t(waiting ? 'nodes.token.first.text' : 'nodes.token.text'),
      action: t(waiting ? 'nodes.token.show' : 'nodes.token.replace'),
      danger: !waiting,
      run,
    })
    if (yes && made) join = made
  }

  async function remove() {
    const name = info!.name
    const yes = await confirm({
      title: t('nodes.delete.title', { name }),
      body: t('nodes.delete.text'),
      action: t('nodes.delete'),
      danger: true,
      run: () => api.nodes.remove(id),
    })
    if (!yes) return
    toasts.ok(t('nodes.deleted', { name }))
    void router.go(href('admin.nodes'))
  }
</script>

<svelte:head><title>{info?.name ?? t('nav.nodes')}</title></svelte:head>

{#snippet amount(label: string, used: number | undefined, reserved: number, total: number)}
  <div>
    <dt>{label}</dt>
    <dd>
      <b>{used === undefined ? '–' : fmt.megabytes(used)}</b>
      {#if total}<small>{t('stat.of', { max: fmt.megabytes(total) })}</small>{/if}
    </dd>
    <dd class="bar"><Capacity {label} {used} {reserved} {total} height={8} /></dd>
    <dd class={['promise', { over: total && reserved > total }]}>
      {t(total && reserved > total ? 'nodes.overbooked' : 'nodes.promised', { size: fmt.megabytes(reserved) })}
    </dd>
  </div>
{/snippet}

{#if !node || !info}
  <PageHeader title={t('nav.nodes')} {back} />
  {#if nodes.error}
    <ErrorState message={nodes.error.message} retry={() => nodes.load()} />
  {:else if nodes.list}
    <EmptyState text={t('nodes.missing')}><Button href={back.href}>{t('nodes.all')}</Button></EmptyState>
  {:else}
    <Skeleton height={140} count={3} gap={20} />
  {/if}
{:else}
  <PageHeader title={info.name} {back}>
    <div class="facts">
      <NodeState {node} />
      {#if stats}<span class="num up">{t('server.up', { time: fmt.duration(stats.uptime_seconds) })}</span>{/if}
      {#if info.local}<span>{t('nodes.local.text')}</span>{/if}
      <Copy value={info.public_host} />
    </div>
    {#snippet actions()}
      <Button icon={Pencil} onclick={() => (editing = true)}>{t('nodes.edit')}</Button>
      <Menu
        items={[
          { label: t('report.open'), icon: LifeBuoy, run: () => (reporting = true) },
          ...(info.local ? [] : [
            { label: t('nodes.token'), icon: KeyRound, run: newToken },
            'line' as const,
            {
              label: t('nodes.delete'),
              icon: Trash,
              danger: true,
              run: remove,
              disabled: info.server_count > 0,
              hint: info.server_count ? t('nodes.delete.servers', { n: info.server_count }) : undefined,
            },
          ]),
        ]}
      >
        {#snippet trigger(props)}<IconButton {...props} icon={Ellipsis} variant="plain" label={t('ui.actions')} />{/snippet}
      </Menu>
    {/snippet}
  </PageHeader>

  <div class="stack">
    {#if node.awaited}
      <Notice icon={Hourglass} tone="warn" title={t('nodes.awaited')}>
        <p>{t('nodes.awaited.text')}</p>
        {#snippet actions()}<Button variant="primary" onclick={newToken}>{t('nodes.token.show')}</Button>{/snippet}
      </Notice>
    {:else if !info.online}
      <Notice icon={CloudOff} tone="bad" title={t('nodes.gone')}>
        <p>{#if info.last_seen_at}{t('nodes.gone.seen')} <Time at={info.last_seen_at} />.{/if}{' '}{t('nodes.gone.text')}</p>
      </Notice>
    {/if}
    {#if machine}<Warnings info={machine} />{/if}

    {#if machine}
      <dl class="now num">
        <div>
          <dt>{t('stat.cpu')}</dt>
          <dd>
            <b>{stats ? fmt.percent(stats.cpu_percent) : '–'}</b>
            <small>{t('nodes.cores', { n: machine.cpu_cores })}</small>
          </dd>
          <dd class="chart"><Sparkline values={node.cpu} max={100} height={37} /></dd>
        </div>
        {@render amount(t('stat.memory'), stats?.memory_used_mb, info.reserved.memory_mb, nodeMemory(info))}
        {@render amount(t('stat.disk'), stats?.disk_used_mb, info.reserved.disk_mb, nodeDisk(info))}
      </dl>

      <div class="pair">
        <Panel title={t(`nodes.isolation.${isolationOf(machine)}`)} text={t(`nodes.isolation.${isolationOf(machine)}.text`)}>
          <ul>
            {#each promises(machine) as { kept, text } (text)}
              <li class={{ kept }}>
                {#if kept}<Check size={16} strokeWidth={2.4} />{:else}<X size={16} strokeWidth={2.4} />{/if}
                {t(text)}
              </li>
            {/each}
          </ul>
        </Panel>
        <Panel title={t('nodes.machine')}>
          <dl class="machine">
            <dt>{t('nodes.system')}</dt>
            <dd>{machine.os}, {machine.arch}</dd>
            <dt>{t('nodes.kernel')}</dt>
            <dd class="mono">{machine.kernel}</dd>
            <dt>{t('limits.cpu')}</dt>
            <dd>{machine.cpu_model}</dd>
            <dt>{t('nodes.hostname')}</dt>
            <dd class="mono">{machine.hostname}</dd>
            <dt>{t('nodes.version')}</dt>
            <dd class="mono">{machine.version}</dd>
            <dt>{t('nodes.ports')}</dt>
            <dd class="mono">{info.port_start}–{info.port_end}</dd>
            <dt>{t('nodes.added')}</dt>
            <dd>{fmt.date(info.created_at)}</dd>
          </dl>
        </Panel>
      </div>
      <Internet node={info} />
    {/if}

    {#if !node.awaited}<ServerList only={(s) => s.node_id === id} empty={t('nodes.no_servers')} owner />{/if}
  </div>

  {#if editing}<NodeForm node={info} onclose={() => (editing = false)} />{/if}
  {#if reporting}
    {#await import('$lib/server/ReportDialog.svelte') then { default: ReportDialog }}
      <ReportDialog load={() => api.nodes.report(id)} onclose={() => (reporting = false)} />
    {/await}
  {/if}
  {#if join}
    <Dialog open title={t('nodes.join.title', { name: info.name })} width={620} onclose={() => (join = null)}>
      <Join {join} />
      {#snippet actions()}<Button onclick={() => (join = null)}>{t('ui.close')}</Button>{/snippet}
    </Dialog>
  {/if}
{/if}

<style>
  .facts {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 2px 18px;
    margin-top: 2px;
    font-size: var(--t-13);
  }
  .up {
    margin-left: -10px;
  }
  .stack {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 20px;
  }
  .stack > :global(section:last-child) {
    margin-top: 12px;
  }
  .now {
    display: grid;
    grid-template-columns: repeat(3, minmax(0, 1fr));
    border: 1px solid var(--line);
    border-radius: var(--r-panel);
    background: var(--surface);
  }
  .now > div {
    padding: 18px 24px 20px;
  }
  .now > div + div {
    border-left: 1px solid var(--line);
  }
  dt,
  small {
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  .now dd {
    display: flex;
    align-items: baseline;
    gap: 8px;
  }
  .now b {
    font-size: var(--t-28);
    font-weight: 600;
    letter-spacing: -0.02em;
    line-height: 1.35;
  }
  .now .chart,
  .now .bar {
    display: block;
    margin-top: 10px;
  }
  .promise {
    margin-top: 8px;
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  .over {
    color: var(--warn);
  }
  .pair {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(380px, 100%), 1fr));
    gap: 20px;
  }
  ul {
    display: grid;
    gap: 10px;
  }
  li {
    display: grid;
    grid-template-columns: 16px 1fr;
    gap: 10px;
  }
  li :global(svg) {
    margin-top: 3px;
    color: var(--warn);
  }
  .kept :global(svg) {
    color: var(--ok);
  }
  .machine {
    display: grid;
    grid-template-columns: auto minmax(0, 1fr);
    gap: 8px 24px;
  }
  .machine dd {
    overflow-wrap: anywhere;
  }
  @media (max-width: 719px) {
    .now {
      grid-template-columns: 1fr;
    }
    .now > div {
      padding: 14px 16px 16px;
    }
    .now > div + div {
      border-left: 0;
      border-top: 1px solid var(--line);
    }
    .now b {
      font-size: var(--t-20);
    }
  }
</style>
