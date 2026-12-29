/** Seeded, so the demo looks the same on every visit. */
let state = 0x2f6e2b1
export function random(): number {
  state = (state + 0x6d2b79f5) | 0
  let t = Math.imul(state ^ (state >>> 15), 1 | state)
  t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t
  return ((t ^ (t >>> 14)) >>> 0) / 4294967296
}
export const between = (min: number, max: number) => min + random() * (max - min)
export const int = (min: number, max: number) => Math.floor(between(min, max + 1))
export const pick = <T>(list: readonly T[]): T => list[int(0, list.length - 1)]!
export const newId = () => Array.from({ length: 12 }, () => pick([...'abcdefghijkmnpqrstuvwxyz23456789'])).join('')

const START = Date.now()
/** An RFC 3339 time some minutes before the page was opened. */
export const ago = (minutes: number) => new Date(START - minutes * 60_000).toISOString()
export const nowIso = () => new Date().toISOString()

/** The same number for the same text on every visit. */
export function hash(text: string): number {
  let h = 2166136261
  for (let i = 0; i < text.length; i++) h = Math.imul(h ^ text.charCodeAt(i), 16777619)
  return h >>> 0
}
export function shuffled<T>(list: readonly T[]): T[] {
  const out = [...list]
  for (let i = out.length - 1; i > 0; i--) {
    const j = int(0, i)
    ;[out[i], out[j]] = [out[j]!, out[i]!]
  }
  return out
}
