<script lang="ts">
  import Check from '@lucide/svelte/icons/check'
  import CircleQuestionMark from '@lucide/svelte/icons/circle-question-mark'
  import Download from '@lucide/svelte/icons/download'
  import { api, ApiError, type AddonProject } from '$lib/api'
  import { fmt, t } from '$lib/i18n'
  import { href, router } from '$lib/router/router.svelte'
  import Button from '$ui/Button.svelte'
  import EmptyState from '$ui/EmptyState.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import SearchInput from '$ui/SearchInput.svelte'
  import Segmented from '$ui/Segmented.svelte'
  import Select from '$ui/Select.svelte'
  import Skeleton from '$ui/Skeleton.svelte'
  import Time from '$ui/Time.svelte'
  import { untrack } from 'svelte'
  import AddonIcon from './AddonIcon.svelte'
  import type { Shelf } from './shelf.svelte'

  /** Finds plugins or mods that fit this server. The search lives in the address. */
  interface Props {
    shelf: Shelf
    server: string
    write: boolean
    onopen: (project: AddonProject) => void
  }
  let { shelf, server, write, onopen }: Props = $props()

  const SORTS = ['relevance', 'downloads', 'updated'] as const
  type Sort = (typeof SORTS)[number]
  const query = $derived(router.query.get('q') ?? '')
  /** Without words nothing matches better than anything else; then what most people use comes first. */
  const usual = $derived<Sort>(query.trim() ? 'relevance' : 'downloads')
  const sorts = $derived(SORTS.filter((s) => s !== 'relevance' || usual === s))
  const sort = $derived(sorts.find((s) => s === router.query.get('sort')) ?? usual)
  const sources = $derived(shelf.list!.sources)
  const source = $derived(sources.find((s) => s === router.query.get('source')) ?? sources[0] ?? '')

  let found = $state.raw<AddonProject[] | null>(null)
  let next = $state<string>()
  let error = $state('')
  let looking = $state(false)
  let more = $state(false)
  let turn = 0

  async function search(cursor?: string) {
    const mine = cursor ? turn : ++turn
    looking = true
    try {
      const page = await api.addons.search(server, { q: query.trim(), source, sort: sort === 'relevance' ? undefined : sort, cursor })
      if (mine !== turn) return
      found = cursor ? [...(found ?? []), ...page.items] : page.items
      next = page.next_cursor
      error = ''
    } catch (e) {
      if (mine !== turn) return
      error = e instanceof ApiError ? e.message : t('error.internal')
      if (!cursor) found = null
    } finally {
      if (mine === turn) looking = false
    }
  }
  $effect(() => {
    void [query, source, sort]
    // Not a request for every letter.
    const timer = setTimeout(() => void search(), untrack(() => found) ? 250 : 0)
    return () => clearTimeout(timer)
  })

  async function showMore() {
    more = true
    await search(next)
    more = false
  }

  /** From the list, not from the result: it changes while the results stay. */
  const has = (p: AddonProject) => shelf.list!.items.some((a) => a.source === p.source && a.project_id === p.id)
</script>

<div class="tools">
  <div class="search"><SearchInput value={query} label={t('addons.search')} onsearch={(q) => router.setQuery({ q: q || undefined })} /></div>
  {#if sources.length > 1}
    <Segmented
      label={t('addons.source')}
      value={source}
      onchange={(v) => router.setQuery({ source: v === sources[0] ? undefined : v })}
      options={sources.map((s) => ({ value: s, label: t(`addons.source.${s as 'modrinth'}`) }))}
    />
  {/if}
  <span class="sort">
    <Select
      inline
      aria-label={t('addons.sort')}
      bind:value={() => sort, (v: Sort) => router.setQuery({ sort: v === usual ? undefined : v })}
      options={sorts.map((s) => ({ value: s, label: t(`addons.sort.${s}`) }))}
    />
  </span>
</div>

{#if error && !found && !shelf.list!.game_version}
  <!-- Nothing to retry: the panel first has to learn which version this is. -->
  <EmptyState icon={CircleQuestionMark} text={error}>
    <Button href={href('server.settings', { id: server })}>{t('notice.settings')}</Button>
  </EmptyState>
{:else if error && !found}
  <ErrorState message={error} retry={() => search()} />
{:else if !found}
  <Skeleton height={92} count={6} gap={1} />
{:else if !found.length}
  <EmptyState text={query ? t('addons.nothing', { query }) : t('addons.nothing.all')} />
{:else}
  <ul class={{ looking: looking && !more }} aria-label={t('addons.results')} aria-busy={looking}>
    {#each found as project (`${project.source}/${project.id}`)}
      {const busy = $derived(shelf.isBusy(`${project.source}/${project.id}`))}
      <li>
        <AddonIcon src={project.icon} name={project.name} size={52} />
        <div class="words">
          <h2><button type="button" onclick={() => onopen(project)}>{project.name}</button><small>{t('addons.by', { name: project.author })}</small></h2>
          <p>{project.summary}</p>
          <div class="facts num">
            <span title={t('addons.downloads')}><Download size={13} />{fmt.compact(project.downloads)}</span>
            <span>{t('addons.changed')} <Time at={project.updated_at} /></span>
          </div>
        </div>
        <div class="act">
          {#if has(project)}
            <span class="has"><Check size={16} strokeWidth={2.4} />{t('addons.has')}</span>
          {:else if write}
            <Button size="small" {busy} aria-label={t('addons.install.name', { name: project.name })} onclick={() => shelf.install(project)}>{t('addons.install')}</Button>
          {/if}
        </div>
      </li>
    {/each}
  </ul>
  {#if next}<footer><Button onclick={showMore} busy={more}>{t('addons.more')}</Button></footer>{/if}
{/if}

<style>
  .tools {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 10px;
    margin-bottom: 16px;
  }
  .search {
    flex: 0 1 340px;
  }
  .sort {
    margin-left: auto;
  }
  ul {
    border: 1px solid var(--line);
    border-radius: var(--r-panel);
    background: var(--surface);
    transition: opacity var(--calm);
  }
  /* The old results stay, quieter, until the new ones are here. */
  .looking {
    opacity: 0.55;
  }
  li {
    position: relative;
    display: grid;
    grid-template-columns: 52px minmax(0, 1fr) auto;
    align-items: center;
    gap: 0 18px;
    padding: 16px 16px 16px 18px;
  }
  li + li {
    border-top: 1px solid var(--line);
  }
  h2 {
    display: flex;
    flex-wrap: wrap;
    align-items: baseline;
    gap: 0 8px;
  }
  h2 button {
    font-size: var(--t-16);
    font-weight: 600;
    letter-spacing: -0.01em;
    text-align: left;
  }
  /* The whole row opens the project; installing lies above. */
  h2 button::after {
    content: '';
    position: absolute;
    inset: 0;
  }
  h2 button:focus-visible {
    outline: none;
  }
  h2 button:focus-visible::after {
    outline: 2px solid var(--gold-ink);
    outline-offset: -2px;
    border-radius: 9px;
  }
  @media (hover: hover) {
    li:hover {
      background: var(--raised);
    }
    li:first-child:hover {
      border-radius: 9px 9px 0 0;
    }
    li:last-child:hover {
      border-radius: 0 0 9px 9px;
    }
  }
  small {
    font-weight: 400;
    font-size: var(--t-13);
    color: var(--ink-3);
  }
  p {
    display: -webkit-box;
    max-width: 82ch;
    overflow: hidden;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    color: var(--ink-2);
  }
  .facts {
    display: flex;
    flex-wrap: wrap;
    gap: 0 16px;
    margin-top: 3px;
    font-size: var(--t-13);
    color: var(--ink-3);
  }
  .facts span {
    display: inline-flex;
    align-items: center;
    gap: 5px;
  }
  .act {
    position: relative;
    z-index: 1;
  }
  .has {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: var(--t-13);
    font-weight: 600;
    color: var(--ok);
  }
  footer {
    display: grid;
    justify-items: center;
    margin-top: 20px;
  }
  @media (max-width: 719px) {
    .search {
      flex: 1 1 100%;
    }
    .sort {
      margin-left: 0;
    }
    li {
      grid-template-columns: 44px minmax(0, 1fr);
      gap: 0 14px;
      align-items: start;
      padding: 14px;
    }
    li > :global(:first-child) {
      --size: 44px !important;
    }
    .act {
      grid-column: 2;
      justify-self: start;
      margin-top: 10px;
    }
  }
</style>
