<script lang="ts">
  import type { Limits } from '$lib/api'
  import { fmt, t } from '$lib/i18n'
  import Field from '$ui/Field.svelte'
  import NumberInput from '$ui/NumberInput.svelte'
  import Slider from '$ui/Slider.svelte'
  import { limitProblems, stops, type Room } from './limits'

  /** Memory, processor and disk of a server: a slider for the usual values, an input for any other. */
  interface Props {
    limits: Limits
    room: Room
    /** Marked on the sliders. */
    recommended?: Limits
    /** form.fields, with keys such as "limits.memory_mb". */
    errors?: Record<string, string>
    /** Said under memory while there is no error. */
    memoryHint?: string
    /** Say at once what the panel would refuse. */
    strict?: boolean
  }
  let { limits = $bindable(), room, recommended, errors = {}, memoryHint, strict = false }: Props = $props()

  /** Stands for "no limit" on a slider: one step past the largest stop. */
  const FREE = Number.MAX_SAFE_INTEGER
  const open = (list: number[], optional: boolean) => (optional ? [...list, FREE] : list)
  const cpuOptional = $derived(!Number.isFinite(room.cpu))
  const diskOptional = $derived(room.diskOptional ?? !Number.isFinite(room.disk))

  const memory = $derived(stops('memory', room.memory))
  const cpu = $derived(open(stops('cpu', room.cpu), cpuOptional))
  const disk = $derived(open(stops('disk', room.disk), diskOptional))

  const round = (n: number) => Math.round(n * 100) / 100
  const set = (change: Partial<Limits>) => (limits = { ...limits, ...change })
  const cores = (percent: number) => (percent === FREE ? t('limits.none') : t('limits.cores.n', { n: fmt.decimal(percent / 100) }))
  const size = (mb: number) => (mb === FREE ? t('limits.none') : fmt.megabytes(mb))
  const problems = $derived(strict ? limitProblems(limits, room) : {})
  const problem = (kind: keyof Limits, max: string, text: (n: number) => string) => {
    const found = problems[`limits.${kind}`]
    if (!found) return errors[`limits.${kind}`]
    if (found.why === 'over') return t('limits.over', { max })
    if (found.why === 'least') return t('limits.least', { min: text(found.least) })
    return t(found.why === 'spent' ? 'limits.spent' : 'limits.needed')
  }
  const hint = (max: number, text: string, optional: boolean) =>
    [Number.isFinite(max) && t('limits.up_to', { max: text }), optional && t('limits.empty')].filter(Boolean).join(' ')
</script>

<div class="limits">
  <div class="row">
    <Field label={t('stat.memory')} error={problem('memory_mb', size(room.memory), size)} hint={memoryHint ?? (Number.isFinite(room.memory) ? t('limits.up_to', { max: fmt.megabytes(room.memory) }) : undefined)}>
      <div class="pair">
        <Slider
          label={t('stat.memory')}
          value={limits.memory_mb}
          stops={memory}
          mark={recommended && recommended.memory_mb <= room.memory ? recommended.memory_mb : undefined}
          text={size}
          onpick={(memory_mb) => set({ memory_mb })}
        />
        <NumberInput
          unit="GB"
          min={0}
          step="any"
          bind:value={() => (limits.memory_mb ? round(limits.memory_mb / 1024) : null), (v) => set({ memory_mb: Math.round((v ?? 0) * 1024) })}
        />
      </div>
    </Field>
  </div>
  <div class="row">
    <Field label={t('limits.cpu')} error={problem('cpu_percent', cores(room.cpu), cores)} hint={hint(room.cpu, cores(room.cpu), cpuOptional)}>
      <div class="pair">
        <Slider
          label={t('limits.cpu')}
          value={limits.cpu_percent || FREE}
          stops={cpu}
          mark={recommended?.cpu_percent && recommended.cpu_percent <= room.cpu ? recommended.cpu_percent : undefined}
          text={cores}
          onpick={(v) => set({ cpu_percent: v === FREE ? 0 : v })}
        />
        <NumberInput
          unit={t('limits.cores')}
          min={0}
          step="any"
          placeholder={cpuOptional ? t('limits.none') : undefined}
          bind:value={() => (limits.cpu_percent ? round(limits.cpu_percent / 100) : null), (v) => set({ cpu_percent: Math.round((v ?? 0) * 100) })}
        />
      </div>
    </Field>
  </div>
  <div class="row">
    <Field label={t('stat.disk')} error={problem('disk_mb', size(room.disk), size)} hint={hint(room.disk, size(room.disk), diskOptional)}>
      <div class="pair">
        <Slider
          label={t('stat.disk')}
          value={limits.disk_mb || FREE}
          stops={disk}
          mark={recommended?.disk_mb && recommended.disk_mb <= room.disk ? recommended.disk_mb : undefined}
          text={size}
          onpick={(v) => set({ disk_mb: v === FREE ? 0 : v })}
        />
        <NumberInput
          unit="GB"
          min={0}
          step="any"
          placeholder={diskOptional ? t('limits.none') : undefined}
          bind:value={() => (limits.disk_mb ? round(limits.disk_mb / 1024) : null), (v) => set({ disk_mb: Math.round((v ?? 0) * 1024) })}
        />
      </div>
    </Field>
  </div>
</div>

<style>
  .limits {
    display: grid;
    gap: 22px;
  }
  .pair {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 132px;
    gap: 20px;
    align-items: center;
  }
  @media (max-width: 599px) {
    .pair {
      grid-template-columns: minmax(0, 1fr) 118px;
      gap: 14px;
    }
  }
</style>
