import { i18n, t } from '$lib/i18n'
import { parse, type Cron } from './cron'

const two = (n: number) => String(n).padStart(2, '0')
const and = (list: string[]) => new Intl.ListFormat(i18n.locale, { type: 'conjunction' }).format(list)

/** Monday, Tuesday, … in the current language; 0 is Sunday. */
export function weekday(day: number, width: 'long' | 'short' = 'long'): string {
  // 4 January 1970 was a Sunday.
  return new Intl.DateTimeFormat(i18n.locale, { weekday: width, timeZone: 'UTC' }).format(new Date(Date.UTC(1970, 0, 4 + day)))
}
const month = (n: number) => new Intl.DateTimeFormat(i18n.locale, { month: 'long', timeZone: 'UTC' }).format(new Date(Date.UTC(1970, n - 1, 1)))

/** "Every day at 04:00". Null for expressions no short sentence can tell; show those as they are. */
export function describe(expression: string): string | null {
  const cron = parse(expression)
  if (!cron) return null
  const time = when(cron)
  const days = which(cron)
  if (!time || days === null) return null
  const sentence = [days, time].filter(Boolean).join(' ')
  const months = cron.month.any ? '' : ` ${t('schedules.in.months', { months: and(cron.month.values.map(month)) })}`
  return sentence[0]!.toUpperCase() + sentence.slice(1) + months
}

function when({ minute, hour }: Cron): string | null {
  if (hour.any && minute.any) return t('schedules.every.minute')
  if (hour.any && minute.step) return t('schedules.every.minutes', { n: minute.step })
  if (minute.values.length !== 1) return null
  const m = minute.values[0]!
  if (hour.any || hour.step) {
    const n = hour.step ?? 1
    const every = n === 1 ? t('schedules.every.hour') : t('schedules.every.hours', { n })
    return m ? `${every} ${t('schedules.past', { n: m })}` : every
  }
  if (hour.values.length > 6) return null
  return t('schedules.at', { times: and(hour.values.map((h) => `${two(h)}:${two(m)}`)) })
}

/** Which days; empty when the time already says it all ("every 5 minutes"). */
function which({ minute, hour, day, weekday: on }: Cron): string | null {
  const often = hour.any || hour.step || minute.step
  if (day.any && on.any) return often ? '' : t('schedules.every.day')
  const dates = day.any ? '' : day.values.length <= 5 ? t('schedules.on.dates', { days: and(day.values.map(String)) }) : null
  if (dates === null) return null
  if (on.any) return dates
  const list = on.values.join()
  const names =
    list === '1,2,3,4,5' ? t('schedules.on.workdays') : list === '0,6' ? t('schedules.on.weekend') : t('schedules.on.weekdays', { days: and([...on.values].sort((a, b) => ((a + 6) % 7) - ((b + 6) % 7)).map((d) => weekday(d))) })
  return dates ? t('schedules.either', { a: dates, b: names }) : names
}

/** Whether clocks in `zone` show the same time as here, so that naming the zone would only be noise. */
export function sameClock(zone: string): boolean {
  const time = (timeZone?: string) => new Intl.DateTimeFormat('en', { timeZone, dateStyle: 'short', timeStyle: 'short' }).format()
  try {
    return time(zone) === time()
  } catch {
    return false // a zone this browser does not know
  }
}
