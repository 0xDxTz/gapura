import raw from './benchmark.json'
import { copy, type Lang } from '../i18n'
import { bytes, decimal } from '$lib/format'

type Local = Record<Lang, string>
export interface Value { median: number; min: number; max: number }
export interface Metric { id: string; unit: 'bytes' | 'count' | 'seconds' | 'percent'; lower_is_better: true; label: Local; explain: Local }
export interface Contender { id: string; name: string; version: string; setup: string; notes: string[]; metrics: Record<string, Value | null> }
interface Benchmark {
  sample: boolean; measured_at: string; runner: string; runs: number; method_url: string
  contenders: Contender[]; metrics: Metric[]
}

export const benchmark = raw as unknown as Benchmark
export const contenders = ['gapura', 'pelican', 'pterodactyl'].map((id) => {
  const found = benchmark.contenders.find((c) => c.id === id)
  if (!found) throw new Error(`benchmark.json has no "${id}"`)
  return found
})
/** Rows that at least one contender was measured in. */
export const metrics = benchmark.metrics.filter((m) => contenders.some((c) => c.metrics[m.id]))

export function show(lang: Lang, unit: Metric['unit'], value: number): string {
  const t = copy(lang).measured
  if (unit === 'bytes') return bytes(lang, value)
  if (unit === 'count') return value === 0 ? t.none : decimal(lang, value)
  return decimal(lang, value) + t.unit[unit]
}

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
