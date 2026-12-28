<script lang="ts">
  interface Props {
    /** Read aloud: "Memory". */
    label: string
    value: number
    /** 0 means there is no limit: an empty track, no percentage. */
    max: number
    /** What a screen reader says, e.g. "2.1 GB of 4 GB". */
    text?: string
    /** Work on its way: being full is good, so nothing turns red. */
    progress?: boolean
  }
  let { label, value, max, text, progress = false }: Props = $props()
  const share = $derived(max > 0 ? Math.min(1, Math.max(0, value / max)) : 0)
</script>

<div
  role={progress ? 'progressbar' : 'meter'}
  aria-label={label}
  aria-valuemin="0"
  aria-valuemax={max || undefined}
  aria-valuenow={value}
  aria-valuetext={text}
  class={{ high: !progress && share >= 0.8, full: !progress && share >= 0.95 }}
>
  <i style:transform="scaleX({share})"></i>
</div>

<style>
  div {
    height: 4px;
    border-radius: 2px;
    background: var(--press);
    overflow: hidden;
  }
  i {
    display: block;
    height: 100%;
    background: var(--ink-3);
    transform-origin: left;
    transition: transform var(--calm) var(--ease);
  }
  .high i {
    background: var(--warn);
  }
  .full i {
    background: var(--bad);
  }
</style>
