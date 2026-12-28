<script lang="ts">
  import { t } from '$lib/i18n'
  import type { Attachment } from 'svelte/attachments'
  import { split, validName } from './paths'

  /** Types a name in the place where it will stand. Enter or leaving saves, Esc gives up. */
  interface Props {
    label: string
    value?: string
    /** Resolves to false when the name was refused; the input then stays. */
    save: (name: string) => Promise<boolean>
    cancel: () => void
  }
  let { label, value = '', save, cancel }: Props = $props()

  // svelte-ignore state_referenced_locally
  let name = $state(value)
  let bad = $state(false)
  let over = false

  const ready: Attachment<HTMLInputElement> = (input) => {
    input.focus()
    input.setSelectionRange(0, split(value)[0].length)
    input.scrollIntoView({ block: 'nearest' })
  }

  async function finish(leaving = false) {
    if (over) return
    const wanted = name.trim()
    if (wanted === value || (leaving && !validName(wanted))) return stop()
    bad = !validName(wanted)
    if (bad) return
    over = true
    if (!(await save(wanted))) {
      over = false
      bad = true
      if (leaving) stop()
    }
  }
  function stop() {
    over = true
    cancel()
  }
  function keys(e: KeyboardEvent) {
    e.stopPropagation() // the list has its own use for these keys
    if (e.key === 'Enter') void finish()
    else if (e.key === 'Escape') stop()
    else return
    e.preventDefault()
  }
</script>

<!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
<span onclick={(e) => e.stopPropagation()} ondblclick={(e) => e.stopPropagation()}>
  <input
    {@attach ready}
    bind:value={name}
    oninput={() => (bad = false)}
    onkeydown={keys}
    onblur={() => finish(true)}
    aria-label={label}
    aria-invalid={bad || undefined}
    title={bad ? t('files.name.bad') : undefined}
    autocomplete="off"
    autocapitalize="off"
    autocorrect="off"
    spellcheck="false"
    enterkeyhint="done"
  />
</span>

<style>
  span {
    display: block;
    min-width: 0;
    flex: 1;
  }
  input {
    width: min(100%, 420px);
    height: 30px;
    margin-left: -9px;
    padding: 0 8px;
    border: 1px solid var(--gold-ink);
    border-radius: var(--r-small);
    background: var(--raised);
    outline: 1px solid var(--gold-ink);
    outline-offset: 0;
    user-select: text;
  }
  input[aria-invalid] {
    border-color: var(--bad);
    outline-color: var(--bad);
  }
  @media (pointer: coarse) {
    input {
      height: 38px;
      font-size: var(--t-16);
    }
  }
</style>
