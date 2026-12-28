<script lang="ts">
  import Laptop from '@lucide/svelte/icons/laptop'
  import Smartphone from '@lucide/svelte/icons/smartphone'
  import Terminal from '@lucide/svelte/icons/terminal'
  import { api, ApiError, type Session } from '$lib/api'
  import { confirm } from '$lib/confirm.svelte'
  import { device } from '$lib/device'
  import { fmt, t } from '$lib/i18n'
  import { toasts } from '$lib/toasts.svelte'
  import Button from '$ui/Button.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import Rows from '$ui/Rows.svelte'
  import Skeleton from '$ui/Skeleton.svelte'
  import Time from '$ui/Time.svelte'

  const ICONS = { desktop: Laptop, phone: Smartphone, program: Terminal }

  let sessions = $state.raw<Session[] | null>(null)
  let error = $state('')
  let ending = $state('')

  export async function load() {
    try {
      const list = await api.account.sessions()
      sessions = list.toSorted((a, b) => Number(b.current) - Number(a.current) || b.last_seen_at.localeCompare(a.last_seen_at))
      error = ''
    } catch (e) {
      error = e instanceof ApiError ? e.message : t('error.internal')
    }
  }
  void load()

  const others = $derived(sessions?.filter((s) => !s.current) ?? [])
  const title = (s: Session) => {
    const { browser, system } = device(s.user_agent)
    if (browser && system) return t('account.device', { browser, system })
    return browser || system || t('account.device.unknown')
  }

  async function end(s: Session) {
    ending = s.id
    try {
      await api.account.endSession(s.id)
      toasts.ok(t('account.session.ended'))
    } catch (e) {
      toasts.error(e instanceof ApiError ? e.message : t('error.internal'))
    }
    await load()
    ending = ''
  }

  const endAll = () =>
    confirm({
      title: t('account.sessions.end_all.title'),
      body: t('account.sessions.end_all.text'),
      action: t('account.sessions.end_all'),
      danger: true,
      run: async () => {
        await Promise.all(others.map((s) => api.account.endSession(s.id)))
        await load()
        toasts.ok(t('account.sessions.ended'))
      },
    })
</script>

<header>
  <h2>{t('account.sessions')}</h2>
  {#if others.length > 1}<Button size="small" onclick={endAll}>{t('account.sessions.end_all')}</Button>{/if}
</header>

{#if sessions}
  <Rows label={t('account.sessions')} rows={sessions} rowKey={(s) => s.id}>
    {#snippet row(s)}
      {const Glyph = $derived(ICONS[device(s.user_agent).kind])}
      <article title={s.user_agent}>
        <Glyph size={22} strokeWidth={1.6} />
        <div>
          <h3>{title(s)}{#if s.current}<span>{t('account.session.current')}</span>{/if}</h3>
          <p>
            <span class="mono">{s.ip}</span>
            {#if !s.current}<span>{t('account.session.seen')} <Time at={s.last_seen_at} /></span>{/if}
            <span>{t('account.session.since', { date: fmt.dateTime(s.created_at) })}</span>
          </p>
        </div>
        {#if !s.current}<Button size="small" busy={ending === s.id} onclick={() => end(s)}>{t('account.session.end')}</Button>{/if}
      </article>
    {/snippet}
  </Rows>
{:else if error}
  <ErrorState message={error} retry={load} />
{:else}
  <Skeleton height={68} count={2} gap={1} />
{/if}

<style>
  header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    min-height: var(--control);
    margin-bottom: 8px;
  }
  h2 {
    font-size: var(--t-16);
    font-weight: 650;
  }
  article {
    display: grid;
    grid-template-columns: 24px minmax(0, 1fr) auto;
    align-items: center;
    gap: 16px;
    min-height: 68px;
    padding: 12px 16px 12px 18px;
  }
  article > :global(svg) {
    color: var(--ink-3);
  }
  h3 {
    font-weight: 600;
  }
  h3 span {
    margin-left: 10px;
    font-weight: 500;
    font-size: var(--t-13);
    color: var(--ok);
  }
  p {
    display: flex;
    flex-wrap: wrap;
    gap: 0 18px;
    font-size: var(--t-13);
    color: var(--ink-2);
  }
</style>
