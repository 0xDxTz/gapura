import { readFileSync } from 'node:fs'
import { describe, expect, test } from 'vitest'
import { fold, sentence } from '$lib/activity'
import type { Activity } from '$lib/api'
import { LEVELS, levelOf, toggle } from '../src/pages/server/members/access'
import { apply, expand, patchOf, type Fields } from '../src/pages/server/settings/changes'
import { i18n } from '$lib/i18n'
import { en } from '$lib/i18n/en'
import { activity } from '$lib/i18n/en.activity'
import { tabs } from '$lib/i18n/en.tabs'
import type { Messages } from '$lib/i18n/i18n.svelte'

i18n.messages = { ...en, ...tabs, ...activity } as Messages // the app loads its language before anything asks for text

describe('activity', () => {
  const event = (event: string, data: Record<string, unknown> = {}, actor = 'raka', at = '2026-01-01T00:00:00Z'): Activity => ({
    id: Math.random().toString(), event, actor_name: actor, data, at,
  })
  const text = (a: Activity) => sentence(a).map((p) => p.text).join('')

  test('says what happened', () => {
    expect(text(event('server.power', { action: 'restart' }))).toBe('raka restarted the server')
    expect(text(event('file.rename', { path: '/a/x.yml', to: '/a/y.yml' }))).toBe('raka renamed /a/x.yml to y.yml')
    expect(text(event('file.rename', { path: '/a/x.yml', to: '/b/x.yml' }))).toBe('raka moved /a/x.yml to /b/x.yml')
    expect(text(event('file.delete', { paths: ['/a', '/b'] }))).toBe('raka deleted 2 files')
    expect(text(event('backup.create', { name: 'Nightly' }, 'schedule: Night'))).toBe('Schedule Night started the backup Nightly')
    expect(text(event('something.new'))).toBe('raka: something.new')
  })
  test('no documented event is without a sentence', () => {
    const docs = readFileSync(new URL('../../docs/events.md', import.meta.url), 'utf8')
    const rows = docs.split('\n').filter((line) => /^\| `/.test(line))
    const documented = rows.flatMap((row) => [...row.split('|')[1]!.matchAll(/`([a-z_]+\.[a-z_]+)`/g)].map((m) => m[1]!))
    expect(documented.length).toBeGreaterThan(60)
    const data = { action: 'start', result: 'ok', changed: [] }
    expect(documented.filter((name) => text(event(name, data)) === `raka: ${name}`)).toEqual([])
  })
  test('text from people cannot pass for another part of the sentence', () => {
    const parts = sentence(event('server.command', { command: 'say {actor} \u0002hi' }))
    expect(parts[0]).toEqual({ text: 'raka', kind: 'name' })
    expect(parts.slice(1).every((p) => p.kind !== 'name')).toBe(true)
  })
  test('a run of uploads is one line', () => {
    const lines = fold([event('file.write'), event('file.write'), event('server.crash'), event('file.write'), event('file.write', {}, 'sekar')])
    expect(lines.map((l) => l.entries.length)).toEqual([2, 1, 1, 1])
  })
})

describe('access', () => {
  test('changing includes seeing', () => {
    expect(toggle([], 'files.write', true)).toEqual(['files.read', 'files.write'])
    expect(toggle(['files.read', 'files.write', 'power'], 'files.read', false)).toEqual(['power'])
  })
  test('levels are recognised in any order', () => {
    expect(levelOf([...LEVELS.moderator].reverse())).toBe('moderator')
    expect(levelOf([...LEVELS.moderator, 'files.read'])).toBeNull()
    expect(LEVELS.manager).not.toContain('members.manage')
  })
})

describe('settings', () => {
  const base: Fields = {
    name: 'A', emblem: 'aaaaaaaa', description: '', limits: { memory_mb: 1024, cpu_percent: 0, disk_mb: 0 },
    variables: { SLOTS: '20', SECRET: '' }, start: 'run {{PORT}}', ports: { game: 1, query: 2 }, auto_start: true, crash_restart: true, sleep_minutes: 0, public_address: '',
    public_status: { slug: '', show_players: false }, owner_id: 'u',
  }
  test('only what differs is sent', () => {
    expect(patchOf(base, apply(base, { name: 'A', limits: { ...base.limits } }), base.start)).toEqual({})
    expect(patchOf(base, apply(base, { variables: { SLOTS: '30' }, ports: { query: 3 } }), base.start)).toEqual({ variables: { SLOTS: '30' }, ports: { query: 3 } })
    expect(patchOf({ ...base, public_address: 'abc.joinmc.link' }, apply(base, { public_address: '' }), base.start)).toEqual({ public_address: '' })
  })
  test("the template's command is saved as no command", () => {
    const own = { ...base, start: 'mine' }
    expect(patchOf(own, apply(own, { start: ' run {{PORT}} ' }), 'run {{PORT}}')).toEqual({ start: '' })
  })
  test('placeholders are filled once and unknown ones are named', () => {
    expect(expand('-p {{ PORT }} {{X}} {{NO}}', { PORT: '1', X: '{{PORT}}' })).toEqual({ text: '-p 1 {{PORT}} {{NO}}', unknown: ['NO'] })
  })
})
