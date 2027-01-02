<script lang="ts">
  import Ban from '@lucide/svelte/icons/ban'
  import CloudOff from '@lucide/svelte/icons/cloud-off'
  import Hammer from '@lucide/svelte/icons/hammer'
  import Gamepad from '@lucide/svelte/icons/gamepad-2'
  import Moon from '@lucide/svelte/icons/moon'
  import RefreshCw from '@lucide/svelte/icons/refresh-cw'
  import RotateCw from '@lucide/svelte/icons/rotate-cw'
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert'
  import { api } from '$lib/api'
  import { causeBefore, causeOf, type Cause } from '$lib/console/causes'
  import { fmt, t } from '$lib/i18n'
  import { Form } from '$lib/form.svelte'
  import { useServer } from '$lib/live/server.svelte'
  import { session } from '$lib/live/session.svelte'
  import { href, router } from '$lib/router/router.svelte'
  import { power } from '$lib/server/power'
  import { movingVersion } from '$lib/server/version'
  import { load, save } from '$lib/storage'
  import Button from '$ui/Button.svelte'
  import FormError from '$ui/FormError.svelte'
  import Notice from '$ui/Notice.svelte'
  import ConsolePanel from './console/ConsolePanel.svelte'
  import Stats from './console/Stats.svelte'
  import ReinstallDialog from './settings/ReinstallDialog.svelte'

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

  /** Why it ended, in plain words. The buffer is no state, so it says when something new arrived. */
  let cause = $state<Cause | null>(null)
  $effect(() => {
    const { phase } = live
    if (phase !== 'crashed' && phase !== 'starting') return void (cause = null)
    const look = () => (cause = phase === 'crashed' ? causeOf(server.console.lines) : causeBefore(server.console.lines))
    look()
    return server.console.on(look)
  })
  const port = $derived(String(live.info.ports[0]?.port ?? ''))

  /** The first days of a server, until somebody plays on it or says that they know. */
  const NEW = 2 * 86_400_000
  let known = $state(load(`join.${server.id}`, false))
  const played = $derived(!!live.stats?.players?.online)
  $effect(() => {
    if (played) known = true
    if (known) save(`join.${server.id}`, true)
  })
  const fresh = $derived(live.phase === 'running' && !known && !!live.info.ports.length && Date.now() - Date.parse(live.info.created_at) < NEW)

  const retry = new Form()
  /**
   * Trying again keeps the files. When nobody knows their version, somebody has to decide which one is installed, and
   * a server that is not new may have a world that the newest version would convert.
   */
  let asking = $state(false)
  const installAgain = retry.submit(() => api.servers.reinstall(server.id, { wipe: false }))
  const risky = $derived(!!detail && (!!detail.unknown_version || (!!movingVersion(detail) && Date.now() - Date.parse(live.info.created_at) >= NEW)))
  const tryAgain = () => (risky ? (asking = true) : installAgain())
  const release = new Form()
</script>

{#snippet toSettings()}<Button href={href('server.settings', { id: server.id })}>{t('notice.settings')}</Button>{/snippet}
<!-- Quiet: most people get along with what stands beside it. -->
{#snippet report()}
  {#if live.can('console.read')}<Button variant="quiet" onclick={() => (server.reporting = true)}>{t('report.open')}</Button>{/if}
{/snippet}
{#snippet crashed()}
  {@render report()}
  {#if cause && live.can('settings.write')}{@render toSettings()}{/if}
{/snippet}

<div class="notices">
  {#if live.phase === 'suspended' && live.info.world_wait === 'lost'}
    <Notice icon={Ban} tone="warn" title={t('notice.world')}>
      <p>{t('notice.world.body')}{#if !session.admin}{' '}{t('notice.world.ask')}{/if}</p>
      <FormError message={release.message} />
      {#snippet actions()}
        {#if live.can('files.read')}<Button href={href('server.files', { id: server.id })}>{t('tab.files')}</Button>{/if}
        {#if session.admin}
          <Button variant="primary" busy={release.busy} onclick={release.submit(async () => server.set(await api.servers.update(server.id, { suspended: false })))}>{t('notice.world.release')}</Button>
        {/if}
      {/snippet}
    </Notice>
  {:else if live.phase === 'suspended'}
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
        {@render report()}
        {#if live.can('settings.write')}
          <Button href={href('server.settings', { id: server.id })}>{t('notice.settings')}</Button>
          <Button
            variant="primary"
            icon={RefreshCw}
            busy={retry.busy}
            onclick={tryAgain}>{t('notice.retry')}</Button
          >
        {/if}
      {/snippet}
    </Notice>
  {:else if live.phase === 'sleeping'}
    <Notice icon={Moon} title={t('notice.sleeping')}>
      <p>{t('notice.sleeping.body')}</p>
    </Notice>
  {:else if live.phase === 'crashed' || (live.phase === 'starting' && cause)}
    <Notice icon={TriangleAlert} tone="bad" actions={crashed} title={cause ? t(`notice.cause.${cause}`, { port }) : t('notice.crashed')}>
      {#if cause === 'memory'}
        {const limits = $derived(live.info.limits)}
        <p>{t('notice.cause.memory.text', { now: fmt.megabytes(limits.memory_mb), name: live.info.template_name, wanted: fmt.megabytes(detail?.template.limits.memory_mb ?? limits.memory_mb) })}</p>
      {:else if cause}<p>{t(`notice.cause.${cause}.text`)}</p>{/if}
      <p>
        {#if live.phase === 'starting'}{t('notice.trying')}
        {:else if cause && detail?.restart_at}{again > 0 ? t('notice.again', { n: again }) : t('notice.trying')}
        {:else if cause}{t('notice.start.again')}
        {:else if detail?.restart_at}{again > 0 ? t('notice.crashed.again', { n: again }) : t('notice.crashed.now')}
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
        {@render report()}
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
  {:else if server.silent}
    <Notice icon={TriangleAlert} tone="warn" title={t('notice.silent')}>
      <p>{t('notice.silent.body', { port })}</p>
      {#snippet actions()}
        {@render report()}
        {#if live.can('settings.write')}{@render toSettings()}{/if}
        {#if live.can('power')}
          <Button icon={RotateCw} busy={live.asked === 'restart'} onclick={() => power(live, 'restart')}>{t('power.restart')}</Button>
        {/if}
      {/snippet}
    </Notice>
  {:else if fresh}
    <Notice icon={Gamepad} tone="ok" title={t('notice.ready')}>
      <p>{t('notice.ready.body')}</p>
      {#snippet actions()}
        <Button onclick={() => (known = true)}>{t('notice.dismiss')}</Button>
        <Button variant="primary" onclick={() => router.setQuery({ invite: true })}>{t('notice.ready.do')}</Button>
      {/snippet}
    </Notice>
  {/if}
</div>

<div class="split">
  <ConsolePanel />
  <Stats server={live} />
</div>

{#if asking && detail}<ReinstallDialog server={live} {detail} keep onclose={() => (asking = false)} />{/if}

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
