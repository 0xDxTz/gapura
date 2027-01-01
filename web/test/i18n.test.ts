import { readdirSync, readFileSync } from 'node:fs'
import { expect, test, vi } from 'vitest'
import { i18n } from '$lib/i18n'
import { en } from '$lib/i18n/en'
import { activity as enActivity } from '$lib/i18n/en.activity'
import { admin as enAdmin } from '$lib/i18n/en.admin'
import { report as enReport } from '$lib/i18n/en.report'
import { tabs as enTabs } from '$lib/i18n/en.tabs'
import { world as enWorld } from '$lib/i18n/en.world'
import { id } from '$lib/i18n/id'
import { activity as idActivity } from '$lib/i18n/id.activity'
import { admin as idAdmin } from '$lib/i18n/id.admin'
import { report as idReport } from '$lib/i18n/id.report'
import { tabs as idTabs } from '$lib/i18n/id.tabs'
import { world as idWorld } from '$lib/i18n/id.world'
import { games } from '$lib/i18n/id.games'
import { server } from '$lib/i18n/id.server'
import { server as serverAdmin } from '$lib/i18n/id.server.admin'
import { server as serverWorld } from '$lib/i18n/id.server.world'
import { translator } from '$lib/i18n/server'
import catalog from '../src/mock/catalog.json'

const vars = (text: unknown) => [...new Set(JSON.stringify(text).match(/\{\w+\}/g) ?? [])].sort()

test('translations use the same variables', () => {
  const english = { ...en, ...enAdmin, ...enTabs, ...enActivity, ...enReport, ...enWorld }
  const other = { ...id, ...idAdmin, ...idTabs, ...idActivity, ...idReport, ...idWorld }
  for (const key of Object.keys(english) as (keyof typeof english)[]) expect(vars(other[key]), key).toEqual(vars(english[key]))
})

test.each([
  ['the administration', enAdmin, /^(lib\/i18n|mock|pages\/admin)\//],
  ['the report', enReport, /^(lib\/i18n)\/|^lib\/server\/Report/],
  ['the server pages', enTabs, /^(lib\/i18n|mock|pages\/server)\/|^lib\/(live\/server\.|server\/)|^frame\/ServerFrame/],
  ['bringing a world', enWorld, /^(lib\/i18n|mock|pages\/create)\//],
] as const)('text of %s is used nowhere else, where it would not be loaded', (_, texts, own) => {
  const root = new URL('../src/', import.meta.url)
  const code = readdirSync(root, { recursive: true, encoding: 'utf8' })
    .filter((f) => /\.(svelte|ts)$/.test(f) && !own.test(f))
    .map((f) => readFileSync(new URL(f, root), 'utf8'))
    .join('\n')
  expect(Object.keys(texts).filter((key) => code.includes(`'${key}'`))).toEqual([])
})

test('parts of the text that arrive together do not push each other out', async () => {
  vi.stubGlobal('document', { documentElement: {} })
  await i18n.set('en', false)
  await Promise.all([i18n.need('server'), i18n.need('activity'), i18n.need('admin')])
  for (const texts of [en, enTabs, enActivity, enAdmin]) expect(Object.keys(i18n.messages)).toEqual(expect.arrayContaining(Object.keys(texts)))
})

test('what the panel says is translated, and the rest passes through', () => {
  const text = translator(server)
  expect(text('Already in use.')).toBe('Sudah dipakai.')
  expect(text('Must be at least 64 MB.')).toBe('Paling sedikit 64 MB.')
  expect(text('Node "ruang-belakang" is not connected.')).toBe('Node "ruang-belakang" tidak tersambung.')
  expect(text('This must be between 1 and 1000.')).toBe('Harus di antara 1 dan 1000.')
  expect(text('Something nobody translated.')).toBe('Something nobody translated.')
  expect(text('Already in use. Must be at least 64 MB.')).toBe('Sudah dipakai. Paling sedikit 64 MB.')
  expect(text('Already in use. Something nobody translated.')).toBe('Already in use. Something nobody translated.')
})

test('every translated sentence still stands in the Go code', () => {
  const root = new URL('../../internal/', import.meta.url)
  const code = readdirSync(root, { recursive: true, encoding: 'utf8' })
    .filter((f) => f.endsWith('.go') && !f.endsWith('_test.go'))
    .map((f) => readFileSync(new URL(f, root), 'utf8'))
    .join('\n')
  expect(Object.keys({ ...server, ...serverAdmin, ...serverWorld }).filter((text) => !code.includes(`"${text}"`))).toEqual([])
})

test('what the templates say is translated, for Minecraft completely', () => {
  type Told = { id: string; description: string; notices?: string[]; variables: { name: string; description?: string; labels?: Record<string, string> }[] }
  const said = (t: Told) => [t.description, ...(t.notices ?? []), ...t.variables.flatMap((v) => [v.name, v.description ?? '', ...Object.values(v.labels ?? {})])].filter(Boolean)
  const all = (catalog as unknown as Told[]).map((t) => ({ id: t.id, said: said(t) }))
  const sentences = new Set(all.flatMap((t) => t.said.flatMap((text) => [text, ...text.split(/(?<=[.?!]) (?=\p{Lu})/u)])))
  expect(Object.keys(games).filter((text) => !sentences.has(text))).toEqual([])

  // Names that are the same in the game.
  const same = /^(Survival|Creative|Adventure|Spectator|Normal|Fabric loader)$/
  const text = translator(games)
  const left = all.filter((t) => /^minecraft-(?!velocity)/.test(t.id)).flatMap((t) => t.said.filter((s) => !same.test(s) && text(s) === s))
  expect(left).toEqual([])
  // Everybody sees every description when choosing a game.
  expect((catalog as unknown as Told[]).filter((t) => text(t.description) === t.description).map((t) => t.id)).toEqual([])
})
