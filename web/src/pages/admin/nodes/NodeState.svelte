<script lang="ts">
  import { t } from '$lib/i18n'
  import type { LiveNode } from './live.svelte'

  let { node }: { node: LiveNode } = $props()
  const state = $derived(node.info.online ? 'online' : node.awaited ? 'waiting' : 'offline')
</script>

<!-- The shapes of StateBadge, so the same shape means the same thing everywhere. -->
<span class={state}>
  <svg width="12" height="12" viewBox="0 0 12 12" aria-hidden="true">
    {#if state === 'online'}
      <circle cx="6" cy="6" r="4.5" class="fill" />
    {:else if state === 'waiting'}
      <circle cx="6" cy="6" r="4.5" opacity=".3" /><path d="M6 1.5A4.5 4.5 0 0 1 10.5 6" />
    {:else}
      <circle cx="6" cy="6" r="4.5" stroke-dasharray="2.4 2.31" />
    {/if}
  </svg>
  {t(`nodes.${state}`)}
</span>

<style>
  span {
    display: inline-flex;
    align-items: center;
    gap: 7px;
    font-weight: 600;
    font-size: var(--t-13);
    white-space: nowrap;
  }
  svg {
    fill: none;
    stroke: currentColor;
    stroke-width: 1.8;
    stroke-linecap: round;
  }
  .fill {
    fill: currentColor;
    stroke: none;
  }
  .online {
    color: var(--ok);
  }
  .offline {
    color: var(--bad);
  }
  .waiting {
    color: var(--warn);
  }
  .waiting svg {
    animation: spin 1.1s linear infinite;
  }
  @keyframes spin {
    to {
      transform: rotate(1turn);
    }
  }
</style>
