<script lang="ts">
  import Check from '@lucide/svelte/icons/check'
  import CircleDashed from '@lucide/svelte/icons/circle-dashed'
  import Minus from '@lucide/svelte/icons/minus'
  import RefreshCw from '@lucide/svelte/icons/refresh-cw'
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert'
  import { api, type Import, type ImportServer } from '$lib/api'
  import { Form } from '$lib/form.svelte'
  import { fmt, i18n, t } from '$lib/i18n'
  import { href } from '$lib/router/router.svelte'
  import Button from '$ui/Button.svelte'
  import FormError from '$ui/FormError.svelte'
  import Meter from '$ui/Meter.svelte'
  import Rows from '$ui/Rows.svelte'
  import Spinner from '$ui/Spinner.svelte'
  import People from './People.svelte'

  /** How a started import goes, and what is left to do when it has ended. */
  let { job, onchanged, onchoose }: { job: Import; onchanged: () => unknown; onchoose: () => void } = $props()

  const STATES = ['waiting', 'creating', 'packing', 'copying', 'done', 'failed', 'skipped'] as const
  const stateOf = (s: ImportServer) => STATES.find((x) => x === s.state) ?? 'waiting'
  const busy = (s: ImportServer) => ['creating', 'packing', 'copying'].includes(s.state)

  const servers = $derived(job.servers.filter((s) => s.state !== 'new' && s.state !== 'skipped'))
  const left = $derived(job.servers.filter((s) => s.state === 'skipped' || s.state === 'new'))
  const done = $derived(servers.filter((s) => s.state === 'done').length)
  const failed = $derived(servers.filter((s) => s.state === 'failed'))
  const running = $derived(job.state === 'running')
  /** Only while something failed does the panel keep the old panel's keys. */
  const open = $derived(job.state === 'failed')

  const retry = new Form()
  const again = (list: ImportServer[]) =>
    retry.submit(async () => {
      await api.imports.run(job.id, { users: [], servers: list.map((s) => ({ source_id: s.source_id, files: job.can_files })) })
      await onchanged()
    })
</script>

<div class="stack">
  {#if job.error}<FormError message={i18n.server(job.error)} />{/if}

  {#if servers.length}
    <section>
      <div class="total">
        <p role="status"><b class="num">{t('import.progress', { done, n: servers.length })}</b>{#if failed.length}<span class="bad">{t('import.failed.n', { n: failed.length })}</span>{/if}</p>
        {#if failed.length > 1 && open}
          <Button size="small" icon={RefreshCw} busy={retry.busy} onclick={again(failed)}>{t('import.retry.all')}</Button>
        {/if}
      </div>
      <Meter label={t('import.running')} value={done + failed.length} max={servers.length} progress />
      <FormError message={retry.message} />
      <Rows label={t('home.title')} rows={servers} rowKey={(s) => s.source_id}>
        {#snippet row(s)}
          {const state = $derived(stateOf(s))}
          <article>
            <span class={['mark', state]}>
              {#if state === 'done'}<Check size={18} strokeWidth={2.4} />
              {:else if state === 'failed'}<TriangleAlert size={18} />
              {:else if busy(s)}<Spinner size={18} />
              {:else}<CircleDashed size={18} />{/if}
            </span>
            <div class="name">
              <h3 class="clip">{#if s.server_id && state === 'done'}<a href={href('server.console', { id: s.server_id })}>{s.name}</a>{:else}{s.name}{/if}</h3>
              <p>{s.owner} · {s.template_name}</p>
            </div>
            <div class="state">
              {#if busy(s) && s.percent >= 0}
                <span class="num">{t(`import.step.${state}`)} <b>{fmt.percent(s.percent)}</b></span>
                <Meter label={s.name} value={s.percent} max={100} progress />
              {:else}
                <span class={state}>{t(`import.step.${state}`)}</span>
              {/if}
            </div>
            <div class="act">
              {#if state === 'done' && s.server_id}<Button size="small" href={href('server.console', { id: s.server_id })}>{t('import.server.open')}</Button>
              {:else if state === 'failed' && open}<Button size="small" icon={RefreshCw} busy={retry.busy} onclick={again([s])}>{t('ui.retry')}</Button>{/if}
            </div>
            {#if s.error}<p class="error">{i18n.server(s.error)}</p>{/if}
          </article>
        {/snippet}
      </Rows>
    </section>
  {/if}

  {#if !running}
    <People users={job.users} />
    {#if done}
      <section>
        <h2>{t('import.next')}</h2>
        <ol>
          <li>{t('import.next.stop')}</li>
          <li>{t('import.next.start')}</li>
          <li>{t('import.next.address')}</li>
        </ol>
      </section>
    {/if}
    {#if left.length}
      <div class="left">
        <Minus size={15} />
        <p>
          {t('import.left', { names: left.map((s) => s.name).join(', ') })}
          {#if open}<button type="button" onclick={onchoose}>{t('import.more')}</button>{:else}<a href={href('admin.import')}>{t('import.again')}</a>{/if}
        </p>
      </div>
    {/if}
  {:else}
    <p class="left">{t('import.leave')}</p>
  {/if}
</div>

<style>
  .stack {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 32px;
  }
  section {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 14px;
  }
  .total {
    display: flex;
    align-items: center;
    justify-content: space-between;
    min-height: 32px;
    margin-bottom: -6px;
  }
  .total b {
    font-size: var(--t-16);
    font-weight: 650;
  }
  .bad {
    margin-left: 12px;
    color: var(--bad);
  }
  article {
    display: grid;
    grid-template-columns: 20px minmax(0, 1fr) 200px 130px;
    align-items: center;
    gap: 4px 18px;
    min-height: 68px;
    padding: 12px 18px;
  }
  .mark {
    color: var(--ink-3);
  }
  .mark.done {
    color: var(--ok);
  }
  .mark.failed {
    color: var(--bad);
  }
  .mark:is(.creating, .packing, .copying) {
    color: var(--warn);
  }
  h2 {
    font-size: var(--t-16);
    font-weight: 650;
  }
  h3 {
    font-size: var(--t-16);
    font-weight: 600;
    letter-spacing: -0.01em;
  }
  h3 a {
    color: inherit;
    text-decoration: none;
  }
  h3 a:hover {
    text-decoration: underline;
  }
  .name p,
  .state {
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  .state {
    display: grid;
    gap: 6px;
  }
  .state b {
    font-weight: 600;
    color: var(--ink);
  }
  .state .failed {
    font-weight: 600;
    color: var(--bad);
  }
  .act {
    justify-self: end;
  }
  .error {
    grid-column: 2 / -1;
    max-width: 80ch;
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  ol {
    display: grid;
    gap: 6px;
    margin-top: -6px;
    padding-left: 20px;
    list-style: decimal;
    color: var(--ink-2);
  }
  .left {
    display: flex;
    gap: 8px;
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  .left button {
    font-weight: 600;
    color: var(--gold-ink);
  }
  .left button:hover {
    text-decoration: underline;
  }
  .left :global(svg) {
    margin-top: 2px;
  }
  @media (max-width: 719px) {
    article {
      grid-template-columns: 20px minmax(0, 1fr) auto;
      gap: 4px 14px;
      padding: 12px 14px;
    }
    .state {
      grid-column: 2 / -1;
    }
    .act {
      grid-column: 3;
      grid-row: 1;
    }
    .act:empty {
      display: none;
    }
  }
</style>
