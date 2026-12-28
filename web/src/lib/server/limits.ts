import type { Limits, Node, Quota, User } from '$lib/api'

/** What is still free of each resource. Infinity: nothing holds it back. */
export interface Room {
  memory: number
  cpu: number
  disk: number
  /** The disk is finite but nobody has to be held to a share of it. */
  diskOptional?: boolean
}

/** Quotas count 0 as unlimited, except for the number of servers. */
const left = (quota: number, used: number) => (quota ? Math.max(0, quota - used) : Infinity)

/** What a person may still hand out; `mine` is what the server being edited already has. */
export function quotaRoom(user: User, mine?: Limits): Room {
  if (user.role === 'admin') return { memory: Infinity, cpu: Infinity, disk: Infinity }
  const { quota, usage } = user
  return {
    memory: left(quota.memory_mb, usage.memory_mb - (mine?.memory_mb ?? 0)),
    cpu: left(quota.cpu_percent, usage.cpu_percent - (mine?.cpu_percent ?? 0)),
    disk: left(quota.disk_mb, usage.disk_mb - (mine?.disk_mb ?? 0)),
  }
}

export const canCreateMore = (quota: Quota, usage: Quota) => usage.servers < quota.servers

/** What servers may take of a node together. 0 when it is not known. */
export const nodeMemory = (node: Node) => node.memory_mb || node.info?.memory_mb || 0
export const nodeDisk = (node: Node) => node.disk_mb || node.info?.disk_mb || 0

/** Memory not promised to a server yet. */
export function freeMemory(node: Node): number {
  const all = nodeMemory(node)
  return all ? Math.max(0, all - node.reserved.memory_mb) : Infinity
}
export function freeDisk(node: Node): number {
  const all = nodeDisk(node)
  return all ? Math.max(0, all - node.reserved.disk_mb) : Infinity
}

const GB = 1024
const MEMORY = [0.5, 1, 2, 3, 4, 6, 8, 10, 12, 16, 20, 24, 32, 48, 64, 96, 128, 192, 256].map((n) => n * GB)
const DISK = [1, 2, 5, 10, 15, 20, 30, 40, 60, 80, 100, 150, 200, 300, 500, 1000, 2000].map((n) => n * GB)
const CPU = [50, 100, 150, 200, 300, 400, 600, 800, 1200, 1600, 2400, 3200, 6400]

/** Slider stops up to `max`, ending exactly there. Without a maximum they end at a generous one. */
export function stops(of: 'memory' | 'cpu' | 'disk', max: number): number[] {
  const [all, usual] = of === 'memory' ? [MEMORY, 32 * GB] : of === 'disk' ? [DISK, 200 * GB] : [CPU, 1600]
  const top = Number.isFinite(max) ? max : usual
  const list = all.filter((n) => n < top)
  return [...list, top]
}
