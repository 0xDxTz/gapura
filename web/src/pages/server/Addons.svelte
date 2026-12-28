<script lang="ts">
  import ArrowUp from '@lucide/svelte/icons/arrow-up'
  import CloudOff from '@lucide/svelte/icons/cloud-off'
  import Puzzle from '@lucide/svelte/icons/puzzle'
  import RotateCw from '@lucide/svelte/icons/rotate-cw'
  import Search from '@lucide/svelte/icons/search'
  import { t } from '$lib/i18n'
  import { events } from '$lib/live/events.svelte'
  import { useServer } from '$lib/live/server.svelte'
  import { router } from '$lib/router/router.svelte'
  import { power } from '$lib/server/power'
  import Button from '$ui/Button.svelte'
  import EmptyState from '$ui/EmptyState.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import Notice from '$ui/Notice.svelte'
  import Segmented from '$ui/Segmented.svelte'
  import Skeleton from '$ui/Skeleton.svelte'
  import { untrack, type ComponentProps } from 'svelte'
  import Browse from './addons/Browse.svelte'
  import Installed from './addons/Installed.svelte'
  import Project from './addons/Project.svelte'
  import { Shelf } from './addons/shelf.svelte'

  const server = useServer()
  const { id } = server
  const live = $derived(server.live!)
  const write = $derived(live.can('files.write'))
  const shelf = new Shelf(server)
  const list = $derived(shelf.list)
  const mods = $derived((list?.kind ?? server.detail?.template.addons?.kind) === 'mod')

  $effect(() => {
    const off = [server.onAddons(() => void shelf.load()), events.onResync(() => void shelf.load())]
    return () => off.forEach((stop) => stop())
  })
  // Back from a node that was away, or after an installation: the files may be others.
  const settled = $derived(live.state === 'unknown' || live.state === 'installing' ? live.state : '')
  $effect(() => {
    if (settled !== 'unknown') untrack(() => void shelf.load())
  })

  const view = $derived(router.query.get('view') === 'browse' ? 'browse' : 'installed')
  const show = (v: 'installed' | 'browse') => router.setQuery({ view: v === 'browse' ? v : undefined, q: undefined, source: undefined, sort: undefined })

  /** Changed while this page was open, or newer than the running game when it was not. */
  const pending = $derived.by(() => {
    if (!live.up) return false
    if (server.addonsPending) return true
    const { stats } = live
    if (live.state !== 'running' || !stats?.uptime_seconds) return false
    const started = Date.parse(stats.at) - stats.uptime_seconds * 1000
    return !!list?.items.some((a) => a.enabled && Date.parse(a.installed_at) > started)
  })

  let about = $state.raw<ComponentProps<typeof Project>['about'] | null>(null)
</script>

{#if live.state === 'unknown' || (shelf.error?.code === 'node_offline' && !list)}
  <Notice icon={CloudOff} title={t('files.away', { node: live.info.node_name })}><p>{t('addons.away')}</p></Notice>
{:else if shelf.error && !list}
  <ErrorState message={shelf.error.message} retry={() => shelf.load()} />
{:else if !list}
  <Skeleton height={68} count={5} gap={1} />
{:else if !list.supported}
  <EmptyState icon={Puzzle} text={t('addons.unsupported')} />
{:else}
  {#if pending}
    <div class="notice">
      <Notice icon={RotateCw} tone="warn" title={t('addons.restart')}>
        <p>{t(mods ? 'addons.restart.mods' : 'addons.restart.plugins')}</p>
        {#snippet actions()}
          {#if live.can('power')}<Button icon={RotateCw} busy={live.asked === 'restart'} onclick={() => power(live, 'restart')}>{t('power.restart')}</Button>{/if}
        {/snippet}
      </Notice>
    </div>
  {/if}

  <div class="bar">
    <Segmented
      label={t('addons.view')}
      value={view}
      onchange={show}
      options={[
        { value: 'installed', label: t('addons.view.installed'), count: list.items.length },
        { value: 'browse', label: t('addons.view.browse') },
      ]}
    />
    <p class="clip">{list.game_version ? t('addons.fits', { game: live.info.template_name, version: list.game_version }) : live.info.template_name}</p>
    {#if view === 'installed' && shelf.updates.length > 1 && write}
      <Button icon={ArrowUp} busy={shelf.updating} onclick={() => shelf.updateAll()}>{t('addons.update.all', { n: shelf.updates.length })}</Button>
    {/if}
    {#if view === 'installed' && list.items.length && write}
      <Button variant="primary" icon={Search} onclick={() => show('browse')}>{t(mods ? 'addons.find.mods' : 'addons.find.plugins')}</Button>
    {/if}
  </div>

  {#if view === 'browse'}
    <Browse {shelf} server={id} {write} onopen={(p) => (about = p)} />
  {:else if list.items.length || list.unmanaged.length}
    <Installed
      {shelf}
      {write}
      server={id}
      dir={server.detail?.template.addons?.dir ?? ''}
      onopen={(a) => (about = { source: a.source, id: a.project_id, name: a.name, icon: a.icon, url: a.url })}
    />
  {:else}
    <EmptyState icon={Puzzle} text={t(mods ? 'addons.empty.mods' : 'addons.empty.plugins')}>
      {#if write}<Button variant="primary" icon={Search} onclick={() => show('browse')}>{t(mods ? 'addons.find.mods' : 'addons.find.plugins')}</Button>{/if}
    </EmptyState>
  {/if}

  {#if about}<Project {about} {shelf} {write} server={id} onclose={() => (about = null)} />{/if}
{/if}

<style>
  .notice {
    margin-bottom: 16px;
  }
  .bar {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px 14px;
    min-height: var(--control);
    margin-bottom: 16px;
  }
  p.clip {
    flex: 1;
    min-width: 0;
    color: var(--ink-2);
  }
  @media (max-width: 599px) {
    .bar > :global(.button) {
      flex: 1 1 auto;
    }
    /* Said again while browsing, where it matters and there is room. */
    p.clip:has(~ :global(.button)) {
      display: none;
    }
  }
</style>
