/**
 * Turns the events of docs/events.md into sentences. Used by the activity of a
 * server and by the admin's log, so that both speak the same way.
 */
import type { Activity } from '$lib/api'
import { fmt, i18n, t, type Key } from '$lib/i18n'

/** A piece of a sentence. Names are set apart so that a page can emphasise them. */
export interface Part {
  text: string
  kind?: 'name' | 'code'
}

/** The part of an event's name before the dot, which is also what the API filters by. */
export type EventGroup =
  | 'server' | 'file' | 'sftp' | 'backup' | 'schedule' | 'member' | 'auth' | 'account' | 'user' | 'node' | 'webhook' | 'template'
  | 'addon' | 'database' | 'database_host' | 'backup_storage' | 'import' | 'relay'

/** What can happen on one server, in the order of its tabs. */
export const SERVER_GROUPS: EventGroup[] = ['server', 'file', 'addon', 'backup', 'schedule', 'database', 'member', 'sftp']
/** What can happen anywhere. */
export const ALL_GROUPS: EventGroup[] = [...SERVER_GROUPS, 'auth', 'account', 'user', 'node', 'webhook', 'template', 'import', 'backup_storage', 'database_host', 'relay']

export const groupOf = (event: string) => event.split('.')[0] as EventGroup

const BAD = new Set([
  'auth.login_failed', 'node.offline', 'server.crash', 'server.install_failed', 'backup.failed', 'backup.restore_failed',
  'server.transfer_failed',
])
/** Something went wrong that a person may want to look at. */
export const isBad = (a: Activity) =>
  BAD.has(a.event) || (a.event === 'schedule.run' && String(a.data?.result).startsWith('error'))

const has = (key: string): key is Key => key in i18n.messages
/** The label of a changed field or setting; unknown ones appear as they are. */
const named = (prefix: string, name: string) => (has(`${prefix}.${name}`) ? i18n.text(`${prefix}.${name}` as Key) : name)

const strings = (value: unknown): string[] => (Array.isArray(value) ? value.map(String) : [])
const parent = (path: string) => path.slice(0, path.lastIndexOf('/') + 1)

function actor({ actor_name: name }: Activity): string {
  if (name === 'system') return t('activity.actor.system')
  if (name.startsWith('schedule: ')) return t('activity.actor.schedule', { name: name.slice(10) })
  return name
}

/** Which sentence tells this event; some events have more than one. */
function sentenceKey({ event, actor_name, data = {} }: Activity): string {
  switch (event) {
    case 'server.power':
      return `server.${data.action}`
    case 'server.reinstall':
      return data.wipe ? 'server.reinstall.wipe' : event
    case 'file.rename':
      return parent(String(data.path)) === parent(String(data.to)) ? event : 'file.move'
    case 'file.delete':
      return strings(data.paths).length > 1 ? 'file.delete.many' : event
    case 'schedule.run':
      return String(data.result).startsWith('error') ? 'schedule.failed' : event
    case 'backup.delete':
      return actor_name === 'system' ? 'backup.delete.rotation' : event
  }
  return event
}

const CODE = new Set(['command', 'path', 'to', 'mode', 'event'])
/** Where `to` is a version or a node and not a path. */
const PLAIN_TO = /^(addon|server)\./

export function sentence(a: Activity): Part[] {
  const data = a.data ?? {}
  const paths = strings(data.paths)
  let to = String(data.to ?? '')
  // In a renamed file only the new name is news.
  if (a.event === 'file.rename' && parent(String(data.path)) === parent(to)) to = to.slice(parent(to).length)
  const vars: Record<string, string | number> = {
    ...Object.fromEntries(Object.entries(data).map(([k, v]) => [k, String(v)])),
    actor: actor(a),
    event: a.event,
    path: String(data.path ?? paths[0] ?? ''),
    to,
    n: paths.length,
    changed: strings(data.changed).map((name) => named('activity.setting', name)).join(', '),
    size: typeof data.size_bytes === 'number' ? fmt.bytes(data.size_bytes) : '',
  }
  const key = `activity.${sentenceKey(a)}`
  return compose(has(key) ? key : 'activity.other', vars, PLAIN_TO.test(a.event))
}

/** "raka saved 24 files" for a run of entries that fold() put together. */
export function sentenceForMany(first: Activity, n: number): Part[] {
  return compose(`activity.${first.event}.many` as Key, { actor: actor(first), n })
}

/** Variables travel through the translation between two marks, which then say where the text must be cut. */
function compose(key: Key, vars: Record<string, string | number>, plainTo = false): Part[] {
  const marked = Object.fromEntries(
    Object.entries(vars).map(([name, v]) => [name, name === 'n' ? v : `\u0001${CODE.has(name) && !(plainTo && name === 'to') ? 'c' : 'n'}${v}\u0002`]),
  )
  return i18n
    .text(key, marked)
    .split(/(\u0001[^\u0002]*\u0002)/)
    .filter(Boolean)
    .map((text) =>
      text[0] === '\u0001' ? { text: text.slice(2, -1), kind: text[1] === 'c' ? 'code' : 'name' } : { text },
    )
}

export interface Detail {
  label: string
  /** More than one for lists. */
  values: string[]
  code?: boolean
}

/** The sentence already names these. */
const SAID = new Set(['name', 'username'])

/** Everything known about an event, for people who want to look closer. */
export function details(a: Activity): Detail[] {
  const list: Detail[] = []
  for (const [key, value] of Object.entries(a.data ?? {})) {
    // Ids are for programs; the name beside them says the same.
    if (key.endsWith('_id') || SAID.has(key) || value === '' || value === null) continue
    list.push({ label: named('activity.field', key), values: readable(key, value), code: !WORDS.has(key) })
  }
  list.push({ label: t('activity.field.at'), values: [fmt.dateTime(a.at)] })
  if (a.ip) list.push({ label: t('activity.field.ip'), values: [a.ip], code: true })
  list.push({ label: t('activity.field.event'), values: [a.event], code: true })
  return list
}

/** Fields whose values are words, not something typed or copied. */
const WORDS = new Set(['error', 'result', 'changed', 'permissions', 'method', 'action', 'size_bytes', 'wipe', 'read_only', 'locked', 'dependencies', 'from', 'source', 'version', 'dropped', 'backups', 'backups_lost', 'force', 'role', 'minutes', 'player'])

function readable(key: string, value: unknown): string[] {
  if (typeof value === 'boolean') return [t(value ? 'activity.yes' : 'activity.no')]
  if (key === 'size_bytes') return [fmt.bytes(Number(value))]
  if (key === 'method') return [named('activity.method', String(value))]
  if (key === 'action' && has(`power.${value}`)) return [i18n.text(`power.${value}` as Key)]
  if (Array.isArray(value)) {
    const prefix = key === 'changed' ? 'activity.setting' : key === 'permissions' ? 'members.perm' : ''
    return value.map((v) => (prefix ? named(prefix, String(v)) : String(v)))
  }
  return [typeof value === 'object' ? JSON.stringify(value) : String(value)]
}

/** One line of the feed: an entry, or several of the same kind that belong together. */
export interface Line {
  id: string
  entries: Activity[]
}

const FOLDS = new Set(['file.write', 'file.download'])
const TOGETHER = 5 * 60_000

/** Uploading a folder writes one entry per file. Such a run becomes a single line. */
export function fold(list: readonly Activity[]): Line[] {
  const lines: Line[] = []
  for (const entry of list) {
    const last = lines.at(-1)
    const before = last?.entries.at(-1)
    const same =
      before &&
      FOLDS.has(entry.event) &&
      before.event === entry.event &&
      before.actor_name === entry.actor_name &&
      before.server_id === entry.server_id &&
      Date.parse(before.at) - Date.parse(entry.at) < TOGETHER
    if (same) last!.entries.push(entry)
    else lines.push({ id: entry.id, entries: [entry] })
  }
  return lines
}
