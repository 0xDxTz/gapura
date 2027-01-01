<script lang="ts">
  import CloudOff from '@lucide/svelte/icons/cloud-off'
  import { ApiError } from '$lib/api'
  import { t } from '$lib/i18n'
  import { href } from '$lib/router/router.svelte'
  import { toasts } from '$lib/toasts.svelte'
  import Button from '$ui/Button.svelte'
  import Notice from '$ui/Notice.svelte'
  import Progress from './Progress.svelte'
  import type { WorldChoice } from './world.svelte'

  /** In the place of the form while the panel makes the server. */
  let { world }: { world: WorldChoice } = $props()

  const STEPS = ['waiting', 'checking', 'installing', 'copying', 'finishing'] as const
  /** After a restart of the panel: nothing to cancel until the node has answered. */
  const settling = $derived(world.is?.step === 'settling')
  const step = $derived(STEPS.find((s) => s === world.is?.step) ?? 'waiting')
  let stopping = $state(false)

  async function cancel() {
    stopping = true
    try {
      await world.remove()
    } catch (e) {
      toasts.error(e instanceof ApiError ? e.message : t('error.internal'))
    } finally {
      stopping = false
    }
  }
</script>

<section>
  <h2>{t('world.run.title')}{#if world.is?.preview?.name}<span>{world.is.preview.name}</span>{/if}</h2>
  <Progress label={t(settling ? 'world.run.settling' : `world.run.${step}`)} share={(world.is?.percent ?? -1) / 100} text="{STEPS.indexOf(step)}/{STEPS.length - 1}" />
  <p>{t(settling ? 'world.run.settling.text' : 'world.run.text')}</p>
  {#if world.lost}<Notice icon={CloudOff} tone="warn" title={t('world.run.lost')} />{/if}
  <div>
    {#if settling && world.is?.server_id}
      <Button href={href('server.settings', { id: world.is.server_id })}>{t('world.run.settling.open')}</Button>
    {:else}
      <Button busy={stopping} disabled={settling || step === 'finishing'} onclick={cancel}>{t('world.run.cancel')}</Button>
    {/if}
  </div>
</section>

<style>
  section {
    display: grid;
    gap: 14px;
    max-width: 640px;
    padding: 22px 24px 26px;
    border: 1px solid var(--line);
    border-radius: var(--r-panel);
    background: var(--surface);
  }
  h2 {
    font-size: var(--t-16);
    font-weight: 650;
  }
  h2 span {
    display: block;
    font-size: var(--t-14);
    font-weight: 400;
    color: var(--ink-2);
    overflow-wrap: anywhere;
  }
  p {
    color: var(--ink-2);
  }
</style>
