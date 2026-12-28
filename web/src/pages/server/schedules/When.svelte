<script lang="ts">
  import { t } from '$lib/i18n'
  import Field from '$ui/Field.svelte'
  import NumberInput from '$ui/NumberInput.svelte'
  import Select from '$ui/Select.svelte'
  import TextInput from '$ui/TextInput.svelte'
  import { cronOf, HOUR_STEPS, MINUTE_STEPS, parse, planOf, type Plan, type Repeat } from './cron'
  import { weekday } from './describe'

  /** Edits a cron expression without having to know what that is. */
  interface Props {
    cron: string
    zone: string
    errors: Record<string, string>
  }
  let { cron = $bindable(), zone = $bindable(), errors }: Props = $props()

  // svelte-ignore state_referenced_locally
  let plan = $state.raw(planOf(cron))
  function set(change: Partial<Plan>) {
    plan = { ...plan, ...change }
    if (plan.repeat !== 'custom') cron = cronOf(plan)
  }
  const repeat = (repeat: Repeat) => set({ repeat, every: repeat === 'minutes' ? 30 : 6 })

  const REPEATS: Repeat[] = ['minutes', 'hours', 'day', 'week', 'month', 'custom']
  const zones = $derived(
    [...new Set(['UTC', zone, ...Intl.supportedValuesOf('timeZone')])].map((value) => ({ value, label: value.replaceAll('_', ' ') })),
  )
  const flip = (day: number) =>
    set({ weekdays: plan.weekdays.includes(day) ? plan.weekdays.filter((d) => d !== day) : [...plan.weekdays, day] })
</script>

<div class="when">
  <Field label={t('schedules.repeat')}>
    <Select bind:value={() => plan.repeat, repeat} options={REPEATS.map((value) => ({ value, label: t(`schedules.repeat.${value}`) }))} />
  </Field>

  {#if plan.repeat === 'minutes'}
    <Field label={t('schedules.every')}>
      <Select bind:value={() => String(plan.every), (v) => set({ every: Number(v) })} options={MINUTE_STEPS.map((n) => ({ value: String(n), label: `${n} ${t('schedules.minutes')}` }))} />
    </Field>
  {:else if plan.repeat === 'hours'}
    <Field label={t('schedules.every')}>
      <Select bind:value={() => String(plan.every), (v) => set({ every: Number(v) })} options={HOUR_STEPS.map((n) => ({ value: String(n), label: `${n} ${t('schedules.hours')}` }))} />
    </Field>
    <Field label={t('schedules.minute')}>
      <NumberInput min={0} max={59} bind:value={() => plan.minute, (v) => set({ minute: Math.min(59, Math.max(0, v ?? 0)) })} />
    </Field>
  {:else if plan.repeat === 'custom'}
    <div class="wide">
      <Field label={t('schedules.cron')} hint={cron.trim() && !parse(cron) ? t('schedules.cron.bad') : t('schedules.cron.hint')} error={errors.cron}>
        <TextInput mono bind:value={cron} autocomplete="off" spellcheck={false} />
      </Field>
    </div>
  {:else}
    {#if plan.repeat === 'month'}
      <Field label={t('schedules.day')} hint={plan.day > 28 ? t('schedules.day.hint') : undefined}>
        <NumberInput min={1} max={31} bind:value={() => plan.day, (v) => set({ day: Math.min(31, Math.max(1, v ?? 1)) })} />
      </Field>
    {/if}
    <Field label={t('schedules.time')}>
      <TextInput type="time" required bind:value={() => plan.time, (time) => time && set({ time })} />
    </Field>
  {/if}

  {#if plan.repeat === 'week'}
    <fieldset class="wide">
      <legend>{t('schedules.weekdays')}</legend>
      <div class="days">
        {#each [1, 2, 3, 4, 5, 6, 0] as day (day)}
          <button type="button" aria-pressed={plan.weekdays.includes(day)} aria-label={weekday(day)} onclick={() => flip(day)}>{weekday(day, 'short')}</button>
        {/each}
      </div>
      {#if !plan.weekdays.length}<p role="alert">{t('schedules.weekdays.none')}</p>{/if}
    </fieldset>
  {/if}

  <div class="wide zone">
    <Field label={t('schedules.zone')} error={errors.timezone}>
      <Select bind:value={zone} options={zones} />
    </Field>
  </div>
</div>

<style>
  .when {
    display: grid;
    grid-template-columns: repeat(auto-fit, minmax(170px, 1fr));
    align-items: start;
    gap: 18px 16px;
  }
  .wide {
    grid-column: 1 / -1;
  }
  .zone {
    max-width: 340px;
  }
  legend {
    padding: 0 0 6px;
    font-size: var(--t-13);
    font-weight: 600;
  }
  .days {
    display: grid;
    grid-template-columns: repeat(7, minmax(0, 72px));
    gap: 6px;
  }
  button {
    height: var(--control);
    border: 1px solid var(--line);
    border-radius: var(--r-control);
    background: var(--surface);
    font-size: var(--t-13);
    font-weight: 600;
    color: var(--ink-2);
  }
  button:hover {
    border-color: var(--edge);
    color: var(--ink);
  }
  /* Filled in the ink of the page: chosen, but not something to press next. */
  [aria-pressed='true'],
  [aria-pressed='true']:hover {
    border-color: var(--ink);
    background: var(--ink);
    color: var(--surface);
  }
  p {
    margin-top: 6px;
    font-size: var(--t-13);
    color: var(--bad);
  }
</style>
