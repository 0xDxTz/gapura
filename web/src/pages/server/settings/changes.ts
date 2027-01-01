import type { ServerDetail, UpdateServerRequest } from '$lib/api'

/** What the form edits. */
export interface Fields {
  name: string
  emblem: string
  description: string
  limits: ServerDetail['limits']
  variables: Record<string, string>
  start: string
  ports: Record<string, number>
  auto_start: boolean
  crash_restart: boolean
  sleep_minutes: number
  public_address: string
  /** Of the public page; without a slug there is none. */
  public_status: { slug: string; show_players: boolean }
  owner_id: string
}

export const fieldsOf = (d: ServerDetail): Fields => ({
  name: d.name,
  emblem: d.emblem,
  description: d.description,
  limits: d.limits,
  variables: d.variables,
  start: (d.start || d.start_default).trim(), // a template's may end with a line break
  ports: Object.fromEntries(d.ports.map((p) => [p.name, p.port])),
  auto_start: d.auto_start,
  crash_restart: d.crash_restart,
  sleep_minutes: d.sleep_minutes,
  public_address: d.public_address,
  public_status: { slug: d.public_status.slug, show_players: d.public_status.show_players },
  owner_id: d.owner_id,
})

/**
 * Edits on top of what the server says now. The server may be reloaded or
 * changed by someone else while the form is open; only what was touched here
 * is held on to.
 */
export type Changes = Partial<Fields>

export const apply = (base: Fields, c: Changes): Fields => ({
  ...base,
  ...c,
  variables: { ...base.variables, ...c.variables },
  ports: { ...base.ports, ...c.ports },
})

/** The request that turns `base` into `now`: only what really differs. */
export function patchOf(base: Fields, now: Fields, defaultStart: string): UpdateServerRequest {
  const patch: UpdateServerRequest = {}
  for (const key of ['name', 'emblem', 'description', 'auto_start', 'crash_restart', 'sleep_minutes', 'public_address', 'owner_id'] as const) {
    if (now[key] !== base[key]) Object.assign(patch, { [key]: now[key] })
  }
  const { memory_mb, cpu_percent, disk_mb } = now.limits
  if (memory_mb !== base.limits.memory_mb || cpu_percent !== base.limits.cpu_percent || disk_mb !== base.limits.disk_mb) patch.limits = now.limits
  const variables = differing(base.variables, now.variables)
  if (variables) patch.variables = variables
  const ports = differing(base.ports, now.ports)
  if (ports) patch.ports = ports
  const { slug, show_players } = now.public_status
  if (slug !== base.public_status.slug || show_players !== base.public_status.show_players) patch.public_status = { slug, show_players, url: '' }
  // An empty command means the template's, also after the template changes.
  if (now.start.trim() !== base.start) patch.start = now.start.trim() === defaultStart.trim() ? '' : now.start.trim()
  return patch
}

function differing<V>(base: Record<string, V>, now: Record<string, V>): Record<string, V> | undefined {
  const changed = Object.entries(now).filter(([key, value]) => value !== base[key])
  return changed.length ? Object.fromEntries(changed) : undefined
}

const PLACEHOLDER = /\{\{\s*([A-Za-z_][A-Za-z0-9_]*)\s*\}\}/g

/** Fills in {{KEY}} like the node does and lists the keys it does not know. */
export function expand(command: string, values: Record<string, string>): { text: string; unknown: string[] } {
  const unknown = new Set<string>()
  const text = command.replace(PLACEHOLDER, (all, key: string) => {
    if (key in values) return values[key]!
    unknown.add(key)
    return all
  })
  return { text, unknown: [...unknown] }
}
