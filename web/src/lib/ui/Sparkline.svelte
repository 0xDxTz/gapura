<script lang="ts">
  import { HISTORY } from '$lib/live/servers.svelte'

  interface Props {
    /** Oldest first; the newest sits at the right edge. */
    values: readonly number[]
    /** Top of the scale. Grows when a value exceeds it. */
    max: number
    height?: number
  }
  let { values, max, height = 28 }: Props = $props()

  const path = $derived.by(() => {
    if (!values.length) return ''
    const top = Math.max(max, ...values, 1)
    // One lone sample still deserves a mark.
    const points = values.length === 1 ? [values[0]!, values[0]!] : values
    const from = HISTORY - points.length
    return points.map((v, i) => `${i ? 'L' : 'M'}${from + i} ${(1 - v / top).toFixed(3)}`).join('')
  })
  const start = $derived(HISTORY - Math.max(2, values.length))
</script>

<!-- Decoration beside a number that says the same, so it is hidden from screen readers. -->
<svg viewBox="0 0 {HISTORY - 1} 1" preserveAspectRatio="none" style:height="{height}px" aria-hidden="true">
  <path class="base" d="M0 1H{HISTORY - 1}" />
  {#if path}
    <path class="area" d="{path}L{HISTORY - 1} 1L{start} 1z" />
    <path class="line" d={path} />
  {/if}
</svg>

<style>
  svg {
    width: 100%;
    overflow: visible;
  }
  path {
    vector-effect: non-scaling-stroke;
    fill: none;
  }
  .base {
    stroke: var(--line);
    stroke-width: 1;
  }
  .line {
    stroke: var(--ink-2);
    stroke-width: 1.5;
    stroke-linejoin: round;
  }
  .area {
    fill: var(--ink-3);
    opacity: 0.14;
  }
</style>
