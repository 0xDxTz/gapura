<script lang="ts">
  import { fmt, t } from '$lib/i18n'
  import type { LiveServer } from '$lib/live/servers.svelte'
  import Meter from '$ui/Meter.svelte'
  import Sparkline from '$ui/Sparkline.svelte'

  let { server }: { server: LiveServer } = $props()

  const limits = $derived(server.info.limits)
  const stats = $derived(server.stats)
  const running = $derived(server.up ? stats : undefined)
  const players = $derived(running?.players)
</script>

{#snippet of(max: number, text: string)}
  <small>{max ? t('stat.of', { max: text }) : t('stat.unlimited')}</small>
{/snippet}

<dl class="num">
  <div class="stat">
    <dt>{t('stat.cpu')}</dt>
    <dd>
      <b>{running ? fmt.percent(running.cpu_percent) : '–'}</b>
      {@render of(limits.cpu_percent, fmt.percent(limits.cpu_percent))}
    </dd>
    <dd class="chart"><Sparkline values={server.cpu} max={limits.cpu_percent || 100} height={36} /></dd>
  </div>
  <div class="stat">
    <dt>{t('stat.memory')}</dt>
    <dd>
      <b>{running ? fmt.megabytes(running.memory_mb) : '–'}</b>
      {@render of(limits.memory_mb, fmt.megabytes(limits.memory_mb))}
    </dd>
    <dd class="chart"><Sparkline values={server.memory} max={limits.memory_mb || 1024} height={36} /></dd>
  </div>
  <div class="stat">
    <dt>{t('stat.disk')}</dt>
    <dd>
      <b>{stats ? fmt.megabytes(stats.disk_mb) : '–'}</b>
      {@render of(limits.disk_mb, fmt.megabytes(limits.disk_mb))}
    </dd>
    <dd class="chart">
      <Meter
        label={t('stat.disk')}
        value={stats?.disk_mb ?? 0}
        max={limits.disk_mb}
        text={stats && fmt.megabytes(stats.disk_mb)}
      />
    </dd>
  </div>
  {#if players}
    <div class="stat players">
      <dt>{t('stat.players')}</dt>
      <dd><b>{fmt.count(players.online)}</b><small>{t('stat.of', { max: fmt.count(players.max) })}</small></dd>
      {#if players.names?.length}
        <dd class="chart">
          <ul>
            {#each players.names as name (name)}<li class="clip">{name}</li>{/each}
          </ul>
        </dd>
      {/if}
    </div>
  {/if}
</dl>

<style>
  dl {
    display: flex;
    flex-direction: column;
    gap: 22px;
    min-height: 0;
    overflow-y: auto;
    scrollbar-width: none;
  }
  dt {
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  dd {
    display: flex;
    align-items: baseline;
    gap: 6px;
  }
  b {
    font-size: var(--t-20);
    font-weight: 600;
    letter-spacing: -0.02em;
    line-height: 1.4;
  }
  small {
    font-size: var(--t-13);
    color: var(--ink-3);
  }
  .chart {
    display: block;
    margin-top: 6px;
  }
  li {
    padding: 3px 0;
    font-size: var(--t-13);
    color: var(--ink-2);
  }

  /* Narrow: one strip above the console, so the log keeps the space. */
  @media (max-width: 1099px) {
    dl {
      flex: none;
      flex-direction: row;
      gap: 0;
      justify-content: space-between;
      overflow: visible;
    }
    .chart,
    small {
      display: none;
    }
    dt {
      font-size: var(--t-12);
      line-height: 1.3;
    }
    b {
      font-size: var(--t-16);
    }
    .stat {
      min-width: 62px;
    }
  }
</style>
