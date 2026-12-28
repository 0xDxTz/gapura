<script lang="ts" module>
  import type { ScheduleStep } from '$lib/api'

  export interface Draft extends ScheduleStep {
    /** Keeps the inputs of a step while it moves. */
    key: number
  }
  let keys = 0
  export const draft = (step: ScheduleStep): Draft => ({ ...step, key: keys++ })
</script>

<script lang="ts">
  import GripVertical from '@lucide/svelte/icons/grip-vertical'
  import Plus from '@lucide/svelte/icons/plus'
  import X from '@lucide/svelte/icons/x'
  import type { Perm, PowerAction } from '$lib/api'
  import { t } from '$lib/i18n'
  import type { LiveServer } from '$lib/live/servers.svelte'
  import Button from '$ui/Button.svelte'
  import Field from '$ui/Field.svelte'
  import IconButton from '$ui/IconButton.svelte'
  import NumberInput from '$ui/NumberInput.svelte'
  import Select from '$ui/Select.svelte'
  import TextInput from '$ui/TextInput.svelte'
  import { tick } from 'svelte'
  import { flip } from 'svelte/animate'
  import { prefersReducedMotion } from 'svelte/motion'

  /** The steps of a schedule: what, after which pause, in which order. */
  interface Props {
    steps: Draft[]
    server: LiveServer
    /** form.fields, with keys such as "steps.0.payload". */
    errors: Record<string, string>
    /** The errors name steps by number; call when the numbers change. */
    onreorder: () => void
  }
  let { steps = $bindable(), server, errors, onreorder }: Props = $props()

  const MOST = 20
  /** What a step needs, and what it starts out as. */
  const ACTIONS: Record<string, { perm: Perm; payload: string; label: 'schedules.step.command' | 'schedules.step.power' | 'schedules.step.backup' }> = {
    command: { perm: 'console.write', payload: '', label: 'schedules.step.command' },
    power: { perm: 'power', payload: 'restart', label: 'schedules.step.power' },
    backup: { perm: 'backups.write', payload: '7', label: 'schedules.step.backup' },
  }
  const actions = $derived(
    Object.entries(ACTIONS).map(([value, { perm, label }]) => ({
      value,
      label: server.can(perm) ? t(label) : `${t(label)} (${t('schedules.step.denied', { perm: t(`members.perm.${perm}`) })})`,
      disabled: !server.can(perm),
    })),
  )
  const POWER: PowerAction[] = ['start', 'stop', 'restart', 'kill']
  const powers = $derived(POWER.map((value) => ({ value, label: t(`power.${value}`) })))

  let list: HTMLElement
  let held = $state<number | null>(null)
  let said = $state('')

  function change(i: number, change: Partial<ScheduleStep>) {
    steps = steps.map((s, at) => (at === i ? { ...s, ...change } : s))
  }

  function add() {
    const action = Object.entries(ACTIONS).find(([, a]) => server.can(a.perm))
    if (!action) return
    steps = [...steps, draft({ action: action[0], payload: action[1].payload, delay_seconds: 0 })]
  }

  function move(from: number, to: number) {
    if (to < 0 || to >= steps.length || from === to) return
    const next = [...steps]
    next.splice(to, 0, ...next.splice(from, 1))
    steps = next
    said = t('schedules.step.moved', { n: to + 1, total: steps.length })
    onreorder()
  }

  async function arrows(e: KeyboardEvent, i: number) {
    const by = e.key === 'ArrowUp' ? -1 : e.key === 'ArrowDown' ? 1 : 0
    if (!by) return
    e.preventDefault()
    const grip = e.currentTarget as HTMLElement
    move(i, i + by)
    await tick()
    grip.focus() // moving an element takes its focus away
  }

  // Pointer events instead of drag and drop, which does not exist under a finger.
  // The window listens: a row that moves in the document loses its hold on the pointer.
  const letGo = () => (held = null)
  function pull(e: PointerEvent) {
    if (held === null) return
    const from = steps.findIndex((s) => s.key === held)
    const rows = [...list.children].map((li) => li.getBoundingClientRect())
    const mine = rows[from]!
    // Only past the middle of a neighbour, or two steps of different height would swap forever.
    if (from > 0 && e.clientY < rows[from - 1]!.top + Math.min(mine.height, rows[from - 1]!.height) / 2) move(from, from - 1)
    else if (from < rows.length - 1 && e.clientY > rows[from + 1]!.bottom - Math.min(mine.height, rows[from + 1]!.height) / 2) move(from, from + 1)
  }
</script>

<svelte:window onpointermove={pull} onpointerup={letGo} onpointercancel={letGo} />

<ol bind:this={list}>
  {#each steps as step, i (step.key)}
    {const n = $derived(i + 1)}
    <li class={{ held: held === step.key }} aria-label={t('schedules.step', { n })} animate:flip={{ duration: prefersReducedMotion.current ? 0 : 160 }}>
      <button
        type="button"
        class="grip"
        aria-label={t('schedules.step.drag', { n })}
        title={t('schedules.step.drag', { n })}
        disabled={steps.length < 2}
        onkeydown={(e) => arrows(e, i)}
        onpointerdown={(e) => e.button === 0 && (held = step.key)}
      >
        <GripVertical size={16} /><span class="num">{n}</span>
      </button>
      <div class="fields">
        <Field label={t('schedules.step.wait')} error={errors[`steps.${i}.delay_seconds`]}>
          <NumberInput min={0} max={900} step={1} unit="s" bind:value={() => step.delay_seconds, (v) => change(i, { delay_seconds: v ?? 0 })} />
        </Field>
        <Field label={t('schedules.step.action')} error={errors[`steps.${i}.action`]}>
          <Select bind:value={() => step.action, (action) => change(i, { action, payload: ACTIONS[action]!.payload })} options={actions} />
        </Field>
        {#if step.action === 'command'}
          <Field label={t('schedules.step.payload')} error={errors[`steps.${i}.payload`]}>
            <TextInput mono placeholder={t('schedules.step.command.hint')} maxlength={1000} autocomplete="off" autocapitalize="off" spellcheck={false} bind:value={() => step.payload, (payload) => change(i, { payload })} />
          </Field>
        {:else if step.action === 'power'}
          <Field label={t('schedules.step.power.what')} error={errors[`steps.${i}.payload`]}>
            <Select bind:value={() => step.payload, (payload) => change(i, { payload })} options={powers} />
          </Field>
        {:else}
          <Field label={t('schedules.step.keep')} note={t('schedules.step.keep.all')} error={errors[`steps.${i}.payload`]}>
            <NumberInput min={0} max={100} step={1} bind:value={() => (step.payload === '' ? null : Number(step.payload)), (v) => change(i, { payload: v === null ? '' : String(v) })} />
          </Field>
        {/if}
      </div>
      <IconButton
        icon={X}
        label={t('schedules.step.remove', { n })}
        disabled={steps.length < 2}
        onclick={() => ((steps = steps.filter((s) => s !== step)), onreorder())}
      />
    </li>
  {/each}
</ol>
<div class="add"><Button icon={Plus} onclick={add} disabled={steps.length >= MOST}>{t('schedules.step.add')}</Button></div>
<span class="sr" aria-live="assertive">{said}</span>

<style>
  li {
    position: relative;
    display: grid;
    grid-template-columns: 44px minmax(0, 1fr) var(--control);
    gap: 0 8px;
    margin-inline: -10px;
    padding: 14px 10px 16px;
    background: var(--surface);
  }
  li + li {
    border-top: 1px solid var(--line);
  }
  ol:has(.held) {
    user-select: none;
  }
  li:first-child {
    margin-top: -10px;
    padding-top: 10px;
  }
  .held {
    z-index: 1;
    border-color: transparent;
    box-shadow: 0 0 0 1px var(--gold-ink);
    border-radius: var(--r-small);
  }
  .grip {
    display: flex;
    align-items: center;
    gap: 5px;
    height: var(--control);
    margin-top: 25px;
    border-radius: var(--r-small);
    color: var(--ink-3);
    font-weight: 600;
    cursor: grab;
    touch-action: none;
  }
  .grip:hover:not(:disabled) {
    color: var(--ink);
  }
  .grip:disabled {
    cursor: default;
  }
  .grip:disabled :global(svg) {
    visibility: hidden;
  }
  .held .grip {
    cursor: grabbing;
    color: var(--gold-ink);
  }
  .fields {
    display: grid;
    grid-template-columns: 104px 188px minmax(0, 1fr);
    align-items: start;
    gap: 12px;
  }
  li > :global(button:last-child) {
    margin-top: 25px;
  }
  .add {
    padding-top: 4px;
  }
  @media (max-width: 719px) {
    li {
      grid-template-columns: 34px minmax(0, 1fr) var(--control);
    }
    .fields {
      grid-template-columns: minmax(0, 1fr);
    }
  }
</style>
