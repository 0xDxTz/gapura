<script lang="ts" module>
  import type { Icon } from './icon'

  export interface MenuItem {
    label: string
    icon?: Icon
    /** Shown at the end of the row: a shortcut or the current value. */
    hint?: string
    run?: () => void
    href?: string
    danger?: boolean
    disabled?: boolean
    checked?: boolean
  }
</script>

<script lang="ts">
  import Check from '@lucide/svelte/icons/check'
  import { float } from '$lib/float'
  import { tick, type Snippet } from 'svelte'

  interface Props {
    /** Spread the given props on the button that opens the menu. */
    trigger: Snippet<[Record<string, unknown>]>
    /** Falsy entries are skipped; 'line' draws a separator. */
    items: (MenuItem | 'line' | false | null | undefined)[]
    align?: 'start' | 'end'
  }
  let { trigger, items, align = 'end' }: Props = $props()

  const id = $props.id()
  let menu = $state<HTMLElement>()
  let open = $state(false)

  const anchor = () => document.getElementById(`${id}-trigger`)
  const entries = () => [...(menu?.querySelectorAll<HTMLElement>('[role^=menuitem]:not(:disabled)') ?? [])]

  async function toggled(e: ToggleEvent) {
    open = e.newState === 'open'
    if (!open) return
    await tick()
    entries()[0]?.focus({ preventScroll: true })
  }

  function keys(e: KeyboardEvent) {
    const all = entries()
    const at = all.indexOf(document.activeElement as HTMLElement)
    let to = -1
    if (e.key === 'ArrowDown') to = (at + 1) % all.length
    else if (e.key === 'ArrowUp') to = (at - 1 + all.length) % all.length
    else if (e.key === 'Home') to = 0
    else if (e.key === 'End') to = all.length - 1
    else if (e.key === 'Tab') return menu?.hidePopover()
    else if (e.key.length === 1 && e.key !== ' ') {
      const wanted = e.key.toLowerCase()
      to = [...all.keys()]
        .map((i) => (i + at + 1) % all.length)
        .find((i) => all[i]!.textContent!.trim().toLowerCase().startsWith(wanted)) ?? -1
    }
    if (to < 0) return
    e.preventDefault()
    all[to]?.focus()
  }

  function choose(item: MenuItem) {
    menu?.hidePopover()
    anchor()?.focus()
    item.run?.()
  }
</script>

{@render trigger({
  id: `${id}-trigger`,
  popovertarget: id,
  'aria-haspopup': 'menu',
  'aria-expanded': open,
})}

<!-- svelte-ignore a11y_interactive_supports_focus -->
<div {id} popover role="menu" bind:this={menu} ontoggle={toggled} onkeydown={keys} {@attach float(anchor, align)}>
  {#if open}
    {#each items as item, i (i)}
      {#if item === 'line'}
        <hr />
      {:else if item}
        {const role = $derived(item.checked === undefined ? 'menuitem' : 'menuitemradio')}
        <svelte:element
          this={item.href ? 'a' : 'button'}
          class={{ danger: item.danger }}
          href={item.href}
          type={item.href ? undefined : 'button'}
          disabled={item.disabled || undefined}
          tabindex="-1"
          {role}
          aria-checked={item.checked}
          onclick={() => choose(item)}
        >
          {#if item.icon}<item.icon size={16} strokeWidth={1.9} />{/if}
          <span>{item.label}</span>
          {#if item.checked}<Check size={15} />{:else if item.hint}<small>{item.hint}</small>{/if}
        </svelte:element>
      {/if}
    {/each}
  {/if}
</div>

<style>
  [popover] {
    position: fixed;
    inset: auto;
    margin: 0;
    min-width: 200px;
    max-width: calc(100vw - 16px);
    padding: 5px;
    border: 1px solid var(--line);
    border-radius: var(--r-panel);
    background: var(--surface);
    color: var(--ink);
    box-shadow: var(--shadow);
    transition: opacity var(--quick);
  }
  [popover]:popover-open {
    @starting-style {
      opacity: 0;
    }
  }
  [role^='menuitem'] {
    display: flex;
    align-items: center;
    gap: 10px;
    width: 100%;
    min-height: 34px;
    padding: 0 10px;
    border-radius: var(--r-small);
    font-size: var(--t-14);
    font-weight: 500;
    text-align: left;
    text-decoration: none;
    color: inherit;
  }
  [role^='menuitem']:is(:hover, :focus-visible):not(:disabled) {
    background: var(--raised);
    outline: none;
  }
  [role^='menuitem']:focus-visible {
    box-shadow: inset 0 0 0 2px var(--gold-ink);
  }
  [role^='menuitem']:disabled {
    color: var(--ink-3);
  }
  [role^='menuitem'] :global(svg) {
    color: var(--ink-3);
  }
  .danger,
  .danger :global(svg) {
    color: var(--bad) !important;
  }
  span {
    flex: 1;
  }
  small {
    color: var(--ink-3);
    font-size: var(--t-12);
  }
  hr {
    margin: 5px 0;
    border: 0;
    border-top: 1px solid var(--line);
  }
  @media (pointer: coarse) {
    [role^='menuitem'] {
      min-height: 44px;
    }
  }
</style>
