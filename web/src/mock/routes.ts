/** The panel API of docs/architecture.md, answered from memory. */
import type * as T from '$lib/api'
import type { PowerAction } from '$lib/api'
import { i18n } from '$lib/i18n'
import * as db from './data'
import { parse, upcoming } from '../pages/server/schedules/cron'
import { addActivity, addRunner, broadcast, joinSoon, refresh, Runner, runners, setNode, showPast } from './engine'
import { entry, type MockFile } from './files'
import { downloadOf } from './games'
import { ipOf } from './people'
import { activity, record } from './past'
import { memberReport, panelReport, serverReport } from './report'
import { ago, int, newId, nowIso } from './random'

export class Problem {
  constructor(readonly status: number, readonly code: string, readonly message: string, readonly fields?: Record<string, string>) {}
}
export const invalid = (fields: Record<string, string>) => new Problem(400, 'invalid', 'Check the highlighted fields.', fields)
export const conflict = (message: string) => new Problem(409, 'conflict', message)
/** For what the real panel never says, in the language of the page. */
export const both = (en: string, id: string) => (i18n.locale === 'id' ? id : en)
export const missing = (what: string) => new Problem(404, 'not_found', both(`${what} not found.`, `${what} tidak ditemukan.`))

export interface Request {
  params: Record<string, string>
  query: URLSearchParams
  body: any
  raw: Blob | string | null
  headers: Headers
}
/** What a handler returns is sent as JSON; `undefined` is 204. A Response goes out as it is. */
export type Handler = (r: Request) => unknown

const query = new URLSearchParams(location.search)
// Storage may be blocked, above all inside another page.
const stored = (key: string) => {
  try {
    return sessionStorage.getItem(`gapura.mock.${key}`)
  } catch {
    return null
  }
}
const store = (key: string, value: string | null) => {
  try {
    if (value === null) sessionStorage.removeItem(`gapura.mock.${key}`)
    else sessionStorage.setItem(`gapura.mock.${key}`, value)
  } catch {
    // It is forgotten with the page.
  }
}

/** ?mock=setup | signin | user | empty | many | admin chooses where to begin; it is remembered for the tab. */
export const scene = query.get('mock') ?? stored('scene') ?? ''
store('scene', scene)
if (query.has('mock')) store('user', null) // a chosen scene starts over
let needsSetup = scene === 'setup' && !stored('user')
let me: T.User | null = null
{
  const id = stored('user') ?? (scene === 'setup' || scene === 'signin' ? '' : scene === 'user' ? 'u-sekar' : scene === 'empty' ? 'u-ayu' : 'u-raka')
  me = db.users.find((u) => u.id === id) ?? null
}
function become(user: T.User | null) {
  me = user
  // Without a scene a reload always leads back in: nobody should be locked out of a demo.
  if (user || scene) store('user', user?.id ?? '-')
  else store('user', null)
}
export const current = () => me

export const json = (status: number, body: unknown) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } })
export const accepted = () => new Response(null, { status: 202 })
export const user = (): T.User => {
  if (!me) throw new Problem(401, 'unauthorized', 'Sign in to continue.')
  return me
}
export const admin = (): T.User => {
  if (user().role !== 'admin') throw new Problem(403, 'forbidden', 'Only an admin can do this.')
  return me!
}

/** The caller's permissions on a server; empty when it is invisible to them. */
export function rights(r: Runner): string[] {
  if (!me) return []
  if (me.role === 'admin' || r.s.detail.owner_id === me.id) return db.PERMISSIONS
  return r.members.find((m) => m.user_id === me!.id)?.permissions ?? []
}
export function server(r: Request, perm?: T.Perm): Runner {
  user()
  const runner = runners.get(r.params.id!)
  const have = runner ? rights(runner) : []
  if (!runner || !have.length) throw missing('Server')
  if (perm && !have.includes(perm)) throw new Problem(403, 'forbidden', `You need the "${perm}" permission on this server.`)
  return runner
}
const view = (r: Runner): T.Server => {
  const { start, start_default, variables, template, auto_start, crash_restart, sftp, install_error, unknown_version, restart_needed, ...rest } = r.s.detail
  return { ...rest, permissions: rights(r) }
}
const detail = (r: Runner): T.ServerDetail => ({
  ...r.s.detail, permissions: rights(r),
  sftp: { ...r.s.detail.sftp, username: `${me!.username}.${r.id}` },
  backup_storage: db.storage.is.configured ? (db.storage.is.default ? 's3' : 'node') : '',
})
export const log = (event: string, data?: Record<string, unknown>, r?: Runner) => addActivity(record(event, user().username, 0, r?.s, data))
export const need = (value: unknown, field: string, message: string) => {
  if (typeof value !== 'string' || !value.trim()) throw invalid({ [field]: message })
}

function page(list: T.Activity[], r: Request): T.Page<T.Activity> {
  const limit = Number(r.query.get('limit')) || 50
  const event = r.query.get('event')
  if (event) list = list.filter((a) => a.event.startsWith(event))
  const from = Number(r.query.get('cursor')) || 0
  // Members see who did what, but only admins see from which address others did it.
  const items = list.slice(from, from + limit).map((a) => (me!.role === 'admin' || a.actor_id === me!.id ? a : { ...a, ip: undefined }))
  return { items, next_cursor: from + limit < list.length ? String(from + limit) : undefined }
}

const POWER: Record<PowerAction, T.State[]> = {
  start: ['offline', 'crashed', 'sleeping'],
  stop: ['running', 'starting', 'sleeping'],
  restart: ['running', 'starting'],
  kill: ['running', 'starting', 'stopping'],
}

const nextRun = (s: T.SaveScheduleRequest) => {
  const cron = s.enabled ? parse(s.cron) : null
  return cron ? upcoming(cron, s.timezone, 1)[0]?.toISOString() : undefined
}

function checkSchedule(s: T.SaveScheduleRequest) {
  const fields: Record<string, string> = {}
  if (!s.name?.trim()) fields.name = 'Enter a name.'
  if (!parse(s.cron ?? '')) fields.cron = 'This does not have the expected format.'
  if (!s.steps?.length) fields.steps = 'This is required.'
  s.steps?.forEach((step, i) => {
    if (step.action === 'command' && !step.payload.trim()) fields[`steps.${i}.payload`] = 'This is required.'
    if (step.action === 'power' && !(step.payload in POWER)) fields[`steps.${i}.payload`] = 'This is required.'
    if (step.action === 'backup' && !/^\d+$/.test(step.payload)) fields[`steps.${i}.payload`] = 'This must be a whole number.'
  })
  if (Object.keys(fields).length) throw invalid(fields)
}

// ---------- files ----------

const clean = (path: string) => '/' + path.split('/').filter((p) => p && p !== '.' && p !== '..').join('/')
const parent = (path: string) => clean(path.split('/').slice(0, -1).join('/'))
const inside = (path: string, dir: string) => path !== dir && path.startsWith(dir === '/' ? '/' : `${dir}/`)

function mkdirs(files: Map<string, MockFile>, path: string) {
  if (files.has(path)) return
  mkdirs(files, parent(path))
  files.set(path, { type: 'dir', size: 0, mode: '0755', modified: nowIso() })
}
function move(files: Map<string, MockFile>, from: string, to: string, keep: boolean) {
  if (!files.has(from)) throw missing(from)
  if (files.has(to)) throw conflict(`${to} already exists.`)
  mkdirs(files, parent(to))
  for (const [path, file] of [...files]) {
    if (path !== from && !inside(path, from)) continue
    files.set(to + path.slice(from.length), keep ? { ...file, modified: nowIso() } : file)
    if (!keep) files.delete(path)
  }
}
function fileOp(files: Map<string, MockFile>, op: T.FileOp) {
  const path = clean(op.path ?? '')
  const to = clean(op.to ?? '')
  const total = (paths: string[]) => [...files].filter(([p]) => paths.some((x) => p === x || inside(p, x))).reduce((n, [, f]) => n + f.size, 0)
  switch (op.op) {
    case 'mkdir':
      if (files.has(path)) throw conflict(`${path} already exists.`)
      return mkdirs(files, path)
    case 'rename':
      return move(files, path, to, false)
    case 'copy':
      return move(files, path, to, true)
    case 'delete':
      for (const target of (op.paths ?? []).map(clean)) for (const p of [...files.keys()]) if (p === target || inside(p, target)) files.delete(p)
      return
    case 'compress':
      files.set(to, { type: 'file', size: Math.round(total((op.paths ?? []).map(clean)) * 0.6) + 512, mode: '0644', modified: nowIso() })
      return
    case 'extract': {
      if (!files.has(path)) throw missing(path)
      const name = path.split('/').pop()!.replace(/\.(zip|tar\.\w+|tgz|gz)$/, '')
      mkdirs(files, clean(`${to}/${name}`))
      files.set(clean(`${to}/${name}/readme.txt`), { type: 'file', content: `Extracted from ${path}\n`, size: 40, mode: '0644', modified: nowIso() })
      return
    }
    case 'chmod': {
      const file = files.get(path)
      if (!file) throw missing(path)
      file.mode = op.mode ?? file.mode
      return
    }
    default:
      throw invalid({ op: 'Unknown operation.' })
  }
}

/** A server icon: a few grass blocks. */
function picture(): Promise<Blob> {
  const canvas = new OffscreenCanvas(64, 64)
  const c = canvas.getContext('2d')!
  for (let i = 0; i < 64; i++) {
    const [x, y] = [i % 8, i >> 3]
    c.fillStyle = y < 3 ? ['#5f9f3f', '#6fb04a', '#4f8a35'][(x * 5 + y * 3) % 3]! : ['#7a5638', '#8b6442', '#69482e'][(x * 3 + y * 7) % 3]!
    c.fillRect(x * 8, y * 8, 8, 8)
  }
  return canvas.convertToBlob()
}

/** The node with the most memory to give away. */
const roomiest = () => db.nodes.filter((n) => n.online).sort((a, b) => room(b) - room(a))[0]!.id
const room = (n: T.Node) => (n.memory_mb || n.info?.memory_mb || 0) - n.reserved.memory_mb

// ---------- routes ----------

const joinCommand = (token: string) => `gapura node --panel https://panel.gapura.example --token ${token}`
const sessions: T.Session[] = [
  { id: 's-1', current: true, ip: ipOf('raka'), user_agent: navigator.userAgent, created_at: ago(120), last_seen_at: ago(0), expires_at: ago(-43000) },
  { id: 's-2', current: false, ip: '198.51.100.77', user_agent: 'Mozilla/5.0 (iPhone; CPU iPhone OS 19_1 like Mac OS X) AppleWebKit/605.1.15 Version/19.1 Mobile/15E148 Safari/604.1', created_at: ago(9000), last_seen_at: ago(190), expires_at: ago(-34000) },
]
let keys: T.APIKey[] = [{ id: 'k-1', name: 'Backup script', prefix: 'gpk_7Qm2ax', created_at: ago(80 * 1440), last_used_at: ago(460) }]

/** Servers that the panel reached from outside, and when. */
const checked = new Map<string, string>()

function routerAnswers(node: T.Node) {
  if (!node.open_ports) return
  node.network = { ...node.network!, router: { state: 'open', external_ip: '203.0.113.24', method: 'upnp' } }
  readdress(node)
}

/** When a server began to use a relay. */
const relayedAt = new Map<string, number>()
const relayAddress = (r: Runner) => `${db.relay.is.host}:${db.relay.is.port_start + (r.s.detail.ports[0]!.port % 100)}`

/** Like cleanPublicAddress in internal/panel/servers/address.go, as far as a demo needs it. */
function publicAddress(typed: string): string {
  const text = typed.trim().toLowerCase()
  const [, host, port] = /^((?:[a-z0-9](?:[a-z0-9-]*[a-z0-9])?\.)+[a-z0-9-]*[a-z0-9]|\[[0-9a-f:]+\])(?::(\d+))?$/.exec(text) ?? []
  if (text && !host) throw invalid({ public_address: 'Enter a host name or IP address, with a port if it needs one: play.example.com:25565. An IPv6 address goes in brackets.' })
  if (port && (Number(port) < 1 || Number(port) > 65535)) throw invalid({ public_address: 'A port is a number from 1 to 65535.' })
  return text
}

/** What players elsewhere type. */
export function addressOf(r: Runner): string {
  const d = r.s.detail
  const port = d.ports[0]!.port
  if (d.public_address) return /:\d+$/.test(d.public_address.replace(/^\[.*\]/, '')) ? d.public_address : `${d.public_address}:${port}`
  return d.relay && db.relay.is.enabled ? relayAddress(r) : `${db.hostOf(find(db.nodes, d.node_id, 'Node'))}:${port}`
}

function readdress(node: T.Node) {
  broadcast({ type: 'node', node_id: node.id, online: node.online, node_network: node.network })
  for (const r of runners.values()) {
    const d = r.s.detail
    if (d.node_id !== node.id) continue
    d.address = addressOf(r)
    broadcast({ type: 'network', server_id: r.id, address: d.address })
  }
}

function inviteOf(r: Runner): T.Invite {
  const d = r.s.detail
  const node = find(db.nodes, d.node_id, 'Node')
  const home = node.public_host.startsWith('192.168.')
  const opened = node.network?.router.state === 'open'
  const up = d.state === 'running' || d.state === 'sleeping'
  const players = d.stats?.players?.online ?? 0
  const bedrock = d.template.query?.type === 'bedrock'
  const ready = !bedrock && (!!node.relay_address || (!node.local && db.relay.is.enabled))
  const listed = /^(?:white|allow)-list=(true|false)$/m.exec(r.files.get('/server.properties')?.content ?? '')?.[1]
  // As in internal/panel/servers/invite.go: nothing to send yet.
  const wait = d.suspended ? 'suspended' : d.state === 'installing' || d.state === 'install_failed' ? d.state : ''
  if (wait) return { wait, address: '', game: d.template.game, version: '', way: 'local', reach: 'unlikely', steps: [], ports: [], relay: false, relay_ready: false, up: false, checkable: false, node_id: node.id, node_name: node.name }
  const base: T.Invite = {
    allow_list: listed && (listed === 'true' ? 'on' : 'off'),
    relay: d.relay, relay_ready: ready,
    address: d.address, game: d.template.game, version: /^\d/.test(d.variables.VERSION ?? '') ? d.variables.VERSION! : '', up, node_id: node.id, node_name: node.name,
    way: home ? (opened ? 'router' : 'local') : 'direct', reach: 'unverified', steps: ['friend', 'firewall'],
    ports: d.ports.filter((p) => !/rcon|telnet|rest/.test(p.name)), local_ip: me!.role === 'admin' ? node.network!.local_ip : undefined, checkable: !home && !node.local,
  }
  if (d.public_address && d.address !== `${db.hostOf(node)}:${d.ports[0]!.port}`) {
    return {
      ...base, way: 'custom', home: home && !opened ? `${node.public_host}:${d.ports[0]!.port}` : undefined, checkable: false, steps: ['custom_try', 'custom_look'],
      // As in the panel: another address does not close the relay.
      beside_relay: d.relay ? { address: ready || bedrock ? relayAddress(r) : undefined, problem: ready || bedrock ? undefined : 'relay_disabled' } : undefined,
      ...(bedrock && { problem: 'custom_game', reach: d.address.endsWith(`:${d.ports[0]!.port}`) ? 'unverified' : 'unlikely' }),
    }
  }
  if (d.relay && bedrock) return { ...base, way: 'relay', address: relayAddress(r), reach: 'unlikely', problem: 'relay_game', steps: ['relay_leave'], checkable: false }
  if (d.relay) {
    if (!ready) return { ...base, way: 'relay', reach: 'unlikely', problem: 'relay_disabled', steps: ['relay_look'] }
    const relayed = { ...base, way: 'relay', address: relayAddress(r), checkable: false, steps: [] }
    if (Date.now() - (relayedAt.get(r.id) ?? 0) < 1500) return { ...relayed, problem: 'relay_connecting' }
    return { ...relayed, reach: 'proven', proof: { kind: 'checked', at: new Date(relayedAt.get(r.id) ?? 0).toISOString() } }
  }
  if (home && !opened) {
    if (node.open_ports) return { ...base, problem: 'searching', steps: [] }
    return { ...base, reach: 'unlikely', problem: 'lan', steps: ['open_ports', ready ? 'relay' : 'forward', ready ? 'forward' : 'host', ...(ready ? ['host'] : [bedrock ? 'rented' : 'relay_setup'])] }
  }
  if (home && bedrock) {
    // As in internal/panel/servers/invite.go: an open port is not enough for this game.
    const [told, now] = [d.variables.PUBLIC_IP, node.network!.router.external_ip!]
    if (told !== now) return { ...base, reach: 'unlikely', problem: told ? 'public_ip_changed' : 'public_ip', public_ip: now, steps: players ? ['public_ip'] : ['public_ip', 'friend', 'firewall'] }
    if (up && d.restart_needed) return { ...base, problem: 'public_ip_restart', public_ip: now, steps: ['restart'] }
  }
  const at = checked.get(r.id)
  if (at) return { ...base, reach: 'proven', proof: { kind: 'checked', at }, steps: [] }
  if (up && players) return { ...base, reach: 'proven', proof: { kind: 'joined', at: d.stats!.at }, steps: [] }
  return base
}

const report = (text: string): T.Report => ({ text, issue_url: 'https://github.com/0xDxTz/gapura/issues/new?template=bug.yml' })

export const routes: Record<string, Handler> = {
  'GET /api/bootstrap': (): T.Bootstrap => ({ name: 'Gapura', version: db.VERSION, needs_setup: needsSetup, user: me ?? undefined }),
  'POST /api/setup': ({ body }) => {
    const fields: Record<string, string> = {}
    if (!body.token) fields.token = 'This is required.'
    if (!/^[A-Za-z0-9][\w.-]{1,31}$/.test(body.username)) fields.username = 'Use 2 to 32 letters, digits, dots, dashes or underscores, starting with a letter or digit.'
    if (!/^\S+@\S+$/.test(body.email)) fields.email = 'This is not an email address.'
    if ((body.password ?? '').length < 10) fields.password = 'Use at least 10 characters.'
    if (Object.keys(fields).length) throw invalid(fields)
    Object.assign(db.users[0]!, { username: body.username, email: body.email })
    needsSetup = false
    become(db.users[0]!)
    return me
  },
  'POST /api/auth/login': ({ body }) => {
    if (!body.login?.trim() || !body.password) throw new Problem(401, 'unauthorized', 'That username and password do not match.')
    // Whoever tries the demo cannot know who lives here: any name will do.
    const found = db.users.find((u) => u.username === body.login || u.email === body.login) ?? db.users[0]!
    if (body.password === 'wrong') throw new Problem(401, 'unauthorized', 'That username and password do not match.')
    if (found.suspended) throw new Problem(403, 'forbidden', 'This account is suspended. Ask an admin.')
    if (found.totp_enabled && !body.totp) throw new Problem(401, 'totp_required', both('In this demo the code is 123456.', 'Di demo ini kodenya 123456.'))
    if (found.totp_enabled && body.totp !== '123456' && body.totp.length < 8) throw new Problem(401, 'totp_required', 'That code is wrong or was already used. Wait for the next one.')
    become(found)
    return found
  },
  'POST /api/auth/logout': () => become(null),
  'GET /api/overview': (): T.Overview => {
    user()
    const seen = [...runners.values()].filter((r) => rights(r).length)
    const online = db.nodes.filter((n) => n.online)
    return {
      servers: seen.length,
      running: seen.filter((r) => r.s.detail.state === 'running').length,
      players_online: seen.reduce((n, r) => n + (r.s.detail.state === 'running' ? (r.s.detail.stats?.players?.online ?? 0) : 0), 0),
      nodes: me!.role === 'admin' ? db.nodes.length : 0,
      nodes_online: me!.role === 'admin' ? online.length : 0,
      memory_used_mb: online.reduce((n, x) => n + (x.stats?.memory_used_mb ?? 0), 0),
      memory_total_mb: online.reduce((n, x) => n + (x.info?.memory_mb ?? 0), 0),
      recent: activity.slice(0, 8),
    }
  },

  // account
  'GET /api/account': () => (refresh(), user()),
  'PATCH /api/account': ({ body }) => Object.assign(user(), body),
  'POST /api/account/password': ({ body }) => {
    if (body.current === 'wrong') throw new Problem(400, 'invalid', 'Your current password is not right.', { current: 'Not your current password.' })
    if ((body.new ?? '').length < 10) throw invalid({ new: 'Use at least 10 characters.' })
  },
  'POST /api/account/totp': (): T.TOTPSetup => ({ secret: 'JBSWY3DPEHPK3PXPJBSWY3DPEH', url: `otpauth://totp/Gapura:${user().username}?secret=JBSWY3DPEHPK3PXPJBSWY3DPEH&issuer=Gapura` }),
  'POST /api/account/totp/enable': ({ body }): T.RecoveryCodes => {
    if (body.code !== '123456') throw invalid({ code: both('In this demo the code is 123456.', 'Di demo ini kodenya 123456.') })
    user().totp_enabled = true
    return { codes: Array.from({ length: 10 }, () => `${newId().slice(0, 5)}-${newId().slice(0, 5)}`) }
  },
  'POST /api/account/totp/disable': ({ body }) => {
    if (body.password === 'wrong') throw invalid({ password: 'Not your current password.' })
    user().totp_enabled = false
  },
  'GET /api/account/sessions': () => (user(), sessions),
  'DELETE /api/account/sessions/:sid': ({ params }) => void sessions.splice(sessions.findIndex((s) => s.id === params.sid), 1),
  'GET /api/account/keys': () => (user(), keys),
  'POST /api/account/keys': ({ body }): Response => {
    need(body.name, 'name', 'Enter a name.')
    const key = `gpk_${newId()}${newId()}`
    const made: T.CreatedAPIKey = { id: newId(), name: body.name, prefix: key.slice(0, 10), created_at: nowIso(), expires_at: body.expires_in_days ? ago(-body.expires_in_days * 1440) : undefined, key }
    keys = [{ ...made, key: undefined } as T.APIKey, ...keys]
    return json(201, made)
  },
  'DELETE /api/account/keys/:kid': ({ params }) => void (keys = keys.filter((k) => k.id !== params.kid)),

  // users
  'GET /api/users': () => (admin(), refresh(), db.users),
  'POST /api/users': ({ body }) => {
    admin()
    need(body.username, 'username', 'This is required.')
    if (db.users.some((u) => u.username === body.username)) throw invalid({ username: 'Already in use.' })
    if ((body.password ?? '').length < 10) throw invalid({ password: 'Use at least 10 characters.' })
    const { password: _, ...rest } = body
    const made: T.User = { totp_enabled: false, suspended: false, usage: { servers: 0, memory_mb: 0, cpu_percent: 0, disk_mb: 0 }, ...rest, id: newId(), created_at: nowIso() }
    db.users.push(made)
    log('user.create', { user_id: made.id, username: made.username, role: made.role })
    return json(201, made)
  },
  'GET /api/users/:uid': ({ params }) => (admin(), refresh(), find(db.users, params.uid!, 'User')),
  'PATCH /api/users/:uid': ({ params, body }) => {
    admin()
    const { password: _, ...rest } = body
    const target = Object.assign(find(db.users, params.uid!, 'User'), rest)
    log('user.update', { user_id: target.id, username: target.username, changed: Object.keys(body) })
    return target
  },
  'DELETE /api/users/:uid': ({ params }) => {
    const target = find(db.users, params.uid!, 'User')
    if (target.id === admin().id) throw conflict(both('You cannot delete your own account.', 'Kamu tidak bisa menghapus akunmu sendiri.'))
    if ([...runners.values()].some((r) => r.s.detail.owner_id === target.id)) throw conflict('This user still owns servers. Delete them or give them to someone else first.')
    db.users.splice(db.users.indexOf(target), 1)
    log('user.delete', { user_id: target.id, username: target.username })
  },

  // nodes
  'GET /api/nodes': () => (admin(), refresh(), showPast(db.nodes), db.nodes),
  'POST /api/nodes': ({ body }) => {
    admin()
    need(body.name, 'name', 'Enter a name.')
    if (db.nodes.some((n) => n.name === body.name)) throw invalid({ name: 'Already in use.' })
    const made: T.Node = { ...body, id: newId(), local: false, online: false, reserved: { servers: 0, memory_mb: 0, cpu_percent: 0, disk_mb: 0 }, server_count: 0, created_at: nowIso() }
    db.nodes.push(made)
    const token = `gpn_${newId()}${newId()}`
    log('node.create', { node_id: made.id, name: made.name })
    joinSoon(made)
    return json(201, { node: made, token, command: joinCommand(token) } satisfies T.NodeJoin)
  },
  'GET /api/nodes/:nid': ({ params }) => (admin(), refresh(), find(db.nodes, params.nid!, 'Node')),
  'PATCH /api/nodes/:nid': ({ params, body }) => {
    admin()
    if (body.name !== undefined && !body.name.trim()) throw invalid({ name: 'Enter a name.' })
    if (body.port_end < body.port_start) throw invalid({ port_end: 'Must be between the first port and 65535.' })
    refresh()
    const target = Object.assign(find(db.nodes, params.nid!, 'Node'), body)
    if (body.relay_code !== undefined) {
      const { relay_code: code, ...bare } = target as T.Node & { relay_code?: string }
      if (code && !/^gpr_[\w-]{43}\.[\w-]{43}@\S+:\d+$/.test(code)) throw invalid({ relay_code: 'This is not a relay code. It looks like gpr_…@relay.example.com:8421.' })
      Object.assign(target, bare, { relay_address: code ? code.slice(code.indexOf('@') + 1) : undefined, relay_code: undefined, network: { ...target.network, relay: code ? 'idle' : '' } })
    }
    if (body.open_ports !== undefined && target.network) {
      // The router takes a moment to answer, as at home.
      target.network = { ...target.network, router: { state: body.open_ports ? 'searching' : 'off' } }
      if (body.open_ports) setTimeout(() => routerAnswers(target), 1800)
      readdress(target)
    }
    return target
  },
  'DELETE /api/nodes/:nid': ({ params }) => {
    admin()
    refresh()
    const target = find(db.nodes, params.nid!, 'Node')
    if (target.local) throw conflict('The local node is part of the panel. Start the panel with --no-local-node to do without it.')
    if (target.server_count) throw conflict('This node still has servers. Delete them first.')
    db.nodes.splice(db.nodes.indexOf(target), 1)
  },
  'POST /api/nodes/:nid/token': ({ params }): T.NodeJoin => {
    admin()
    const token = `gpn_${newId()}${newId()}`
    const target = find(db.nodes, params.nid!, 'Node')
    if (target.local) throw conflict(both('The local node runs inside the panel and has no token.', 'Node lokal berjalan di dalam panel dan tidak punya token.'))
    if (target.online) setNode(target, false)
    log('node.token', { node_id: target.id, name: target.name })
    joinSoon(target)
    return { node: target, token, command: joinCommand(token) }
  },
  'GET /api/placements': () => (user(), refresh(), db.nodes.map(({ id, name, system, public_host, online, memory_mb, local, reserved, info }) => ({ id, name, system, public_host, online, memory_mb: memory_mb || info?.memory_mb || 0, local, reserved, port_start: 0, port_end: 0, disk_mb: 0, server_count: 0, created_at: nowIso() }))),

  // activity, webhooks, templates
  'GET /api/activity': (r) => (admin(), page(activity, r)),
  'GET /api/webhooks': () => (admin(), db.webhooks),
  'POST /api/webhooks': ({ body }) => {
    admin()
    const wrong: Record<string, string> = {}
    if (!body.name.trim()) wrong.name = 'Enter a name.'
    if (body.format === 'telegram') {
      if (!/^\d+:[\w-]{20,}$/.test(body.bot_token ?? '')) wrong.bot_token = 'This does not look like a bot token. It has the form 123456:ABC-DEF…'
      if (!/^(-?\d+|@\w+)$/.test(body.chat_id ?? '')) wrong.chat_id = 'Must be a number, negative for groups, or the @name of a public channel.'
    } else if (!/^https?:\/\/\S+/.test(body.url)) wrong.url = 'Must be a complete http:// or https:// address.'
    if (!body.events.length) wrong.events = 'Choose between 1 and 100 events.'
    if (Object.keys(wrong).length) throw invalid(wrong)
    const { bot_token: _, ...rest } = body
    const made: T.Webhook = { ...rest, id: newId(), created_at: nowIso() }
    db.webhooks.push(made)
    return json(201, { ...made, secret: `whsec_${newId()}${newId()}` } satisfies T.CreatedWebhook)
  },
  'PATCH /api/webhooks/:wid': ({ params, body }) => (admin(), Object.assign(find(db.webhooks, params.wid!, 'Webhook'), body)),
  'DELETE /api/webhooks/:wid': ({ params }) => (admin(), void db.webhooks.splice(db.webhooks.indexOf(find(db.webhooks, params.wid!, 'Webhook')), 1)),
  'POST /api/webhooks/:wid/test': async ({ params }) => {
    admin()
    const target = find(db.webhooks, params.wid!, 'Webhook')
    await new Promise((done) => setTimeout(done, 700))
    const last_status = target.last_status?.startsWith('Failed') ? target.last_status : target.format === 'discord' ? '204 No Content' : '200 OK'
    return Object.assign(target, { last_status, last_sent_at: nowIso() })
  },
  'GET /api/templates': () => (user(), db.templates.map((t) => db.summary(t, [...runners.values()].filter((r) => r.s.detail.template_id === t.id).length))),
  'GET /api/templates/:tid': ({ params }) => (user(), find(db.templates, params.tid!, 'Template')),
  'POST /api/templates/import': ({ body }): T.ImportTemplateResult => {
    admin()
    need(body.content, 'content', 'This is required.')
    const egg = body.content.trim().startsWith('{')
    let name = /^name:\s*(.+)$/m.exec(body.content)?.[1] ?? ''
    if (egg) {
      try {
        name = JSON.parse(body.content).name ?? ''
      } catch {
        throw invalid({ content: both('This is not valid JSON.', 'Ini bukan JSON yang benar.') })
      }
    }
    if (!name) throw invalid({ content: 'line 1: name: is required\nline 1: game: is required\nstart: is required' })
    const id = (!egg && /^id:\s*(\S+)$/m.exec(body.content)?.[1]) || name.toLowerCase().replace(/[^a-z0-9]+/g, '-')
    const made = db.importTemplate(egg ? JSON.parse(body.content) : null, body.content, id, name)
    const warnings = egg ? db.eggWarnings(made) : []
    if (db.isBuiltin(id)) {
      const text = both(`The id "${id}" belongs to a built-in template. Change the id to import this one.`, `Id "${id}" milik templat bawaan. Ganti id-nya untuk mengimpor yang ini.`)
      if (!body.dry_run) throw conflict(text)
      warnings.push(text)
    }
    if (!body.dry_run) {
      const old = db.templates.findIndex((x) => x.id === id)
      db.templates.splice(old < 0 ? db.templates.length : old, old < 0 ? 0 : 1, made)
      db.markImported(id)
      log('template.import', { template_id: id, name })
    }
    return { source: egg ? 'pterodactyl' : 'gapura', template: made, yaml: db.toYaml(made), warnings, saved: !body.dry_run }
  },
  'DELETE /api/templates/:tid': ({ params }) => {
    admin()
    const target = find(db.templates, params.tid!, 'Template')
    if (db.isBuiltin(target.id)) throw conflict(both('Built-in templates cannot be deleted.', 'Templat bawaan tidak bisa dihapus.'))
    db.templates.splice(db.templates.indexOf(target), 1)
    log('template.delete', { template_id: target.id, name: target.name })
  },

  // servers
  'GET /api/servers': ({ query }) => {
    const { id, role } = user()
    const all = query.get('all') === '1' && role === 'admin'
    return [...runners.values()].filter((r) => all || r.s.detail.owner_id === id || r.members.some((m) => m.user_id === id && role !== 'admin')).map(view)
  },
  'POST /api/servers': ({ body }: { body: T.CreateServerRequest }) => {
    const { id, role, quota } = user()
    if (role !== 'admin' && !quota.servers) throw new Problem(403, 'quota_exceeded', 'This account may not create servers. Ask an admin.')
    const t = find(db.templates, body.template_id, 'Template')
    const wrong: Record<string, string> = {}
    if (!body.name.trim()) wrong.name = 'Enter a name.'
    if (body.limits.memory_mb < 64) wrong['limits.memory_mb'] = 'Must be at least 64 MB.'
    for (const v of t.variables) {
      const value = body.variables[v.key] ?? v.default
      if (v.type === 'bool' && v.required && value !== 'true') wrong[`variables.${v.key}`] = 'You need to accept this to continue.'
      else if (v.required && !value) wrong[`variables.${v.key}`] = 'This is required.'
    }
    if (Object.keys(wrong).length) throw invalid(wrong)
    refresh()
    if (role !== 'admin' && quota.memory_mb && me!.usage.memory_mb + body.limits.memory_mb > quota.memory_mb)
      throw new Problem(403, 'quota_exceeded', `The owner's quota is ${quota.memory_mb} MB of memory in total; this would need ${me!.usage.memory_mb + body.limits.memory_mb}.`)
    const made = db.makeServer({
      id: newId(), emblem: body.emblem, name: body.name.trim(), template: t.id, node: body.node_id || roomiest(), owner: body.owner_id || id, state: 'offline',
      port: Object.values(body.ports ?? {})[0], mem: body.limits.memory_mb, cpuLimit: body.limits.cpu_percent, disk: body.limits.disk_mb, description: body.description, variables: body.variables,
      load: [int(20, 60), Math.round(body.limits.memory_mb * 0.52), downloadOf(t.id)],
    })
    made.detail.created_at = nowIso()
    const runner = addRunner(made, true)
    runner.lines = []
    runner.install(body.start_after_install)
    log('server.create', { template_id: t.id, node_id: made.detail.node_id, owner_id: made.detail.owner_id }, runner)
    broadcast({ type: 'server_created', server_id: made.detail.id })
    return json(201, detail(runner))
  },
  'GET /api/servers/:id': (r) => detail(server(r)),
  'PATCH /api/servers/:id': (r) => {
    const s = server(r, 'settings.write')
    const { ports, variables, owner_id, start, ...rest } = r.body as T.UpdateServerRequest
    if (rest.name !== undefined) need(rest.name, 'name', 'Enter a name.')
    if (rest.relay && !s.s.detail.relay && s.s.detail.template.query?.type === 'bedrock') throw new Problem(409, 'conflict', 'Minecraft: Bedrock Edition cannot be played through a relay.')
    const fields: Record<string, string> = {}
    for (const v of s.s.detail.template.variables) {
      const value = variables?.[v.key]
      if (value === undefined) continue
      if (v.required && (value === '' || (v.type === 'bool' && value === 'false'))) fields[`variables.${v.key}`] = v.type === 'bool' ? 'You need to accept this to continue.' : 'This is required.'
      else if (v.type === 'int' && value && (Number(value) < (v.min ?? -Infinity) || Number(value) > (v.max ?? Infinity))) fields[`variables.${v.key}`] = `This must be between ${v.min} and ${v.max}.`
    }
    for (const [name, port] of Object.entries(ports ?? {})) {
      if (port < 1 || port > 65535) fields[`ports.${name}`] = 'A port is a number from 1 to 65535.'
      else if ([...runners.values()].some((o) => o !== s && o.s.detail.node_id === s.s.detail.node_id && o.s.detail.ports.some((p) => p.port === port))) fields[`ports.${name}`] = 'Already in use.'
    }
    if (rest.limits && rest.limits.memory_mb < 64) fields['limits.memory_mb'] = 'Must be at least 64 MB.'
    if (Object.keys(fields).length) throw invalid(fields)
    const status = rest.public_status
    if (status?.slug && !/^[a-z0-9-]{3,40}$/.test(status.slug)) throw invalid({ 'public_status.slug': 'Use 3 to 40 lower-case letters, digits and dashes.' })
    if (status?.slug && [...runners.values()].some((o) => o !== s && o.s.detail.public_status.slug === status.slug)) throw invalid({ 'public_status.slug': 'Already in use.' })
    if (status) rest.public_status = { ...status, url: status.slug ? `${location.origin}${import.meta.env.BASE_URL}status/${status.slug}` : '' }
    if (rest.public_address !== undefined) rest.public_address = publicAddress(rest.public_address)
    const d = Object.assign(s.s.detail, rest)
    const known = variables?.[d.unknown_version ?? '']
    if (known && /^\d/.test(known) && known !== d.variables[d.unknown_version!]) d.unknown_version = undefined
    if (variables) d.variables = { ...d.variables, ...variables }
    if (start !== undefined) d.start = start
    if (owner_id) Object.assign(d, { owner_id, owner_name: find(db.users, owner_id, 'User').username })
    if (ports) {
      d.ports = d.ports.map((p) => ({ ...p, port: ports[p.name] ?? p.port }))
      d.address = addressOf(s)
    }
    if (rest.public_address !== undefined) {
      d.address = addressOf(s)
      broadcast({ type: 'network', server_id: s.id, address: d.address })
    }
    if (rest.relay !== undefined) {
      if (rest.relay) relayedAt.set(s.id, Date.now())
      readdress(find(db.nodes, d.node_id, 'Node'))
      if (rest.relay) setTimeout(() => broadcast({ type: 'network', server_id: s.id, address: d.address }), 1700)
    }
    if (d.state === 'running' && (variables || ports || start !== undefined || rest.limits)) d.restart_needed = true
    log('server.settings', { changed: Object.keys(r.body), variables: Object.keys(variables ?? {}) }, s)
    return detail(s)
  },
  'DELETE /api/servers/:id': (r) => {
    const s = server(r)
    if (me!.role !== 'admin' && s.s.detail.owner_id !== me!.id) throw new Problem(403, 'forbidden', 'Only the owner or an admin can delete a server.')
    log('server.delete', { node_id: s.s.detail.node_id }, s)
    runners.delete(s.id)
    db.servers.splice(db.servers.indexOf(s.s), 1)
    broadcast({ type: 'server_deleted', server_id: s.id })
  },
  'GET /api/servers/:id/invite': (r) => inviteOf(server(r)),
  'GET /api/servers/:id/report': (r): T.Report => {
    const s = server(r, 'console.read')
    const d = s.s.detail
    const head = me!.role === 'admin' ? panelReport(db.VERSION, db.nodes[0]!, (refresh(), find(db.nodes, d.node_id, 'Node'))) : memberReport(db.VERSION)
    return report(`${head}\n${serverReport(d, inviteOf(s), rights(s), db.isBuiltin(d.template_id), s.lines)}`)
  },
  'GET /api/report': ({ query }): T.Report => {
    admin()
    refresh()
    return report(panelReport(db.VERSION, db.nodes[0]!, query.get('node') ? find(db.nodes, query.get('node')!, 'Node') : db.nodes[0]!))
  },
  'POST /api/servers/:id/invite/check': async (r) => {
    await new Promise((done) => setTimeout(done, 1500))
    checked.set(server(r).id, nowIso())
    return inviteOf(server(r))
  },
  'POST /api/servers/:id/power': (r) => {
    const s = server(r, 'power')
    const d = s.s.detail
    const action = r.body.action as PowerAction
    if (d.state === 'unknown') throw new Problem(503, 'node_offline', `Node "${d.node_name}" is not connected.`)
    if (d.suspended) throw conflict('The server is suspended.')
    if (d.busy === 'transfer') throw conflict('This server is moving to another node. Wait until it has arrived.')
    if (!POWER[action]?.includes(d.state)) throw conflict(action === 'start' ? 'The server is already running.' : d.state === 'stopping' ? 'The server is already stopping.' : 'The server is not running.')
    log('server.power', { action }, s)
    setTimeout(() => s.power(action), 150)
    return accepted()
  },
  'POST /api/servers/:id/command': (r) => {
    const s = server(r, 'console.write')
    if (!['running', 'starting'].includes(s.s.detail.state)) throw conflict('The server is not running.')
    s.command(r.body.command, me!.username)
    return accepted()
  },
  'POST /api/servers/:id/reinstall': (r) => {
    const s = server(r, 'settings.write')
    if (['running', 'starting', 'stopping'].includes(s.s.detail.state)) throw conflict('The server must be stopped first.')
    const d = s.s.detail
    const { wipe, version, accept_update } = r.body as T.ReinstallRequest
    if (version) {
      if (!d.unknown_version) throw invalid({ version: 'The version of this server is known. Change it in its settings.' })
      if (!/^\d+(\.\d+)+$/.test(version)) throw invalid({ version: 'Enter a version such as 1.21.11.' })
      d.variables = { ...d.variables, [d.unknown_version]: version }
    } else if (d.unknown_version && !wipe && !accept_update) {
      throw new Problem(409, 'version_unknown', 'Nobody knows which version of the game this server has, and a newer one would convert its world for good. Say which version it has, or accept the update.')
    }
    d.unknown_version = undefined
    log('server.reinstall', { wipe }, s)
    s.install(false)
    return accepted()
  },
  'GET /api/servers/:id/activity': (r) => {
    const s = server(r, 'activity.read')
    return page(activity.filter((a) => a.server_id === s.id), r)
  },

  'GET /api/servers/:id/members': (r) => server(r, 'members.manage').members,
  'POST /api/servers/:id/members': (r) => {
    const s = server(r, 'members.manage')
    const found = db.users.find((u) => u.username === r.body.login || u.email === r.body.login)
    if (!found) throw invalid({ login: 'Nobody here has this username or email.' })
    if (found.id === s.s.detail.owner_id) throw invalid({ login: 'Already in use.' })
    if (s.members.some((m) => m.user_id === found.id)) throw invalid({ login: 'Already in use.' })
    const made: T.Member = { user_id: found.id, username: found.username, email: found.email, permissions: r.body.permissions, created_at: nowIso() }
    s.members.push(made)
    log('member.add', { user_id: found.id, username: found.username, permissions: made.permissions }, s)
    return json(201, made)
  },
  'PATCH /api/servers/:id/members/:uid': (r) => {
    const s = server(r, 'members.manage')
    const target = s.members.find((m) => m.user_id === r.params.uid)
    if (!target) throw missing('Member')
    target.permissions = r.body.permissions
    log('member.update', { user_id: target.user_id, username: target.username, permissions: target.permissions }, s)
    return { ...target }
  },
  'DELETE /api/servers/:id/members/:uid': (r) => {
    const s = server(r, 'members.manage')
    const target = s.members.find((m) => m.user_id === r.params.uid)
    if (!target) throw missing('Member')
    s.members = s.members.filter((m) => m !== target)
    log('member.remove', { user_id: target.user_id, username: target.username }, s)
  },

  'GET /api/servers/:id/files': (r): T.FileList => {
    const { files } = server(r, 'files.read')
    const path = clean(r.query.get('path') ?? '/')
    if (files.get(path)?.type !== 'dir') throw missing(path)
    const { log } = server(r)
    const entries = [...files].filter(([p]) => p !== '/' && parent(p) === path).map(([p, f]) => entry(p, f.live ? { ...f, size: log.length, modified: nowIso() } : f))
    entries.sort((a, b) => (a.type === b.type ? a.name.localeCompare(b.name) : a.type === 'dir' ? -1 : 1))
    return { path, entries }
  },
  'GET /api/servers/:id/files/content': async (r) => {
    const path = clean(r.query.get('path') ?? '')
    const s = server(r, 'files.read')
    const file = s.files.get(path)
    if (!file) throw missing(path)
    if (file.live) return new Response(s.log)
    if (path.endsWith('.png') && file.content === undefined) return new Response(await picture())
    return new Response(file.content ?? '(binary file, not part of the demo)\n')
  },
  'PUT /api/servers/:id/files/content': async (r) => {
    const s = server(r, 'files.write')
    const path = clean(r.query.get('path') ?? '')
    const old = s.files.get(path)
    const since = r.headers.get('If-Unmodified-Since-Ms')
    if (since && old && Date.parse(old.modified) > Number(since)) throw conflict(both('Someone changed this file after you opened it.', 'Berkas ini diubah orang lain setelah kamu membukanya.'))
    const body = r.raw instanceof Blob ? r.raw : new Blob([r.raw ?? ''])
    mkdirs(s.files, parent(path))
    const file: MockFile = { type: 'file', size: body.size, mode: old?.mode ?? '0644', modified: nowIso(), content: body.size < 1 << 20 ? await body.text() : undefined }
    if (file.content?.includes('\0')) file.content = undefined
    s.files.set(path, file)
    log('file.write', { path }, s)
    return entry(path, file)
  },
  'POST /api/servers/:id/files/ops': (r) => {
    const s = server(r, 'files.write')
    fileOp(s.files, r.body)
    const { op, ...rest } = r.body as T.FileOp
    log(`file.${op}`, rest, s)
  },

  'GET /api/servers/:id/backups': (r) => server(r, 'backups.read').backups,
  'POST /api/servers/:id/backups': (r) => {
    const s = server(r, 'backups.write')
    if (s.s.detail.state === 'unknown') throw new Problem(503, 'node_offline', `Node "${s.s.detail.node_name}" is not connected.`)
    const made = s.backup(r.body.name?.trim() || 'Backup', me!.username, r.body.location || s.s.detail.backup_storage || 'node')
    log('backup.create', { backup_id: made.id, name: made.name }, s)
    return json(201, made)
  },
  'PATCH /api/servers/:id/backups/:bid': (r) => ({ ...Object.assign(find(server(r, 'backups.write').backups, r.params.bid!, 'Backup'), r.body) }),
  'DELETE /api/servers/:id/backups/:bid': (r) => {
    const s = server(r, 'backups.write')
    const target = find(s.backups, r.params.bid!, 'Backup')
    if (target.locked) throw conflict('This backup is locked. Unlock it first.')
    s.backups = s.backups.filter((b) => b !== target)
    s.tellDeleted(target)
    log('backup.delete', { backup_id: target.id, name: target.name }, s)
  },
  'GET /api/servers/:id/backups/:bid/download': (r) => (server(r, 'backups.read'), new Response('This is a demo, so there is nothing in this backup.\n')),
  'POST /api/servers/:id/backups/:bid/restore': (r) => {
    const s = server(r, 'backups.write')
    if (!['offline', 'crashed'].includes(s.s.detail.state)) throw conflict('Stop the server before restoring a backup.')
    const target = find(s.backups, r.params.bid!, 'Backup')
    log('backup.restore', { backup_id: target.id, name: target.name, wipe: r.body.wipe }, s)
    s.setBusy('restore')
    setTimeout(() => {
      s.unpack(target, r.body.wipe)
      s.setBusy('')
      s.tellRestored(target)
      addActivity(record('backup.restored', 'system', 0, s.s, { backup_id: target.id }))
    }, 4000)
    return accepted()
  },

  'GET /api/servers/:id/schedules': (r) => server(r, 'schedules.read').schedules,
  'POST /api/servers/:id/schedules': (r) => {
    const s = server(r, 'schedules.write')
    checkSchedule(r.body)
    const made: T.Schedule = { ...r.body, id: newId(), next_run_at: nextRun(r.body) }
    s.schedules.push(made)
    log('schedule.create', { schedule_id: made.id, name: made.name }, s)
    return json(201, made)
  },
  'PUT /api/servers/:id/schedules/:sid': (r) => {
    const target = find(server(r, 'schedules.write').schedules, r.params.sid!, 'Schedule')
    checkSchedule(r.body)
    return Object.assign(target, r.body, { next_run_at: nextRun(r.body) })
  },
  'DELETE /api/servers/:id/schedules/:sid': (r) => {
    const s = server(r, 'schedules.write')
    s.schedules = s.schedules.filter((x) => x.id !== r.params.sid)
  },
  'POST /api/servers/:id/schedules/:sid/run': (r) => {
    const s = server(r, 'schedules.write')
    const target = find(s.schedules, r.params.sid!, 'Schedule')
    if (s.busySchedules.has(target.id)) throw conflict(both('This schedule is already running.', 'Jadwal ini sedang berjalan.'))
    s.runSchedule(target)
    return accepted()
  },
}

export function find<R extends { id: string }>(list: R[], id: string, what: string): R {
  const found = list.find((x) => x.id === id)
  if (!found) throw missing(what)
  return found
}
