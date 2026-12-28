<script lang="ts">
  import { api, ApiError, type Overview } from '$lib/api'
  import { fmt, t } from '$lib/i18n'
  import { events } from '$lib/live/events.svelte'

  // One line instead of a grid of tiles: an admin reads it in a second.
  let overview = $state.raw<Overview | null>(null)
  let timer: ReturnType<typeof setTimeout> | undefined

  async function load() {
    try {
      overview = await api.overview()
    } catch (e) {
      if (!(e instanceof ApiError)) throw e // the list below already reports failures
    }
  }

  $effect(() => {
    void load()
    const poll = setInterval(load, 30_000) // players and memory drift without an event
    const off = events.on((frame) => {
      if (frame.type === 'stats' || (frame.type === 'node' && frame.online === undefined)) return
      timer ??= setTimeout(() => {
        timer = undefined
        void load()
      }, 1000)
    })
    return () => {
      clearInterval(poll)
      clearTimeout(timer)
      off()
    }
  })
</script>

<p class="num">
  {#if overview}
    <span><b>{fmt.count(overview.running)}</b> {t('fleet.running', { total: overview.servers })}</span>
    <span><b>{fmt.count(overview.players_online)}</b> {t('fleet.players', { n: overview.players_online })}</span>
    <span class={{ off: overview.nodes_online < overview.nodes }}>
      <b>{fmt.count(overview.nodes_online)}</b> {t('fleet.nodes', { total: overview.nodes })}
    </span>
    <span><b>{fmt.megabytes(overview.memory_used_mb)}</b> {t('fleet.memory', { total: fmt.megabytes(overview.memory_total_mb) })}</span>
  {:else}
    &nbsp;
  {/if}
</p>

<style>
  p {
    display: flex;
    flex-wrap: wrap;
    gap: 2px 28px;
    min-height: 1.5em;
  }
  b {
    font-weight: 650;
    color: var(--ink);
  }
  @media (max-width: 599px) {
    p {
      gap: 0 14px;
      font-size: var(--t-13);
    }
  }
  .off b {
    color: var(--warn);
  }
</style>
