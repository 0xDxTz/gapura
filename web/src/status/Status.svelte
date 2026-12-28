<script lang="ts">
  import type { PublicStatus } from '$lib/api/types.gen'
  import { transport } from '$lib/api/transport'
  import { copy } from '$lib/clipboard'
  import { count, relative } from '$lib/format'
  import { load, save } from '$lib/storage'
  import Emblem from '$ui/Emblem.svelte'
  import GateWalls from '../frame/GateWalls.svelte'
  import { fill, texts, type Locale, type Word } from './text'

  let { slug }: { slug: string } = $props()

  const EVERY = 10_000 // the panel's answer is as old as that anyway

  let locale = $state<Locale>(load<Locale>('locale', navigator.language.startsWith('id') ? 'id' : 'en'))
  let status = $state.raw<PublicStatus | null>(null)
  let missing = $state(false)
  /** The last try did not work; what is shown may be old. */
  let lost = $state(false)
  let now = $state(Date.now())
  let copied = $state(false)

  const words = $derived(texts[locale] ?? texts.en)
  const w = (key: Word, vars: Record<string, string> = {}) => fill(words[key], vars)

  async function refresh() {
    try {
      const res = await transport.fetch(`/api/public/status/${encodeURIComponent(slug)}`)
      if (res.status === 404) {
        missing = true
        status = null
        return
      }
      if (!res.ok) throw new Error(String(res.status))
      status = (await res.json()) as PublicStatus
      missing = lost = false
    } catch {
      lost = true
    }
    now = Date.now()
  }

  // Only while somebody looks; coming back to the tab asks at once.
  $effect(() => {
    void refresh()
    const timer = setInterval(() => !document.hidden && void refresh(), EVERY)
    const seen = () => !document.hidden && void refresh()
    document.addEventListener('visibilitychange', seen)
    return () => {
      clearInterval(timer)
      document.removeEventListener('visibilitychange', seen)
    }
  })

  const STATES = ['online', 'offline', 'starting', 'sleeping'] as const
  /** A state this page does not know is "offline": it promises nothing. */
  const phase = $derived(STATES.find((s) => s === (status?.state as string)) ?? 'offline')
  const players = $derived(phase === 'online' ? status?.players : undefined)
  const names = $derived(players?.names ?? [])
  const when = $derived(status ? relative(locale, status.updated_at, now) : '')
  const hint = $derived(phase === 'online' ? (players && !players.online ? words.empty : '') : words[`${phase}.text`])

  const title = $derived(
    status ? `${status.name} · ${players ? `${players.online}/${players.max}` : words[phase]}` : missing ? words.missing : 'Gapura',
  )

  let timer: ReturnType<typeof setTimeout>
  async function copyAddress() {
    copied = await copy(status!.address)
    clearTimeout(timer)
    timer = setTimeout(() => (copied = false), 1800)
  }
  function switchLanguage() {
    locale = locale === 'en' ? 'id' : 'en'
    save('locale', locale)
  }
  $effect(() => {
    document.documentElement.lang = locale
  })
</script>

<svelte:head><title>{title}</title></svelte:head>

<div class={['scene', { shut: missing }]}>
  <GateWalls />
  <main aria-busy={!status && !missing && !lost}>
    {#if status}
      <div class="cloth"><Emblem kind="band" seed={status.emblem} color={status.color} /></div>
      <div class="emblem"><Emblem seed={status.emblem} color={status.color} size={104} /></div>
      <h1>{status.name}</h1>
      <p class="game">{status.game}</p>

      <p class={['state', phase]}>
        <svg width="14" height="14" viewBox="0 0 12 12" aria-hidden="true">
          {#if phase === 'online'}<circle cx="6" cy="6" r="4.5" class="fill" />
          {:else if phase === 'starting'}<circle cx="6" cy="6" r="4.5" opacity=".3" /><path d="M6 1.5A4.5 4.5 0 0 1 10.5 6" />
          {:else if phase === 'sleeping'}<path d="M9.8 7.4A4.4 4.4 0 0 1 4.6 2.2a4.4 4.4 0 1 0 5.2 5.2z" />
          {:else}<circle cx="6" cy="6" r="4.5" />{/if}
        </svg>
        {words[phase]}
      </p>

      {#if players}
        <p class="players">
          <b>{count(locale, players.online)}</b>
          {fill(players.online === 1 ? words.players.one : words.players.other, { n: '', max: count(locale, players.max) }).trim()}
        </p>
      {/if}
      {#if hint}<p class="hint">{hint}</p>{/if}
      {#if names.length}
        <ul>
          {#each names as name (name)}<li>{name}</li>{/each}
          {#if players && players.online > names.length}<li class="rest">+{count(locale, players.online - names.length)}</li>{/if}
        </ul>
      {/if}

      {#if status.address}
        <button class={['address', { copied }]} type="button" onclick={copyAddress}>
          <span><small>{words.address}</small><b>{status.address}</b></span>
          <i aria-live="polite">{copied ? words.copied : words.copy}</i>
        </button>
      {/if}
      <p class={['fresh', { lost }]}>{w(lost ? 'lost' : 'updated', { when })}</p>
    {:else if missing}
      <div class="closed">
        <h1>{words.missing}</h1>
        <p class="hint">{words['missing.text']}</p>
      </div>
    {:else if lost}
      <div class="closed" role="alert">
        <h1>{words.failed}</h1>
        <p class="hint">{words['failed.text']}</p>
      </div>
    {:else}
      <p class="sr" role="status">{words.loading}</p>
    {/if}
  </main>

  <footer>
    <a href="https://github.com/0xDxTz/game-panel" rel="noreferrer" target="_blank">
      {words.by}
      <svg width="16" height="16" viewBox="0 0 32 32" aria-hidden="true">
        <path d="M14.2 2.5 11.6 6.4V10H8.8v4.7H6.2v5H3.8v4.8H1.5v5h12.7z" /><path d="m17.8 2.5 2.6 3.9V10h2.8v4.7h2.6v5h2.4v4.8h2.3v5H17.8z" />
      </svg>
      <b>Gapura</b>
    </a>
    <button type="button" onclick={switchLanguage}>{locale === 'en' ? 'Bahasa Indonesia' : 'English'}</button>
  </footer>
</div>

<style>
  /* The server's cloth hangs in the opening of the gate; below it one reads what is behind. */
  .scene {
    --opening-phone: 74px;
    position: relative;
    display: grid;
    grid-template: 1fr auto / minmax(0, 1fr) min(464px, 100%) minmax(0, 1fr);
    min-height: 100dvh;
    overflow: hidden;
  }
  .shut {
    --opening-phone: 3px;
  }
  main {
    grid-column: 2;
    position: relative;
    display: flex;
    flex-direction: column;
    align-items: center;
    padding: 0 32px 40px;
    text-align: center;
  }
  .cloth {
    width: calc(100% + 64px);
    height: clamp(170px, 30vh, 280px);
    animation: hang 420ms var(--ease);
    clip-path: polygon(
      0 0, 100% 0,
      100% 52%, 87.5% 52%, 87.5% 68%, 75% 68%, 75% 84%, 62.5% 84%, 62.5% 100%,
      37.5% 100%, 37.5% 84%, 25% 84%, 25% 68%, 12.5% 68%, 12.5% 52%, 0 52%
    );
  }
  .emblem {
    position: relative; /* above the cloth, whose clip makes it a layer of its own */
    margin-top: -64px;
    border-radius: 28px;
    box-shadow: 0 0 0 8px var(--bg);
    background: var(--bg);
  }
  h1 {
    margin-top: 26px;
    max-width: 100%;
    font-size: var(--t-40);
    font-weight: 650;
    letter-spacing: -0.03em;
    line-height: 1.12;
    overflow-wrap: anywhere;
  }
  .game {
    margin-top: 6px;
    color: var(--ink-2);
  }
  .state {
    display: inline-flex;
    align-items: center;
    gap: 9px;
    margin-top: 26px;
    font-size: var(--t-20);
    font-weight: 650;
    letter-spacing: -0.01em;
    color: var(--idle);
  }
  .state svg {
    fill: none;
    stroke: currentColor;
    stroke-width: 1.6;
    stroke-linecap: round;
    stroke-linejoin: round;
  }
  .state .fill {
    fill: currentColor;
    stroke: none;
  }
  .online {
    color: var(--ok);
  }
  .starting {
    color: var(--warn);
  }
  .starting svg {
    animation: spin 1.1s linear infinite;
  }
  .players {
    margin-top: 4px;
    font-size: var(--t-16);
    color: var(--ink-2);
    font-variant-numeric: tabular-nums;
  }
  .players b {
    font-weight: 650;
    color: var(--ink);
  }
  .hint {
    max-width: 36ch;
    margin-top: 6px;
    color: var(--ink-2);
  }
  ul {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 6px;
    margin-top: 16px;
  }
  li {
    padding: 3px 11px;
    border: 1px solid var(--line);
    border-radius: var(--r-small);
    background: var(--surface);
    font-size: var(--t-13);
  }
  .rest {
    color: var(--ink-2);
  }
  .address {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    width: 100%;
    margin-top: 30px;
    padding: 12px 18px;
    border: 1px solid var(--line);
    border-radius: var(--r-panel);
    background: var(--surface);
    text-align: left;
    transition: border-color var(--quick);
  }
  .address:hover {
    border-color: var(--edge);
  }
  .address span {
    min-width: 0;
  }
  .address small {
    display: block;
    font-size: var(--t-13);
    color: var(--ink-2);
  }
  .address b {
    display: block;
    font-size: var(--t-16);
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .address i {
    flex: none;
    padding: 8px 14px;
    border-radius: var(--r-control);
    background: var(--gold);
    color: var(--on-gold);
    font-style: normal;
    font-weight: 600;
  }
  .copied i {
    background: var(--press);
    color: var(--ok);
  }
  .fresh {
    margin-top: 14px;
    font-size: var(--t-13);
    color: var(--ink-3);
  }
  .fresh.lost {
    color: var(--warn);
  }
  .closed {
    margin: auto 0;
    padding: 64px 0;
  }
  .closed h1 {
    font-size: var(--t-28);
    letter-spacing: -0.02em;
  }
  .closed .hint {
    margin: 10px auto 0;
  }
  footer {
    grid-column: 2;
    position: relative;
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 6px 22px;
    flex-wrap: wrap;
    padding: 0 24px calc(20px + env(safe-area-inset-bottom));
    font-size: var(--t-13);
    color: var(--ink-3);
  }
  footer a {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-height: 40px;
    color: inherit;
    text-decoration: none;
  }
  footer a svg {
    fill: var(--gold);
  }
  footer a b {
    font-weight: 650;
    color: var(--ink-2);
  }
  footer button {
    min-height: 40px;
  }
  footer :is(a, button):hover {
    color: var(--ink);
  }
  @keyframes hang {
    from {
      transform: translateY(-24px);
      opacity: 0;
    }
  }
  @keyframes spin {
    to {
      transform: rotate(1turn);
    }
  }

  /* On a phone the gate is small and stands on the line above the name; the cloth hangs in it. */
  @media (max-width: 899px) {
    main {
      padding: 0 20px 24px;
    }
    main::before {
      content: '';
      position: absolute;
      top: 227px;
      left: 0;
      right: 0;
      border-top: 1px solid var(--line);
    }
    .cloth {
      width: 148px;
      height: 190px;
    }
    .emblem {
      margin-top: -76px;
    }
    h1 {
      margin-top: 22px;
      font-size: 2rem;
    }
    .closed {
      margin: 0;
      padding-top: 270px;
    }
  }
</style>
