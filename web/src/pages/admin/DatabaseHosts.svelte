<script lang="ts">
  import DatabaseIcon from '@lucide/svelte/icons/database'
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import Pencil from '@lucide/svelte/icons/pencil'
  import Plus from '@lucide/svelte/icons/plus'
  import Trash from '@lucide/svelte/icons/trash-2'
  import { api, ApiError, type DatabaseHost } from '$lib/api'
  import { confirm } from '$lib/confirm.svelte'
  import { fmt, i18n, t } from '$lib/i18n'
  import { toasts } from '$lib/toasts.svelte'
  import Button from '$ui/Button.svelte'
  import EmptyState from '$ui/EmptyState.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import IconButton from '$ui/IconButton.svelte'
  import Menu from '$ui/Menu.svelte'
  import Rows from '$ui/Rows.svelte'
  import Skeleton from '$ui/Skeleton.svelte'
  import Head from './settings/Head.svelte'
  import HostForm from './settings/HostForm.svelte'

  let hosts = $state.raw<DatabaseHost[] | null>(null)
  let error = $state('')
  let editing = $state.raw<DatabaseHost | 'new' | null>(null)

  async function load() {
    try {
      hosts = (await api.databaseHosts.list()).toSorted((a, b) => a.name.localeCompare(b.name))
      error = ''
    } catch (e) {
      error = e instanceof ApiError ? e.message : t('error.internal')
    }
  }
  void load()

  const remove = (host: DatabaseHost) =>
    confirm({
      title: t('dbhosts.remove.title', { name: host.name }),
      body: t(host.leftover ? 'dbhosts.remove.leftover' : 'dbhosts.remove.text', { n: host.leftover }),
      action: t('dbhosts.remove'),
      danger: true,
      run: async () => {
        await api.databaseHosts.remove(host.id)
        hosts = hosts?.filter((h) => h.id !== host.id) ?? null
        toasts.ok(t('dbhosts.removed'))
      },
    })
</script>

<Head />

<div class="intro">
  <p>{t('dbhosts.text')}</p>
  {#if hosts?.length}<Button variant="primary" icon={Plus} onclick={() => (editing = 'new')}>{t('dbhosts.add')}</Button>{/if}
</div>

{#if !hosts}
  {#if error}<ErrorState message={error} retry={load} />{:else}<Skeleton height={76} count={2} gap={1} />{/if}
{:else if !hosts.length}
  <EmptyState icon={DatabaseIcon} text={t('dbhosts.empty')}>
    <Button variant="primary" icon={Plus} onclick={() => (editing = 'new')}>{t('dbhosts.add')}</Button>
  </EmptyState>
{:else}
  <Rows label={t('dbhosts.tab')} rows={hosts} rowKey={(h) => h.id}>
    {#snippet row(host)}
      <article>
        <DatabaseIcon size={22} strokeWidth={1.6} />
        <div class="name">
          <h2 class="clip">{host.name}</h2>
          <p class="mono clip">{host.username}@{host.host}:{host.port}</p>
        </div>
        <p class="count num">
          <b>{fmt.count(host.databases)}</b>
          {t('dbhosts.count', { n: host.databases })}
          {#if host.max_databases}<small>{t('stat.of', { max: fmt.count(host.max_databases) })}</small>{/if}
        </p>
        <div class="note">
          {#if host.leftover}<p class="warn">{[t('dbhosts.leftover', { n: host.leftover }), i18n.server(host.last_error ?? '')].filter(Boolean).join(' ')}</p>
          {:else if host.public_host && host.public_host !== host.host}<p>{t('dbhosts.reached', { host: host.public_host })}</p>{/if}
        </div>
        <Menu
          items={[
            { label: t('nodes.edit'), icon: Pencil, run: () => (editing = host) },
            'line',
            {
              label: t('dbhosts.remove'),
              icon: Trash,
              danger: true,
              disabled: host.databases > 0,
              hint: host.databases ? t('dbhosts.remove.used') : undefined,
              run: () => void remove(host),
            },
          ]}
        >
          {#snippet trigger(props)}<IconButton {...props} icon={Ellipsis} label={t('ui.actions')} />{/snippet}
        </Menu>
      </article>
    {/snippet}
  </Rows>
{/if}

{#if editing}
  <HostForm host={editing === 'new' ? undefined : editing} onclose={() => (editing = null)} onsaved={() => void load()} />
{/if}

<style>
  .intro {
    display: flex;
    flex-wrap: wrap;
    align-items: end;
    justify-content: space-between;
    gap: 12px 32px;
    margin-bottom: 16px;
  }
  .intro p {
    flex: 1 1 300px;
    max-width: 70ch;
  }
  article {
    display: grid;
    grid-template-columns: 24px minmax(0, 1.2fr) 170px minmax(0, 1fr) auto;
    align-items: center;
    gap: 18px;
    min-height: 76px;
    padding: 12px 10px 12px 18px;
  }
  article > :global(svg) {
    color: var(--ink-3);
  }
  h2 {
    font-size: var(--t-16);
    font-weight: 600;
    letter-spacing: -0.01em;
  }
  p {
    color: var(--ink-2);
  }
  .name p,
  .note p {
    font-size: var(--t-13);
  }
  b {
    font-weight: 600;
    color: var(--ink);
  }
  small {
    font-size: var(--t-13);
    color: var(--ink-3);
  }
  .warn {
    color: var(--warn);
  }
  @media (max-width: 899px) {
    article {
      grid-template-columns: 24px minmax(0, 1fr) auto;
      gap: 4px 14px;
    }
    .count,
    .note {
      grid-column: 2;
      font-size: var(--t-13);
    }
    .note:empty {
      display: none;
    }
    article > :global(button) {
      grid-column: 3;
      grid-row: 1;
    }
  }
</style>
