<script lang="ts">
  import Ban from '@lucide/svelte/icons/ban'
  import Plus from '@lucide/svelte/icons/plus'
  import ShieldCheck from '@lucide/svelte/icons/shield-check'
  import { api, ApiError, type User } from '$lib/api'
  import { fmt, t } from '$lib/i18n'
  import { href, router } from '$lib/router/router.svelte'
  import { search } from '$lib/search'
  import Button from '$ui/Button.svelte'
  import EmptyState from '$ui/EmptyState.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import Meter from '$ui/Meter.svelte'
  import PageHeader from '$ui/PageHeader.svelte'
  import SearchInput from '$ui/SearchInput.svelte'
  import Segmented from '$ui/Segmented.svelte'
  import Skeleton from '$ui/Skeleton.svelte'
  import Table from '$ui/Table.svelte'
  import Time from '$ui/Time.svelte'
  import UserLabel from '$ui/UserLabel.svelte'
  import NewUser from './users/NewUser.svelte'

  type Filter = 'all' | 'admin' | 'suspended'

  let users = $state.raw<User[] | null>(null)
  let error = $state('')

  async function load() {
    try {
      users = (await api.users.list()).toSorted((a, b) => a.username.localeCompare(b.username))
      error = ''
    } catch (e) {
      error = e instanceof ApiError ? e.message : t('error.internal')
    }
  }
  void load()

  const query = $derived(router.query.get('q') ?? '')
  const filter = $derived((router.query.get('show') as Filter) ?? 'all')
  const adding = $derived(router.query.has('add'))
  const belongs = (user: User, f: Filter) => f === 'all' || (f === 'admin' ? user.role === 'admin' : user.suspended)
  const found = $derived(search(users ?? [], query, (u) => [u.username, u.email]))
  const shown = $derived(found.filter((u) => belongs(u, filter)))
  const count = (f: Filter) => found.filter((u) => belongs(u, f)).length
</script>

<svelte:head><title>{t('nav.users')}</title></svelte:head>

<PageHeader title={t('nav.users')} text={t('users.text')}>
  {#snippet actions()}<Button variant="primary" icon={Plus} onclick={() => router.setQuery({ add: '1' })}>{t('users.create')}</Button>{/snippet}
</PageHeader>

{#snippet share(used: number, max: number, limited: boolean, text: (n: number) => string, label: string)}
  <span class="share num">
    <span>{text(used)}{#if limited}<small>{t('stat.of', { max: text(max) })}</small>{/if}</span>
    {#if limited}<Meter {label} value={used} {max} />{/if}
  </span>
{/snippet}

{#if !users}
  {#if error}<ErrorState message={error} retry={load} />{:else}<Skeleton height={60} count={5} gap={1} />{/if}
{:else}
  <div class="tools">
    <div class="search"><SearchInput label={t('users.search')} value={query} onsearch={(q) => router.setQuery({ q: q || undefined })} /></div>
    <Segmented
      label={t('home.filter')}
      value={filter}
      onchange={(v) => router.setQuery({ show: v === 'all' ? undefined : v })}
      options={[
        { value: 'all', label: t('home.all'), count: count('all') },
        { value: 'admin', label: t('users.admins'), count: count('admin') },
        { value: 'suspended', label: t('state.suspended'), count: count('suspended') },
      ]}
    />
  </div>
  {#if shown.length}
    <Table
      label={t('nav.users')}
      columns={[
        { key: 'user', label: t('users.name') },
        { key: 'servers', label: t('home.title'), width: '17%' },
        { key: 'memory', label: t('stat.memory'), width: '19%' },
        { key: 'seen', label: t('users.seen'), width: '18%' },
        { key: 'state', label: t('users.state'), width: '16%' },
      ]}
      rows={shown}
      rowKey={(u) => u.id}
      href={(u) => href('admin.user', { id: u.id })}
    >
      {#snippet cell(user, column)}
        {const admin = $derived(user.role === 'admin')}
        {#if column === 'user'}<UserLabel name={user.username} id={user.id} email={user.email} role={user.role} />
        {:else if column === 'servers'}{@render share(user.usage.servers, user.quota.servers, !admin && user.quota.servers > 0, fmt.count, t('home.title'))}
        {:else if column === 'memory'}{@render share(user.usage.memory_mb, user.quota.memory_mb, !admin && user.quota.servers > 0 && user.quota.memory_mb > 0, fmt.megabytes, t('stat.memory'))}
        {:else if column === 'seen'}{#if user.last_login_at}<Time at={user.last_login_at} />{:else}<span class="dim">{t('account.key.never_used')}</span>{/if}
        {:else if user.suspended}<span class="mark bad"><Ban size={15} />{t('state.suspended')}</span>
        {:else if user.totp_enabled}<span class="mark"><ShieldCheck size={15} />{t('users.totp')}</span>
        {:else}<span class="dim">{t('users.active')}</span>{/if}
      {/snippet}
    </Table>
  {:else}
    <EmptyState text={t('users.nothing')}>
      <Button onclick={() => router.setQuery({ q: undefined, show: undefined })}>{t('users.show_all')}</Button>
    </EmptyState>
  {/if}
{/if}

{#if adding}<NewUser onclose={() => router.setQuery({ add: undefined })} onmade={() => void load()} />{/if}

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
  .share {
    display: grid;
    gap: 5px;
    width: min(150px, 100%);
  }
  small {
    margin-left: 5px;
    font-size: var(--t-13);
    color: var(--ink-3);
  }
  .mark {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    white-space: nowrap;
  }
  .mark :global(svg) {
    color: var(--ink-3);
  }
  .bad,
  .bad :global(svg) {
    color: var(--bad);
  }
  .dim {
    color: var(--ink-3);
  }
  @media (max-width: 719px) {
    .search {
      flex: 1 1 100%;
    }
  }
</style>
