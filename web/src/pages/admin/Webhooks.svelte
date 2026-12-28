<script lang="ts">
  import Check from '@lucide/svelte/icons/check'
  import Ellipsis from '@lucide/svelte/icons/ellipsis'
  import Pencil from '@lucide/svelte/icons/pencil'
  import Plus from '@lucide/svelte/icons/plus'
  import Send from '@lucide/svelte/icons/send'
  import Trash from '@lucide/svelte/icons/trash-2'
  import TriangleAlert from '@lucide/svelte/icons/triangle-alert'
  import WebhookIcon from '@lucide/svelte/icons/webhook'
  import type { EventGroup } from '$lib/activity'
  import { api, ApiError, type Webhook } from '$lib/api'
  import { confirm } from '$lib/confirm.svelte'
  import { i18n, t, type PlainKey } from '$lib/i18n'
  import { toasts } from '$lib/toasts.svelte'
  import Button from '$ui/Button.svelte'
  import EmptyState from '$ui/EmptyState.svelte'
  import ErrorState from '$ui/ErrorState.svelte'
  import IconButton from '$ui/IconButton.svelte'
  import Menu from '$ui/Menu.svelte'
  import PageHeader from '$ui/PageHeader.svelte'
  import Rows from '$ui/Rows.svelte'
  import Skeleton from '$ui/Skeleton.svelte'
  import Switch from '$ui/Switch.svelte'
  import Time from '$ui/Time.svelte'
  import { scopeOf } from './webhooks/events'
  import WebhookForm from './webhooks/WebhookForm.svelte'

  const FORMATS: Record<string, string> = { json: 'JSON', discord: 'Discord', telegram: 'Telegram' }

  let list = $state.raw<Webhook[] | null>(null)
  let error = $state('')
  let testing = $state('')
  /** The one being edited; 'new' for one more. */
  let editing = $state.raw<Webhook | 'new' | null>(null)

  async function load() {
    try {
      list = (await api.webhooks.list()).toSorted((a, b) => a.name.localeCompare(b.name))
      error = ''
    } catch (e) {
      error = e instanceof ApiError ? e.message : t('error.internal')
    }
  }
  void load()
  // Deliveries happen in the background, so what is shown is looked up again now and then.
  $effect(() => {
    const timer = setInterval(() => !document.hidden && void load(), 15_000)
    return () => clearInterval(timer)
  })

  const put = (fresh: Webhook) => (list = list?.map((w) => (w.id === fresh.id ? fresh : w)) ?? null)
  const fail = (e: unknown) => toasts.error(e instanceof ApiError ? e.message : t('error.internal'))
  const delivered = (w: Webhook) => /^2\d\d\b/.test(w.last_status ?? '')
  /** Only the host, as for Discord the rest of the address is a password; for Telegram the chat. */
  const host = (w: Webhook) => w.chat_id || (URL.canParse(w.url) ? new URL(w.url).host : w.url)

  function describe(w: Webhook): string {
    const scope = scopeOf(w.events)
    if (scope !== 'some') return t(`webhooks.scope.${scope}`)
    return w.events
      .map((e) => (e.endsWith('.*') ? t('webhooks.group.named', { group: t(`activity.group.${e.slice(0, -2) as EventGroup}`) }) : t(`webhooks.event.${e}` as PlainKey)))
      .join(', ')
  }

  async function test(w: Webhook) {
    testing = w.id
    try {
      const fresh = await api.webhooks.test(w.id)
      put(fresh)
      if (delivered(fresh)) toasts.ok(t('webhooks.test.ok', { name: w.name }))
      else toasts.error(t('webhooks.test.failed', { status: i18n.server(fresh.last_status ?? '') }))
    } catch (e) {
      fail(e)
    }
    testing = ''
  }

  async function enable(w: Webhook, enabled: boolean) {
    put({ ...w, enabled })
    try {
      put(await api.webhooks.update(w.id, { name: w.name, url: w.url, chat_id: w.chat_id, format: w.format, events: w.events, enabled }))
    } catch (e) {
      put(w)
      fail(e)
    }
  }

  const remove = (w: Webhook) =>
    confirm({
      title: t('webhooks.delete.title', { name: w.name }),
      body: t('webhooks.delete.text'),
      action: t('webhooks.delete'),
      danger: true,
      run: async () => {
        await api.webhooks.remove(w.id)
        list = list?.filter((x) => x.id !== w.id) ?? null
        toasts.ok(t('webhooks.deleted'))
      },
    })
</script>

<svelte:head><title>{t('nav.webhooks')}</title></svelte:head>

<PageHeader title={t('nav.webhooks')} text={t('webhooks.text')}>
  {#snippet actions()}
    {#if list?.length}<Button variant="primary" icon={Plus} onclick={() => (editing = 'new')}>{t('webhooks.add')}</Button>{/if}
  {/snippet}
</PageHeader>

{#if !list}
  {#if error}<ErrorState message={error} retry={load} />{:else}<Skeleton height={76} count={3} gap={1} />{/if}
{:else if !list.length}
  <EmptyState icon={WebhookIcon} text={t('webhooks.empty')}>
    <Button variant="primary" icon={Plus} onclick={() => (editing = 'new')}>{t('webhooks.add')}</Button>
  </EmptyState>
{:else}
  <Rows label={t('nav.webhooks')} rows={list} rowKey={(w) => w.id}>
    {#snippet row(w)}
      <article class={{ off: !w.enabled }}>
        <div class="name">
          <h2 class="clip">{w.name}</h2>
          <p class="clip"><span class="mono">{host(w)}</span><span>{FORMATS[w.format] ?? w.format}</span></p>
        </div>
        <p class="events" title={w.events.join(', ')}>{describe(w)}</p>
        <div class="status">
          {#if w.last_sent_at}
            {#if delivered(w)}
              <span class="ok"><Check size={15} strokeWidth={2.4} />{t('webhooks.delivered')}</span>
            {:else}
              <span class="bad" title={i18n.server(w.last_status!)}><TriangleAlert size={15} /><span class="clip">{i18n.server(w.last_status!)}</span></span>
            {/if}
            <small><Time at={w.last_sent_at} /></small>
          {:else}
            <small>{t('webhooks.unsent')}</small>
          {/if}
        </div>
        <div class="tools">
          <Button size="small" icon={Send} busy={testing === w.id} onclick={() => test(w)}>{t('webhooks.test')}</Button>
          <Switch bare label={t('webhooks.enabled', { name: w.name })} bind:checked={() => w.enabled, (on) => void enable(w, on)} />
          <Menu
            items={[
              { label: t('nodes.edit'), icon: Pencil, run: () => (editing = w) },
              'line',
              { label: t('webhooks.delete'), icon: Trash, danger: true, run: () => void remove(w) },
            ]}
          >
            {#snippet trigger(props)}<IconButton {...props} icon={Ellipsis} label={t('ui.actions')} />{/snippet}
          </Menu>
        </div>
      </article>
    {/snippet}
  </Rows>
{/if}

{#if editing}
  <WebhookForm webhook={editing === 'new' ? undefined : editing} onclose={() => (editing = null)} onsaved={() => void load()} />
{/if}

<style>
  article {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1.2fr) 190px auto;
    align-items: center;
    gap: 28px;
    min-height: 76px;
    padding: 12px 10px 12px 20px;
  }
  h2 {
    font-size: var(--t-16);
    font-weight: 600;
    letter-spacing: -0.01em;
  }
  p {
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  .name p span + span {
    margin-left: 10px;
    color: var(--ink-3);
  }
  .events {
    display: -webkit-box;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    -webkit-box-orient: vertical;
    overflow: hidden;
  }
  .off :is(h2, .events, .status) {
    color: var(--ink-3);
  }
  .status {
    display: grid;
    min-width: 0;
    font-size: var(--t-13);
  }
  .status > span {
    display: flex;
    align-items: center;
    gap: 7px;
    min-width: 0;
    font-weight: 600;
  }
  .ok {
    color: var(--ok);
  }
  .bad {
    color: var(--bad);
  }
  .off .ok,
  .off .bad {
    color: inherit;
  }
  .status small {
    margin-left: 22px;
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  .status small:only-child {
    margin: 0;
    color: var(--ink-3);
  }
  .tools {
    display: flex;
    align-items: center;
    gap: 14px;
  }
  @media (max-width: 1099px) {
    article {
      grid-template-columns: minmax(0, 1fr) auto;
      gap: 8px 16px;
      padding: 14px 8px 14px 16px;
    }
    .events,
    .status {
      grid-column: 1;
    }
    .tools {
      grid-column: 2;
      grid-row: 1 / 4;
    }
  }
  @media (max-width: 599px) {
    article {
      padding-right: 16px;
    }
    .name {
      padding-right: 40px;
    }
    .name,
    .events,
    .status,
    .tools {
      grid-column: 1 / -1;
      grid-row: auto;
    }
    .tools {
      position: relative;
      justify-content: flex-start;
      margin-top: 4px;
    }
    .tools > :global(label) {
      margin-left: auto;
    }
  }
</style>
