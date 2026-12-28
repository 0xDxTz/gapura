<script lang="ts">
  import Ban from '@lucide/svelte/icons/ban'
  import KeyRound from '@lucide/svelte/icons/key-round'
  import Link from '@lucide/svelte/icons/link'
  import RotateCcw from '@lucide/svelte/icons/rotate-ccw'
  import Trash from '@lucide/svelte/icons/trash-2'
  import { api, ApiError, type Quota, type User } from '$lib/api'
  import { confirm } from '$lib/confirm.svelte'
  import { Form } from '$lib/form.svelte'
  import { fmt, t } from '$lib/i18n'
  import { events } from '$lib/live/events.svelte'
  import { session } from '$lib/live/session.svelte'
  import { href, router } from '$lib/router/router.svelte'
  import QuotaMeter from '$lib/server/QuotaMeter.svelte'
  import { toasts } from '$lib/toasts.svelte'
  import Button from '$ui/Button.svelte'
  import EmptyState from '$ui/EmptyState.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import Field from '$ui/Field.svelte'
  import FormError from '$ui/FormError.svelte'
  import Notice from '$ui/Notice.svelte'
  import PageHeader from '$ui/PageHeader.svelte'
  import Panel from '$ui/Panel.svelte'
  import Segmented from '$ui/Segmented.svelte'
  import Skeleton from '$ui/Skeleton.svelte'
  import TextInput from '$ui/TextInput.svelte'
  import Time from '$ui/Time.svelte'
  import ServerList from './ServerList.svelte'
  import QuotaFields from './users/QuotaFields.svelte'
  import PasswordLink from './users/PasswordLink.svelte'
  import ResetPassword from './users/ResetPassword.svelte'

  let { id }: { id: string } = $props()

  let user = $state.raw<User | null>(null)
  let error = $state.raw<ApiError | null>(null)
  let username = $state('')
  let email = $state('')
  let role = $state<string>('user')
  let quota = $state.raw<Quota>({ servers: 0, memory_mb: 0, cpu_percent: 0, disk_mb: 0, databases: 0 })
  let resetting = $state(false)
  let linking = $state(false)

  /** Takes over what the panel says, and with it the fields. */
  function show(fresh: User) {
    user = fresh
    ;({ username, email, role, quota } = fresh)
    if (fresh.id === session.user!.id) session.user = fresh
  }

  async function load() {
    try {
      show(await api.users.get(id))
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
  // Usage follows the person's servers; what is being typed stays.
  $effect(() =>
    events.on((frame) => {
      if (frame.type !== 'server_created' && frame.type !== 'server_deleted') return
      void api.users.get(id).then((fresh) => (user = fresh), () => {})
    }),
  )

  const self = $derived(id === session.user!.id)
  const admin = $derived(user?.role === 'admin')
  const profileDirty = $derived(!!user && (username !== user.username || email !== user.email || role !== user.role))
  const quotaDirty = $derived(!!user && (Object.keys(quota) as (keyof Quota)[]).some((k) => quota[k] !== user!.quota[k]))

  const profile = new Form()
  const saveProfile = profile.submit(async () => {
    const before = quota
    show(await api.users.update(id, { username, email, role }))
    quota = before
    toasts.ok(t('users.saved'))
  })
  const limits = new Form()
  const saveQuota = limits.submit(async () => {
    user = await api.users.update(id, { quota })
    quota = user.quota
    toasts.ok(t('users.quota.saved'))
  })

  async function suspend() {
    const suspended = !user!.suspended
    const change = async () => (user = await api.users.update(id, { suspended }))
    if (suspended) {
      const yes = await confirm({
        title: t('users.suspend.title', { name: user!.username }),
        body: t('users.suspend.text'),
        action: t('users.suspend'),
        danger: true,
        run: change,
      })
      if (yes) toasts.ok(t('users.suspended'))
      return
    }
    try {
      await change()
      toasts.ok(t('users.released'))
    } catch (e) {
      toasts.error(e instanceof ApiError ? e.message : t('error.internal'))
    }
  }

  async function remove() {
    const name = user!.username
    const yes = await confirm({
      title: t('users.delete.title', { name }),
      body: t('users.delete.text'),
      action: t('users.delete'),
      danger: true,
      run: () => api.users.remove(id),
    })
    if (!yes) return
    toasts.ok(t('users.deleted', { name }))
    void router.go(href('admin.users'))
  }

  const back = { href: href('admin.users'), label: t('nav.users') }
</script>

<svelte:head><title>{user?.username ?? t('nav.users')}</title></svelte:head>

{#if !user}
  <PageHeader title={t('nav.users')} {back} />
  {#if error?.code === 'not_found'}
    <EmptyState text={t('users.missing')}><Button href={back.href}>{t('users.show_all')}</Button></EmptyState>
  {:else if error}
    <ErrorState message={error.message} retry={load} />
  {:else}
    <Skeleton height={200} count={2} gap={20} />
  {/if}
{:else}
  <PageHeader title={user.username} {back}>
    <div class="facts">
      {#if self}<span>{t('users.self')}</span>{/if}
      {#if admin}<span>{t('user.admin')}</span>{/if}
      <span>
        {#if user.last_login_at}{t('users.seen')} <Time at={user.last_login_at} />{:else}{t('users.seen.never')}{/if}
      </span>
      <span>{t('account.since.short', { date: fmt.date(user.created_at) })}</span>
      <span>{t(user.totp_enabled ? 'users.totp.on' : 'users.totp.off')}</span>
    </div>
  </PageHeader>

  <div class="stack">
    {#if user.suspended}
      <Notice icon={Ban} title={t('users.suspended.title')}>
        <p>{t('users.suspended.text')}</p>
        {#snippet actions()}<Button icon={RotateCcw} onclick={suspend}>{t('users.release')}</Button>{/snippet}
      </Notice>
    {/if}

    <div class="split">
      <div class="main">
        <form novalidate onsubmit={saveProfile}>
          <Panel title={t('account.profile')}>
            <div class="fields">
              <Field label={t('setup.username')} error={profile.fields.username}>
                <TextInput bind:value={username} autocomplete="off" autocapitalize="off" spellcheck={false} />
              </Field>
              <Field label={t('setup.email')} error={profile.fields.email}>
                <TextInput bind:value={email} type="email" autocomplete="off" />
              </Field>
              <div class="role">
                <b>{t('users.role')}</b>
                <Segmented
                  label={t('users.role')}
                  bind:value={role}
                  options={[
                    { value: 'user', label: t('users.user') },
                    { value: 'admin', label: t('user.admin') },
                  ]}
                />
                <p>
                  {t(role === 'admin' ? 'users.role.admin' : 'users.role.user')}
                  {#if self && role !== 'admin'}<strong>{t('users.role.self')}</strong>{/if}
                </p>
              </div>
            </div>
            <FormError message={profile.message} />
            {#snippet footer()}<Button type="submit" busy={profile.busy} disabled={!profileDirty}>{t('account.save')}</Button>{/snippet}
          </Panel>
        </form>

        {#if !admin}
          <form novalidate onsubmit={saveQuota}>
            <Panel title={t('users.quota')} text={t('users.quota.text')}>
              <QuotaFields bind:quota error={limits.fields.quota} />
              <FormError message={limits.message} />
              {#snippet footer()}<Button type="submit" busy={limits.busy} disabled={!quotaDirty}>{t('users.quota.save')}</Button>{/snippet}
            </Panel>
          </form>
        {/if}
      </div>

      <div class="side">
        <h2>{t('users.usage')}</h2>
        <!-- Shows the quota being typed, so that a limit below the present use is seen before saving. -->
        <QuotaMeter {quota} usage={user.usage} free={admin} />
        <div class="actions">
          <h2>{t('users.access')}</h2>
          {#if self}
            <p>{t('users.self.text')}</p>
            <Button icon={KeyRound} href={href('account.security')}>{t('account.password.change')}</Button>
          {:else}
            <Button icon={Link} onclick={() => (linking = true)}>{t('users.link')}</Button>
            <Button icon={KeyRound} onclick={() => (resetting = true)}>{t('users.reset')}</Button>
            {#if !user.suspended}<Button icon={Ban} onclick={suspend}>{t('users.suspend')}</Button>{/if}
            <Button variant="danger" icon={Trash} onclick={remove} disabled={user.usage.servers > 0}>{t('users.delete')}</Button>
            {#if user.usage.servers > 0}<p>{t('users.delete.servers', { n: user.usage.servers })}</p>{/if}
          {/if}
        </div>
      </div>
    </div>

    <ServerList only={(s) => s.owner_id === id} empty={t('users.no_servers', { name: user.username })} />
  </div>

  {#if linking}<PasswordLink {user} onclose={() => (linking = false)} />{/if}
  {#if resetting}<ResetPassword {user} onclose={() => (resetting = false)} />{/if}
{/if}

<style>
  .facts {
    display: flex;
    flex-wrap: wrap;
    gap: 2px 18px;
    font-size: var(--t-13);
  }
  .stack {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 28px;
  }
  .split {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 264px;
    align-items: start;
    gap: 48px;
  }
  .main {
    display: grid;
    gap: 20px;
  }
  .fields {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(min(240px, 100%), 1fr));
    gap: 18px 24px;
  }
  .role {
    grid-column: 1 / -1;
    display: grid;
    gap: 6px;
  }
  .role b {
    font-weight: 600;
    font-size: var(--t-13);
  }
  p {
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  strong {
    font-weight: 500;
    color: var(--warn);
  }
  .side {
    display: grid;
    gap: 14px;
  }
  h2 {
    font-weight: 650;
  }
  .actions {
    display: grid;
    gap: 8px;
    margin-top: 10px;
    padding-top: 18px;
    border-top: 1px solid var(--line);
  }
  .actions h2 {
    margin-bottom: 4px;
  }
  @media (max-width: 999px) {
    .split {
      grid-template-columns: minmax(0, 1fr);
      gap: 28px;
    }
  }
</style>
