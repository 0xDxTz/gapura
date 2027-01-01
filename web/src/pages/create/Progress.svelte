<script lang="ts">
  import { fmt } from '$lib/i18n'
  import type { Snippet } from 'svelte'

  interface Props {
    label: string
    /** 0 to 1, or -1 when nobody knows. */
    share: number
    text?: string
    /** What can be done about it. */
    children?: Snippet
  }
  let { label, share, text, children }: Props = $props()
  const percent = $derived(share < 0 ? undefined : Math.floor(share * 100))
</script>

<div class="head">
  <b aria-live="polite">{label}</b>
  {#if percent !== undefined}<span class="num">{fmt.percent(percent)}{#if text}{' · '}{text}{/if}</span>{/if}
</div>
<div class={{ bar: true, unknown: percent === undefined }} role="progressbar" aria-label={label} aria-valuenow={percent}>
  <i style:transform={percent === undefined ? undefined : `scaleX(${share})`}></i>
</div>
{#if children}<div>{@render children()}</div>{/if}

<style>
  .head {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    gap: 2px 14px;
  }
  b {
    min-width: 0;
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  span {
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  .bar {
    height: 4px;
    border-radius: 2px;
    background: var(--press);
    overflow: hidden;
  }
  i {
    display: block;
    height: 100%;
    background: var(--gold);
    transform-origin: left;
    transition: transform var(--calm) linear;
  }
  .unknown i {
    width: 30%;
    animation: pass 1.6s ease-in-out infinite;
  }
  @keyframes pass {
    from {
      transform: translateX(-100%);
    }
    to {
      transform: translateX(340%);
    }
  }
  @media (prefers-reduced-motion: reduce) {
    .unknown i {
      width: 100%;
      opacity: 0.4;
      animation: none;
    }
  }
</style>
