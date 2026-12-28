import { expect, test } from 'vitest'
import { parse, plain } from '$lib/console/sgr'

const E = '\x1b['

test('plain text is one run, an empty line none', () => {
  expect(parse('hello')).toEqual([{ text: 'hello', cls: '', style: '' }])
  expect(parse('')).toEqual([])
})

test('base colours, bright colours and reset', () => {
  expect(parse(`a${E}31mb${E}92mc${E}0md${E}me`).map((r) => [r.text, r.cls])).toEqual([
    ['a', ''],
    ['b', 'fg-1'],
    ['c', 'fg-10'],
    ['de', ''],
  ])
})

test('flags combine and are switched off one by one', () => {
  expect(parse(`${E}1;4;33mx${E}22my${E}24;39mz`).map((r) => r.cls)).toEqual(['b u fg-3', 'u fg-3', ''])
})

test('background', () => {
  expect(parse(`${E}30;103mx`)[0]!.cls).toBe('fg-0 bg-11')
})

test('256 colours: the first sixteen follow the theme, the rest become exact', () => {
  expect(parse(`${E}38;5;9mx`)[0]!.cls).toBe('fg-9')
  expect(parse(`${E}38;5;208mx`)[0]).toMatchObject({ cls: 'fg-x', style: '--fg:rgb(255 135 0)' })
  expect(parse(`${E}48;5;232mx`)[0]).toMatchObject({ cls: 'bg-x', style: '--bg:rgb(8 8 8)' })
})

test('RGB in both spellings, out-of-range values clamped', () => {
  expect(parse(`${E}38;2;1;2;999mx`)[0]!.style).toBe('--fg:rgb(1 2 255)')
  expect(parse(`${E}38:2::1:2:3mx`)[0]!.style).toBe('--fg:rgb(1 2 3)')
  expect(parse(`${E}38:2:1:2:3mx`)[0]!.style).toBe('--fg:rgb(1 2 3)')
})

test('codes after an extended colour still count', () => {
  expect(parse(`${E}38;5;208;1mx`)[0]!.cls).toBe('b fg-x')
})

test('malformed sequences never lose text or inject style', () => {
  expect(parse(`${E}38mx`)[0]!.text).toBe('x')
  expect(parse(`${E}38;2mx`)[0]!.style).toBe('--fg:rgb(0 0 0)')
  expect(parse(`${E}31`)).toEqual([{ text: `${E}31`, cls: '', style: '' }])
})

test('plain removes colours only', () => {
  expect(plain(`${E}1;31mError:${E}0m x[1m`)).toBe('Error: x[1m')
})
