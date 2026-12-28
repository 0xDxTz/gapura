<script lang="ts">
  import UsersRound from '@lucide/svelte/icons/users-round'
  import { fmt, t } from '$lib/i18n'
  import type { LiveServer } from '$lib/live/servers.svelte'
  import { session } from '$lib/live/session.svelte'
  import { href } from '$lib/router/router.svelte'
  import PowerControls from '$lib/server/PowerControls.svelte'
  import Copy from '$ui/Copy.svelte'
  import Emblem from '$ui/Emblem.svelte'
  import Sparkline from '$ui/Sparkline.svelte'
  import StateBadge from '$ui/StateBadge.svelte'

  let { server, owner = false }: { server: LiveServer; /** Name the owner when it is someone else. */ owner?: boolean } = $props()

  const info = $derived(server.info)
  const stats = $derived(server.up ? server.stats : undefined)
  const players = $derived(stats?.players)
</script>

<article class="cols">
  <Emblem seed={info.emblem || info.id} color={info.color} size={40} />
  <div class="name">
    <h3><a class="clip" href={href('server.console', { id: info.id })}>{info.name}</a></h3>
    <div class="sub">
      {#if owner && info.owner_id !== session.user?.id}<span class="owner clip">{info.owner_name}</span>{/if}
      <span class="lift"><Copy value={info.address} /></span>
    </div>
  </div>

  <div class="meta">
    <div class="state"><StateBadge phase={server.phase} /></div>

    <div class="players num">
      {#if players}
        <b>{fmt.count(players.online)}</b><span class="max">/ {fmt.count(players.max)}</span><i><UsersRound size={13} /><span class="sr">{t('stat.players')}</span></i>
      {/if}
    </div>

    <div class="stat num">
      {#if stats}
        <Sparkline values={server.cpu} max={info.limits.cpu_percent || 100} />
        <span><b>{fmt.percent(stats.cpu_percent)}</b><i>{t('stat.cpu')}</i></span>
      {/if}
    </div>
    <div class="stat memory num">
      {#if stats}
        <Sparkline values={server.memory} max={info.limits.memory_mb || 1024} />
        <span><b>{fmt.megabytes(stats.memory_mb)}</b></span>
      {/if}
    </div>
  </div>

  <div class="lift power"><PowerControls {server} icon /></div>
</article>

<style>
  article {
    position: relative;
    min-height: 72px;
    padding: 12px 12px 12px 16px;
    transition: background-color var(--quick);
  }
  article:hover {
    background: var(--raised);
  }
  .name {
    min-width: 0;
    display: grid;
    gap: 1px;
  }
  h3 {
    display: flex;
    min-width: 0;
    font-size: var(--t-16);
    font-weight: 600;
    letter-spacing: -0.01em;
    line-height: 1.4;
  }
  h3 a {
    color: var(--ink);
    text-decoration: none;
  }
  h3 a::after {
    content: '';
    position: absolute;
    inset: 0;
  }
  h3 a:focus-visible {
    outline: none;
  }
  h3 a:focus-visible::after {
    outline: 2px solid var(--gold-ink);
    outline-offset: -2px;
    border-radius: 9px;
  }
  .sub {
    display: flex;
    align-items: center;
    gap: 10px;
    min-width: 0;
    font-size: var(--t-13);
  }
  .owner {
    flex: none;
    max-width: 12ch;
    color: var(--ink-3);
  }
  /* Above the link that covers the row. */
  .lift {
    position: relative;
    z-index: 1;
    min-width: 0;
  }
  .max {
    margin-left: 4px;
    color: var(--ink-3);
  }
  b {
    font-weight: 600;
  }
  i {
    display: none;
    font-style: normal;
  }
  .stat {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 68px;
    align-items: center;
    gap: 12px;
    min-width: 0;
  }
  .stat span {
    text-align: right;
  }
  .stat b {
    font-weight: 500;
    white-space: nowrap;
  }

  @media (max-width: 1099px) {
    .stat {
      grid-template-columns: 1fr;
    }
    .stat > :global(svg) {
      display: none;
    }
  }
  /* The figures are columns of the row's grid; on a phone they become one line of text. */
  .meta {
    display: contents;
  }
  @media (max-width: 719px) {
    article {
      padding: 14px 6px 14px 14px;
    }
    .meta {
      display: flex;
      flex-wrap: wrap;
      gap: 0 12px;
      /* One line: what does not fit is dropped, not wrapped. */
      height: 1.5em;
      overflow: hidden;
      grid-column: 2 / -1;
      font-size: var(--t-13);
      color: var(--ink-2);
    }
    .meta div:empty {
      display: none;
    }
    .stat {
      display: block;
    }
    .meta b,
    .max {
      font-weight: 500;
      color: inherit;
    }
    i {
      display: inline-block;
      margin-left: 0.3em;
    }
    .players:not(:empty) {
      display: flex;
      flex-direction: row-reverse;
      align-items: center;
    }
    .players i {
      order: 1;
      margin: 0 5px 0 0;
      color: var(--ink-3);
    }
    .max {
      order: -1;
    }
    .power {
      grid-column: 3;
      grid-row: 1;
    }
  }
</style>
