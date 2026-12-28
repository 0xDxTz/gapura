<script lang="ts">
  import type { Quota } from '$lib/api'
  import { fmt, t } from '$lib/i18n'

  /** What a person uses of their quota and, while creating a server, what that one adds. */
  interface Props {
    quota: Quota
    usage: Quota
    adding?: Quota
    /** Admins have no quota: only show what is used. */
    free?: boolean
  }
  let { quota, usage, adding, free = false }: Props = $props()

  const cores = (percent: number) => t('limits.cores.n', { n: fmt.decimal(percent / 100) })
  const all = $derived([
    { key: 'servers', label: t('home.title'), max: quota.servers, limited: true, text: fmt.count },
    { key: 'memory_mb', label: t('stat.memory'), max: quota.memory_mb, limited: quota.memory_mb > 0, text: fmt.megabytes },
    { key: 'cpu_percent', label: t('limits.cpu'), max: quota.cpu_percent, limited: quota.cpu_percent > 0, text: cores },
    { key: 'disk_mb', label: t('stat.disk'), max: quota.disk_mb, limited: quota.disk_mb > 0, text: fmt.megabytes },
    // Most people have no use for databases; a row of zeros would only puzzle them.
    ...(quota.databases || usage.databases ? [{ key: 'databases', label: t('limits.databases'), max: quota.databases, limited: true, text: fmt.count } as const] : []),
  ] as const)
  // Where nothing may be created, limits on the rest say nothing.
  const rows = $derived(free || quota.servers || usage.servers ? all : all.slice(0, 1))
</script>

<dl class="num">
  {#each rows as { key, label, max, limited, text } (key)}
    {const total = $derived(usage[key] + (adding?.[key] ?? 0))}
    {const over = $derived(!free && limited && total > max)}
    {const share = $derived((n: number) => (max ? Math.min(1, n / max) : 0))}
    <div>
      <dt>{label}</dt>
      <dd class={{ over }}>
        <b>{text(total)}</b>
        {#if !free}<span>{limited ? t('stat.of', { max: text(max) }) : t('stat.unlimited')}</span>{/if}
      </dd>
      {#if !free && limited}
        <dd class={['bar', { over }]} aria-hidden="true">
          <i style:transform="scaleX({share(total)})"></i>
          <i class="used" style:transform="scaleX({share(usage[key])})"></i>
        </dd>
      {/if}
    </div>
  {/each}
</dl>

<style>
  dl {
    display: grid;
    gap: 14px;
  }
  div {
    display: grid;
    grid-template-columns: 1fr auto;
    gap: 0 12px;
    align-items: baseline;
    font-size: var(--t-13);
  }
  dt {
    color: var(--ink-2);
  }
  b {
    font-weight: 600;
  }
  span {
    color: var(--ink-3);
  }
  .over b {
    color: var(--bad);
  }
  .bar {
    position: relative;
    grid-column: 1 / -1;
    height: 4px;
    margin-top: 6px;
    border-radius: 2px;
    background: var(--press);
    overflow: hidden;
  }
  i {
    position: absolute;
    inset: 0;
    background: var(--ink);
    transform-origin: left;
    transition: transform var(--calm) var(--ease);
  }
  .used {
    background: var(--ink-3);
  }
  .bar.over i:not(.used) {
    background: var(--bad);
  }
</style>
