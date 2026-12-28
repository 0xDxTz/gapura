import { expect, test } from 'vitest'
import { en } from '$lib/i18n/en'
import { id } from '$lib/i18n/id'

const vars = (text: unknown) => [...new Set(JSON.stringify(text).match(/\{\w+\}/g) ?? [])].sort()

test('translations use the same variables', () => {
  for (const key of Object.keys(en) as (keyof typeof en)[]) expect(vars(id[key]), key).toEqual(vars(en[key]))
})
