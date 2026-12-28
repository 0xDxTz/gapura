import type { Perm } from '$lib/api'

/** All permissions, grouped by what a person wants to do and not by how the API names them. */
export const GROUPS = [
  ['console', ['console.read', 'console.write', 'power']],
  ['files', ['files.read', 'files.write']],
  ['backups', ['backups.read', 'backups.write']],
  ['schedules', ['schedules.read', 'schedules.write']],
  ['databases', ['databases.read', 'databases.write']],
  ['manage', ['settings.read', 'settings.write', 'activity.read', 'members.manage']],
] as const satisfies readonly (readonly [string, readonly Perm[]])[]

export const ALL: Perm[] = GROUPS.flatMap(([, perms]) => [...perms])

export type Level = 'viewer' | 'moderator' | 'manager'

// Files are not for viewers: configuration often holds passwords.
const VIEWER: Perm[] = ['console.read', 'schedules.read', 'activity.read']
export const LEVELS: Record<Level, Perm[]> = {
  viewer: VIEWER,
  moderator: [...VIEWER, 'console.write', 'power', 'backups.read'],
  manager: ALL.filter((perm) => perm !== 'members.manage'),
}

/** The level that is exactly these permissions, if there is one. */
export function levelOf(perms: readonly string[]): Level | null {
  const have = new Set(perms)
  const levels = Object.entries(LEVELS) as [Level, Perm[]][]
  return levels.find(([, wanted]) => wanted.length === have.size && wanted.every((perm) => have.has(perm)))?.[0] ?? null
}

/** Changing something without seeing it makes no sense, so the two go together. */
export function toggle(perms: readonly string[], perm: Perm, on: boolean): string[] {
  const next = new Set(perms)
  const area = perm.split('.')[0]
  if (on) {
    next.add(perm)
    if (perm.endsWith('.write')) next.add(`${area}.read`)
  } else {
    next.delete(perm)
    if (perm.endsWith('.read')) next.delete(`${area}.write`)
  }
  return ALL.filter((p) => next.has(p))
}
