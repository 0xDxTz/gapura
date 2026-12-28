<script lang="ts">
  import { api, ApiError, type Server } from '$lib/api'
  import { fmt, t } from '$lib/i18n'
  import { events } from '$lib/live/events.svelte'
  import { servers, type LiveServer } from '$lib/live/servers.svelte'
  import EmptyState from '$ui/EmptyState.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import Rows from '$ui/Rows.svelte'
  import Skeleton from '$ui/Skeleton.svelte'
  import type { Snippet } from 'svelte'
  import ServerRow from '../home/ServerRow.svelte'
  import '../home/cols.css'

  /** The servers of one node, person or template, as on the home page. */
  interface Props {
    only: (server: Server) => boolean
    /** Said when there are none. */
    empty: string
    /** Name the owner of each. */
    owner?: boolean
    /** Beside the heading. */
    actions?: Snippet
  }
  let { only, empty, owner = false, actions }: Props = $props()

  // Asked for apart from the shared list, which may be showing one's own servers only.
  let all = $state.raw<LiveServer[] | null>(null)
  let error = $state('')

  async function load() {
    try {
      const list = await api.servers.list(true)
      all = list.map((s) => servers.track(s)).sort((a, b) => a.info.name.localeCompare(b.info.name))
      error = ''
    } catch (e) {
      error = e instanceof ApiError ? e.message : t('error.internal')
    }
  }
  $effect(() => {
    void load()
    const off = [
      events.on((frame) => (frame.type === 'server_created' || frame.type === 'server_deleted') && void load()),
      events.onResync(() => void load()),
    ]
    return () => off.forEach((stop) => stop())
  })

  const rows = $derived(all?.filter((s) => only(s.info)) ?? [])
</script>

<section>
  <div class="cols head">
    <h2>{t('home.title')}{#if rows.length}<span class="num">{fmt.count(rows.length)}</span>{/if}</h2>
    <span></span>
    {#if rows.length}
      <span>{t('stat.players')}</span>
      <span>{t('stat.cpu')}</span>
      <span>{t('stat.memory')}</span>
    {/if}
    {#if actions}<div class="actions">{@render actions()}</div>{/if}
  </div>
  {#if error && !all}
    <ErrorState message={error} retry={load} />
  {:else if !all}
    <Skeleton height={72} count={2} gap={1} />
  {:else if !rows.length}
    <EmptyState text={empty} />
  {:else}
    <Rows label={t('home.title')} {rows} rowKey={(s) => s.id}>
      {#snippet row(server)}<ServerRow {server} {owner} />{/snippet}
    </Rows>
  {/if}
</section>

<style>
  .head {
    position: relative;
    min-height: 36px;
    padding: 0 12px 4px 17px;
    font-size: var(--t-13);
    color: var(--ink-3);
  }
  h2 {
    grid-column: 1 / 3;
    margin-left: -16px;
    font-size: var(--t-16);
    font-weight: 650;
    color: var(--ink);
  }
  h2 span {
    margin-left: 8px;
    font-weight: 500;
    font-size: var(--t-14);
    color: var(--ink-3);
  }
  .actions {
    position: absolute;
    right: 0;
    bottom: 6px;
  }
  @media (max-width: 1099px) {
    .head span:nth-last-child(-n + 2) {
      text-align: right;
    }
  }
  @media (max-width: 719px) {
    .head {
      padding-inline: 0;
    }
    .head > span {
      display: none;
    }
    h2 {
      grid-column: 1 / -1;
      margin: 0;
    }
  }
</style>
