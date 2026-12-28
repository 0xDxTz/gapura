<script lang="ts">
  import BadgeCheck from '@lucide/svelte/icons/badge-check'
  import type { TemplateSummary } from '$lib/api'
  import { t } from '$lib/i18n'
  import { session } from '$lib/live/session.svelte'
  import { href, router } from '$lib/router/router.svelte'
  import { search } from '$lib/search'
  import { byCategory, categoryKey } from '$lib/server/categories'
  import Button from '$ui/Button.svelte'
  import EmptyState from '$ui/EmptyState.svelte'
  import PageHeader from '$ui/PageHeader.svelte'
  import SearchInput from '$ui/SearchInput.svelte'
  import Swatch from './Swatch.svelte'

  let { templates }: { templates: TemplateSummary[] } = $props()

  const query = $derived(router.query.get('q') ?? '')
  const found = $derived(search(templates, query, (x) => [x.name, x.game, t(categoryKey(x.category)), x.description]))
  // While searching the best match comes first, so there are no groups to break the order.
  const groups = $derived(query ? [{ category: '', rows: found }] : byCategory(found))

  /** Enter opens the first match. */
  function submit(e: Event) {
    e.preventDefault()
    if (query && found[0]) void router.go(href('server.create', undefined, { template: found[0].id }))
  }
</script>

<PageHeader title={t('create.title')} back={{ href: href('home'), label: t('home.title') }}>
  <p class="legend">
    {t('create.text')}
    <span><BadgeCheck size={15} strokeWidth={2} />{t('template.verified.text')}</span>
  </p>
</PageHeader>

<form role="search" onsubmit={submit}>
  <!-- svelte-ignore a11y_autofocus -->
  <SearchInput
    label={t('create.search')}
    value={query}
    onsearch={(q) => router.setQuery({ q: q || undefined })}
    autofocus={matchMedia('(pointer: fine)').matches}
  />
</form>

{#each groups as { category, rows } (category)}
  <section>
    {#if category}<h2>{t(categoryKey(category))}</h2>{/if}
    <ul>
      {#each rows as template (template.id)}<li><Swatch {template} /></li>{/each}
    </ul>
  </section>
{/each}
{#if !found.length}
  <EmptyState text={t(session.admin ? 'create.nothing.admin' : 'create.nothing', { query })}>
    <div class="ways">
      <Button onclick={() => router.setQuery({ q: undefined })}>{t('create.show_all')}</Button>
      {#if session.admin}<Button href={href('admin.templates', undefined, { import: '1' })}>{t('templates.import')}</Button>{/if}
    </div>
  </EmptyState>
{/if}

<style>
  .legend {
    display: flex;
    flex-wrap: wrap;
    gap: 2px 20px;
  }
  .legend span {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  form {
    max-width: 420px;
    margin-bottom: 28px;
  }
  section + section {
    margin-top: 32px;
  }
  h2 {
    margin-bottom: 10px;
    font-weight: 650;
  }
  ul {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(320px, 1fr));
    gap: 12px;
  }
  .ways {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 8px;
  }
  @media (max-width: 719px) {
    ul {
      grid-template-columns: 1fr;
      gap: 10px;
    }
    form {
      max-width: none;
      margin-bottom: 20px;
    }
  }
</style>
