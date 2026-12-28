import { expect, test } from 'vitest'
import type { ConsoleLine } from '$lib/api'
import { ConsoleBuffer, type Change } from '$lib/console/buffer'

const line = (run: number, seq: number): ConsoleLine => ({ run, seq, stream: 'out', text: `${run}/${seq}`, at: '2026-01-01T00:00:00Z' })
const lines = (run: number, from: number, to: number) => Array.from({ length: to - from + 1 }, (_, i) => line(run, from + i))
const texts = (buffer: ConsoleBuffer) => buffer.lines.map((l) => l.text)

function watched(max?: number) {
  const buffer = new ConsoleBuffer(max)
  const changes: Change[] = []
  buffer.on((change) => changes.push(change))
  return { buffer, changes }
}

test('a replay after reconnecting adds only what is new', () => {
  const { buffer, changes } = watched()
  buffer.push(lines(1, 1, 5))
  buffer.push(lines(1, 3, 7))
  expect(texts(buffer)).toEqual(['1/1', '1/2', '1/3', '1/4', '1/5', '1/6', '1/7'])
  expect(changes.map((c) => [c.added.length, c.missed])).toEqual([[5, 0], [2, 0]])
})

test('a replay with nothing new is silent', () => {
  const { buffer, changes } = watched()
  buffer.push(lines(1, 1, 5))
  buffer.push(lines(1, 1, 5))
  expect(changes).toHaveLength(1)
})

test('sequence numbers start over with each run', () => {
  const { buffer } = watched()
  buffer.push(lines(1, 1, 3))
  buffer.push([...lines(1, 2, 3), ...lines(2, 1, 2)])
  expect(texts(buffer)).toEqual(['1/1', '1/2', '1/3', '2/1', '2/2'])
})

test('lines the panel no longer had are reported as missed', () => {
  const { buffer, changes } = watched()
  buffer.push(lines(1, 1, 5))
  buffer.push(lines(1, 9, 10))
  expect(changes[1]).toMatchObject({ missed: 3 })
})

test('the first hello does not count as a gap', () => {
  const { buffer, changes } = watched()
  buffer.push(lines(1, 400, 402))
  expect(changes[0]).toMatchObject({ missed: 0 })
})

test('the oldest lines make room', () => {
  const { buffer, changes } = watched(4)
  buffer.push(lines(1, 1, 3))
  buffer.push(lines(1, 4, 6))
  expect(texts(buffer)).toEqual(['1/3', '1/4', '1/5', '1/6'])
  expect(changes[1]).toMatchObject({ dropped: 2 })
})
