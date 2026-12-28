<script lang="ts">
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import SlidersHorizontal from '@lucide/svelte/icons/sliders-horizontal'
  import UserMinus from '@lucide/svelte/icons/user-minus'
  import UserPlus from '@lucide/svelte/icons/user-plus'
  import { api, ApiError, type Member } from '$lib/api'
  import { confirm } from '$lib/confirm.svelte'
  import { fmt, i18n, t } from '$lib/i18n'
  import { events } from '$lib/live/events.svelte'
  import { useServer } from '$lib/live/server.svelte'
  import { session } from '$lib/live/session.svelte'
  import { toasts } from '$lib/toasts.svelte'
  import Button from '$ui/Button.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import IconButton from '$ui/IconButton.svelte'
  import Menu from '$ui/Menu.svelte'
  import Skeleton from '$ui/Skeleton.svelte'
  import UserLabel from '$ui/UserLabel.svelte'
  import AccessDialog from './members/AccessDialog.svelte'
  import { levelOf } from './members/access'

  const server = useServer()
  const { id } = server
  const live = $derived(server.live!)

  const day = (at: string) => new Intl.DateTimeFormat(i18n.locale, { dateStyle: 'medium' }).format(new Date(at))

  let list = $state.raw<Member[] | null>(null)
  let error = $state('')
  /** `true` adds someone, a member changes them. */
  let dialog = $state.raw<Member | true | null>(null)

  async function load() {
    try {
      list = await api.members.list(id)
      error = ''
    } catch (e) {
      error = e instanceof ApiError ? e.message : t('error.internal')
    }
  }
  $effect(() => {
    void load()
    return events.onResync(load)
  })

  async function save(login: string, permissions: string[]) {
    if (dialog === true) {
      const made = await api.members.add(id, { login, permissions })
      list = [...(list ?? []), made].sort((a, b) => a.username.localeCompare(b.username))
      toasts.ok(t('members.added', { name: made.username }))
    } else if (dialog) {
      const changed = await api.members.update(id, dialog.user_id, { permissions })
      list = list?.map((m) => (m.user_id === changed.user_id ? changed : m)) ?? null
      toasts.ok(t('members.changed', { name: changed.username }))
      // One's own access decides which tabs there are.
      if (changed.user_id === session.user?.id) void server.reload()
    }
  }

  async function remove(member: Member) {
    const name = member.username
    const yes = await confirm({
      title: t('members.remove.title', { name }),
      body: t(member.user_id === session.user?.id ? 'members.remove.self' : 'members.remove.body'),
      action: t('members.remove'),
      danger: true,
      run: () => api.members.remove(id, member.user_id),
    })
    if (!yes) return
    list = list?.filter((m) => m !== member) ?? null
    toasts.ok(t('members.removed', { name }))
  }
</script>

{#if error && !list}
  <ErrorState message={error} retry={load} />
{:else if !list}
  <Skeleton height={64} count={4} gap={1} />
{:else}
  <header>
    <p>{t(list.length ? 'members.intro' : 'members.empty')}</p>
    <Button variant="primary" icon={UserPlus} onclick={() => (dialog = true)}>{t('members.add')}</Button>
  </header>
  <ul aria-label={t('members.list')}>
    <li>
      <UserLabel name={live.info.owner_name} id={live.info.owner_id} />
      <span class="level"><b>{t('members.owner')}</b><small>{t('members.all')}</small></span>
    </li>
    {#each list as member (member.user_id)}
      {const level = $derived(levelOf(member.permissions))}
      <li>
        <UserLabel name={member.username} id={member.user_id} email={member.email} />
        <span class="level">
          <b>{t(`members.level.${level ?? 'custom'}`)}</b>
          <small class="num">{t('members.count', { n: member.permissions.length })}</small>
        </span>
        <small class="since" title={fmt.dateTime(member.created_at)}>{t('members.since', { date: day(member.created_at) })}</small>
        <span class="actions">
          <Button size="small" onclick={() => (dialog = member)}>{t('members.change')}</Button>
          <Menu
            items={[
              { label: t('members.change'), icon: SlidersHorizontal, run: () => (dialog = member) },
              'line',
              { label: t('members.remove'), icon: UserMinus, danger: true, run: () => void remove(member) },
            ]}
          >
            {#snippet trigger(props)}<IconButton {...props} icon={Ellipsis} label={t('members.menu', { name: member.username })} />{/snippet}
          </Menu>
        </span>
      </li>
    {/each}
  </ul>
{/if}

{#if dialog}
  <AccessDialog member={dialog === true ? undefined : dialog} server={live} {save} onclose={() => (dialog = null)} />
{/if}

<style>
  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    margin-bottom: 16px;
  }
  header p {
    max-width: 62ch;
    color: var(--ink-2);
  }
  ul {
    border: 1px solid var(--line);
    border-radius: var(--r-panel);
    background: var(--surface);
  }
  li {
    display: grid;
    grid-template-columns: minmax(0, 1.3fr) minmax(0, 1fr) 150px 172px;
    align-items: center;
    gap: 0 24px;
    min-height: 66px;
    padding: 10px 10px 10px 18px;
  }
  li + li {
    border-top: 1px solid var(--line);
  }
  .level {
    display: grid;
    line-height: 1.35;
  }
  b {
    font-weight: 600;
  }
  small {
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  .since {
    color: var(--ink-3);
  }
  .actions {
    display: flex;
    justify-content: flex-end;
    gap: 4px;
  }
  @media (max-width: 719px) {
    header {
      align-items: flex-start;
      flex-direction: column;
      gap: 12px;
    }
    header > :global(button) {
      width: 100%;
    }
    li {
      grid-template-columns: minmax(0, 1fr) auto;
      gap: 2px 12px;
      padding: 12px 6px 12px 16px;
    }
    .level {
      grid-row: 2;
      display: flex;
      align-items: baseline;
      gap: 8px;
      font-size: var(--t-13);
    }
    .since,
    .actions > :global(button:first-child) {
      display: none;
    }
    .actions {
      grid-column: 2;
      grid-row: 1 / 3;
    }
  }
</style>
