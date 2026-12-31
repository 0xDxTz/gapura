<script lang="ts">
  import { api, ApiError, type Node, type TemplateSummary } from '$lib/api'
  import { t } from '$lib/i18n'
  import { session } from '$lib/live/session.svelte'
  import { href, router } from '$lib/router/router.svelte'
  import { canCreateMore, quotaSpent } from '$lib/server/limits'
  import Button from '$ui/Button.svelte'
  import EmptyState from '$ui/EmptyState.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import PageHeader from '$ui/PageHeader.svelte'
  import Skeleton from '$ui/Skeleton.svelte'
  import Catalog from './create/Catalog.svelte'
  import Refused from './create/Refused.svelte'
  import Setup from './create/Setup.svelte'

  // The template is in the address: a link can start with a game already chosen, and Back returns to the shelf.
  const chosen = $derived(router.query.get('template'))

  let templates = $state.raw<TemplateSummary[] | null>(null)
  /** Where servers can go. Some games have no server for some systems. */
  let nodes = $state.raw<Node[]>([])
  let error = $state('')
  /** Survives a change of mind about the game. */
  let name = $state('')

  async function load() {
    try {
      // Usage changes whenever a server is made or deleted, so the quota is asked for again.
      const [list, user, places] = await Promise.all([api.templates.list(), api.account.get(), api.placements()])
      session.user = user
      nodes = places
      templates = list
      error = ''
    } catch (e) {
      error = e instanceof ApiError ? e.message : t('error.internal')
    }
  }
  void load()

  const user = $derived(session.user!)
  const allowed = $derived(session.admin || (session.canCreate && canCreateMore(user.quota, user.usage) && !quotaSpent(user)))

  $effect(() => {
    void chosen
    scrollTo(0, 0)
  })
</script>

<svelte:head><title>{t('home.create')}</title></svelte:head>

{#if error && !templates}
  <PageHeader title={t('home.create')} back={{ href: href('home'), label: t('home.title') }} />
  <ErrorState message={error} retry={load} />
{:else if !templates}
  <PageHeader title={t('create.title')} back={{ href: href('home'), label: t('home.title') }} />
  <Skeleton height={104} count={5} gap={12} />
{:else if !allowed}
  <PageHeader title={t('home.create')} back={{ href: href('home'), label: t('home.title') }} />
  <Refused {user} />
{:else if chosen}
  {const template = $derived(templates.find((x) => x.id === chosen))}
  {#if template}
    {#key template.id}<Setup {template} bind:name />{/key}
  {:else}
    <PageHeader title={t('home.create')} back={{ href: href('server.create'), label: t('create.all') }} />
    <EmptyState text={t('create.unknown', { id: chosen })}>
      <Button href={href('server.create')}>{t('create.all')}</Button>
    </EmptyState>
  {/if}
{:else}
  <Catalog {templates} {nodes} />
{/if}
