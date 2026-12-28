<script lang="ts">
  import { t } from '$lib/i18n'
  import { events } from '$lib/live/events.svelte'
  import Spinner from '$ui/Spinner.svelte'

  // A blip that heals at once is not news.
  let shown = $state(false)
  $effect(() => {
    if (events.status !== 'lost') {
      shown = false
      return
    }
    const timer = setTimeout(() => (shown = true), 1500)
    return () => clearTimeout(timer)
  })
</script>

<div role="status">
  {#if shown}<p><Spinner size={14} />{t('shell.lost')}</p>{/if}
</div>

<style>
  /* Lies over the page: nothing may jump when the connection comes and goes. */
  div {
    position: sticky;
    top: 0;
    z-index: 4;
    height: 0;
  }
  p {
    display: flex;
    align-items: center;
    gap: 9px;
    width: max-content;
    max-width: calc(100% - 24px);
    margin: 0 auto;
    padding: 8px 16px;
    border: 1px solid var(--line);
    border-top: 0;
    border-radius: 0 0 var(--r-panel) var(--r-panel);
    background: var(--raised);
    color: var(--ink);
    font-size: var(--t-13);
    box-shadow: var(--shadow);
  }
  @media (max-width: 899px) {
    div {
      top: calc(56px + env(safe-area-inset-top));
    }
  }
</style>
