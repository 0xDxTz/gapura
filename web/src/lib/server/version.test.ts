import { expect, test } from 'vitest'
import { movingVersion } from './version'

const server = (template_id: string, variables: Record<string, string>) =>
  ({ template_id, variables, template: { variables: Object.keys(variables).map((key) => ({ key, name: key })) } }) as unknown as Parameters<typeof movingVersion>[0]

test('only a setting that brings a newer world counts as moving', () => {
  expect(movingVersion(server('minecraft-paper', { JAVA_VERSION: '21', VERSION: 'latest' }))).toEqual({ name: 'VERSION', value: 'latest' })
  expect(movingVersion(server('paper', { BUILD_NUMBER: 'latest', MINECRAFT_VERSION: 'latest' }))).toMatchObject({ name: 'MINECRAFT_VERSION' })
  expect(movingVersion(server('minecraft-bedrock', { VERSION: 'preview' }))).toMatchObject({ value: 'preview' })
  expect(movingVersion(server('minecraft-fabric', { VERSION: '1.21.11', LOADER_VERSION: 'latest' }))).toBeNull()
  expect(movingVersion(server('minecraft-velocity', { VERSION: 'latest' }))).toBeNull()
  expect(movingVersion(server('rust', {}))).toBeNull()
})
