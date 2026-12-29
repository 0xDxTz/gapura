import raw from './benchmark.json'
import { copy, type Lang } from '../i18n'
import { decimal } from '$lib/format'

type Local = Record<Lang, string>
export interface Value { median: number; min: number; max: number }
export interface Metric { id: string; unit: 'bytes' | 'count' | 'seconds' | 'percent'; lower_is_better: true; label: Local; explain: Local }
export interface Contender { id: string; name: string; version: string; setup: string; notes: string[]; metrics: Record<string, Value | null> }
interface Benchmark {
  sample: boolean; measured_at: string; runner: string; runs: number; method_url: string
  contenders: Contender[]; metrics: Metric[]
}

export const benchmark = raw as unknown as Benchmark
/** In the order of the file, Gapura first: the page compares the others with it. */
export const contenders = benchmark.contenders
if (contenders[0]?.id !== 'gapura') throw new Error('benchmark.json does not begin with "gapura"')
/** "GitHub Actions, ubuntu-24.04: 2 virtual CPUs, 8 GB of memory" in the page's words, or as it is. */
export function runner(lang: Lang): string {
  const parts = /^(.+): (\d+) virtual CPUs, (\d+) GB of memory$/.exec(benchmark.runner)
  return parts ? copy(lang).measured.runner(parts[1]!, parts[2]!, parts[3]!) : benchmark.runner
}
/** Rows that at least one contender was measured in. */
export const metric = (id: string): Metric => {
  const found = metrics.find((m) => m.id === id)
  if (!found) throw new Error(`benchmark.json has no "${id}"`)
  return found
}
export const metrics = benchmark.metrics.filter((m) => contenders.some((c) => c.metrics[m.id]))

const rounded = (lang: Lang, value: number, digits: number) => new Intl.NumberFormat(lang, { maximumFractionDigits: digits }).format(value)

export function show(lang: Lang, unit: Metric['unit'], value: number): string {
  const t = copy(lang).measured
  // Decimal units and the same rounding as in docs/benchmarks.md.
  if (unit === 'bytes') return value >= 1e6 ? `${rounded(lang, value / 1e6, value < 1e8 ? 1 : 0)}\u00a0MB` : `${rounded(lang, value / 1e3, 0)}\u00a0kB`
  if (unit === 'count') return value === 0 ? t.none : decimal(lang, value)
  return decimal(lang, value) + t.unit[unit]
}

/** A null for Docker means that there is none, elsewhere that nobody measured. */
export const cell = (lang: Lang, metric: Metric, contender: Contender): string => {
  const value = contender.metrics[metric.id]
  if (value) return show(lang, metric.unit, value.median)
  const t = copy(lang).measured
  return metric.id === 'memory_docker' ? t.unused : t.missing
}

/**
 * Pelican's memory without containers for the panel: one run, so not part of
 * the data. From "Installations without containers" in docs/benchmarks.md.
 */
export const PELICAN_NATIVE_MEMORY = 241e6

/** Where Gapura is beaten, with the best of the others: said on the page, whatever the numbers become. */
export const behind = metrics.flatMap((metric) => {
  const own = contenders[0]!.metrics[metric.id]
  if (!own) return []
  const better = contenders
    .slice(1)
    .filter((c) => (c.metrics[metric.id]?.median ?? Infinity) < own.median)
    .sort((a, b) => a.metrics[metric.id]!.median - b.metrics[metric.id]!.median)[0]
  return better ? [{ metric, better }] : []
})
