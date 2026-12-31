<script lang="ts">
  import Plus from '@lucide/svelte/icons/plus'
  import SearchIcon from '@lucide/svelte/icons/search'
  import ServerIcon from '@lucide/svelte/icons/server'
  import SlidersHorizontal from '@lucide/svelte/icons/sliders-horizontal'
  import { t } from '$lib/i18n'
  import { servers, type LiveServer } from '$lib/live/servers.svelte'
  import { session } from '$lib/live/session.svelte'
  import { href, router } from '$lib/router/router.svelte'
  import { search } from '$lib/search'
  import Button from '$ui/Button.svelte'
  import EmptyState from '$ui/EmptyState.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import IconButton from '$ui/IconButton.svelte'
  import Menu from '$ui/Menu.svelte'
  import PageHeader from '$ui/PageHeader.svelte'
  import Rows from '$ui/Rows.svelte'
  import Segmented from '$ui/Segmented.svelte'
  import Select from '$ui/Select.svelte'
  import Skeleton from '$ui/Skeleton.svelte'
  import Fleet from './home/Fleet.svelte'
  import ServerRow from './home/ServerRow.svelte'
  import './home/cols.css'

  type Filter = 'all' | 'running' | 'stopped' | 'attention'
  type Group = 'node' | 'game' | 'none'

  const ATTENTION = ['crashed', 'install_failed', 'unknown', 'suspended', 'closed']
  const belongs = (server: LiveServer, filter: Filter) => {
    const { phase } = server
    if (filter === 'all') return true
    if (filter === 'attention') return ATTENTION.includes(phase)
    // Unreachable is not stopped: the games there probably go on.
    // Asleep is neither running nor a problem: it comes back by itself.
    if (filter === 'stopped') return ['offline', 'sleeping', 'restoring', 'moving'].includes(phase) || (phase !== 'unknown' && phase !== 'closed' && ATTENTION.includes(phase))
    return phase === 'running' || phase === 'closed' || phase === 'starting' || phase === 'stopping'
  }

  // The address holds every choice, so a filtered list can be bookmarked and shared.
  const query = $derived(router.query.get('q') ?? '')
  const filter = $derived((router.query.get('show') as Filter) ?? 'all')
  const group = $derived((router.query.get('by') as Group) ?? 'node')

  const groupBy = (by: Group) => router.setQuery({ by: by === 'node' ? undefined : by })
  const groupings = $derived([
    { value: 'node' as const, label: t('home.group.node') },
    { value: 'game' as const, label: t('home.group.game') },
    { value: 'none' as const, label: t('home.group.none') },
  ])
  const scopes = $derived([
    { value: 'mine' as const, label: t('home.mine') },
    { value: 'all' as const, label: t('home.everyone') },
  ])

  const list = $derived(servers.list ?? [])
  const found = $derived(search(list, query, (s) => [s.info.name, s.info.address, s.info.game, s.info.node_name, s.info.owner_name]))
  const shown = $derived(found.filter((s) => belongs(s, filter)))
  const count = (f: Filter) => found.reduce((n, s) => n + (belongs(s, f) ? 1 : 0), 0)

  const groups = $derived.by(() => {
    if (group === 'none') return [{ name: '', rows: shown }]
    const by = Map.groupBy(shown, (s) => (group === 'node' ? s.info.node_name : s.info.game))
    // A node that is away goes last: nothing there can be acted on.
    const away = (rows: LiveServer[]) => Number(rows.every((s) => s.phase === 'unknown'))
    return [...by]
      .map(([name, rows]) => ({ name, rows }))
      .sort((a, b) => away(a.rows) - away(b.rows) || a.name.localeCompare(b.name))
  })
  const manyNodes = $derived(new Set(list.map((s) => s.info.node_id)).size > 1)
  const titled = $derived(group === 'game' || (group === 'node' && manyNodes))
</script>

<PageHeader title={t('home.title')}>
  {#if session.admin && (list.length || !servers.list)}<Fleet />{/if}
  {#snippet actions()}
    {#if session.canCreate && list.length}
      <Button variant="primary" icon={Plus} href={href('server.create')}>{t('home.create')}</Button>
    {/if}
  {/snippet}
</PageHeader>

{#if servers.error && !servers.list}
  <ErrorState message={servers.error.message} retry={() => servers.load()} />
{:else if !servers.list}
  <Skeleton height={72} count={6} gap={1} />
{:else if !list.length}
  <EmptyState icon={ServerIcon} text={t(session.canCreate ? 'home.empty.create' : 'home.empty')}>
    {#if session.canCreate}
      <div class="ways">
        <Button variant="primary" icon={Plus} href={href('server.create')}>{t('home.create')}</Button>
        {#if session.admin}<Button href={href('admin.import')}>{t('home.import')}</Button>{/if}
      </div>
    {/if}
  </EmptyState>
{:else}
  <div class="tools">
    <div class="search">
      <SearchIcon size={16} />
      <input
        class="control"
        type="search"
        aria-label={t('home.search')}
        placeholder={t('home.search')}
        value={query}
        oninput={(e) => router.setQuery({ q: e.currentTarget.value || undefined })}
      />
    </div>
    <div class="filter"><Segmented
      label={t('home.filter')}
      value={filter}
      onchange={(v) => router.setQuery({ show: v === 'all' ? undefined : v })}
      options={[
        { value: 'all', label: t('home.all'), count: count('all') },
        { value: 'running', label: t('home.running'), count: count('running') },
        { value: 'stopped', label: t('home.stopped'), count: count('stopped') },
        { value: 'attention', label: t('home.attention'), count: count('attention') },
      ]}
    /></div>
    <div class="more">
      <Menu
        items={[
          ...groupings.map(({ value, label }) => ({ label, checked: group === value, run: () => groupBy(value) })),
          session.admin && 'line',
          ...(session.admin ? scopes : []).map(({ value, label }) => ({
            label,
            checked: servers.all === (value === 'all'),
            run: () => void servers.load(value === 'all'),
          })),
        ]}
      >
        {#snippet trigger(props)}
          <IconButton {...props} icon={SlidersHorizontal} variant="plain" label={t('home.options')} />
        {/snippet}
      </Menu>
    </div>
    <div class="end">
      {#if session.admin}
        <Select
          inline
          aria-label={t('home.scope')}
          bind:value={() => (servers.all ? 'all' : 'mine'), (v) => void servers.load(v === 'all')}
          options={scopes}
        />
      {/if}
      <Select
        inline
        aria-label={t('home.group')}
        bind:value={() => group, groupBy}
        options={groupings}
      />
    </div>
  </div>

  {#each groups as { name, rows } (name)}
    <section>
      <div class="cols head">
        <h2 class="clip">{titled ? name : ''}</h2>
        <span></span>
        <span>{t('stat.players')}</span>
        <span>{t('stat.cpu')}</span>
        <span>{t('stat.memory')}</span>
      </div>
      <Rows label={name || t('home.title')} {rows} rowKey={(s) => s.id}>
        {#snippet row(server)}<ServerRow {server} owner={servers.all} />{/snippet}
      </Rows>
    </section>
  {/each}
  {#if !shown.length}
    <EmptyState text={t('home.nothing')}>
      <Button onclick={() => router.setQuery({ q: undefined, show: undefined })}>{t('home.clear')}</Button>
    </EmptyState>
  {/if}
{/if}

<style>
  .ways {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 8px;
  }
  .tools {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px;
    margin-bottom: 20px;
  }
  .search {
    position: relative;
    flex: 0 1 260px;
  }
  .search input {
    padding-left: 36px;
    background: var(--surface);
    border-color: var(--line);
  }
  .search > :global(svg) {
    position: absolute;
    left: 12px;
    top: 50%;
    translate: 0 -50%;
    color: var(--ink-3);
    pointer-events: none;
  }
  .more {
    display: none;
  }
  .filter {
    display: flex;
    min-width: 0;
  }
  .end {
    display: flex;
    gap: 10px;
    margin-left: auto;
  }
  section + section {
    margin-top: 28px;
  }
  .head {
    padding: 0 12px 8px 17px;
    font-size: var(--t-13);
    color: var(--ink-3);
  }
  .head h2 {
    grid-column: 1 / 3;
    margin-left: -16px;
    font-size: var(--t-14);
    font-weight: 650;
    color: var(--ink);
  }
  @media (max-width: 1099px) {
    .end {
      display: none;
    }
    .more {
      display: block;
      margin-left: auto;
    }
    /* Without the charts the figures stand alone, flush right. */
    .head span:nth-last-child(-n + 2) {
      text-align: right;
    }
  }
  @media (max-width: 719px) {
    .tools {
      gap: 8px;
    }
    .search {
      flex: 1;
    }
    .filter {
      order: 1;
      flex: 1 1 100%;
    }
    .head {
      padding-inline: 0;
    }
    .head h2 {
      grid-column: 1 / -1;
      margin: 0;
    }
    .head span {
      display: none;
    }
    .head h2:empty {
      display: none;
    }
  }
</style>
