import { expect, test } from 'vitest'
import type { Template } from '$lib/api'
import { choices } from '$lib/server/choices'
import { byCategory } from '$lib/server/categories'
import catalog from '../src/mock/catalog.json'

const templates = catalog as unknown as Template[]
const keys = (id: string) => {
  const { first, rest } = choices(templates.find((t) => t.id === id)!.variables.filter((v) => !(v.type === 'bool' && v.required)))
  return [first.map((v) => v.key), rest.length] as const
}

test('a new server asks few questions, and none about versions', () => {
  expect(keys('minecraft-bedrock')).toEqual([['GAMEMODE', 'DIFFICULTY', 'MAX_PLAYERS'], 7])
  expect(keys('minecraft-paper')[0]).toEqual(['GAMEMODE', 'DIFFICULTY', 'MAX_PLAYERS'])
  // What has no default always stands on top.
  expect(keys('valheim')[0]).toEqual(['SERVER_PASSWORD', 'PRESET'])
  expect(keys('project-zomboid')[0]).toEqual(['ADMIN_PASSWORD', 'MAX_PLAYERS', 'SERVER_PASSWORD'])
  expect(keys('teamspeak')).toEqual([[], 2])
  for (const { variables } of templates) {
    const { first, rest } = choices(variables)
    expect([...first, ...rest].map((v) => v.key).sort()).toEqual(variables.map((v) => v.key).sort())
  }
})

test('the two kinds of Minecraft that most people want come first', () => {
  const list = templates.map((t) => ({ ...t, server_count: 0 })) as unknown as Parameters<typeof byCategory>[0]
  expect(byCategory(list)[0]!.rows.map((t) => t.id).slice(0, 3)).toEqual(['minecraft-bedrock', 'minecraft-paper', 'minecraft-vanilla'])
})
