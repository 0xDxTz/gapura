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

const LEAST: Limits = { memory_mb: 64, cpu_percent: 5, disk_mb: 1 }
const USUAL: Limits = { memory_mb: 1024, cpu_percent: 200, disk_mb: 10240 }
const KINDS = [
  ['memory_mb', 'memory'],
  ['cpu_percent', 'cpu'],
  ['disk_mb', 'disk'],
] as const
type Kind = (typeof KINDS)[number][0]

/** Whether this limit may be left out. Memory never may. */
const optional = (kind: Kind, room: Room) =>
  kind === 'cpu_percent' ? room.cpu === Infinity : kind === 'disk_mb' && (room.diskOptional ?? room.disk === Infinity)

/**
 * What a new server starts from: the template's recommendation when there is
 * room for it. Otherwise a fair share, so that the first server does not use up
 * what the quota holds for the next ones.
 */
export function startLimits(wanted: Limits, user: User, room: Room): Limits {
  const mine = quotaRoom(user)
  const more = user.role === 'admin' ? 1 : Math.max(1, user.quota.servers - user.usage.servers)
  const start = { ...wanted }
  for (const [kind, key] of KINDS) {
    const want = wanted[kind]
    if (want ? want <= room[key] : optional(kind, room)) continue
    const share = Math.max(LEAST[kind], Math.floor(mine[key] / more))
    start[kind] = Math.min(room[key], share, want || USUAL[kind])
  }
  return start
}

export type Problem = 'spent' | 'needed' | 'least' | 'over'
type Problems = Partial<Record<`limits.${Kind}`, { why: Problem; least: number }>>

/** What the panel would refuse, by the names it has for the fields. */
export function limitProblems(limits: Limits, room: Room): Problems {
  const out: Problems = {}
  for (const [kind, key] of KINDS) {
    const value = limits[kind]
    const free = optional(kind, room)
    let why: Problem | undefined
    if (!free && room[key] < LEAST[kind]) why = 'spent'
    else if (!value) why = free ? undefined : 'needed'
    else if (value < LEAST[kind]) why = 'least'
    else if (value > room[key]) why = 'over'
    if (why) out[`limits.${kind}`] = { why, least: LEAST[kind] }
  }
  return out
}

/** Part of the quota is used up, so that no server fits however small it is. */
export const quotaSpent = (user: User) => Object.values(limitProblems(LEAST, quotaRoom(user))).some((p) => p.why === 'spent')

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
