<script lang="ts">
  import { api, ApiError, type Import } from '$lib/api'
  import { confirm } from '$lib/confirm.svelte'
  import { t } from '$lib/i18n'
  import { href, router } from '$lib/router/router.svelte'
  import { toasts } from '$lib/toasts.svelte'
  import Button from '$ui/Button.svelte'
  import EmptyState from '$ui/EmptyState.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import PageHeader from '$ui/PageHeader.svelte'
  import Skeleton from '$ui/Skeleton.svelte'
  import Plan from './import/Plan.svelte'
  import Progress from './import/Progress.svelte'

  /** One import: first the plan to choose from, then how it goes. */
  let { id }: { id: string } = $props()

  const EVERY = 1500

  let job = $state.raw<Import | null>(null)
  let error = $state.raw<ApiError | null>(null)

  async function load() {
    try {
      job = await api.imports.get(id)
      error = null
    } catch (e) {
      if (!(e instanceof ApiError)) throw e
      error = e
    }
  }
  $effect(() => {
    void id
    void load()
  })
  const running = $derived(job?.state === 'running')
  $effect(() => {
    if (!running) return
    const timer = setInterval(() => !document.hidden && void load(), EVERY)
    return () => clearInterval(timer)
  })

  /** After failures the plan can be opened again, to change a template or bring over what was left out. */
  let choosing = $state(false)
  const planned = $derived(job?.state === 'planned' || (choosing && job?.state === 'failed'))
  const host = $derived(job?.url.replace(/^https?:\/\//, '') ?? '')
  const panel = $derived(job?.panel === 'pelican' ? 'Pelican' : 'Pterodactyl')

  /** Ends a running import; afterwards, or before it began, removes it and its keys. */
  async function remove() {
    const yes = await confirm({
      title: t(running ? 'import.cancel.title' : 'import.forget.title'),
      body: t(running ? 'import.cancel.text' : 'import.forget.text'),
      action: t(running ? 'import.cancel' : 'import.forget'),
      dismiss: running ? t('ui.keep_going') : undefined,
      danger: true,
      run: () => api.imports.remove(id),
    })
    if (!yes) return
    if (running) return void load()
    toasts.ok(t('import.forgotten'))
    void router.go(href('admin.import'))
  }

  const back = { href: href('admin.import'), label: t('nav.import') }
</script>

<svelte:head><title>{t('import.title')}</title></svelte:head>

{#if !job}
  <PageHeader title={t('import.title')} {back} />
  {#if error?.code === 'not_found'}
    <EmptyState text={t('import.missing')}><Button href={back.href}>{t('import.again')}</Button></EmptyState>
  {:else if error}
    <ErrorState message={error.message} retry={load} />
  {:else}
    <Skeleton height={72} count={5} gap={1} />
  {/if}
{:else}
  <PageHeader title={t(planned ? 'import.plan' : running ? 'import.running' : `import.ended.${job.state as 'done' | 'failed' | 'cancelled'}`)} text={t('import.from', { panel, host })} {back}>
    {#snippet actions()}
      <Button variant={running ? 'danger' : 'plain'} onclick={remove}>{t(running ? 'import.cancel' : 'import.forget')}</Button>
    {/snippet}
  </PageHeader>
  {#if planned}<Plan {job} onstarted={async () => (await load(), (choosing = false))} />{:else}<Progress {job} onchanged={load} onchoose={() => (choosing = true)} />{/if}
{/if}
