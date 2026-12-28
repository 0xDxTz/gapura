<script lang="ts">
  import ChevronsUpDown from '@lucide/svelte/icons/chevrons-up-down'
  import Search from '@lucide/svelte/icons/search'
  import { float } from '$lib/float'
  import { t } from '$lib/i18n'
  import { servers } from '$lib/live/servers.svelte'
  import { href, router } from '$lib/router/router.svelte'
  import { search } from '$lib/search'
  import Emblem from '$ui/Emblem.svelte'
  import StateBadge from '$ui/StateBadge.svelte'
  import { tick } from 'svelte'

  const id = $props.id()
  let button = $state<HTMLButtonElement | null>(null)
  let popover = $state<HTMLElement>()
  let input = $state<HTMLInputElement>()
  let open = $state(false)
  let query = $state('')
  let active = $state(0)

  const current = $derived(
    router.view.name?.startsWith('server.') && router.view.params.id
      ? servers.list?.find((s) => s.id === router.view.params.id)
      : undefined,
  )
  const found = $derived(
    open ? search(servers.list ?? [], query, (s) => [s.info.name, s.info.game, s.info.address]).slice(0, 50) : [],
  )
  /** Stay on the same tab when hopping between servers. */
  const link = (server: string) => {
    // An open file or schedule only exists here, its tab does everywhere.
    const name = router.view.name?.split('.').slice(0, 2).join('.')
    return name?.startsWith('server.') && name !== 'server.create'
      ? href(name as 'server.console', { id: server })
      : href('server.console', { id: server })
  }

  async function toggled(e: ToggleEvent) {
    open = e.newState === 'open'
    query = ''
    active = 0
    if (!open) return
    await tick()
    input?.focus()
  }

  function keys(e: KeyboardEvent) {
    if (e.key === 'ArrowDown') active = Math.min(active + 1, found.length - 1)
    else if (e.key === 'ArrowUp') active = Math.max(active - 1, 0)
    else if (e.key === 'Enter' && found[active]) {
      popover?.hidePopover()
      void router.go(link(found[active].id))
    } else return
    e.preventDefault()
    document.getElementById(`${id}-${active}`)?.scrollIntoView({ block: 'nearest' })
  }

  function shortcut(e: KeyboardEvent) {
    if (e.key !== '/' || e.ctrlKey || e.metaKey || e.altKey) return
    const target = e.target as HTMLElement
    if (target.closest('input, textarea, select, [contenteditable], dialog') || !button?.checkVisibility()) return
    e.preventDefault()
    popover?.showPopover()
  }
</script>

<svelte:window onkeydown={shortcut} />

<button bind:this={button} class="open" type="button" popovertarget={id} aria-haspopup="dialog" aria-expanded={open}>
  {#if current}
    <Emblem seed={current.info.emblem || current.id} color={current.info.color} size={22} />
    <span class="clip name">{current.info.name}</span>
    <ChevronsUpDown size={15} />
  {:else}
    <Search size={16} />
    <span>{t('switcher.find')}</span>
    <kbd>/</kbd>
  {/if}
</button>

<div {id} popover role="dialog" aria-label={t('switcher.find')} bind:this={popover} ontoggle={toggled} {@attach float(() => button)}>
  {#if open}
    <input
      bind:this={input}
      bind:value={query}
      oninput={() => (active = 0)}
      onkeydown={keys}
      type="text"
      role="combobox"
      aria-expanded="true"
      aria-controls="{id}-list"
      aria-activedescendant={found.length ? `${id}-${active}` : undefined}
      aria-label={t('switcher.find')}
      placeholder={t('switcher.find')}
      autocomplete="off"
      spellcheck="false"
    />
    <div id="{id}-list" role="listbox" aria-label={t('nav.servers')}>
      {#each found as server, i (server.id)}
        <a
          id="{id}-{i}"
          href={link(server.id)}
          role="option"
          tabindex="-1"
          aria-selected={i === active}
          onpointermove={() => (active = i)}
          onclick={() => popover?.hidePopover()}
        >
          <Emblem seed={server.info.emblem || server.id} color={server.info.color} size={28} />
          <span class="clip"><b class="clip">{server.info.name}</b><small class="clip">{server.info.game}</small></span>
          <StateBadge phase={server.phase} bare />
        </a>
      {:else}
        <p>{t('switcher.none')}</p>
      {/each}
    </div>
  {/if}
</div>

<style>
  .open {
    display: flex;
    align-items: center;
    gap: 9px;
    height: 40px;
    flex: none;
    padding: 0 10px;
    border: 1px solid var(--line);
    border-radius: var(--r-control);
    background: var(--surface);
    color: var(--ink-2);
    text-align: left;
  }
  .open:hover {
    border-color: var(--edge);
  }
  .open span {
    flex: 1;
  }
  .open .name {
    font-weight: 600;
    color: var(--ink);
  }
  .open > :global(svg:last-child) {
    color: var(--ink-3);
  }
  kbd {
    display: grid;
    place-items: center;
    width: 20px;
    height: 20px;
    border: 1px solid var(--line);
    border-radius: 5px;
    font: 500 var(--t-12) var(--mono);
    color: var(--ink-3);
  }
  [popover] {
    position: fixed;
    inset: auto;
    margin: 0;
    width: min(320px, calc(100vw - 16px));
    padding: 0;
    overflow: hidden;
    border: 1px solid var(--line);
    border-radius: var(--r-panel);
    background: var(--surface);
    color: var(--ink);
    box-shadow: var(--shadow);
  }
  input {
    width: 100%;
    height: 44px;
    padding: 0 14px;
    border: 0;
    border-bottom: 1px solid var(--line);
    background: none;
    outline: none;
  }
  input::placeholder {
    color: var(--ink-3);
  }
  [role='listbox'] {
    max-height: min(400px, 60vh);
    overflow-y: auto;
    padding: 5px;
  }
  [role='option'] {
    display: flex;
    align-items: center;
    gap: 10px;
    min-height: 46px;
    padding: 0 10px 0 8px;
    border-radius: var(--r-small);
    color: inherit;
    text-decoration: none;
    line-height: 1.3;
  }
  [aria-selected='true'] {
    background: var(--raised);
  }
  [role='option'] > span:first-of-type {
    flex: 1;
  }
  b,
  small {
    display: block;
  }
  b {
    font-weight: 600;
  }
  small,
  p {
    color: var(--ink-3);
    font-size: var(--t-12);
  }
  p {
    padding: 14px 10px;
    font-size: var(--t-13);
  }
  @media (pointer: coarse) {
    kbd {
      display: none;
    }
    .open {
      height: 44px;
    }
    input {
      font-size: var(--t-16);
    }
  }
</style>
