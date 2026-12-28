import { expect, test } from 'vitest'
import type { Node, User } from '$lib/api'
import { freeMemory, quotaRoom, stops } from '$lib/server/limits'

const user = (role: string, memory: number, used: number) =>
  ({ role, quota: { servers: 2, memory_mb: memory, cpu_percent: 0, disk_mb: 0 }, usage: { servers: 1, memory_mb: used, cpu_percent: 0, disk_mb: 0 } }) as User

test('a quota leaves what is not used yet, and zero means unlimited', () => {
  expect(quotaRoom(user('user', 8192, 6144))).toEqual({ memory: 2048, cpu: Infinity, disk: Infinity })
  expect(quotaRoom(user('user', 8192, 9000)).memory).toBe(0)
  expect(quotaRoom(user('admin', 8192, 9000)).memory).toBe(Infinity)
  // Editing a server: what it already has is still its own.
  expect(quotaRoom(user('user', 8192, 6144), { memory_mb: 4096, cpu_percent: 0, disk_mb: 0 }).memory).toBe(6144)
})

test('a node is full when its servers were promised everything', () => {
  const node = (memory_mb: number, reserved: number) => ({ memory_mb, reserved: { memory_mb: reserved } }) as Node
  expect(freeMemory(node(8192, 2048))).toBe(6144)
  expect(freeMemory(node(8192, 10000))).toBe(0)
  expect(freeMemory(node(0, 10000))).toBe(Infinity)
})

test('slider stops end exactly at the maximum', () => {
  expect(stops('memory', 5000)).toEqual([512, 1024, 2048, 3072, 4096, 5000])
  expect(stops('cpu', 100)).toEqual([50, 100])
  expect(stops('memory', 256)).toEqual([256])
})
