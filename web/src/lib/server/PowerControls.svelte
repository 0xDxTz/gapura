<script lang="ts">
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import RotateCw from '@lucide/svelte/icons/rotate-cw'
  import Zap from '@lucide/svelte/icons/zap'
  import { t } from '$lib/i18n'
  import type { LiveServer } from '$lib/live/servers.svelte'
  import Button from '$ui/Button.svelte'
  import IconButton from '$ui/IconButton.svelte'
  import Start from '$ui/icons/Start.svelte'
  import Stop from '$ui/icons/Stop.svelte'
  import Menu from '$ui/Menu.svelte'
  import { allowed, power } from './power'

  /** `icon`: the one button of a list row. Otherwise the main button and a menu with the rest. */
  let { server, icon = false }: { server: LiveServer; icon?: boolean } = $props()

  const can = $derived(allowed(server))
  const main = $derived(can.includes('start') ? 'start' : can.includes('stop') ? 'stop' : null)
  const asleep = $derived(server.phase === 'sleeping')
  const waiting = $derived(server.asked !== null || server.phase === 'stopping')
</script>

{#if (server.phase === 'restoring' || server.phase === 'moving') && server.can('power')}
  {const why = $derived(t(server.phase === 'moving' ? 'power.start.moving' : 'power.start.restoring'))}
  {#if icon}
    <IconButton icon={Start} label={why} disabled />
  {:else}
    <Button icon={Start} title={why} disabled>{t('power.start')}</Button>
  {/if}
{:else if icon}
  {#if main === 'start'}
    <IconButton
      icon={Start}
      tone="ok"
      label={t(asleep ? 'power.wake.name' : 'power.start.name', { name: server.info.name })}
      busy={waiting}
      onclick={() => power(server, 'start')}
    />
  {:else if main === 'stop'}
    <IconButton
      icon={Stop}
      label={t('power.stop.name', { name: server.info.name })}
      busy={waiting}
      onclick={() => power(server, 'stop')}
    />
  {/if}
{:else if can.length}
  <div>
    {#if main === 'start'}
      <Button variant="primary" icon={Start} busy={waiting} onclick={() => power(server, 'start')}>{t(asleep ? 'power.wake' : 'power.start')}</Button>
    {:else if main === 'stop'}
      <Button icon={Stop} busy={waiting} onclick={() => power(server, 'stop')}>{t('power.stop')}</Button>
    {:else}
      <Button busy>{t('state.stopping')}</Button>
    {/if}
    {#if can.includes('kill') || asleep}
      <Menu
        items={[
          asleep && { label: t('power.stop'), icon: Stop, run: () => power(server, 'stop') },
          can.includes('restart') && { label: t('power.restart'), icon: RotateCw, run: () => power(server, 'restart') },
          can.includes('kill') && { label: t('power.kill'), icon: Zap, danger: true, run: () => power(server, 'kill') },
        ]}
      >
        {#snippet trigger(props)}
          <IconButton {...props} icon={Ellipsis} variant="plain" label={t('power.more')} />
        {/snippet}
      </Menu>
    {/if}
  </div>
{/if}

<style>
  div {
    display: flex;
    gap: 6px;
  }
</style>
