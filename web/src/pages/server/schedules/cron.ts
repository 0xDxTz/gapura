/**
 * Reads the five fields of a cron expression the way the panel does
 * (github.com/robfig/cron): enough to say when a schedule runs next and to
 * describe it. The panel has the last word on what is valid.
 */
export interface Cron {
  minute: Field
  hour: Field
  day: Field
  month: Field
  weekday: Field
}
interface Field {
  /** Every value it matches, ascending. */
  values: number[]
  /** Written as "*": says nothing about when. */
  any: boolean
  /** The n of an "every nth" field. */
  step?: number
}

const MONTHS = 'jan feb mar apr may jun jul aug sep oct nov dec'.split(' ')
const DAYS = 'sun mon tue wed thu fri sat'.split(' ')
const RANGES: [keyof Cron, number, number, string[]?][] = [
  ['minute', 0, 59],
  ['hour', 0, 23],
  ['day', 1, 31],
  ['month', 1, 12, MONTHS],
  ['weekday', 0, 6, DAYS],
]

/** Null when it is not a cron expression. */
export function parse(expression: string): Cron | null {
  const parts = expression.trim().split(/\s+/)
  if (parts.length !== 5) return null
  const cron = {} as Cron
  for (const [i, [name, min, max, names]] of RANGES.entries()) {
    const field = readField(parts[i]!.toLowerCase(), min, max, names)
    if (!field) return null
    cron[name] = field
  }
  return cron
}

function readField(text: string, min: number, max: number, names?: string[]): Field | null {
  const values = new Set<number>()
  let any = false
  let step: number | undefined
  const number = (s: string) => {
    const at = names?.indexOf(s) ?? -1
    if (at >= 0) return at + min
    return /^\d+$/.test(s) ? Number(s) : NaN
  }
  for (const part of text.split(',')) {
    const [range = '', by, extra] = part.split('/')
    if (extra !== undefined) return null
    const stride = by === undefined ? 1 : /^\d+$/.test(by) ? Number(by) : NaN
    if (!(stride > 0)) return null
    let from = min
    let to = max
    if (range === '*' || range === '?') {
      if (stride === 1) any = true
      else if (!text.includes(',')) step = stride
    } else {
      const [a = '', b, c] = range.split('-')
      if (c !== undefined) return null
      from = number(a)
      // "5/10" means from 5 on, "5" just that.
      to = b === undefined ? (by === undefined ? from : max) : number(b)
      if (!(from >= min && to <= max && from <= to)) return null
    }
    for (let v = from; v <= to; v += stride) values.add(v)
  }
  return { values: [...values].sort((a, b) => a - b), any, step }
}

const HOUR = 3_600_000

/** When it runs next, `count` times, on the clock of `zone`. Empty when never. */
export function upcoming(cron: Cron, zone: string, count: number, after = new Date()): Date[] {
  return [...(cron.hour.any ? hourly : daily)(cron, clockOf(zone), after, count)]
}

const YEARS = 366 * 5 // enough to meet every 29 February

/** With a fixed hour it runs once a day on the wall clock, whatever daylight saving does to that day. */
function* daily(cron: Cron, clock: Clock, after: Date, count: number) {
  const day = clock(after).date
  let last = after.getTime()
  for (let i = 0; i < YEARS && count > 0; i++, day.setUTCDate(day.getUTCDate() + 1)) {
    if (!onDay(cron, day)) continue
    for (const hour of cron.hour.values) {
      for (const minute of cron.minute.values) {
        const at = instant(day.getTime() + hour * HOUR + minute * 60_000, clock)
        if (at <= last || count <= 0) continue
        yield new Date((last = at))
        count--
      }
    }
  }
}

/** Every hour means every hour that passes: none is left out and none runs twice. */
function* hourly(cron: Cron, clock: Clock, after: Date, count: number) {
  const end = after.getTime() + YEARS * 24 * HOUR
  let hour = after.getTime() - (clock(after).wall % HOUR)
  while (hour < end && count > 0) {
    const { date, wall } = clock(new Date(hour))
    if (!onDay(cron, date)) {
      hour += Math.max(1, 23 - new Date(wall).getUTCHours()) * HOUR
      continue
    }
    for (const minute of cron.minute.values) {
      const at = hour + minute * 60_000
      if (at <= after.getTime() || count <= 0) continue
      yield new Date(at)
      count--
    }
    hour += HOUR
  }
}

function onDay(cron: Cron, day: Date): boolean {
  if (!cron.month.values.includes(day.getUTCMonth() + 1)) return false
  const date = cron.day.values.includes(day.getUTCDate())
  const weekday = cron.weekday.values.includes(day.getUTCDay())
  // With both given, either is enough. That is how cron has always been.
  return cron.day.any || cron.weekday.any ? date && weekday : date || weekday
}

/** What the clocks in a zone show at a moment: the day, and the time, both as if they were UTC. */
type Clock = (at: Date) => { date: Date; wall: number }

function clockOf(zone: string): Clock {
  const format = new Intl.DateTimeFormat('en-US', {
    timeZone: zone, hourCycle: 'h23', year: 'numeric', month: 'numeric', day: 'numeric', hour: 'numeric', minute: 'numeric', second: 'numeric',
  })
  return (at) => {
    const p = Object.fromEntries(format.formatToParts(at).map(({ type, value }) => [type, Number(value)])) as Record<string, number>
    const day = Date.UTC(p.year!, p.month! - 1, p.day)
    return { date: new Date(day), wall: day + p.hour! * HOUR + p.minute! * 60_000 + p.second! * 1000 }
  }
}

/** The moment the clocks show `wall`: the first when it comes twice, that of the change when it is skipped. */
function instant(wall: number, clock: Clock): number {
  const shown = (at: number) => clock(new Date(at)).wall
  const [a, b] = [-24 * HOUR, 24 * HOUR].map((by) => wall - (shown(wall + by) - (wall + by))) as [number, number]
  for (const at of [Math.min(a, b), Math.max(a, b)]) if (shown(at) === wall) return at
  // Between the two lies the change. The clocks show less than `wall` before it and more after.
  let [before, from] = [Math.min(a, b), Math.max(a, b)]
  while (from - before > 60_000) {
    const middle = Math.floor((before + from) / 120_000) * 60_000
    if (shown(middle) < wall) before = middle
    else from = middle
  }
  return from
}

// ---------- presets: what most people want, without the five fields ----------

export type Repeat = 'minutes' | 'hours' | 'day' | 'week' | 'month' | 'custom'
export interface Plan {
  repeat: Repeat
  /** Every so many minutes or hours. */
  every: number
  /** Minute past the hour, for `hours`. */
  minute: number
  /** "04:00" */
  time: string
  /** 0 is Sunday. */
  weekdays: number[]
  day: number
}

export const MINUTE_STEPS = [5, 10, 15, 20, 30]
export const HOUR_STEPS = [1, 2, 3, 4, 6, 8, 12]

const two = (n: number) => String(n).padStart(2, '0')
export const EMPTY_PLAN: Plan = { repeat: 'day', every: 30, minute: 0, time: '04:00', weekdays: [1], day: 1 }

/** Finds the preset behind an expression, else `custom`. */
export function planOf(expression: string): Plan {
  const cron = parse(expression)
  const plan = { ...EMPTY_PLAN }
  const custom: Plan = { ...plan, repeat: 'custom' }
  if (!cron || !cron.month.any) return custom
  const { minute, hour, day, weekday } = cron
  const fixed = minute.values.length === 1
  if (day.any && weekday.any) {
    if (hour.any && minute.step && MINUTE_STEPS.includes(minute.step)) return { ...plan, repeat: 'minutes', every: minute.step }
    if (fixed && (hour.any || (hour.step && HOUR_STEPS.includes(hour.step)))) {
      return { ...plan, repeat: 'hours', every: hour.step ?? 1, minute: minute.values[0]! }
    }
  }
  if (!fixed || hour.values.length !== 1) return custom
  plan.time = `${two(hour.values[0]!)}:${two(minute.values[0]!)}`
  if (day.any && weekday.any) return { ...plan, repeat: 'day' }
  if (day.any) return { ...plan, repeat: 'week', weekdays: weekday.values }
  if (weekday.any && day.values.length === 1) return { ...plan, repeat: 'month', day: day.values[0]! }
  return custom
}

/** The expression of a plan. `custom` has none of its own. */
export function cronOf(plan: Plan): string {
  const [hour = 0, minute = 0] = plan.time.split(':').map(Number)
  switch (plan.repeat) {
    case 'minutes':
      return `*/${plan.every} * * * *`
    case 'hours':
      return `${plan.minute} ${plan.every === 1 ? '*' : `*/${plan.every}`} * * *`
    case 'week':
      return `${minute} ${hour} * * ${[...plan.weekdays].sort().join(',') || '*'}`
    case 'month':
      return `${minute} ${hour} ${plan.day} * *`
    default:
      return `${minute} ${hour} * * *`
  }
}
