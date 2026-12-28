/** Pure formatters. The locale is passed in; `fmt` in $lib/i18n binds the current one. */

const cache = new Map<string, Intl.NumberFormat>()
function number(locale: string, value: number, digits = 0): string {
  const key = `${locale}:${digits}`
  let format = cache.get(key)
  if (!format) cache.set(key, (format = new Intl.NumberFormat(locale, { maximumFractionDigits: digits })))
  return format.format(value)
}

const UNITS = ['B', 'KB', 'MB', 'GB', 'TB', 'PB']

/** 1536 -> "1.5 KB". Steps of 1024, three significant digits at most. */
export function bytes(locale: string, value: number): string {
  let unit = 0
  while (Math.abs(value) >= 1024 && unit < UNITS.length - 1) {
    value /= 1024
    unit++
  }
  return `${number(locale, value, unit === 0 || value >= 100 ? 0 : 1)} ${UNITS[unit]}`
}

export const megabytes = (locale: string, mb: number) => bytes(locale, mb * 1024 * 1024)

/** CPU is per core, so values above 100 are normal. */
export function percent(locale: string, value: number): string {
  return `${number(locale, value, value > 0 && value < 1 ? 1 : 0)}%`
}

export const count = (locale: string, value: number) => number(locale, value)

/** 9410000 -> "9.4M", for numbers whose size matters more than their digits. */
export const compact = (locale: string, value: number) =>
  new Intl.NumberFormat(locale, { notation: 'compact', maximumFractionDigits: 1 }).format(value)

/** 1.5 -> "1.5" or "1,5". */
export const decimal = (locale: string, value: number) => number(locale, value, 2)

/** The two largest units: "3d 4h", "12m", "8s". */
export function duration(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds))
  const parts: [number, string][] = [
    [Math.floor(s / 86400), 'd'],
    [Math.floor(s / 3600) % 24, 'h'],
    [Math.floor(s / 60) % 60, 'm'],
    [s % 60, 's'],
  ]
  const first = parts.findIndex(([n]) => n > 0)
  if (first === -1) return '0s'
  return parts
    .slice(first, first + 2)
    .filter(([n], i) => i === 0 || n > 0)
    .map(([n, unit]) => n + unit)
    .join(' ')
}

const STEPS: [limit: number, size: number, unit: Intl.RelativeTimeFormatUnit][] = [
  [60, 1, 'second'],
  [3600, 60, 'minute'],
  [86400, 3600, 'hour'],
  [86400 * 7, 86400, 'day'],
]

/** "5 minutes ago", "in 2 hours"; a date once it is more than a week away. */
export function relative(locale: string, at: string | number | Date, now: number): string {
  const time = new Date(at).getTime()
  const seconds = (time - now) / 1000
  const distance = Math.abs(seconds)
  const format = new Intl.RelativeTimeFormat(locale, { numeric: 'auto', style: 'long' })
  if (distance < 10) return format.format(0, 'second')
  for (const [limit, size, unit] of STEPS) {
    if (distance < limit) return format.format(Math.trunc(seconds / size), unit)
  }
  const sameYear = new Date(at).getFullYear() === new Date(now).getFullYear()
  return new Intl.DateTimeFormat(locale, {
    day: 'numeric',
    month: 'short',
    year: sameYear ? undefined : 'numeric',
  }).format(time)
}

export function date(locale: string, at: string | number | Date): string {
  return new Intl.DateTimeFormat(locale, { dateStyle: 'medium' }).format(new Date(at))
}

export function dateTime(locale: string, at: string | number | Date): string {
  return new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeStyle: 'short' }).format(new Date(at))
}

/** 24-hour clock for log lines, in the viewer's time zone. */
export function clock(at: string | number | Date): string {
  const d = new Date(at)
  const two = (n: number) => String(n).padStart(2, '0')
  return `${two(d.getHours())}:${two(d.getMinutes())}:${two(d.getSeconds())}`
}
