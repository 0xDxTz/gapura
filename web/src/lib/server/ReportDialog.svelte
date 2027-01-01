<script lang="ts">
  import Check from '@lucide/svelte/icons/check'
  import CopyIcon from '@lucide/svelte/icons/copy'
  import ExternalLink from '@lucide/svelte/icons/external-link'
  import { i18n, t } from '$lib/i18n'
  import { session } from '$lib/live/session.svelte'
  import { toasts } from '$lib/toasts.svelte'
  import type { Report } from '$lib/api'
  import Button from '$ui/Button.svelte'
  import Dialog from '$ui/Dialog.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import Skeleton from '$ui/Skeleton.svelte'
  import { untrack } from 'svelte'
  import { Reporting } from './reporting.svelte'
  import ReportText from './ReportText.svelte'

  /** The whole report, to read and copy. Nothing leaves the browser before somebody follows the link. */
  let { load, onclose }: { load: () => Promise<Report>; onclose: () => void } = $props()

  const reporting = untrack(() => new Reporting(load))
  $effect(() => untrack(() => void reporting.load()))

  let copied = $state(false)
  let timer: ReturnType<typeof setTimeout>
  async function take() {
    copied = await reporting.copy()
    if (!copied) toasts.error(t('ui.copy.failed'))
    clearTimeout(timer)
    timer = setTimeout(() => (copied = false), 2000)
  }
</script>

{#await i18n.need('report') then}
  <Dialog open title={t('report.open')} width={600} {onclose}>
    {#if reporting.error && !reporting.report}
      <ErrorState message={reporting.error.message} retry={() => reporting.load()} />
    {:else if !reporting.report}
      <Skeleton height={120} count={2} gap={14} />
    {:else}
      <div class="stack">
        <p>{t('report.text')}</p>
        {#if !session.admin}<p>{t('report.member')}</p>{/if}
        <ReportText text={reporting.text} />
        <p>{t('report.by_hand')}</p>
      </div>
    {/if}
    {#snippet actions()}
      {#if reporting.report}
        <Button icon={ExternalLink} href={reporting.report.issue_url} away>{t('report.form')}</Button>
        <Button variant="primary" icon={copied ? Check : CopyIcon} onclick={take}>{t(copied ? 'report.copied' : 'report.copy')}</Button>
        <span class="sr" aria-live="polite">{copied ? t('report.copied') : ''}</span>
      {/if}
    {/snippet}
  </Dialog>
{/await}

<style>
  .stack {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 14px;
  }
  p {
    color: var(--ink-2);
  }
</style>
