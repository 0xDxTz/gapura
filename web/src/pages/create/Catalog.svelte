<script lang="ts">
  import BadgeCheck from '@lucide/svelte/icons/badge-check'
  import type { Node, TemplateSummary } from '$lib/api'
  import { i18n, t } from '$lib/i18n'
  import { session } from '$lib/live/session.svelte'
  import { href, router } from '$lib/router/router.svelte'
  import { search } from '$lib/search'
  import { byCategory, categoryKey } from '$lib/server/categories'
  import { fitsSome } from '$lib/server/systems'
  import Button from '$ui/Button.svelte'
  import EmptyState from '$ui/EmptyState.svelte'
  import PageHeader from '$ui/PageHeader.svelte'
  import SearchInput from '$ui/SearchInput.svelte'
  import Swatch from './Swatch.svelte'

  let { templates, nodes }: { templates: TemplateSummary[]; nodes: Node[] } = $props()

  const query = $derived(router.query.get('q') ?? '')
  const found = $derived(search(templates, query, (x) => [x.name, x.game, t(categoryKey(x.category)), x.description, i18n.game(x.description)]))
  const usable = $derived(found.filter((x) => fitsSome(x.systems, nodes)))
  const elsewhere = $derived(found.filter((x) => !fitsSome(x.systems, nodes)))
  // While searching the best match comes first, so there are no groups to break the order.
  const groups = $derived(query ? [{ category: '', rows: usable }] : byCategory(usable))

  /** Two games with one name: the first question of everybody who is new here. */
  const pick = (id: string) => usable.find((x) => x.id === id)
  const bedrock = $derived(pick('minecraft-bedrock'))
  const paper = $derived(pick('minecraft-paper'))

  /** Enter opens the first match. */
  function submit(e: Event) {
    e.preventDefault()
    if (query && usable[0]) void router.go(href('server.create', undefined, { template: usable[0].id }))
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
    {#if category === 'minecraft' && bedrock && paper}
      <p class="why">
        {t('create.which.phone')} <a href={href('server.create', undefined, { template: bedrock.id })}>{bedrock.name}</a>.
        {t('create.which.java')} <a href={href('server.create', undefined, { template: paper.id })}>{paper.name}</a>.
        {t('create.which.apart')}
      </p>
    {/if}
    <ul>
      {#each rows as template (template.id)}<li><Swatch {template} /></li>{/each}
    </ul>
  </section>
{/each}
{#if elsewhere.length}
  <section>
    <h2>{t('create.elsewhere')}</h2>
    <p class="why">{t('create.elsewhere.text')}</p>
    <ul>
      {#each elsewhere as template (template.id)}<li><Swatch {template} unfit /></li>{/each}
    </ul>
  </section>
{/if}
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
  .why {
    max-width: 70ch;
    margin: -6px 0 12px;
    font-size: var(--t-13);
    color: var(--ink-2);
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
