/** What a game says on its console, and the marks and colours every one of them uses. */
import type { ServerDetail } from '$lib/api'
import type { MockFile } from './files'

/** A line, how many seconds after the one before it, and what happens with it. */
export type Beat = [after: number, text: string, then?: () => void]

/** What a game knows about itself. */
export interface Cast {
  detail: ServerDetail
  players: string[]
  max: number
  files: Map<string, MockFile>
  /** Plugins or mods it has loaded. */
  addons: { name: string; version: string }[]
  /** Scores, counters, threads of a conversation. Gone when the game restarts. */
  memo: Record<string, any>
  /** True once in so many minutes: for what a game does by the clock. */
  every: (minutes: number, what: string) => boolean
  /** Minutes somebody has been on. */
  played: (name: string) => number
  leave: (name: string) => void
}

export interface Voice {
  /** Seconds between two events when one person plays; more players make it busier. */
  pace: number
  /** The last line is the one that says it is ready. */
  boot: (c: Cast) => string[]
  live: (c: Cast) => Beat[]
  join: (c: Cast, player: string) => Beat[]
  leave: (c: Cast, player: string) => Beat[]
  /** The answer to a console command. */
  reply: (c: Cast, command: string) => string[]
  stop: (c: Cast) => string[]
  crash?: string[]
}

// Places in a line for the moment it is printed at; see inked().
export const TIME = '\uE000' // 14:03:22
export const DATE = '\uE001' // 2026-12-28
export const US_DATE = '\uE002' // 12/28/2026
export const MILLI = '\uE003' // 482
export const UPTIME = '\uE004' // 6.214, seconds since the start

const pad = (n: number, width = 2) => String(n).padStart(width, '0')
/** Every line carries the time it was printed at, not the time somebody thought of it. */
export function inked(text: string, at: Date, since: number): string {
  if (!/[\uE000-\uE004]/.test(text)) return text
  const [y, m, d] = [at.getFullYear(), pad(at.getMonth() + 1), pad(at.getDate())]
  return text
    .replaceAll(TIME, `${pad(at.getHours())}:${pad(at.getMinutes())}:${pad(at.getSeconds())}`)
    .replaceAll(DATE, `${y}-${m}-${d}`)
    .replaceAll(US_DATE, `${m}/${d}/${y}`)
    .replaceAll(MILLI, pad(at.getMilliseconds(), 3))
    .replaceAll(UPTIME, (Math.max(0, at.getTime() - since) / 1000).toFixed(3))
}

export const G = '\x1b[32m'
export const Y = '\x1b[33m'
export const R = '\x1b[31m'
export const C = '\x1b[36m'
export const D = '\x1b[90m'
export const X = '\x1b[0m'
