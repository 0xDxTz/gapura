<script lang="ts">
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert'
  import Truck from '@lucide/svelte/icons/truck'
  import { api, ApiError, type Transfer } from '$lib/api'
  import { confirm } from '$lib/confirm.svelte'
  import { fmt, i18n, t } from '$lib/i18n'
  import type { OpenServer } from '$lib/live/server.svelte'
  import { session } from '$lib/live/session.svelte'
  import { toasts } from '$lib/toasts.svelte'
  import Button from '$ui/Button.svelte'

  /** A server on its way to another node, or why it did not get there. Stands under its name on every tab. */
  let { server, transfer }: { server: OpenServer; transfer: Transfer } = $props()

  const failed = $derived(transfer.state === 'failed')
  const STEPS = ['packing', 'copying', 'unpacking'] as const
  const step = $derived(STEPS.indexOf(transfer.state as 'packing'))
  /** Each step is a third of the way; how long it really takes depends on disk and line. */
  const share = $derived(step < 0 ? 0 : (step + Math.max(0, transfer.percent) / 100) / STEPS.length)
  let busy = $state(false)

  async function drop() {
    busy = true
    try {
      await api.servers.cancelTransfer(server.id)
      await server.reload()
    } catch (e) {
      toasts.error(e instanceof ApiError ? e.message : t('error.internal'))
    } finally {
      busy = false
    }
  }
  const cancel = () =>
    confirm({
      title: t('transfer.cancel.title'),
      body: t('transfer.cancel.body', { node: server.live!.info.node_name }),
      action: t('transfer.cancel'),
      dismiss: t('ui.keep_going'),
      run: async () => {
        await api.servers.cancelTransfer(server.id)
        await server.reload()
      },
    })
</script>

<div class={['band', { failed }]} role="status">
  {#if failed}<TriangleAlert size={18} strokeWidth={1.9} />{:else}<Truck size={18} strokeWidth={1.9} />{/if}
  <p>
    {#if failed}
      <b>{t('transfer.failed', { node: transfer.to_node_name })}</b>
      <span>{i18n.server(transfer.error ?? '')} {t('transfer.failed.text', { node: server.live!.info.node_name })}</span>
    {:else}
      <b>{t('transfer.moving', { node: transfer.to_node_name })}</b>
      <span class="num">
        {step < 0 ? '' : t(`transfer.step.${STEPS[step]!}`)}{#if transfer.percent >= 0}{` ${fmt.percent(transfer.percent)}`}{/if}
      </span>
    {/if}
  </p>
  {#if session.admin}
    <Button size="small" {busy} onclick={failed ? drop : cancel}>{t(failed ? 'ui.dismiss' : 'transfer.cancel')}</Button>
  {/if}
  {#if !failed}<i style:transform="scaleX({share})"></i>{/if}
</div>

<style>
  .band {
    --tone: var(--warn);
    position: relative;
    display: flex;
    flex: none;
    align-items: center;
    gap: 12px;
    min-height: 48px;
    padding: 6px var(--gutter);
    border-bottom: 1px solid var(--line);
    background: color-mix(in oklab, var(--tone) 7%, var(--surface));
  }
  .failed {
    --tone: var(--bad);
  }
  .band > :global(svg) {
    color: var(--tone);
  }
  p {
    flex: 1;
    display: flex;
    flex-wrap: wrap;
    gap: 0 14px;
    min-width: 0;
  }
  b {
    font-weight: 650;
  }
  span {
    color: var(--ink-2);
    overflow-wrap: anywhere;
  }
  i {
    position: absolute;
    inset: auto 0 -1px;
    height: 2px;
    background: var(--tone);
    transform-origin: left;
    transition: transform 0.6s linear;
  }
</style>
