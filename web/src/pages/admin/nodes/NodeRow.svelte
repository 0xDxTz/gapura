<script lang="ts">
  import { fmt, t } from '$lib/i18n'
  import { href } from '$lib/router/router.svelte'
  import { nodeDisk, nodeMemory } from '$lib/server/limits'
  import Copy from '$ui/Copy.svelte'
  import Sparkline from '$ui/Sparkline.svelte'
  import Time from '$ui/Time.svelte'
  import Capacity from './Capacity.svelte'
  import type { LiveNode } from './live.svelte'
  import NodeState from './NodeState.svelte'

  let { node }: { node: LiveNode } = $props()
  const info = $derived(node.info)
  const stats = $derived(node.stats)
</script>

{#snippet amount(label: string, used: number | undefined, reserved: number, total: number)}
  <div class="amount num">
    <span class="tag">{label}</span>
    {#if total}
      <Capacity {label} {used} {reserved} {total} />
      <small>
        {#if used !== undefined}<b>{fmt.megabytes(used)}</b>{/if}
        {t('stat.of', { max: fmt.megabytes(total) })}
      </small>
    {/if}
  </div>
{/snippet}

<article class="node-cols">
  <div class="name">
    <h2>
      <a class="clip" href={href('admin.node', { id: info.id })}>{info.name}</a>
      {#if info.local}<i>{t('nodes.local')}</i>{/if}
    </h2>
    <span class="lift"><Copy value={info.public_host} /></span>
  </div>
  <div class="state">
    <NodeState {node} />
    {#if info.online}
      {#if info.info?.warnings.length}<small class="warn">{t('nodes.warnings.short', { n: info.info.warnings.length })}</small>{/if}
    {:else if info.last_seen_at}
      <small><Time at={info.last_seen_at} /></small>
    {/if}
  </div>
  <div class="cpu num">
    <span class="tag">{t('stat.cpu')}</span>
    {#if stats}
      <Sparkline values={node.cpu} max={100} height={24} />
      <b>{fmt.percent(stats.cpu_percent)}</b>
    {/if}
  </div>
  {@render amount(t('stat.memory'), stats?.memory_used_mb, info.reserved.memory_mb, nodeMemory(info))}
  {@render amount(t('stat.disk'), stats?.disk_used_mb, info.reserved.disk_mb, nodeDisk(info))}
  <div class="count num"><b>{fmt.count(info.server_count)}</b><span>{t('nodes.servers', { n: info.server_count })}</span></div>
</article>

<style>
  article {
    position: relative;
    min-height: 84px;
    padding: 14px 20px;
    transition: background-color var(--quick);
  }
  article:hover {
    background: var(--raised);
  }
  .name {
    display: grid;
    gap: 1px;
    min-width: 0;
  }
  h2 {
    display: flex;
    align-items: baseline;
    gap: 8px;
    font-size: var(--t-16);
    font-weight: 600;
    letter-spacing: -0.01em;
    line-height: 1.4;
  }
  h2 a {
    /* Room for the overhang of a leading j. */
    margin-left: -2px;
    padding-left: 2px;
    color: var(--ink);
    text-decoration: none;
  }
  h2 a::after {
    content: '';
    position: absolute;
    inset: 0;
  }
  h2 a:focus-visible {
    outline: none;
  }
  h2 a:focus-visible::after {
    outline: 2px solid var(--gold-ink);
    outline-offset: -2px;
    border-radius: 9px;
  }
  h2 i {
    flex: none;
    font-style: normal;
    font-weight: 400;
    font-size: var(--t-12);
    letter-spacing: 0;
    color: var(--ink-3);
  }
  .lift {
    position: relative;
    z-index: 1;
    justify-self: start;
    max-width: 100%;
    font-size: var(--t-13);
  }
  .state {
    display: grid;
    justify-items: start;
  }
  small {
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  .state small {
    margin-left: 19px;
  }
  .warn {
    color: var(--warn);
  }
  b {
    font-weight: 600;
  }
  .cpu {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 40px;
    align-items: center;
    gap: 10px;
    text-align: right;
  }
  .amount {
    display: grid;
    gap: 6px;
    min-width: 0;
    white-space: nowrap;
  }
  .count {
    text-align: right;
  }
  .count span,
  .tag {
    display: none;
  }
  @media (min-width: 900px) and (max-width: 1199px) {
    .cpu {
      grid-template-columns: 1fr;
    }
    .cpu > :global(svg) {
      display: none;
    }
  }
  /* On a phone: name and state on top, then the three resources side by side. */
  @media (max-width: 899px) {
    article {
      grid-template-columns: 48px minmax(0, 1fr) minmax(0, 1fr);
      gap: 14px 18px;
      padding: 16px;
    }
    .name {
      grid-column: 1 / 3;
    }
    .state {
      justify-items: end;
      align-self: start;
      padding-top: 3px;
    }
    .state small {
      margin: 0;
    }
    .tag {
      display: block;
      font-size: var(--t-12);
      color: var(--ink-3);
    }
    .cpu {
      display: grid;
      grid-template-columns: 1fr;
      gap: 0;
      align-self: start;
      text-align: left;
    }
    .cpu > :global(svg) {
      display: none;
    }
    .amount {
      gap: 5px;
      align-content: start;
      order: 0;
    }
    .cpu b {
      font-size: var(--t-16);
    }
    .count {
      display: none;
    }
  }
</style>
