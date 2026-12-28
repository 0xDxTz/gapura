import { describe, expect, test } from 'vitest'
import { cronOf, parse, planOf, upcoming } from '../src/pages/server/schedules/cron'

const next = (cron: string, zone: string, after: string, n = 1) =>
  upcoming(parse(cron)!, zone, n, new Date(after)).map((d) => d.toISOString().slice(0, 16))

describe('parse', () => {
  test.each(['* * * *', '60 * * * *', '* 24 * * *', '* * 0 * *', '* * * * 7', '*/0 * * * *', '5-1 * * * *', 'a * * * *', '1,, * * * *'])(
    'refuses %s',
    (cron) => expect(parse(cron)).toBeNull(),
  )
  test('names, ranges, steps and lists', () => {
    expect(parse('5/20 1-3 1,15 jan,dec MON-fri')).toMatchObject({
      minute: { values: [5, 25, 45] },
      hour: { values: [1, 2, 3] },
      day: { values: [1, 15] },
      month: { values: [1, 12] },
      weekday: { values: [1, 2, 3, 4, 5] },
    })
  })
})

describe('upcoming', () => {
  test('follows the clock of the zone', () => {
    expect(next('0 4 * * *', 'Asia/Jakarta', '2026-12-28T00:00:00Z', 2)).toEqual(['2026-12-28T21:00', '2026-12-29T21:00'])
  })
  test('a day of the month or a weekday is enough when both are given', () => {
    // 1 January 2027 is a Friday.
    expect(next('0 0 1 * 1', 'UTC', '2026-12-29T00:00:00Z', 3)).toEqual(['2027-01-01T00:00', '2027-01-04T00:00', '2027-01-11T00:00'])
  })
  test('leap days are found, impossible ones are not', () => {
    expect(next('0 0 29 2 *', 'UTC', '2026-12-29T00:00:00Z')).toEqual(['2028-02-29T00:00'])
    expect(next('0 0 30 2 *', 'UTC', '2026-12-29T00:00:00Z')).toEqual([])
  })
  // The panel decides when things run; these are its own cases, from internal/panel/schedules/cron_test.go.
  test.each([
    ['30 2 * * *', 'America/New_York', '2026-03-07T12:00:00-05:00', ['2026-03-08T07:00', '2026-03-09T06:30']],
    ['0 * * * *', 'America/New_York', '2026-03-08T01:00:00-05:00', ['2026-03-08T07:00', '2026-03-08T08:00']],
    ['30 1 * * *', 'America/New_York', '2026-11-01T00:00:00-04:00', ['2026-11-01T05:30', '2026-11-02T06:30']],
    ['30 1 * * *', 'America/New_York', '2026-11-01T01:10:00-05:00', ['2026-11-02T06:30']],
    ['30 * * * *', 'America/New_York', '2026-11-01T00:45:00-04:00', ['2026-11-01T05:30', '2026-11-01T06:30', '2026-11-01T07:30']],
    ['0 0 * * *', 'Africa/Cairo', '2026-04-23T12:00:00+02:00', ['2026-04-23T22:00', '2026-04-24T21:00']],
    ['15 2 * * *', 'Australia/Lord_Howe', '2026-10-04T00:00:00+10:30', ['2026-10-03T15:30', '2026-10-04T15:15']],
    ['0 */6 * * MON-FRI', 'UTC', '2026-01-02T18:00:00Z', ['2026-01-05T00:00', '2026-01-05T06:00']],
  ])('%s in %s when the clocks change', (cron, zone, after, want) => {
    expect(next(cron, zone, after, want.length)).toEqual(want)
  })
})

describe('plans', () => {
  test.each(['*/15 * * * *', '0 * * * *', '10 */6 * * *', '0 4 * * *', '30 5 * * 1,3', '0 3 1 * *'])('%s survives the round trip', (cron) => {
    const plan = planOf(cron)
    expect(plan.repeat).not.toBe('custom')
    expect(cronOf(plan)).toBe(cron)
  })
  test.each(['0 4 * 1 *', '*/7 * * * *', '0 4,16 * * *', '0 0 1 * 1', 'nonsense'])('%s is custom', (cron) => {
    expect(planOf(cron).repeat).toBe('custom')
  })
})
