import { describe, expect, test } from 'vitest'
import type { Limits, Node, User } from '$lib/api'
import { freeMemory, limitProblems, quotaRoom, quotaSpent, startLimits, stops } from '$lib/server/limits'

const user = (role: string, memory: number, used: number) =>
  ({ role, quota: { servers: 2, memory_mb: memory, cpu_percent: 0, disk_mb: 0 }, usage: { servers: 1, memory_mb: used, cpu_percent: 0, disk_mb: 0 } }) as User

test('a quota leaves what is not used yet, and zero means unlimited', () => {
  expect(quotaRoom(user('user', 8192, 6144))).toEqual({ memory: 2048, cpu: Infinity, disk: Infinity })
  expect(quotaRoom(user('user', 8192, 9000)).memory).toBe(0)
  expect(quotaRoom(user('admin', 8192, 9000)).memory).toBe(Infinity)
  // Editing a server: what it already has is still its own.
  expect(quotaRoom(user('user', 8192, 6144), { memory_mb: 4096, cpu_percent: 0, disk_mb: 0 }).memory).toBe(6144)
})

describe('a new server within a quota', () => {
  const limits = (memory_mb: number, cpu_percent: number, disk_mb: number): Limits => ({ memory_mb, cpu_percent, disk_mb })
  const person = (servers: number, all: Limits, used = 0, usage = limits(0, 0, 0)) =>
    ({ role: 'user', quota: { servers, ...all }, usage: { servers: used, ...usage } }) as User
  const start = (wanted: Limits, user: User) => startLimits(wanted, user, quotaRoom(user))

  test('the recommendation counts when it fits', () => {
    expect(start(limits(3072, 150, 5120), person(2, limits(4096, 200, 20480)))).toEqual(limits(3072, 150, 5120))
  })
  test('without one, or without room for it, the first server leaves a share for the next', () => {
    const sari = person(2, limits(1024, 200, 4096))
    const first = start(limits(1024, 0, 0), sari)
    expect(first).toEqual(limits(1024, 100, 2048))
    expect(start(limits(3072, 0, 10240), sari)).toEqual(limits(512, 100, 2048))
    // The last one may have everything that is left.
    expect(start(limits(256, 0, 0), person(2, limits(1024, 200, 4096), 1, limits(512, 100, 2048)))).toEqual(limits(256, 100, 2048))
  })
  test('no quota, no limits nobody asked for', () => {
    const free = person(3, limits(0, 0, 0))
    expect(start(limits(1024, 0, 0), free)).toEqual(limits(1024, 0, 0))
  })
  test('what a form starts with is never refused, unless the quota is used up', () => {
    for (const servers of [1, 2, 5, 40]) {
      const user = person(servers, limits(2048, 200, 8192))
      const room = quotaRoom(user)
      expect(limitProblems(startLimits(limits(3072, 0, 10240), user, room), room), `${servers} servers`).toEqual({})
    }
    const full = person(2, limits(1024, 200, 4096), 1, limits(512, 200, 1024))
    expect(quotaSpent(full)).toBe(true)
    expect(quotaSpent(person(2, limits(1024, 200, 4096), 1, limits(512, 100, 1024)))).toBe(false)
  })
  test('what the panel would refuse is known beforehand', () => {
    const room = quotaRoom(person(2, limits(1024, 200, 0)))
    const why = (l: Limits) => Object.fromEntries(Object.entries(limitProblems(l, room)).map(([k, p]) => [k, p.why]))
    expect(why(limits(512, 100, 0))).toEqual({})
    expect(why(limits(0, 0, 0))).toEqual({ 'limits.memory_mb': 'needed', 'limits.cpu_percent': 'needed' })
    expect(why(limits(32, 300, 0))).toEqual({ 'limits.memory_mb': 'least', 'limits.cpu_percent': 'over' })
  })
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
