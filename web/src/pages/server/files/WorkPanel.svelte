<script lang="ts">
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert'
  import X from '@lucide/svelte/icons/x'
  import { fmt, t } from '$lib/i18n'
  import { now } from '$lib/live/now.svelte'
  import Button from '$ui/Button.svelte'
  import IconButton from '$ui/IconButton.svelte'
  import Spinner from '$ui/Spinner.svelte'
  import { base } from './paths'
  import type { Work } from './work.svelte'

  /** Uploads and long operations: what runs, what failed, and how many still wait. */
  let { work }: { work: Work } = $props()

  const running = $derived(work.jobs.filter((j) => j.state === 'running'))
  const failed = $derived(work.jobs.filter((j) => j.state === 'failed'))
  /** Mostly one: when the connection breaks, every upload says the same. */
  const reasons = $derived([...new Set(failed.map((j) => j.error))])
  const waiting = $derived(work.jobs.length - running.length - failed.length)

  // What ends in a blink is not worth moving the page for.
  let shown = $state(false)
  $effect(() => {
    if (!work.jobs.length) {
      shown = false
      return
    }
    if (failed.length) shown = true
    const timer = setTimeout(() => (shown = true), 400)
    return () => clearTimeout(timer)
  })

  const share = $derived(work.bytes ? work.sent / work.bytes : 0)
  const left = $derived.by(() => {
    void now.at
    const seconds = (Date.now() - work.since) / 1000
    if (seconds < 3 || !work.sent) return ''
    return t('files.upload.left', { time: fmt.duration(Math.max(1, ((work.bytes - work.sent) / work.sent) * seconds)) })
  })
</script>

{#if shown && work.jobs.length}
  <section aria-label={t('files.working')}>
    {#if failed.length}
      <header class="failed">
        <TriangleAlert size={16} />
        <span class="why">
          <b class="num" role="alert">{failed.length > 1 ? t('files.upload.failed', { n: failed.length }) : t('files.upload.failed.one', { name: base(failed[0]!.path) })}</b>
          {#each reasons as reason (reason)}<small>{reason}</small>{/each}
        </span>
        <Button size="small" onclick={() => failed.forEach((job) => work.retry(job))}>{t('ui.retry')}</Button>
        <IconButton icon={X} label={t('ui.dismiss')} onclick={() => failed.forEach((job) => work.dismiss(job))} />
      </header>
    {/if}
    {#if work.uploading}
      <header>
        <b class="num" aria-live="polite">{t('files.upload.progress', { done: work.done + 1 > work.count ? work.count : work.done + 1, total: work.count })}</b>
        <span class="num">{t('files.upload.sent', { sent: fmt.bytes(work.sent), total: fmt.bytes(work.bytes) })}</span>
        <span class="num left">{left}</span>
        <Button size="small" variant="quiet" onclick={() => work.cancelAll()}>{t('files.upload.cancel_all')}</Button>
      </header>
      <div class="bar" role="progressbar" aria-valuenow={Math.round(share * 100)} aria-label={t('files.upload')}>
        <i style:transform="scaleX({share})"></i>
      </div>
    {/if}
    {#if running.length}<ul>
      {#each running as job (job)}
        <li>
          <Spinner size={15} />
          {#if job.kind === 'upload'}
            <span class="what"><span class="clip" title={job.path}>{base(job.path)}</span></span>
            <span class="num share">{job.size ? fmt.percent(Math.floor((job.sent / job.size) * 100)) : ''}</span>
            <IconButton icon={X} label={t('files.upload.cancel', { name: base(job.path) })} onclick={() => work.cancel(job)} />
          {:else}
            <span class="what"><span class="clip" title={job.path}>{t(`files.job.${job.kind}`, { name: base(job.path) })}</span></span>
          {/if}
        </li>
      {/each}
    </ul>{/if}
    {#if waiting}<p>{t('files.upload.waiting', { n: waiting })}</p>{/if}
  </section>
{/if}

<style>
  section {
    margin-bottom: 16px;
    border: 1px solid var(--line);
    border-radius: var(--r-panel);
    background: var(--surface);
    overflow: hidden;
  }
  header {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 2px 14px;
    padding: 8px 8px 8px 16px;
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  b {
    font-size: var(--t-14);
    font-weight: 650;
    color: var(--ink);
  }
  .left {
    flex: 1;
    color: var(--ink-3);
  }
  .bar {
    height: 3px;
    background: var(--press);
  }
  i {
    display: block;
    height: 100%;
    background: var(--gold);
    transform-origin: left;
    transition: transform var(--calm) linear;
  }
  ul {
    max-height: 232px;
    overflow: auto;
    padding: 4px 0;
  }
  li {
    display: grid;
    grid-template-columns: 16px minmax(0, 1fr) auto var(--control);
    align-items: center;
    gap: 0 12px;
    min-height: 38px;
    padding: 0 8px 0 16px;
    color: var(--ink-2);
  }
  .what {
    display: grid;
    color: var(--ink);
  }
  .share {
    font-size: var(--t-13);
    text-align: right;
  }
  .failed {
    flex-wrap: nowrap;
    align-items: flex-start;
    gap: 12px;
  }
  .failed:not(:last-child) {
    border-bottom: 1px solid var(--line);
  }
  .failed > :global(svg) {
    margin-top: 9px;
    color: var(--bad);
  }
  .why {
    flex: 1;
    min-width: 0;
    padding: 6px 0;
  }
  small {
    display: block;
    font-size: var(--t-13);
  }
  p {
    padding: 0 16px 10px 44px;
    font-size: var(--t-13);
    color: var(--ink-3);
  }
  @media (max-width: 599px) {
    header > :global(:last-child) {
      margin-left: auto;
    }
    .left {
      display: none;
    }
  }
</style>
