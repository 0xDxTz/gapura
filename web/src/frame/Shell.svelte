<script lang="ts">
  import Menu from '@lucide/svelte/icons/menu'
  import Search from '@lucide/svelte/icons/search'
  import { t } from '$lib/i18n'
  import { router } from '$lib/router/router.svelte'
  import IconButton from '$ui/IconButton.svelte'
  import type { Component, Snippet } from 'svelte'
  import type { Attachment } from 'svelte/attachments'
  import ConnectionBar from './ConnectionBar.svelte'
  import Logo from './Logo.svelte'
  import Rail from './Rail.svelte'

  let { children }: { children: Snippet } = $props()

  let drawer = $state(false)
  let Palette = $state.raw<Component<{ onclose: () => void }> | null>(null)
  let paletteOpen = $state(false)

  async function openPalette() {
    drawer = false
    paletteOpen = true
    Palette ??= (await import('./Palette.svelte')).default
  }

  function keys(e: KeyboardEvent) {
    if (e.key.toLowerCase() === 'k' && (e.ctrlKey || e.metaKey) && !e.shiftKey && !e.altKey) {
      e.preventDefault()
      if (paletteOpen) paletteOpen = false
      else void openPalette()
    }
  }

  // Fetched while nobody waits, so that the first Ctrl+K does not swallow what is typed after it.
  $effect(() => {
    const timer = setTimeout(async () => (Palette = (await import('./Palette.svelte')).default), 2000)
    return () => clearTimeout(timer)
  })

  // Arriving somewhere closes the drawer.
  $effect(() => {
    void router.view
    drawer = false
  })

  const show: Attachment<HTMLDialogElement> = (dialog) => {
    const back = document.activeElement as HTMLElement | null
    dialog.showModal()
    return () => back?.focus({ preventScroll: true })
  }
</script>

<svelte:window onkeydown={keys} />

<a class="skip" href="#main" onclick={(e) => (e.preventDefault(), document.getElementById('main')?.focus())}>
  {t('shell.skip')}
</a>

<div class="shell">
  <aside><Rail onpalette={openPalette} /></aside>

  <header class="topbar">
    <IconButton icon={Menu} label={t('shell.menu')} onclick={() => (drawer = true)} />
    <a href={router.home}><Logo size={22} /></a>
    <IconButton icon={Search} label={t('shell.palette')} onclick={openPalette} />
  </header>

  <main id="main" tabindex="-1" aria-busy={router.loading || undefined}>
    <ConnectionBar />
    {@render children()}
  </main>
</div>

{#if drawer}
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
  <dialog
    {@attach show}
    aria-label={t('shell.menu')}
    onclose={() => (drawer = false)}
    onclick={(e) => e.target === e.currentTarget && (drawer = false)}
  >
    <Rail onpalette={openPalette} />
  </dialog>
{/if}

{#if paletteOpen && Palette}<Palette onclose={() => (paletteOpen = false)} />{/if}

<style>
  .shell {
    display: grid;
    grid-template-columns: var(--rail) minmax(0, 1fr);
    min-height: 100dvh;
  }
  aside {
    position: sticky;
    top: 0;
    height: 100dvh;
    border-right: 1px solid var(--line);
  }
  main {
    display: flex;
    flex-direction: column;
    min-width: 0;
    outline: none;
  }
  .topbar {
    display: none;
  }
  .skip {
    position: fixed;
    z-index: 10;
    top: -60px;
    left: 12px;
    padding: 10px 14px;
    border-radius: var(--r-control);
    background: var(--gold);
    color: var(--on-gold);
    font-weight: 600;
  }
  .skip:focus {
    top: 12px;
  }

  dialog {
    width: min(300px, 84vw);
    max-width: none;
    height: 100dvh;
    max-height: none;
    margin: 0;
    padding: 0;
    border: 0;
    border-right: 1px solid var(--line);
    background: var(--bg);
    color: var(--ink);
    animation: slide var(--calm) var(--ease);
  }
  dialog::backdrop {
    background: var(--backdrop);
  }
  @keyframes slide {
    from {
      transform: translateX(-24px);
      opacity: 0;
    }
  }

  @media (max-width: 899px) {
    .shell {
      display: flex;
      flex-direction: column;
    }
    aside {
      display: none;
    }
    .topbar {
      position: sticky;
      top: 0;
      z-index: 5;
      display: flex;
      align-items: center;
      justify-content: space-between;
      height: calc(56px + env(safe-area-inset-top));
      padding: env(safe-area-inset-top) 6px 0;
      border-bottom: 1px solid var(--line);
      background: var(--bg);
    }
    .topbar a {
      text-decoration: none;
    }
    main {
      flex: 1;
    }
  }
</style>
