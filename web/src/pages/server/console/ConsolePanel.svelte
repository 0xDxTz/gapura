<script lang="ts">
  import ArrowDown from '@lucide/svelte/icons/arrow-down'
  import ArrowUp from '@lucide/svelte/icons/arrow-up'
  import Clock from '@lucide/svelte/icons/clock'
  import CopyIcon from '@lucide/svelte/icons/copy'
  import CornerDownLeft from '@lucide/svelte/icons/corner-down-left'
  import LifeBuoy from '@lucide/svelte/icons/life-buoy'
  import Search from '@lucide/svelte/icons/search'
  import WrapText from '@lucide/svelte/icons/wrap-text'
  import X from '@lucide/svelte/icons/x'
  import { ApiError } from '$lib/api'
  import { copy } from '$lib/clipboard'
  import { CommandHistory } from '$lib/console/history'
  import { plain } from '$lib/console/sgr'
  import { fmt, t } from '$lib/i18n'
  import { useServer } from '$lib/live/server.svelte'
  import { load, save } from '$lib/storage'
  import { toasts } from '$lib/toasts.svelte'
  import IconButton from '$ui/IconButton.svelte'
  import Spinner from '$ui/Spinner.svelte'
  import LogView from './LogView.svelte'

  const server = useServer()
  const live = $derived(server.live!)

  let log = $state<LogView>()
  let find = $state<HTMLInputElement>()
  let wrap = $state(load('console.wrap', true))
  let times = $state(load('console.times', false))
  $effect(() => save('console.wrap', wrap))
  $effect(() => save('console.times', times))

  let query = $state('')
  let matches = $state({ current: 0, total: 0 })

  let command = $state('')
  const history = new CommandHistory(server.id)
  const readable = $derived(live.can('console.read'))
  const writable = $derived(live.can('console.write'))
  const listening = $derived(live.phase === 'running' || live.phase === 'closed' || live.phase === 'starting')

  async function send(e: SubmitEvent) {
    e.preventDefault()
    const text = command.trim()
    if (!text) return
    history.add(text)
    command = ''
    log?.latest()
    try {
      await server.command(text)
    } catch (e) {
      command = text
      if (e instanceof ApiError) toasts.error(e.message)
      else throw e
    }
  }

  function recall(e: KeyboardEvent) {
    if (e.key !== 'ArrowUp' && e.key !== 'ArrowDown') return
    e.preventDefault()
    const next = e.key === 'ArrowUp' ? history.older(command) : history.newer()
    if (next !== null) command = next
  }

  async function copyAll() {
    const text = server.console.lines
      .map((line) => (times ? `${fmt.clock(line.at)} ` : '') + (line.stream === 'in' ? '> ' : '') + plain(line.text))
      .join('\n')
    if (await copy(text)) toasts.ok(t('console.copied'))
    else toasts.error(t('ui.copy.failed'))
  }

  function searchKeys(e: KeyboardEvent) {
    if (e.key === 'Enter') log?.step(e.shiftKey ? -1 : 1)
    else if (e.key === 'Escape' && query) query = ''
    else return
    e.preventDefault()
  }

  /** Ctrl+F searches the log, unless pressed twice: then the browser's own search opens. */
  function shortcut(e: KeyboardEvent) {
    if (e.key !== 'f' || !(e.ctrlKey || e.metaKey) || e.shiftKey || document.activeElement === find) return
    e.preventDefault()
    find?.focus()
    find?.select()
  }
</script>

<svelte:window onkeydown={shortcut} />

<section aria-label={t('tab.console')}>
  <header>
    <div class="find">
      <Search size={15} />
      <input
        bind:this={find}
        bind:value={query}
        onkeydown={searchKeys}
        type="text"
        placeholder={t('console.search')}
        aria-label={t('console.search')}
        autocomplete="off"
        spellcheck="false"
      />
      {#if query}
        <span class="num" role="status">{matches.total ? `${matches.current}/${matches.total}` : t('console.nomatch')}</span>
        <button type="button" aria-label={t('console.older')} onclick={() => log?.step(1)}><ArrowUp size={15} /></button>
        <button type="button" aria-label={t('console.newer')} onclick={() => log?.step(-1)}><ArrowDown size={15} /></button>
        <button type="button" aria-label={t('console.clear')} onclick={() => (query = '')}><X size={15} /></button>
      {/if}
    </div>
    {#if server.status === 'lost'}<span class="lost"><Spinner size={13} />{t('console.lost')}</span>{/if}
    <div class="tools">
      <IconButton icon={Clock} label={t('console.times')} pressed={times} onclick={() => (times = !times)} />
      <IconButton icon={WrapText} label={t('console.wrap')} pressed={wrap} onclick={() => (wrap = !wrap)} />
      <IconButton icon={CopyIcon} label={t('console.copy')} onclick={copyAll} />
      {#if readable}<IconButton icon={LifeBuoy} label={t('report.open')} onclick={() => (server.reporting = true)} />{/if}
    </div>
  </header>

  {#if readable}
    <LogView
      bind:this={log}
      buffer={server.console}
      heard={server.heard}
      {wrap}
      {times}
      {query}
      onmatches={(current, total) => (matches = { current, total })}
    />
  {:else}
    <p class="denied">{t('console.denied')}</p>
  {/if}

  {#if writable}
    <form onsubmit={send} class={{ idle: !listening }}>
      <span aria-hidden="true">›</span>
      <input
        bind:value={command}
        onkeydown={recall}
        disabled={!listening}
        placeholder={t(listening ? 'console.command' : 'console.command.off')}
        aria-label={t('console.command')}
        autocomplete="off"
        autocapitalize="off"
        autocorrect="off"
        spellcheck="false"
        enterkeyhint="send"
      />
      <IconButton icon={CornerDownLeft} type="submit" label={t('console.send')} disabled={!listening || !command.trim()} />
    </form>
  {/if}
</section>

<style>
  section {
    display: flex;
    flex-direction: column;
    flex: 1;
    min-width: 0;
    min-height: 0;
    overflow: hidden;
    border: 1px solid var(--line);
    border-radius: var(--r-panel);
    background: var(--surface);
  }
  header {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 4px 6px 4px 14px;
    border-bottom: 1px solid var(--line);
  }
  .find {
    display: flex;
    flex: 1;
    align-items: center;
    gap: 8px;
    min-width: 0;
    height: var(--control);
    color: var(--ink-3);
  }
  .find input {
    flex: 1;
    min-width: 0;
    height: 100%;
    padding: 0;
    border: 0;
    background: none;
    outline: none;
    color: var(--ink);
    font-size: var(--t-13);
  }
  .find input::placeholder {
    color: var(--ink-3);
  }
  .find:focus-within > :global(svg:first-child) {
    color: var(--gold-ink);
  }
  .find span {
    font-size: var(--t-12);
    white-space: nowrap;
  }
  .find button {
    display: grid;
    place-items: center;
    width: 26px;
    height: 26px;
    border-radius: var(--r-small);
  }
  .find button:hover {
    background: var(--raised);
    color: var(--ink);
  }
  .tools {
    display: flex;
  }
  .lost {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: var(--t-13);
    color: var(--warn);
    white-space: nowrap;
  }
  .denied {
    flex: 1;
    display: grid;
    place-items: center;
    padding: 24px;
    color: var(--ink-2);
    text-align: center;
  }
  form {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 5px 6px 5px 16px;
    border-top: 1px solid var(--line);
    font-family: var(--mono);
  }
  form:focus-within {
    box-shadow: inset 0 1px var(--gold-ink);
    border-top-color: var(--gold-ink);
  }
  form > span {
    font-weight: 700;
    color: var(--gold-ink);
  }
  .idle > span {
    color: var(--ink-3);
  }
  form input {
    flex: 1;
    min-width: 0;
    height: var(--control);
    padding: 0;
    border: 0;
    background: none;
    outline: none;
    font-size: var(--t-13);
  }
  form input::placeholder {
    font-family: var(--sans);
    color: var(--ink-3);
    opacity: 1;
  }
  @media (pointer: coarse) {
    form input,
    .find input {
      font-size: var(--t-16);
    }
    form input::placeholder,
    .find input::placeholder {
      font-size: var(--t-14);
    }
  }
</style>
