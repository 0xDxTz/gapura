import { readFileSync } from 'node:fs'
import { expect, test } from 'vitest'
import { EVENTS, groupState, isOn, PROBLEMS, scopeOf, toggleEvent, toggleGroup } from '../src/pages/admin/webhooks/events'

test('lists exactly the events that are documented', () => {
  const docs = readFileSync(new URL('../../docs/events.md', import.meta.url), 'utf8')
  const rows = docs.split('\n').filter((line) => /^\| `/.test(line))
  const documented = rows.flatMap((row) => [...row.split('|')[1]!.matchAll(/`([\w.]+)`/g)].map((m) => m[1]!))
  const ours = Object.entries(EVENTS).flatMap(([group, names]) => names.map((name) => `${group}.${name}`))
  expect(ours.toSorted()).toEqual(documented.toSorted())
})

test('a group is a wildcard until one of its events is left out', () => {
  const all = toggleGroup(['node.offline', 'server.crash'], 'node')
  expect(all).toEqual(['server.crash', 'node.*'])
  expect(groupState(all, 'node')).toBe('all')
  const most = toggleEvent(all, 'node.online')
  expect(isOn(most, 'node.online')).toBe(false)
  expect(isOn(most, 'node.token')).toBe(true)
  expect(groupState(most, 'node')).toBe('some')
  expect(groupState(toggleGroup(all, 'node'), 'node')).toBe('none')
})

test('knows the presets', () => {
  expect(scopeOf(PROBLEMS)).toBe('problems')
  expect(scopeOf(['*'])).toBe('all')
  expect(scopeOf(['server.*'])).toBe('some')
})
