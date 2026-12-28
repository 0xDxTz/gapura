<script lang="ts">
  import ArrowRight from '@lucide/svelte/icons/arrow-right'
  import LogOut from '@lucide/svelte/icons/log-out'
  import Moon from '@lucide/svelte/icons/moon'
  import Plus from '@lucide/svelte/icons/plus'
  import RotateCw from '@lucide/svelte/icons/rotate-cw'
  import Sun from '@lucide/svelte/icons/sun'
  import Zap from '@lucide/svelte/icons/zap'
  import type { PowerAction } from '$lib/api'
  import { t } from '$lib/i18n'
  import { servers, type LiveServer } from '$lib/live/servers.svelte'
  import { session } from '$lib/live/session.svelte'
  import { href, router } from '$lib/router/router.svelte'
  import { search } from '$lib/search'
  import { allowed, power } from '$lib/server/power'
  import { theme } from '$lib/theme.svelte'
  import Emblem from '$ui/Emblem.svelte'
  import type { Icon } from '$ui/icon'
  import Start from '$ui/icons/Start.svelte'
  import Stop from '$ui/icons/Stop.svelte'
  import StateBadge from '$ui/StateBadge.svelte'
  import type { Attachment } from 'svelte/attachments'

  let { onclose }: { onclose: () => void } = $props()

  interface Item {
    label: string
    /** Second line of thought: the game, or which server an action is for. */
    note?: string
    icon?: Icon
    server?: LiveServer
    /** Shown with its reason in `note`, but does nothing. */
    disabled?: boolean
    run: () => void
  }

  const id = $props.id()
  let query = $state('')
  let active = $state(0)

  const ICONS: Record<PowerAction, Icon> = { start: Start, stop: Stop, restart: RotateCw, kill: Zap }
  const goto = (to: string) => () => void router.go(to)

  const items = $derived.by<Item[]>(() => {
    const list = servers.list ?? []
    const here = router.view.params.id
    // The open server first: its actions are the ones wanted most.
    const ordered = [...list].sort((a, b) => Number(b.id === here) - Number(a.id === here))
    const actions = ordered.flatMap((server): Item[] =>
      (server.phase === 'restoring' || server.phase === 'moving') && server.can('power')
        ? [{ label: t('power.start.name', { name: server.info.name }), note: t(server.phase === 'moving' ? 'power.start.moving' : 'power.start.restoring'), icon: Start, disabled: true, run: () => {} }]
        : allowed(server).map((action) => ({
            label: t(action === 'start' && server.phase === 'sleeping' ? 'power.wake.name' : `power.${action}.name`, { name: server.info.name }),
            icon: ICONS[action],
            run: () => void power(server, action),
          })),
    )
    const tabs = here && servers.get(here)
      ? (['files', 'backups', 'schedules', 'members', 'settings'] as const).map((tab) => ({
          label: t(`tab.${tab}`),
          note: servers.get(here)!.info.name,
          icon: ArrowRight,
          run: goto(href(`server.${tab}`, { id: here })),
        }))
      : []
    const pages: [string, string, boolean][] = [
      [t('nav.servers'), href('home'), true],
      [t('nav.account'), href('account'), true],
      [t('nav.nodes'), href('admin.nodes'), session.admin],
      [t('nav.users'), href('admin.users'), session.admin],
      [t('nav.templates'), href('admin.templates'), session.admin],
      [t('nav.activity'), href('admin.activity'), session.admin],
      [t('nav.webhooks'), href('admin.webhooks'), session.admin],
      [t('nav.import'), href('admin.import'), session.admin],
      [t('nav.settings'), href('admin.settings'), session.admin],
    ]
    return [
      ...tabs,
      ...ordered.map((server) => ({
        label: server.info.name,
        note: server.info.game,
        server,
        run: goto(href('server.console', { id: server.id })),
      })),
      ...(session.canCreate ? [{ label: t('home.create'), icon: Plus, run: goto(href('server.create')) }] : []),
      ...pages.filter(([, , shown]) => shown).map(([label, to]) => ({ label, icon: ArrowRight, run: goto(to) })),
      {
        label: t(theme.current === 'dark' ? 'palette.light' : 'palette.dark'),
        icon: theme.current === 'dark' ? Sun : Moon,
        run: () => theme.set(theme.current === 'dark' ? 'light' : 'dark'),
      },
      { label: t('nav.signout'), icon: LogOut, run: () => void session.logout() },
      ...actions,
    ]
  })
  // Without a query the actions would bury everything else.
  const found = $derived(
    search(items, query, (item) => [item.label, item.note ?? '']).slice(0, query ? 30 : 12),
  )

  function choose(item: Item | undefined) {
    if (!item || item.disabled) return
    onclose()
    item.run()
  }

  function keys(e: KeyboardEvent) {
    if (e.key === 'ArrowDown') active = (active + 1) % found.length
    else if (e.key === 'ArrowUp') active = (active - 1 + found.length) % found.length
    else if (e.key === 'Enter') choose(found[active])
    else return
    e.preventDefault()
    document.getElementById(`${id}-${active}`)?.scrollIntoView({ block: 'nearest' })
  }

  const show: Attachment<HTMLDialogElement> = (dialog) => {
    const back = document.activeElement as HTMLElement | null
    dialog.showModal()
    return () => back?.focus({ preventScroll: true })
  }
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
<dialog
  {@attach show}
  aria-label={t('shell.palette')}
  {onclose}
  onclick={(e) => e.target === e.currentTarget && onclose()}
>
  <!-- svelte-ignore a11y_autofocus -->
  <input
    bind:value={query}
    oninput={() => (active = 0)}
    onkeydown={keys}
    autofocus
    type="text"
    role="combobox"
    aria-expanded="true"
    aria-controls="{id}-list"
    aria-activedescendant={found.length ? `${id}-${active}` : undefined}
    aria-label={t('palette.placeholder')}
    placeholder={t('palette.placeholder')}
    autocomplete="off"
    spellcheck="false"
  />
  <div class="list" id="{id}-list" role="listbox" aria-label={t('shell.palette')}>
    {#each found as item, i (i)}
      <button
        id="{id}-{i}"
        type="button"
        role="option"
        tabindex="-1"
        aria-selected={i === active}
        aria-disabled={item.disabled}
        onpointermove={() => (active = i)}
        onclick={() => choose(item)}
      >
        {#if item.server}
          <Emblem seed={item.server.info.emblem || item.server.id} color={item.server.info.color} size={24} />
        {:else if item.icon}
          <span class="icon"><item.icon size={17} strokeWidth={1.9} /></span>
        {/if}
        <span class="clip label">{item.label}</span>
        {#if item.note}<small class="clip">{item.note}</small>{/if}
        {#if item.server}<StateBadge phase={item.server.phase} bare />{/if}
      </button>
    {:else}
      <p>{t('palette.none', { query })}</p>
    {/each}
  </div>
</dialog>

<style>
  dialog {
    width: min(600px, calc(100vw - 24px));
    max-width: none;
    margin: 14vh auto auto;
    padding: 0;
    overflow: hidden;
    border: 1px solid var(--line);
    border-radius: 12px;
    background: var(--surface);
    color: var(--ink);
    box-shadow: var(--shadow);
    animation: drop var(--quick) var(--ease);
  }
  dialog::backdrop {
    background: var(--backdrop);
  }
  @keyframes drop {
    from {
      opacity: 0;
      transform: translateY(-6px);
    }
  }
  input {
    width: 100%;
    height: 54px;
    padding: 0 18px;
    border: 0;
    border-bottom: 1px solid var(--line);
    background: none;
    outline: none;
    font-size: var(--t-16);
  }
  input::placeholder {
    color: var(--ink-3);
  }
  .list {
    max-height: min(440px, 60dvh);
    overflow-y: auto;
    padding: 6px;
  }
  button {
    display: flex;
    align-items: center;
    gap: 12px;
    width: 100%;
    min-height: 42px;
    padding: 0 12px;
    border-radius: var(--r-control);
    text-align: left;
  }
  [aria-selected='true'] {
    background: var(--raised);
  }
  [aria-disabled='true'] {
    color: var(--ink-3);
    cursor: default;
  }
  .icon {
    display: grid;
    place-items: center;
    width: 24px;
    color: var(--ink-3);
  }
  .label {
    font-weight: 500;
  }
  small {
    flex: 1;
    font-size: var(--t-13);
    color: var(--ink-3);
  }
  p {
    padding: 18px 12px;
    color: var(--ink-2);
  }
  @media (max-width: 599px) {
    dialog {
      margin-top: 12px;
    }
  }
</style>
