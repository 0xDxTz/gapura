import { expect, test } from 'vitest'
import { bytes, count, duration, megabytes, percent, relative } from '$lib/format'

test('bytes keep three digits at most', () => {
  expect(bytes('en', 0)).toBe('0 B')
  expect(bytes('en', 1023)).toBe('1,023 B')
  expect(bytes('en', 1536)).toBe('1.5 KB')
  expect(bytes('en', 150 * 1024 ** 2)).toBe('150 MB')
  expect(megabytes('en', 8192)).toBe('8 GB')
  expect(megabytes('id', 5530)).toBe('5,4 GB')
})

test('percent shows a decimal only below one', () => {
  expect(percent('en', 0)).toBe('0%')
  expect(percent('en', 0.42)).toBe('0.4%')
  expect(percent('en', 211.7)).toBe('212%')
})

test('duration names the two largest units', () => {
  expect(duration(0)).toBe('0s')
  expect(duration(59.9)).toBe('59s')
  expect(duration(3600)).toBe('1h')
  expect(duration(3 * 86400 + 4 * 3600 + 59)).toBe('3d 4h')
  expect(duration(86400 + 60)).toBe('1d')
})

test('relative time, both directions and languages', () => {
  const now = Date.parse('2026-06-15T12:00:00Z')
  const ago = (s: number) => now - s * 1000
  expect(relative('en', ago(3), now)).toBe('now')
  expect(relative('en', ago(300), now)).toBe('5 minutes ago')
  expect(relative('en', ago(-7200), now)).toBe('in 2 hours')
  expect(relative('en', ago(86400), now)).toBe('yesterday')
  expect(relative('id', ago(300), now)).toBe('5 menit yang lalu')
  expect(relative('en', ago(40 * 86400), now)).toBe('May 6')
  expect(relative('en', ago(400 * 86400), now)).toMatch(/2025/)
})

test('numbers follow the language', () => {
  expect(count('en', 1234567)).toBe('1,234,567')
  expect(count('id', 1234567)).toBe('1.234.567')
})
