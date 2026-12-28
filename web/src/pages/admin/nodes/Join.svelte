<script lang="ts">
  import type { NodeJoin } from '$lib/api'
  import { fmt, t } from '$lib/i18n'
  import { href } from '$lib/router/router.svelte'
  import Copy from '$ui/Copy.svelte'
  import { isolationOf } from './isolation'
  import { nodes } from './live.svelte'

  /** The command for the other machine, and a gate that opens when it has arrived. */
  let { join }: { join: NodeJoin } = $props()

  // A replaced token cuts the old connection first, so "online" counts once it was seen offline or is new.
  const node = $derived(nodes.get(join.node.id))
  const here = $derived(!!node?.info.online)
  const info = $derived(here ? node?.info.info : undefined)
</script>

<div class="join">
  <p>{t('nodes.join.text')}</p>
  <Copy value={join.command} block />
  <p class="small">{t('nodes.join.once')}</p>

  <div class={['gate', { here }]} role="status">
    <svg width="72" height="72" viewBox="0 0 32 32" aria-hidden="true">
      <path class="left" d="M16 2.5 13.4 6.4V10h-2.8v4.7H8v5H5.6v4.8H3.3v5H16z" />
      <path class="right" d="m16 2.5 2.6 3.9V10h2.8v4.7H24v5h2.4v4.8h2.3v5H16z" />
    </svg>
    <div>
      <b>{t(here ? 'nodes.join.here' : 'nodes.join.waiting', { name: join.node.name })}</b>
      {#if info}
        <p>{t('nodes.join.info', { os: info.os, n: info.cpu_cores, memory: fmt.megabytes(info.memory_mb), isolation: t(`nodes.isolation.${isolationOf(info)}`) })}</p>
        <p><a href={href('admin.node', { id: join.node.id })}>{t('nodes.open')}</a></p>
      {:else}
        <p>{t('nodes.join.waiting.text')}</p>
      {/if}
    </div>
  </div>
</div>

<style>
  .join {
    display: grid;
    gap: 14px;
  }
  p {
    color: var(--ink-2);
  }
  .small {
    font-size: var(--t-13);
  }
  .gate {
    display: flex;
    align-items: center;
    gap: 22px;
    min-height: 118px;
    margin-top: 6px;
    padding: 18px 22px;
    border: 1px solid var(--line);
    border-radius: var(--r-panel);
    background: var(--bg);
  }
  .gate b {
    font-size: var(--t-16);
    font-weight: 650;
  }
  svg {
    overflow: visible;
  }
  path {
    fill: var(--ink-3);
    transition:
      transform 420ms var(--ease),
      fill 420ms;
  }
  .gate:not(.here) path {
    animation: breathe 2.4s ease-in-out infinite;
  }
  .here path {
    fill: var(--gold);
  }
  .here .left {
    transform: translateX(-3.4px);
  }
  .here .right {
    transform: translateX(3.4px);
  }
  @keyframes breathe {
    50% {
      opacity: 0.45;
    }
  }
</style>
