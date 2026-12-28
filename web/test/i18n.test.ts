import { readdirSync, readFileSync } from 'node:fs'
import { expect, test } from 'vitest'
import { en } from '$lib/i18n/en'
import { id } from '$lib/i18n/id'
import { server } from '$lib/i18n/id.server'
import { translator } from '$lib/i18n/server'

const vars = (text: unknown) => [...new Set(JSON.stringify(text).match(/\{\w+\}/g) ?? [])].sort()

test('translations use the same variables', () => {
  for (const key of Object.keys(en) as (keyof typeof en)[]) expect(vars(id[key]), key).toEqual(vars(en[key]))
})

test('what the panel says is translated, and the rest passes through', () => {
  const text = translator(server)
  expect(text('Already in use.')).toBe('Sudah dipakai.')
  expect(text('Must be at least 64 MB.')).toBe('Paling sedikit 64 MB.')
  expect(text('Node "ruang-belakang" is not connected.')).toBe('Node "ruang-belakang" tidak tersambung.')
  expect(text('This must be between 1 and 1000.')).toBe('Harus di antara 1 dan 1000.')
  expect(text('Something nobody translated.')).toBe('Something nobody translated.')
})

test('every translated sentence still stands in the Go code', () => {
  const root = new URL('../../internal/', import.meta.url)
  const code = readdirSync(root, { recursive: true, encoding: 'utf8' })
    .filter((f) => f.endsWith('.go') && !f.endsWith('_test.go'))
    .map((f) => readFileSync(new URL(f, root), 'utf8'))
    .join('\n')
  expect(Object.keys(server).filter((text) => !code.includes(`"${text}"`))).toEqual([])
})
