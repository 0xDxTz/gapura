import { expect, test } from 'vitest'
import { search } from '$lib/search'

const names = ['Rust Nusantara', 'Survival', 'Creative plots', 'Kampung modded']
const find = (query: string) => search(names, query, (n) => [n])

test('an empty query keeps everything in order', () => expect(find('  ')).toEqual(names))
test('the start of a word ranks before the middle', () => {
  expect(search(['Megasur', 'Survival'], 'sur', (n) => [n])).toEqual(['Survival', 'Megasur'])
})
test('every word must match', () => {
  expect(find('rust nus')).toEqual(['Rust Nusantara'])
  expect(find('rust plots')).toEqual([])
})
test('initials', () => expect(find('km')).toEqual(['Kampung modded']))
