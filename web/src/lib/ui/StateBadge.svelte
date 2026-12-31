<script lang="ts" module>
  import type { Phase } from '$lib/api'

  /** The colour of a phase; the shape beside it says the same without colour. */
  export const PHASE_TONE: Record<Phase, 'ok' | 'warn' | 'bad' | 'idle'> = {
    running: 'ok',
    starting: 'warn',
    stopping: 'warn',
    installing: 'warn',
    restoring: 'warn',
    moving: 'warn',
    sleeping: 'idle',
    offline: 'idle',
    unknown: 'idle',
    suspended: 'idle',
    crashed: 'bad',
    closed: 'bad',
    install_failed: 'bad',
  }
</script>

<script lang="ts">
  import { t } from '$lib/i18n'

  let { phase, bare = false }: { phase: Phase; /** Only the shape. */ bare?: boolean } = $props()
</script>

<span class={PHASE_TONE[phase]} title={bare ? t(`state.${phase}`) : undefined}>
  <svg width="12" height="12" viewBox="0 0 12 12" aria-hidden="true" class={{ busy: PHASE_TONE[phase] === 'warn' }}>
    {#if phase === 'running'}
      <circle cx="6" cy="6" r="4.5" class="fill" />
    {:else if PHASE_TONE[phase] === 'warn'}
      <circle cx="6" cy="6" r="4.5" opacity=".3" /><path d="M6 1.5A4.5 4.5 0 0 1 10.5 6" />
    {:else if PHASE_TONE[phase] === 'bad'}
      <path class="fill" d="M6 .8 11.6 11H.4z" />
    {:else if phase === 'suspended'}
      <path d="M3.8 2v8M8.2 2v8" />
    {:else if phase === 'sleeping'}
      <path class="fill" d="M10.9 7.6A5 5 0 1 1 4.6 1.1 4 4 0 0 0 10.9 7.6z" />
    {:else if phase === 'unknown'}
      <circle cx="6" cy="6" r="4.5" stroke-dasharray="2.4 2.31" />
    {:else}
      <circle cx="6" cy="6" r="4.5" />
    {/if}
  </svg>
  <span class={{ sr: bare }}>{t(`state.${phase}`)}</span>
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
    stroke-linejoin: round;
  }
  .fill {
    fill: currentColor;
    stroke: none;
  }
  .busy {
    animation: spin 1.1s linear infinite;
  }
  .ok {
    color: var(--ok);
  }
  .warn {
    color: var(--warn);
  }
  .bad {
    color: var(--bad);
  }
  .idle {
    color: var(--idle);
  }
  @keyframes spin {
    to {
      transform: rotate(1turn);
    }
  }
</style>
