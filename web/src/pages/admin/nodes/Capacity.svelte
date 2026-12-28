<script lang="ts">
  import { fmt, t } from '$lib/i18n'

  /**
   * Two facts about one resource in one bar: what is in use now, drawn solid,
   * inside what has been promised to servers, drawn hatched.
   */
  interface Props {
    /** Read aloud: "Memory". */
    label: string
    used?: number
    reserved: number
    /** 0 when unknown. */
    total: number
    height?: number
  }
  let { label, used = 0, reserved, total, height = 6 }: Props = $props()
  const share = (n: number) => (total ? Math.min(1, n / total) : 0)
</script>

<div
  role="img"
  aria-label={t('nodes.capacity', { label, used: fmt.megabytes(used), reserved: fmt.megabytes(reserved), total: fmt.megabytes(total) })}
  style:height="{height}px"
  class={{ high: share(used) >= 0.8, full: share(used) >= 0.95 }}
>
  {#if reserved}<i class="reserved" style:width="{share(reserved) * 100}%"></i>{/if}
  <i class="used" style:width="{share(used) * 100}%"></i>
</div>

<style>
  div {
    position: relative;
    border-radius: 3px;
    background: var(--press);
    overflow: hidden;
  }
  i {
    position: absolute;
    inset: 0 auto 0 0;
    transition: width var(--calm) var(--ease);
  }
  .reserved {
    border-right: 1px solid var(--ink-3);
    background: repeating-linear-gradient(-45deg, color-mix(in oklab, var(--ink-3) 65%, transparent) 0 1.5px, transparent 1.5px 4px);
  }
  .used {
    background: var(--ink-2);
  }
  .high .used {
    background: var(--warn);
  }
  .full .used {
    background: var(--bad);
  }
</style>
