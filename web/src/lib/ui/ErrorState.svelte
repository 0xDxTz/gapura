<script lang="ts">
  import CloudAlert from '@lucide/svelte/icons/cloud-alert'
  import { t } from '$lib/i18n'
  import Button from './Button.svelte'
  import EmptyState from './EmptyState.svelte'

  /** Something could not be loaded. Pass the ApiError's message and how to try again. */
  let { message, retry }: { message: string; retry?: () => unknown } = $props()
  let busy = $state(false)

  async function run() {
    busy = true
    try {
      await retry?.()
    } finally {
      busy = false
    }
  }
</script>

<div role="alert">
  <EmptyState icon={CloudAlert} text={message}>
    {#if retry}<Button onclick={run} {busy}>{t('ui.retry')}</Button>{/if}
  </EmptyState>
</div>
