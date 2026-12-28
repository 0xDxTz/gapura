<script lang="ts">
  import BadgeCheck from '@lucide/svelte/icons/badge-check'
  import FileInput from '@lucide/svelte/icons/file-input'
  import { api, ApiError, type TemplateSummary } from '$lib/api'
  import { fmt, t } from '$lib/i18n'
  import { href, router } from '$lib/router/router.svelte'
  import { search } from '$lib/search'
  import { byCategory, categoryKey } from '$lib/server/categories'
  import Button from '$ui/Button.svelte'
  import Emblem from '$ui/Emblem.svelte'
  import EmptyState from '$ui/EmptyState.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import PageHeader from '$ui/PageHeader.svelte'
  import SearchInput from '$ui/SearchInput.svelte'
  import Segmented from '$ui/Segmented.svelte'
  import Skeleton from '$ui/Skeleton.svelte'
  import Table from '$ui/Table.svelte'
  import Import from './templates/Import.svelte'

  type Filter = 'all' | 'builtin' | 'imported'

  let templates = $state.raw<TemplateSummary[] | null>(null)
  let error = $state('')

  async function load() {
    try {
      templates = await api.templates.list()
      error = ''
    } catch (e) {
      error = e instanceof ApiError ? e.message : t('error.internal')
    }
  }
  void load()

  const importing = $derived(router.query.has('import'))
  const query = $derived(router.query.get('q') ?? '')
  const filter = $derived((router.query.get('show') as Filter) ?? 'all')
  const belongs = (x: TemplateSummary, f: Filter) => f === 'all' || x.builtin === (f === 'builtin')
  const found = $derived(search(templates ?? [], query, (x) => [x.name, x.game, t(categoryKey(x.category)), x.id]))
  const shown = $derived.by(() => {
    const rows = found.filter((x) => belongs(x, filter))
    return query ? rows : byCategory(rows).flatMap((g) => g.rows)
  })
  const count = (f: Filter) => found.filter((x) => belongs(x, f)).length
</script>

<svelte:head><title>{t('nav.templates')}</title></svelte:head>

{#if importing}
  <PageHeader title={t('templates.import')} text={t('templates.import.text')} back={{ href: href('admin.templates'), label: t('nav.templates') }} />
  <Import />
{:else}
  <PageHeader title={t('nav.templates')} text={t('templates.text')}>
    {#snippet actions()}
      <Button variant="primary" icon={FileInput} href={href('admin.templates', undefined, { import: '1' })}>{t('templates.import.short')}</Button>
    {/snippet}
  </PageHeader>

  {#if !templates}
    {#if error}<ErrorState message={error} retry={load} />{:else}<Skeleton height={60} count={8} gap={1} />{/if}
  {:else}
    <div class="tools">
      <div class="search"><SearchInput label={t('templates.search')} value={query} onsearch={(q) => router.setQuery({ q: q || undefined })} /></div>
      <Segmented
        label={t('home.filter')}
        value={filter}
        onchange={(v) => router.setQuery({ show: v === 'all' ? undefined : v })}
        options={[
          { value: 'all', label: t('home.all'), count: count('all') },
          { value: 'builtin', label: t('templates.builtin'), count: count('builtin') },
          { value: 'imported', label: t('templates.imported'), count: count('imported') },
        ]}
      />
    </div>
    {#if shown.length}
      <Table
        label={t('nav.templates')}
        columns={[
          { key: 'template', label: t('templates.template') },
          { key: 'category', label: t('templates.category'), width: '19%' },
          { key: 'source', label: t('templates.source'), width: '22%' },
          { key: 'memory', label: t('stat.memory'), width: '12%', align: 'end' },
          { key: 'servers', label: t('home.title'), width: '12%', align: 'end' },
        ]}
        rows={shown}
        rowKey={(x) => x.id}
        href={(x) => href('admin.template', { id: x.id })}
      >
        {#snippet cell(x, column)}
          {#if column === 'template'}
            <span class="who">
              <Emblem seed={x.id} color={x.color} size={36} />
              <span><b class="clip">{x.name}</b>{#if x.game !== x.name}<small class="clip">{x.game}</small>{/if}</span>
            </span>
          {:else if column === 'category'}{t(categoryKey(x.category))}
          {:else if column === 'source'}
            {#if !x.builtin}{t('templates.imported')}
            {:else if x.verified}<span class="mark"><BadgeCheck size={15} />{t('template.verified')}</span>
            {:else}<span class="dim">{t('template.unverified')}</span>{/if}
          {:else if column === 'memory'}{fmt.megabytes(x.limits.memory_mb)}
          {:else}<span class={{ dim: !x.server_count }}>{fmt.count(x.server_count)}</span>{/if}
        {/snippet}
      </Table>
    {:else}
      <EmptyState text={t(filter === 'imported' && !query ? 'templates.none_imported' : 'templates.nothing')}>
        {#if filter === 'imported' && !query}
          <Button href={href('admin.templates', undefined, { import: '1' })}>{t('templates.import')}</Button>
        {:else}
          <Button onclick={() => router.setQuery({ q: undefined, show: undefined })}>{t('templates.show_all')}</Button>
        {/if}
      </EmptyState>
    {/if}
  {/if}
{/if}

<style>
  .tools {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
    margin-bottom: 16px;
  }
  .search {
    flex: 0 1 260px;
  }
  .who {
    display: flex;
    align-items: center;
    gap: 14px;
    min-width: 0;
    line-height: 1.35;
  }
  .who span {
    display: grid;
    min-width: 0;
  }
  b {
    font-weight: 600;
  }
  small {
    font-weight: 400;
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  .mark {
    display: inline-flex;
    align-items: center;
    gap: 6px;
  }
  .mark :global(svg),
  .dim {
    color: var(--ink-3);
  }
  @media (max-width: 719px) {
    .search {
      flex: 1 1 100%;
    }
  }
</style>
