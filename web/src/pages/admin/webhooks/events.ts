import type { EventGroup } from '$lib/activity'

/** Everything of docs/events.md, by group. */
export const EVENTS = {
  server: ['create', 'settings', 'power', 'command', 'crash', 'sleep', 'wake', 'world', 'install_done', 'install_failed', 'reinstall', 'suspend', 'unsuspend', 'transfer', 'transfer_done', 'transfer_failed', 'transfer_cancel', 'delete'],
  addon: ['install', 'update', 'enable', 'disable', 'remove'],
  backup: ['create', 'done', 'failed', 'update', 'download', 'restore', 'restored', 'restore_failed', 'delete'],
  schedule: ['create', 'update', 'delete', 'run'],
  file: ['write', 'mkdir', 'rename', 'copy', 'delete', 'compress', 'extract', 'chmod', 'download'],
  sftp: ['login'],
  database: ['create', 'password', 'delete'],
  member: ['add', 'update', 'remove'],
  node: ['online', 'offline', 'create', 'update', 'token', 'delete'],
  auth: ['login', 'login_failed', 'logout', 'setup'],
  account: ['update', 'password', 'totp_enable', 'totp_disable', 'session_revoke', 'key_create', 'key_delete', 'ssh_key_create', 'ssh_key_delete', 'password_link'],
  user: ['create', 'update', 'password_link', 'delete'],
  webhook: ['create', 'update', 'delete'],
  template: ['import', 'delete'],
  import: ['create', 'run', 'done', 'failed', 'cancel', 'delete'],
  backup_storage: ['save', 'delete'],
  database_host: ['create', 'update', 'delete'],
  relay: ['save'],
} as const satisfies Record<EventGroup, readonly string[]>

export const GROUPS = Object.keys(EVENTS) as EventGroup[]

/** What an admin would want to be woken for. */
export const PROBLEMS = ['server.crash', 'server.install_failed', 'backup.failed', 'backup.restore_failed', 'node.offline']

export type Scope = 'problems' | 'all' | 'some'
export function scopeOf(events: readonly string[]): Scope {
  if (events.includes('*')) return 'all'
  return events.length === PROBLEMS.length && PROBLEMS.every((e) => events.includes(e)) ? 'problems' : 'some'
}

const wildcard = (group: EventGroup) => `${group}.*`
const namesOf = (group: EventGroup) => EVENTS[group].map((name) => `${group}.${name}`)
const inGroup = (event: string, group: EventGroup) => event.startsWith(`${group}.`)

export const isOn = (events: readonly string[], event: string) =>
  events.includes(event) || events.includes(`${event.split('.')[0]}.*`) || events.includes('*')

export function groupState(events: readonly string[], group: EventGroup): 'all' | 'some' | 'none' {
  if (events.includes('*') || events.includes(wildcard(group))) return 'all'
  return events.some((e) => inGroup(e, group)) ? 'some' : 'none'
}

/** The whole group is a wildcard, so that events added by a later version are included too. */
export function toggleGroup(events: readonly string[], group: EventGroup): string[] {
  const others = events.filter((e) => !inGroup(e, group))
  return groupState(events, group) === 'all' ? others : [...others, wildcard(group)]
}

export function toggleEvent(events: readonly string[], event: string): string[] {
  const group = event.split('.')[0] as EventGroup
  if (events.includes(wildcard(group))) {
    return [...events.filter((e) => e !== wildcard(group)), ...namesOf(group).filter((e) => e !== event)]
  }
  return events.includes(event) ? events.filter((e) => e !== event) : [...events, event]
}
