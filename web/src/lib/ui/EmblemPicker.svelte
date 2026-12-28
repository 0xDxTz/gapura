<script lang="ts" module>
  /** A seed the panel accepts as an emblem. */
  export const newEmblem = () =>
    Array.from(crypto.getRandomValues(new Uint8Array(12)), (b) => 'abcdefghijkmnpqrstuvwxyz23456789'[b & 31]).join('')
</script>

<script lang="ts">
  import Shuffle from '@lucide/svelte/icons/shuffle'
  import { emblemSpec, MOTIFS } from '$lib/emblem'
  import { float } from '$lib/float'
  import { t } from '$lib/i18n'
  import type { Snippet } from 'svelte'
  import Button from './Button.svelte'
  import Emblem from './Emblem.svelte'

  /** Lets a person choose the pattern of a server's emblem from a dozen at a time. */
  interface Props {
    /** The server's `emblem`. */
    value: string
    /** The template's colour. */
    color: string
    onpick?: (seed: string) => void
    /** Spread the given props on the button that opens the picker. */
    trigger: Snippet<[Record<string, unknown>]>
    align?: 'start' | 'end'
  }
  let { value = $bindable(), color, onpick, trigger, align = 'end' }: Props = $props()

  const id = $props.id()
  let open = $state(false)
  let popover = $state<HTMLElement>()
  let seeds = $state.raw<string[]>([])

  /** Two of every motif, never the same twice, starting with the current one. */
  function deal(first?: string) {
    const look = (seed: string) => JSON.stringify(emblemSpec(seed))
    const kept = first ? [first] : []
    const seen = new Set([look(value), ...kept.map(look)])
    const count = (motif: string) => kept.filter((s) => emblemSpec(s).motif === motif).length
    while (kept.length < 2 * MOTIFS.length) {
      const seed = newEmblem()
      if (seen.has(look(seed)) || count(emblemSpec(seed).motif) > 1) continue
      seen.add(look(seed))
      kept.push(seed)
    }
    const rank = (seed: string) => MOTIFS.indexOf(emblemSpec(seed).motif)
    seeds = [...kept.filter((s) => s === first), ...kept.filter((s) => s !== first).sort((a, b) => rank(a) - rank(b))]
  }

  function toggled(e: ToggleEvent) {
    open = e.newState === 'open'
    if (open) deal(value)
  }

  function pick(seed: string) {
    value = seed
    onpick?.(seed)
  }

  function keys(e: KeyboardEvent) {
    const all = [...(popover?.querySelectorAll<HTMLElement>('[role=radio]') ?? [])]
    const at = all.indexOf(document.activeElement as HTMLElement)
    const step = { ArrowRight: 1, ArrowLeft: -1, ArrowDown: 4, ArrowUp: -4 }[e.key]
    if (at < 0 || !step) return
    e.preventDefault()
    all[(at + step + all.length) % all.length]?.focus()
  }
</script>

{@render trigger({ id: `${id}-trigger`, popovertarget: id, 'aria-haspopup': 'dialog', 'aria-expanded': open })}

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<div
  {id}
  popover
  role="dialog"
  tabindex="-1"
  aria-label={t('ui.pattern')}
  bind:this={popover}
  ontoggle={toggled}
  onkeydown={keys}
  {@attach float(() => document.getElementById(`${id}-trigger`), align)}
>
  {#if open}
    <div class="grid" role="radiogroup" aria-label={t('ui.pattern')}>
      {#each seeds as seed, i (seed)}
        {const spec = $derived(emblemSpec(seed))}
        <button
          type="button"
          role="radio"
          aria-checked={seed === value}
          aria-label="{spec.motif} {i + 1}"
          title={spec.motif}
          onclick={() => pick(seed)}
        >
          <Emblem {seed} {color} size={52} />
        </button>
      {/each}
    </div>
    <Button variant="quiet" icon={Shuffle} wide onclick={() => deal()}>{t('ui.pattern.more')}</Button>
  {/if}
</div>

<style>
  [popover] {
    position: fixed;
    inset: auto;
    margin: 0;
    padding: 12px 12px 8px;
    border: 1px solid var(--line);
    border-radius: var(--r-panel);
    background: var(--surface);
    color: var(--ink);
    box-shadow: var(--shadow);
  }
  [popover]:popover-open {
    @starting-style {
      opacity: 0;
    }
    transition: opacity var(--quick);
  }
  .grid {
    display: grid;
    grid-template-columns: repeat(4, 52px);
    gap: 12px;
    margin-bottom: 8px;
  }
  .grid button {
    border-radius: 13px;
    outline-offset: 3px;
  }
  .grid button:hover {
    box-shadow: 0 0 0 2px var(--surface), 0 0 0 4px var(--edge);
  }
  [aria-checked='true'] {
    box-shadow: 0 0 0 2px var(--surface), 0 0 0 4px var(--gold) !important;
  }
</style>
