<script lang="ts">
  import ArrowRight from '@lucide/svelte/icons/arrow-right'
  import type { PowerAction, ScheduleStep } from '$lib/api'
  import { fmt, t } from '$lib/i18n'

  /** The steps of a schedule on one line: "say hi → wait 1m → back up, keep 7". */
  let { steps }: { steps: readonly ScheduleStep[] } = $props()
</script>

<p>
  {#each steps as step, i (i)}
    {#if step.delay_seconds}
      {#if i}<ArrowRight size={13} />{/if}<span>{t('schedules.summary.wait', { time: fmt.duration(step.delay_seconds) })}</span>
    {/if}
    {#if i || step.delay_seconds}<ArrowRight size={13} />{/if}
    {#if step.action === 'command'}<span class="mono clip">{step.payload}</span>
    {:else if step.action === 'power'}<span>{t(`power.${step.payload as PowerAction}`)}</span>
    {:else}<span>{Number(step.payload) ? t('schedules.summary.keep', { n: Number(step.payload) }) : t('schedules.summary.backup')}</span>{/if}
  {/each}
</p>

<style>
  p {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 2px 8px;
    margin-top: 5px;
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  .clip {
    max-width: 38ch;
  }
  p :global(svg) {
    color: var(--ink-3);
  }
</style>
