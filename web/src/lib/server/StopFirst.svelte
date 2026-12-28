<script lang="ts" module>
  import type { LiveServer } from '$lib/live/servers.svelte'

  /** Whether nothing runs in the server, or would start by itself, so that its files may be replaced. */
  export const stopped = (server: LiveServer) => !server.up && !['installing', 'sleeping', 'unknown'].includes(server.state)
</script>

<script lang="ts">
  import CircleCheck from '@lucide/svelte/icons/circle-check'
  import { t } from '$lib/i18n'
  import Button from '$ui/Button.svelte'
  import Spinner from '$ui/Spinner.svelte'
  import Stop from '$ui/icons/Stop.svelte'

  /** For dialogs whose action needs a stopped server: says so and stops it on the spot. */
  let { server }: { server: LiveServer } = $props()

  const players = $derived(server.stats?.players?.online ?? 0)
  /** Only worth a line if it was running when the dialog opened. */
  // svelte-ignore state_referenced_locally
  const wasUp = !stopped(server)
</script>

{#if server.state === 'installing'}
  <p class="box">{t('stopfirst.busy')}</p>
{:else if server.up || server.state === 'sleeping'}
  <div class="box">
    <div>
      <b>{t(server.state === 'sleeping' ? 'stopfirst.sleeping' : 'stopfirst.title')}</b>
      {#if players}<span>{t('stopfirst.players', { n: players })}</span>{/if}
      {#if !server.can('power')}<span>{t('stopfirst.denied')}</span>{/if}
    </div>
    {#if server.can('power')}
      {#if server.asked || server.state === 'stopping'}
        <span class="wait" role="status"><Spinner size={15} />{t('stopfirst.stopping')}</span>
      {:else}
        <!-- Whoever is here has just read what will happen; asking again would only be noise. -->
        <Button icon={Stop} onclick={() => server.power('stop')}>{t('stopfirst.action')}</Button>
      {/if}
    {/if}
  </div>
{:else if wasUp}
  <p class="box done" role="status"><CircleCheck size={17} />{t('stopfirst.done')}</p>
{/if}

<style>
  .box {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 10px 16px;
    min-height: 58px;
    padding: 10px 10px 10px 14px;
    border: 1px solid var(--line);
    border-radius: var(--r-control);
    background: var(--raised);
  }
  div > div {
    display: grid;
    flex: 1 1 180px;
  }
  b {
    font-weight: 600;
  }
  span {
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  .wait {
    display: flex;
    align-items: center;
    gap: 8px;
    padding-right: 6px;
    color: var(--warn);
  }
  .done {
    justify-content: flex-start;
    gap: 9px;
  }
  .done > :global(svg) {
    color: var(--ok);
  }
</style>
