<script lang="ts">
  import UserPlus from '@lucide/svelte/icons/user-plus'
  import { fmt, t } from '$lib/i18n'
  import { events } from '$lib/live/events.svelte'
  import { OpenServer, provideServer } from '$lib/live/server.svelte'
  import { href, router } from '$lib/router/router.svelte'
  import PowerControls from '$lib/server/PowerControls.svelte'
  import TransferBand from '$lib/server/TransferBand.svelte'
  import { toasts } from '$lib/toasts.svelte'
  import { api, type Perm } from '$lib/api'
  import { workOf } from '../pages/server/files/work.svelte'
  import Copy from '$ui/Copy.svelte'
  import Emblem from '$ui/Emblem.svelte'
  import EmptyState from '$ui/EmptyState.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import StateBadge from '$ui/StateBadge.svelte'
  import Tabs from '$ui/Tabs.svelte'
  import { untrack, type Snippet } from 'svelte'

  // Keyed by id in App, so one instance is one server.
  let { id, children }: { id: string; children: Snippet } = $props()

  const server = untrack(() => new OpenServer(id))
  provideServer(() => server)
  $effect(() => untrack(() => server.open()))
  $effect(() =>
    events.on((frame) => {
      if (frame.type !== 'server_deleted' || frame.server_id !== id) return
      toasts.ok(t('server.gone', { name: server.live?.info.name ?? id }))
      void router.go(href('home'), { replace: true })
    }),
  )

  const live = $derived(server.live)
  const work = untrack(() => workOf(id))
  const info = $derived(live?.info)

  const TABS = [
    ['server.console', 'tab.console', 'console.read'],
    ['server.files', 'tab.files', 'files.read'],
    ['server.addons', 'tab.addons.plugin', 'files.read'],
    ['server.backups', 'tab.backups', 'backups.read'],
    ['server.schedules', 'tab.schedules', 'schedules.read'],
    ['server.databases', 'tab.databases', 'databases.read'],
    ['server.members', 'tab.members', 'members.manage'],
    ['server.settings', 'tab.settings', 'settings.read'],
    ['server.activity', 'tab.activity', 'activity.read'],
  ] as const satisfies readonly (readonly [string, string, Perm])[]

  /** A tab stays lit on the pages below it, such as an open file. */
  const on = (name: string) => router.view.name === name || !!router.view.name?.startsWith(`${name}.`)
  /** Plugins or mods, for games that have them. */
  const addons = $derived(server.detail?.template.addons)
  const tabs = $derived(
    // Console stays even without console.read: it is also the overview.
    TABS.filter(([name, , perm]) => name === 'server.console' || (live?.can(perm) && (name !== 'server.addons' || addons))).map(([name, label]) => ({
      href: href(name, { id }),
      label: t(name === 'server.addons' && addons?.kind === 'mod' ? 'tab.addons.mod' : label),
      current: on(name),
      // Uploads go on while someone looks elsewhere.
      badge: name === 'server.files' && work.uploading ? fmt.percent(Math.floor(work.share * 100)) : undefined,
    })),
  )
  const permitted = $derived(
    router.is('server.console') || TABS.some(([name, , perm]) => on(name) && live?.can(perm)),
  )
</script>

<svelte:head>{#if info}<title>{info.name}</title>{/if}</svelte:head>

{#if server.error && !server.detail}
  <div class="page alone">
    {#if server.error.code === 'not_found'}
      <EmptyState text={t('server.missing')}><a href={href('home')}>{t('error.home')}</a></EmptyState>
    {:else}
      <ErrorState message={server.error.message} retry={() => server.reload()} />
    {/if}
  </div>
{:else}
  <div class={['frame', { fill: router.is('server.console') || router.is('server.files.edit') }]}>
    <header>
      {#if info && live}
        <div class="cloth"><Emblem kind="band" seed={info.emblem || info.id} color={info.color} /></div>
        <div class="plinth">
          <Emblem seed={info.emblem || info.id} color={info.color} size={56} />
          <div class="words">
            <h1>{info.name}</h1>
            <div class="facts">
              <StateBadge phase={live.phase} />
              {#if live.state === 'running' && live.stats}
                <span class="num up">{t('server.up', { time: fmt.duration(live.stats.uptime_seconds) })}</span>
              {/if}
              <span class="template clip">{t('server.on', { template: info.template_name, node: info.node_name })}</span>
              <Copy value={info.address} />
              {#if live.phase !== 'installing' && live.phase !== 'install_failed' && live.phase !== 'suspended'}
                <button type="button" class="invite" aria-label={t('invite.open')} onclick={() => router.setQuery({ invite: true })}>
                  <UserPlus size={15} /><span class="long">{t('invite.open')}</span><span class="short">{t('invite.open.short')}</span>
                </button>
              {/if}
            </div>
          </div>
        </div>
        <div class="power"><PowerControls server={live} /></div>
      {/if}
    </header>
    {#if server.detail?.transfer}<TransferBand {server} transfer={server.detail.transfer} />{/if}
    <!-- The address says whether it is open: others can link to it, and a link inside of it leads away from it. -->
    {#if router.query.has('invite') && live}
      {#await import('$lib/server/InviteDialog.svelte') then { default: InviteDialog }}
        <InviteDialog {server} onclose={() => router.setQuery({ invite: undefined })} />
      {/await}
    {/if}
    {#if server.reporting}
      {#await import('$lib/server/ReportDialog.svelte') then { default: ReportDialog }}
        <ReportDialog load={() => api.servers.report(id)} onclose={() => (server.reporting = false)} />
      {/await}
    {/if}
    <div class="tabs"><Tabs label={t('server.tabs')} {tabs} /></div>
    <div class="page">
      {#if live && permitted}{@render children()}{:else if live}<EmptyState text={t('server.denied')} />{/if}
    </div>
  </div>
{/if}

<style>
  .frame {
    display: flex;
    flex-direction: column;
    flex: 1;
    min-width: 0;
  }
  /* The console and the editor fill the window; their content scrolls, the page does not. */
  :global(.shell main:has(> .fill)) {
    height: 100dvh;
    min-height: 640px;
  }
  .fill {
    min-height: 0;
  }
  header {
    position: relative;
    display: flex;
    flex: none;
    align-items: stretch;
    height: 124px;
    overflow: hidden;
    border-bottom: 1px solid var(--line);
  }
  .cloth {
    position: absolute;
    inset: 0;
  }
  /* The title stands on plain stone whose edge steps down like the gate's. */
  .plinth {
    --step: 16px;
    position: relative;
    display: flex;
    align-items: center;
    gap: 18px;
    min-width: 0;
    max-width: calc(100% - 200px);
    padding: 0 calc(var(--step) * 5) 0 var(--gutter);
    background: var(--bg);
    clip-path: polygon(
      0 0,
      calc(100% - 4 * var(--step)) 0,
      calc(100% - 4 * var(--step)) 25%,
      calc(100% - 3 * var(--step)) 25%,
      calc(100% - 3 * var(--step)) 50%,
      calc(100% - 2 * var(--step)) 50%,
      calc(100% - 2 * var(--step)) 75%,
      calc(100% - var(--step)) 75%,
      calc(100% - var(--step)) 100%,
      0 100%
    );
  }
  .words {
    min-width: 0;
  }
  h1 {
    font-size: var(--t-28);
    font-weight: 650;
    letter-spacing: -0.02em;
    line-height: 1.25;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .facts {
    display: flex;
    align-items: center;
    gap: 4px 16px;
    margin-top: 4px;
    font-size: var(--t-13);
    color: var(--ink-2);
    white-space: nowrap;
  }
  .up {
    margin-left: -8px;
  }
  .invite {
    display: inline-flex;
    flex: none;
    align-items: center;
    gap: 6px;
    border-radius: 4px;
    font-weight: 600;
    color: var(--gold-ink);
  }
  .short {
    display: none;
  }
  .invite:hover {
    text-decoration: underline;
    text-underline-offset: 3px;
  }
  .power {
    position: relative;
    margin: auto var(--gutter) auto auto;
  }
  .tabs {
    flex: none;
    padding: 0 calc(var(--gutter) - 12px);
    border-bottom: 1px solid var(--line);
  }
  .tabs > :global(nav) {
    margin-bottom: -1px;
    border-bottom-color: transparent;
  }
  .page {
    width: 100%;
    max-width: 1240px;
    padding: 28px var(--gutter) 64px;
  }
  .fill .page {
    flex: 1;
    display: flex;
    flex-direction: column;
    min-height: 0;
    max-width: none;
    padding: 20px var(--gutter) 24px;
  }
  .alone {
    margin: 0 auto;
  }

  @media (max-width: 899px) {
    :global(.shell main:has(> .fill)) {
      flex: none;
      height: calc(100dvh - 56px - env(safe-area-inset-top));
      min-height: 440px;
    }
    header {
      height: auto;
      min-height: 84px;
      padding: 12px 0;
      background: var(--bg);
    }
    .plinth {
      --step: 6px;
      flex: 1;
      gap: 10px;
      margin: -12px 0;
      padding-block: 12px;
      padding-right: calc(var(--step) * 5);
      max-width: calc(100% - 126px);
    }
    .plinth > :global(svg) {
      width: 36px;
      height: 36px;
    }
    h1 {
      font-size: var(--t-20);
    }
    .facts {
      flex-wrap: wrap;
      margin-top: 1px;
    }
    .template,
    .up {
      display: none;
    }
    .page {
      padding-top: 16px;
    }
    .fill .page {
      padding: 12px var(--gutter) calc(12px + env(safe-area-inset-bottom));
    }
  }
  /* The stone gets a foot as wide as the screen, so that the address can be read to its end. */
  @media (max-width: 599px) {
    .plinth {
      --foot: 40px;
      --cloth: 140px;
      --rise: calc((100% - var(--foot)) / 3);
      align-items: flex-start;
      max-width: none;
      padding-bottom: 4px;
      padding-right: var(--gutter);
      clip-path: polygon(
        0 0,
        calc(100% - var(--cloth) - 2 * var(--step)) 0,
        calc(100% - var(--cloth) - 2 * var(--step)) var(--rise),
        calc(100% - var(--cloth) - var(--step)) var(--rise),
        calc(100% - var(--cloth) - var(--step)) calc(2 * var(--rise)),
        calc(100% - var(--cloth)) calc(2 * var(--rise)),
        calc(100% - var(--cloth)) calc(100% - var(--foot)),
        100% calc(100% - var(--foot)),
        100% 100%,
        0 100%
      );
    }
    .plinth > :global(svg) {
      margin-top: 5px;
    }
    .words {
      flex: 1;
    }
    h1 {
      max-width: calc(100% - var(--cloth) - 2 * var(--step));
    }
    .facts {
      gap: 0;
    }
    /* The state above; the address and what to do with it share the foot. */
    .facts > :global(:first-child) {
      flex-basis: 100%;
    }
    .facts > :global(button) {
      flex: 1 1 140px;
      min-width: 0;
      min-height: 36px;
    }
    .facts > .invite {
      flex: none;
      padding-left: 14px;
    }
    .long {
      display: none;
    }
    .short {
      display: inline;
    }
    .power {
      position: absolute;
      top: 9px;
      right: 0;
      margin-block: 0;
    }
  }
</style>
