import { readFileSync } from 'node:fs'
import { expect, test, vi } from 'vitest'
import type { Activity } from '$lib/api'
import { sentence } from '$lib/activity'
import { i18n } from '$lib/i18n'

const docs = readFileSync(new URL('../../docs/events.md', import.meta.url), 'utf8')
const documented = docs
  .split('\n')
  .filter((line) => /^\| `/.test(line))
  .flatMap((row) => [...row.split('|')[1]!.matchAll(/`([\w.]+)`/g)].map((m) => m[1]!))

const entry = (event: string, data: Activity['data'] = {}) => ({ id: '1', event, actor_name: 'raka', at: '2026-01-01T00:00:00Z', data }) as Activity
const say = (a: Activity) => sentence(a).map((part) => part.text).join('')

test.each(['en', 'id'] as const)('every documented event has a sentence in %s', async (language) => {
  vi.stubGlobal('document', { documentElement: {} })
  await i18n.set(language, false)
  await i18n.need('activity')
  const unknown = documented.filter((event) => {
    const text = say(entry(event, event === 'server.power' ? { action: 'start' } : {}))
    return text === say(entry('nobody.knows')).replace('nobody.knows', event)
  })
  // Such a sentence only repeats the name of the event.
  expect(say(entry('nobody.knows'))).toContain('nobody.knows')
  expect(documented.length).toBeGreaterThan(80)
  expect(unknown).toEqual([])
})
