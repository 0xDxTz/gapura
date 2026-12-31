<script lang="ts">
  import Ban from '@lucide/svelte/icons/ban'
  import CloudOff from '@lucide/svelte/icons/cloud-off'
  import Hammer from '@lucide/svelte/icons/hammer'
  import Moon from '@lucide/svelte/icons/moon'
  import RefreshCw from '@lucide/svelte/icons/refresh-cw'
  import RotateCw from '@lucide/svelte/icons/rotate-cw'
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert'
  import { api } from '$lib/api'
  import { t } from '$lib/i18n'
  import { Form } from '$lib/form.svelte'
  import { useServer } from '$lib/live/server.svelte'
  import { href } from '$lib/router/router.svelte'
  import { power } from '$lib/server/power'
  import Button from '$ui/Button.svelte'
  import FormError from '$ui/FormError.svelte'
  import Notice from '$ui/Notice.svelte'
  import ConsolePanel from './console/ConsolePanel.svelte'
  import Stats from './console/Stats.svelte'

  const server = useServer()
  const live = $derived(server.live!)
  const detail = $derived(server.detail)

  /** Seconds until a crashed server starts again by itself. */
  let again = $state(0)
  $effect(() => {
    if (!detail?.restart_at) return
    const at = Date.parse(detail.restart_at)
    const tick = () => (again = Math.max(0, Math.ceil((at - Date.now()) / 1000)))
    tick()
    const timer = setInterval(tick, 1000)
    return () => clearInterval(timer)
  })

  // Reinstalling keeps the files, so trying again is always safe.
  const retry = new Form()
</script>

<div class="notices">
  {#if live.phase === 'suspended'}
    <Notice icon={Ban} title={t('notice.suspended')}><p>{t('notice.suspended.body')}</p></Notice>
  {:else if live.phase === 'unknown'}
    <Notice icon={CloudOff} title={t('notice.unknown', { node: live.info.node_name })}>
      <p>{t('notice.unknown.body')}</p>
    </Notice>
  {:else if live.phase === 'install_failed'}
    <Notice icon={TriangleAlert} tone="bad" title={t('notice.install_failed')}>
      <p>{detail?.install_error || t('notice.install_failed.body')}</p>
      <FormError message={retry.message} />
      {#snippet actions()}
        {#if live.can('settings.write')}
          <Button href={href('server.settings', { id: server.id })}>{t('notice.settings')}</Button>
          <Button
            variant="primary"
            icon={RefreshCw}
            busy={retry.busy}
            onclick={retry.submit(() => api.servers.reinstall(server.id, false))}>{t('notice.retry')}</Button
          >
        {/if}
      {/snippet}
    </Notice>
  {:else if live.phase === 'sleeping'}
    <Notice icon={Moon} title={t('notice.sleeping')}>
      <p>{t('notice.sleeping.body')}</p>
    </Notice>
  {:else if live.phase === 'crashed'}
    <Notice icon={TriangleAlert} tone="bad" title={t('notice.crashed')}>
      <p>
        {#if detail?.restart_at}{again > 0 ? t('notice.crashed.again', { n: again }) : t('notice.crashed.now')}
        {:else}{t(detail?.crash_restart ? 'notice.crashed.stays' : 'notice.crashed.manual')}{/if}
      </p>
    </Notice>
  {:else if live.phase === 'installing'}
    <Notice icon={Hammer} tone="warn" title={t('notice.installing', { name: live.info.template_name })}>
      <p>{t('notice.installing.body')}</p>
    </Notice>
  {:else if live.phase === 'closed'}
    <Notice icon={TriangleAlert} tone="bad" title={t('notice.closed')}>
      <p>{t('notice.closed.body', { port: String(live.closedPort) })}</p>
      {#snippet actions()}
        {#if live.can('power')}
          <Button icon={RotateCw} busy={live.asked === 'restart'} onclick={() => power(live, 'restart')}
            >{t('power.restart')}</Button
          >
        {/if}
      {/snippet}
    </Notice>
  {:else if detail?.restart_needed && live.up}
    <Notice icon={RotateCw} tone="warn" title={t('notice.restart')}>
      <p>{t('notice.restart.body')}</p>
      {#snippet actions()}
        {#if live.can('power')}
          <Button icon={RotateCw} busy={live.asked === 'restart'} onclick={() => power(live, 'restart')}
            >{t('power.restart')}</Button
          >
        {/if}
      {/snippet}
    </Notice>
  {/if}
</div>

<div class="split">
  <ConsolePanel />
  <Stats server={live} />
</div>

<style>
  .notices:not(:empty) {
    margin-bottom: 16px;
  }
  .split {
    flex: 1;
    display: grid;
    grid-template-columns: minmax(0, 1fr) 232px;
    grid-template-rows: minmax(0, 1fr);
    gap: 24px;
    min-height: 0;
  }
  @media (max-width: 1099px) {
    .split {
      display: flex;
      flex-direction: column-reverse;
      gap: 10px;
    }
    .notices:not(:empty) {
      margin-bottom: 10px;
    }
  }
</style>
