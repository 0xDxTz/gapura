<script lang="ts">
  import { t } from '$lib/i18n'
  import Segmented from '$ui/Segmented.svelte'
  import type { Guide } from './joining'

  /** What to press in the game. */
  let { guide }: { guide: Guide } = $props()

  let device = $state<'phone' | 'console'>('phone')
  const steps = $derived(Array.from({ length: guide.steps }, (_, i) => t(`join.${guide.id}.${i + 1}` as 'join.java.1')))
</script>

<section>
  <div class="head">
    <h3>{t('join.how')}</h3>
    {#if guide.id === 'bedrock'}
      <Segmented
        label={t('join.device')}
        bind:value={device}
        options={[
          { value: 'phone', label: t('join.device.phone') },
          { value: 'console', label: t('join.device.console') },
        ]}
      />
    {/if}
  </div>
  {#if guide.id === 'bedrock' && device === 'console'}
    <p>{t('join.console')}</p>
  {:else}
    <ol>
      {#each steps as step, i (i)}<li>{step}</li>{/each}
    </ol>
  {/if}
</section>

<style>
  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 8px 12px;
    margin-bottom: 8px;
  }
  h3 {
    font-weight: 650;
  }
  p {
    color: var(--ink-2);
  }
  ol {
    display: grid;
    gap: 8px;
    counter-reset: step;
  }
  li {
    position: relative;
    padding-left: 30px;
    counter-increment: step;
  }
  li::before {
    content: counter(step);
    position: absolute;
    left: 0;
    width: 20px;
    height: 20px;
    margin-top: 1px;
    border-radius: 6px;
    background: var(--raised);
    color: var(--ink-2);
    font-size: var(--t-12);
    font-weight: 600;
    line-height: 20px;
    text-align: center;
  }
</style>
