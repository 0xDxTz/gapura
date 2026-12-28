<script lang="ts">
  import Activity from '@lucide/svelte/icons/activity'
  import Blocks from '@lucide/svelte/icons/blocks'
  import ChevronsUpDown from '@lucide/svelte/icons/chevrons-up-down'
  import Command from '@lucide/svelte/icons/command'
  import HardDrive from '@lucide/svelte/icons/hard-drive'
  import LogOut from '@lucide/svelte/icons/log-out'
  import Server from '@lucide/svelte/icons/server'
  import User from '@lucide/svelte/icons/user-round'
  import Users from '@lucide/svelte/icons/users-round'
  import Settings from '@lucide/svelte/icons/settings'
  import Truck from '@lucide/svelte/icons/truck'
  import Webhook from '@lucide/svelte/icons/webhook'
  import { i18n, t, type Locale, type PlainKey } from '$lib/i18n'
  import { session } from '$lib/live/session.svelte'
  import { href, router } from '$lib/router/router.svelte'
  import { theme, type ThemeChoice } from '$lib/theme.svelte'
  import type { Icon } from '$ui/icon'
  import Menu, { type MenuItem } from '$ui/Menu.svelte'
  import type { RouteName } from '../routes'
  import Logo from './Logo.svelte'
  import Switcher from './Switcher.svelte'

  let { onpalette }: { onpalette: () => void } = $props()

  interface Entry {
    href: string
    label: PlainKey
    icon: Icon
    /** Lit for every route whose name starts with one of these. */
    lit: string[]
  }
  const main: Entry[] = [{ href: href('home'), label: 'nav.servers', icon: Server, lit: ['home', 'server.'] }]
  const admin: Entry[] = [
    { href: href('admin.nodes'), label: 'nav.nodes', icon: HardDrive, lit: ['admin.node'] },
    { href: href('admin.users'), label: 'nav.users', icon: Users, lit: ['admin.user'] },
    { href: href('admin.templates'), label: 'nav.templates', icon: Blocks, lit: ['admin.template'] },
    { href: href('admin.activity'), label: 'nav.activity', icon: Activity, lit: ['admin.activity'] },
    { href: href('admin.webhooks'), label: 'nav.webhooks', icon: Webhook, lit: ['admin.webhooks'] },
    { href: href('admin.import'), label: 'nav.import', icon: Truck, lit: ['admin.import'] },
    { href: href('admin.settings'), label: 'nav.settings', icon: Settings, lit: ['admin.settings'] },
  ]
  const lit = (entry: Entry, name: RouteName | null) => entry.lit.some((prefix) => name?.startsWith(prefix))

  const themes: [ThemeChoice, PlainKey][] = [
    ['system', 'theme.system'],
    ['light', 'theme.light'],
    ['dark', 'theme.dark'],
  ]
  const languages: [Locale, string][] = [
    ['en', 'English'],
    ['id', 'Bahasa Indonesia'],
  ]
  const userMenu = $derived<(MenuItem | 'line')[]>([
    { label: t('nav.account'), icon: User, href: href('account') },
    'line',
    ...themes.map(([value, key]) => ({ label: t(key), checked: theme.choice === value, run: () => theme.set(value) })),
    'line',
    ...languages.map(([value, label]) => ({
      label,
      checked: i18n.locale === value,
      run: () => void i18n.set(value),
    })),
    'line',
    { label: t('nav.signout'), icon: LogOut, run: () => void session.logout() },
  ])
</script>

{#snippet links(entries: Entry[])}
  <ul>
    {#each entries as entry (entry.href)}
      {const active = $derived(lit(entry, router.view.name))}
      <li>
        <a href={entry.href} aria-current={active ? 'page' : undefined}>
          <entry.icon size={18} strokeWidth={1.9} />{t(entry.label)}
        </a>
      </li>
    {/each}
  </ul>
{/snippet}

<div class="rail">
  <a class="logo" href={href('home')}><Logo /></a>
  <Switcher />
  <nav aria-label={t('shell.nav')}>
    {@render links(main)}
    {#if session.admin}
      <h2>{t('nav.admin')}</h2>
      {@render links(admin)}
    {/if}
  </nav>
  <div class="foot">
    <button class="palette" type="button" onclick={onpalette}>
      <Command size={16} strokeWidth={1.9} />{t('nav.commands')}<kbd>{navigator.platform.startsWith('Mac') ? '⌘' : 'Ctrl'} K</kbd>
    </button>
    <Menu items={userMenu} align="start">
      {#snippet trigger(props)}
        <button {...props} class="user" type="button">
          <span class="clip">
            <b>{session.user?.username}</b>
            <small class="clip">{session.admin ? t('user.admin') : session.user?.email}</small>
          </span>
          <ChevronsUpDown size={15} />
        </button>
      {/snippet}
    </Menu>
  </div>
</div>

<style>
  .rail {
    display: flex;
    flex-direction: column;
    height: 100%;
    padding: 20px 12px 12px;
    overflow-y: auto;
    scrollbar-width: none;
  }
  .logo {
    align-self: flex-start;
    margin: 0 8px 20px;
    text-decoration: none;
    border-radius: 4px;
  }
  nav {
    flex: 1;
    margin-top: 16px;
  }
  h2 {
    margin: 22px 10px 6px;
    font-size: var(--t-13);
    font-weight: 500;
    color: var(--ink-3);
  }
  ul {
    display: grid;
    gap: 2px;
  }
  li a,
  .palette {
    position: relative;
    display: flex;
    align-items: center;
    gap: 11px;
    width: 100%;
    height: var(--control);
    padding: 0 10px;
    border-radius: var(--r-control);
    font-weight: 500;
    color: var(--ink-2);
    text-decoration: none;
    transition: background-color var(--quick);
  }
  li a:hover,
  .palette:hover {
    background: var(--raised);
    color: var(--ink);
  }
  [aria-current] {
    background: light-dark(var(--surface), var(--raised));
    color: var(--ink) !important;
    font-weight: 600;
  }
  [aria-current]::before {
    content: '';
    position: absolute;
    left: -12px;
    top: 7px;
    bottom: 7px;
    width: 3px;
    border-radius: 0 2px 2px 0;
    background: var(--gold);
  }
  [aria-current] :global(svg) {
    color: var(--gold-ink);
  }
  kbd {
    margin-left: auto;
    font: 500 var(--t-12) var(--sans);
    color: var(--ink-3);
  }
  .foot {
    display: grid;
    gap: 6px;
    margin-top: 16px;
  }
  .user {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    width: 100%;
    padding: 8px 10px;
    border-radius: var(--r-control);
    text-align: left;
    line-height: 1.35;
  }
  .user:hover,
  .user[aria-expanded='true'] {
    background: var(--raised);
  }
  .user b {
    font-weight: 600;
  }
  .user small {
    display: block;
    font-size: var(--t-12);
    color: var(--ink-3);
  }
  .user :global(svg) {
    color: var(--ink-3);
  }
  @media (pointer: coarse) {
    kbd {
      display: none;
    }
  }
</style>
