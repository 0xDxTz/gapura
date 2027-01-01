/** The world the demo starts in. */
import type { BackupStorage, DatabaseHost, Node, Quota, Relay, Server, ServerDetail, State, Template, TemplateSummary, User, Variable, Webhook } from '$lib/api'
import catalog from './catalog.json'
import { NEWCOMER, regulars } from './people'
import { ago, int, pick } from './random'

export const VERSION = 'v0.1.0'

const NONE: Quota = { servers: 0, memory_mb: 0, cpu_percent: 0, disk_mb: 0, databases: 0 }
const person = (id: string, username: string, role: string, days: number, seen: number, more: Partial<User> = {}): User => ({
  id, username, email: `${username}@example.com`, role, totp_enabled: false, suspended: false, quota: NONE, usage: NONE,
  created_at: ago(days * 1440), last_login_at: ago(seen), ...more,
})

const quota = (servers: number, memory_mb: number, disk_mb: number, databases = 0): Quota => ({ servers, memory_mb, cpu_percent: 0, disk_mb, databases })
export const users: User[] = [
  person('u-raka', 'raka', 'admin', 121, 120),
  person('u-sekar', 'sekar', 'user', 97, 47, { totp_enabled: true, quota: { servers: 4, memory_mb: 16384, cpu_percent: 600, disk_mb: 122880, databases: 3 } }),
  person('u-mila', 'mila.novak', 'user', 84, 390, { quota: quota(2, 16384, 153600) }),
  person('u-joonas', 'joonas', 'user', 61, 1220, { quota: quota(2, 8192, 0) }),
  person('u-gilang', 'gilang', 'admin', 118, 310, { totp_enabled: true }),
  person('u-bima', 'bima', 'user', 45, 2710, { quota: quota(1, 8192, 20480, 1) }),
  person('u-ayu', 'ayu.lestari', 'user', 33, 9400),
  person('u-tomas', 'tomas', 'user', 74, 41000, { suspended: true }),
]

const node = (id: string, name: string, host: string, more: Partial<Node>): Node => ({
  id, name, system: 'linux', local: false, public_host: host, port_start: 25565, port_end: 28564, memory_mb: 0, disk_mb: 0, online: true, open_ports: false,
  network: { local_ip: '10.0.0.4', router: { state: 'off' } },
  last_seen_at: ago(0), reserved: NONE, server_count: 0, created_at: ago(121 * 1440), ...more,
})

export const nodes: Node[] = [
  node('n-jkt', 'jakarta-1', 'play.gapura.example', {
    local: true,
    info: { version: VERSION, system: 'linux', hostname: 'jkt1', os: 'Ubuntu 24.04', kernel: '6.8.0-90-generic', arch: 'amd64', cpu_model: 'AMD Ryzen 9 7950X', cpu_cores: 32, memory_mb: 65536, disk_mb: 1907348, driver: 'systemd-system', isolation: 'strong', worlds: true, warnings: [] },
    stats: { cpu_percent: 0, memory_used_mb: 0, disk_used_mb: 0, load1: 0, uptime_seconds: 3921000, at: ago(0) },
  }),
  node('n-home', 'living-room', '192.168.1.20', {
    open_ports: true, network: { local_ip: '192.168.1.20', router: { state: 'open', external_ip: '203.0.113.24', method: 'upnp' } },
    memory_mb: 12288,
    created_at: ago(40 * 1440),
    info: { version: VERSION, system: 'linux', hostname: 'nuc', os: 'Fedora 43', kernel: '6.17.8', arch: 'amd64', cpu_model: 'Intel Core i5-1240P', cpu_cores: 16, memory_mb: 15820, disk_mb: 476837, driver: 'systemd-user', isolation: 'sandbox', worlds: true, warnings: [
      "CPU limits are not enforced because systemd does not delegate them to users here. To fix it run: sudo mkdir -p /etc/systemd/system/user@.service.d && printf '[Service]\\nDelegate=cpu memory pids\\n' | sudo tee /etc/systemd/system/user@.service.d/delegate.conf && sudo systemctl daemon-reload, then log in again.",
    ] },
    stats: { cpu_percent: 0, memory_used_mb: 0, disk_used_mb: 0, load1: 0, uptime_seconds: 1391000, at: ago(0) },
  }),
  node('n-sgp', 'singapore-1', 'sgp.gapura.example', {
    created_at: ago(82 * 1440),
    info: { version: VERSION, system: 'linux', hostname: 'sgp1', os: 'Debian 13', kernel: '6.12.57', arch: 'amd64', cpu_model: 'Intel Xeon E-2388G', cpu_cores: 16, memory_mb: 65536, disk_mb: 953674, driver: 'systemd-system', isolation: 'strong', worlds: true, warnings: [] },
    stats: { cpu_percent: 0, memory_used_mb: 0, disk_used_mb: 0, load1: 0, uptime_seconds: 8112000, at: ago(0) },
  }),
]
/** What players type: a home router knows its address, the machine behind it does not. */
/** The relay of the panel; living-room could use it. */
export const relay = { is: { enabled: false, host: 'play.gapura.example', port_start: 30000, port_end: 30099, mbit: 100 } as Relay }

export const hostOf = (n: Node) => (n.open_ports && n.network?.router.external_ip) || n.public_host

/** What the machine itself uses, besides its servers: memory, disk, processor. */
export const IDLE: Record<string, [memory: number, disk: number, cpu: number]> = { 'n-jkt': [2310, 61_000, 2], 'n-sgp': [1740, 34_000, 2], 'n-home': [1580, 22_000, 3] }

export const databaseHosts: DatabaseHost[] = [
  { id: 'dbh-jkt', name: 'MariaDB Jakarta', host: '10.0.0.5', port: 3306, username: 'gapura', public_host: 'db.gapura.example', max_databases: 50, databases: 0, leftover: 0, created_at: ago(90 * 1440) },
  { id: 'dbh-sgp', name: 'MariaDB Singapura', host: '10.8.0.12', port: 3306, username: 'gapura', public_host: 'db-sgp.gapura.example', max_databases: 0, databases: 0, leftover: 0, created_at: ago(39 * 1440) },
]

/** An object, so that everybody sees a change. */
export const storage: { is: BackupStorage } = {
  is: { configured: true, endpoint: 'https://s3.gapura.example', region: 'ap-southeast-1', bucket: 'gapura-backups', prefix: 'panel/', path_style: true, access_key: 'GPDEMO7K2M9QX4', default: false },
}

const variable = (key: string, name: string, type: string, value: string, more: Partial<Variable> = {}): Variable => ({
  key, name, type, default: value, required: false, admin_only: false, reinstall: false, ...more,
})
const template = (id: string, name: string, game: string, category: string, color: string, description: string, more: Partial<Template> = {}): Template => ({
  id, name, game, category, color, description, systems: ['linux'], version: 1, verified: true, runtime: {}, variables: [],
  ports: [{ name: 'game', protocol: 'both', default: 27015 }],
  limits: { memory_mb: 4096, cpu_percent: 200, disk_mb: 20480 },
  install: { script: 'curl -fsSLo server.jar "$DOWNLOAD_URL"' }, start: './start.sh', tty: false, stop: { signal: 'SIGINT', timeout_seconds: 30 }, ready: {}, files: [], ...more,
})

/** The real ones; see catalog.go. */
export const templates = structuredClone(catalog) as unknown as Template[]
const IMPORTED = new Set<string>()
export const summary = (t: Template, count: number): TemplateSummary => ({
  id: t.id, name: t.name, game: t.game, category: t.category, description: t.description, color: t.color ?? '', verified: t.verified,
  builtin: !IMPORTED.has(t.id), systems: t.systems ?? ['linux'], limits: t.limits, server_count: count, worlds: /^minecraft-(paper|vanilla)$/.test(t.id),
})
export const markImported = (id: string) => IMPORTED.add(id)
export const isBuiltin = (id: string) => templates.some((t) => t.id === id) && !IMPORTED.has(id)

/** Reads just enough of an egg, or of our own format, to give a believable preview. */
export function importTemplate(egg: any, text: string, id: string, name: string): Template {
  const line = (key: string) => new RegExp(`^${key}:\\s*(.+)$`, 'm').exec(text)?.[1]?.replace(/^["']|["']$/g, '')
  const variables = (egg?.variables ?? []).map((v: any) =>
    variable(v.env_variable, v.name, /^\d+$/.test(v.default_value) ? 'int' : 'string', String(v.default_value ?? ''), { description: v.description, required: /required/.test(v.rules ?? ''), admin_only: !v.user_editable }),
  )
  return {
    ...template(id, name, egg ? name : (line('game') ?? name), line('category') ?? 'generic', line('color') ?? '#7a8f6a', egg?.description || line('description') || name),
    variables: egg ? variables : (templates.find((t) => t.id === id)?.variables ?? []),
    start: (egg?.startup ?? line('start') ?? './start.sh').replace(/\{\{SERVER_MEMORY\}\}/g, '{{MEMORY_MB}}'),
    stop: egg?.config?.stop?.startsWith?.('^') ? { signal: 'SIGINT', timeout_seconds: 30 } : { command: egg?.config?.stop ?? 'stop', timeout_seconds: 30 },
    verified: false, // only maintainers verify
  }
}
export const eggWarnings = (t: Template) => [
  `Eggs do not say how much memory the game needs or which port it normally uses. Check the recommended memory (${t.limits.memory_mb} MB) and the default port (${t.ports[0]!.default}).`,
  'The install script wanted to install packages, which needs root and was removed. Make sure the machine has: jq.',
  'The egg does not say which console line means the server has started, so it counts as running at once.',
]

/** A plain YAML writer for the shapes a template has. */
export function toYaml(value: unknown, indent = ''): string {
  if (typeof value !== 'object' || value === null) return JSON.stringify(value)
  const rows = Array.isArray(value)
    ? value.map((v) => `${indent}- ${toYaml(v, `${indent}  `).trimStart()}`)
    : Object.entries(value)
        .filter(([, v]) => v !== undefined && v !== '' && v !== false && !(typeof v === 'object' && !Object.keys(v).length))
        .map(([k, v]) => (typeof v === 'object' ? `${indent}${k}:\n${toYaml(v, `${indent}  `)}` : typeof v === 'string' && /^[\w][\w .-]*$/.test(v) ? `${indent}${k}: ${v}` : `${indent}${k}: ${JSON.stringify(v)}`))
  return rows.join('\n')
}

export const PERMISSIONS = [
  'console.read', 'console.write', 'power', 'files.read', 'files.write', 'backups.read', 'backups.write',
  'schedules.read', 'schedules.write', 'settings.read', 'settings.write', 'activity.read', 'members.manage', 'databases.read', 'databases.write',
]

/** A server plus what only the mock knows about it. */
export interface MockServer {
  detail: ServerDetail
  players: string[]
  max: number
  /** Everybody who comes here, and how many are on at a time. */
  crowd: string[]
  usual: number
  /** Typical load, around which the numbers wander. */
  cpu: number
  memory: number
  disk: number
  since: number
}

interface Seed {
  id: string
  /** Defaults to the id, as in the panel. */
  emblem?: string
  name: string
  template: string
  node: string
  owner: string
  state: State
  port?: number
  mem: number
  cpuLimit: number
  disk: number
  load?: [cpu: number, memory: number, disk: number]
  online?: [now: number, max: number]
  upMinutes?: number
  description?: string
  variables?: Record<string, string>
  more?: Partial<ServerDetail>
}

const publicPage = (slug: string) => ({ slug, show_players: true, url: `${location.origin}${import.meta.env.BASE_URL}status/${slug}` })
const LATEST = { VERSION: '1.21.11', JAVA_VERSION: '21', EULA: 'true' }
const seeds: Seed[] = [
  { id: 'survival', name: 'Survival', template: 'minecraft-paper', node: 'n-jkt', owner: 'u-raka', state: 'running', port: 25565, mem: 8192, cpuLimit: 400, disk: 40960, load: [118, 5480, 18420], online: [11, 60], upMinutes: 6180, description: 'The main world. Whitelist on.', variables: { ...LATEST, MOTD: 'Survival, whitelist on', DIFFICULTY: 'hard', WHITELIST: 'true' }, more: { public_status: publicPage('survival'), created_at: ago(84 * 1440) } },
  { id: 'plots-2', name: 'Creative plots', template: 'minecraft-paper', node: 'n-jkt', owner: 'u-raka', state: 'running', port: 25566, mem: 4096, cpuLimit: 200, disk: 20480, load: [34, 2210, 6100], online: [3, 40], upMinutes: 1490, variables: { ...LATEST, MOTD: 'Creative plots', GAMEMODE: 'creative', DIFFICULTY: 'peaceful' } },
  { id: 'kampung', name: 'Kampung modded', template: 'minecraft-fabric', node: 'n-jkt', owner: 'u-raka', state: 'running', port: 25567, mem: 12288, cpuLimit: 400, disk: 61440, load: [186, 9870, 31200], online: [6, 20], upMinutes: 312, variables: { ...LATEST, MOTD: 'Kampung modded' }, more: { restart_needed: true, created_at: ago(63 * 1440) } },
  { id: 'midgard-3', name: 'Midgard', template: 'valheim', node: 'n-jkt', owner: 'u-joonas', state: 'running', port: 2456, mem: 6144, cpuLimit: 200, disk: 10240, load: [61, 3320, 3890], online: [4, 10], upMinutes: 4350, variables: { WORLD_NAME: 'Midgard', SERVER_PASSWORD: 'yggdrasil-7' } },
  { id: 'megabase', name: 'Megabase', template: 'factorio', node: 'n-jkt', owner: 'u-gilang', state: 'running', port: 34197, mem: 8192, cpuLimit: 200, disk: 10240, load: [95, 4900, 3890], online: [3, 0], upMinutes: 12_740, variables: { DESCRIPTION: 'Pabrik harus tumbuh.' } },
  { id: 'journey-7', name: 'Journey', template: 'terraria', node: 'n-jkt', owner: 'u-sekar', state: 'running', port: 7777, mem: 2048, cpuLimit: 100, disk: 5120, load: [18, 740, 310], online: [2, 8], upMinutes: 95, variables: { WORLD_NAME: 'Nusa', WORLD_DIFFICULTY: '3', MOTD: 'Selamat datang!' } },
  { id: 'sekar-smp', name: 'Sekar SMP', template: 'minecraft-paper', node: 'n-jkt', owner: 'u-sekar', state: 'sleeping', port: 25568, mem: 6144, cpuLimit: 200, disk: 20480, load: [60, 3100, 4200], online: [4, 30], upMinutes: 204.95, variables: { ...LATEST, MOTD: 'Sekar SMP' }, more: { sleep_minutes: 15 } },
  { id: 'pocket', name: 'Pocket realm', template: 'minecraft-bedrock', node: 'n-home', owner: 'u-raka', state: 'running', port: 19132, mem: 2048, cpuLimit: 0, disk: 10240, load: [21, 710, 1240], online: [2, 10], upMinutes: 2210, variables: { EULA: 'true', LEVEL_NAME: 'Pocket realm' } },
  // Published through a relay by somebody who did not know that Bedrock cannot use one.
  { id: 'kelas', name: 'Kelas 9B', template: 'minecraft-bedrock', node: 'n-home', owner: 'u-bima', state: 'running', port: 19133, mem: 2048, cpuLimit: 0, disk: 5120, load: [4, 380, 410], online: [0, 10], upMinutes: 640, variables: { EULA: 'true', LEVEL_NAME: 'Kelas 9B' }, more: { relay: true } },
  { id: 'voice', name: 'Community voice', template: 'mumble', node: 'n-home', owner: 'u-raka', state: 'running', port: 64738, mem: 512, cpuLimit: 0, disk: 2048, load: [2, 60, 90], online: [5, 100], upMinutes: 23_100 },
  { id: 'rust-main', name: 'Rust Nusantara', template: 'rust', node: 'n-sgp', owner: 'u-raka', state: 'running', port: 28015, mem: 16384, cpuLimit: 600, disk: 81920, load: [322, 13_950, 36_800], online: [64, 100], upMinutes: 9940, variables: { WORLD_SIZE: '3500', MAP_SEED: '918233', DESCRIPTION: 'Vanilla, wipe tiap Kamis.', TAGS: 'weekly,vanilla' }, more: { created_at: ago(70 * 1440) } },
  { id: 'retakes-4', name: 'Retakes', template: 'counter-strike-2', node: 'n-sgp', owner: 'u-mila', state: 'running', port: 27015, mem: 4096, cpuLimit: 200, disk: 92160, load: [88, 2480, 64_200], online: [9, 12], upMinutes: 720, variables: { MAP: 'de_mirage' }, more: { created_at: ago(31 * 1440) } },
  { id: 'palpagos', name: 'Palpagos', template: 'palworld', node: 'n-sgp', owner: 'u-raka', state: 'crashed', port: 8211, mem: 8192, cpuLimit: 400, disk: 20480, load: [140, 7600, 9200], online: [6, 32], upMinutes: 15.95, variables: { ADMIN_PASSWORD: 'palu-godam-9' } },
  { id: 'riverside', name: 'Riverside', template: 'project-zomboid', node: 'n-sgp', owner: 'u-bima', state: 'install_failed', port: 16261, mem: 6144, cpuLimit: 200, disk: 6144, load: [70, 3900, 5120], online: [0, 16], variables: { ADMIN_PASSWORD: 'sungai-tenang-4' }, more: { created_at: ago(11), install_error: "The install script failed (exit code 8): ERROR! Failed to install app '380870' (Not enough disk space)" } },
  { id: 'ficsit-1', name: 'Ficsit site 9', template: 'satisfactory', node: 'n-sgp', owner: 'u-mila', state: 'installing', port: 7777, mem: 12288, cpuLimit: 400, disk: 30720, load: [150, 7100, 4210], online: [0, 4], more: { created_at: ago(1) } },
  { id: 'prophunt', name: 'Prop hunt', template: 'garrys-mod', node: 'n-sgp', owner: 'u-tomas', state: 'offline', port: 27016, mem: 4096, cpuLimit: 100, disk: 20480, load: [30, 1200, 7900], online: [0, 24], variables: { GAMEMODE: 'prop_hunt' }, more: { suspended: true } },
]

export function makeServer(seed: Seed): MockServer {
  const t = templates.find((x) => x.id === seed.template)!
  const n = nodes.find((x) => x.id === seed.node)!
  // Like the panel: the port that was asked for, else the usual one, else the first that is free.
  const taken = new Set(servers?.filter((s) => s.detail.node_id === n.id).flatMap((s) => s.detail.ports.map((p) => p.port)))
  const claim = (...wishes: (number | undefined)[]) => {
    let port = wishes.find((p) => p && !taken.has(p)) ?? n.port_start
    while (taken.has(port)) port++
    taken.add(port)
    return port
  }
  const main = claim(seed.port, t.ports[0]!.default)
  const ports = t.ports.map((p, i) => ({ name: p.name, protocol: p.protocol, port: !i ? main : p.offset ? claim(main + p.offset) : claim(p.default) }))
  const [cpu, memory, disk] = seed.load ?? [int(25, 60), seed.mem * 0.55, Math.min(seed.disk || Infinity, int(600, 2400))]
  const variables = { ...Object.fromEntries(t.variables.map((v) => [v.key, v.type === 'bool' && v.required ? 'true' : v.default])), ...seed.variables }
  const [online, max] = seed.online ?? [0, Number(variables.MAX_PLAYERS ?? variables.MAX_USERS) || 20]
  if (max && 'MAX_PLAYERS' in variables) variables.MAX_PLAYERS = String(max)
  const server: Server = {
    id: seed.id, emblem: seed.emblem || seed.id, name: seed.name, description: seed.description ?? '', owner_id: seed.owner,
    owner_name: users.find((u) => u.id === seed.owner)!.username, node_id: n.id, node_name: n.name,
    template_id: t.id, template_name: t.name, game: t.game, color: t.color ?? '', state: seed.state, busy: '', suspended: false,
    address: `${hostOf(n)}:${main}`, ports,
    limits: { memory_mb: seed.mem, cpu_percent: seed.cpuLimit, disk_mb: seed.disk }, permissions: PERMISSIONS, created_at: ago(int(18, 78) * 1440),
  }
  const up = seed.state === 'running'
  const crowd = online ? regulars(Math.ceil(online * 1.4) + 2) : []
  if (seed.id === 'survival') crowd.push(NEWCOMER)
  return {
    detail: {
      ...server, start: '', start_default: t.start, variables, template: t,
      auto_start: true, crash_restart: true, sftp: { enabled: true, host: 'panel.gapura.example', port: 2022, username: `raka.${seed.id}` },
      restart_needed: false, sleep_minutes: 0, relay: false, public_address: '', sleep_supported: t.query?.type === 'minecraft', public_status: { slug: '', show_players: false, url: '' }, backup_storage: 'node', ...seed.more,
    },
    players: up ? crowd.slice(0, online) : [],
    max, crowd, usual: online, cpu, memory, disk, since: ago_ms(seed.upMinutes ?? 0),
  }
}
const ago_ms = (minutes: number) => Date.now() - minutes * 60_000
export type { Seed }
export const servers: MockServer[] = []
for (const seed of seeds) servers.push(makeServer(seed))
export const at = (id: string) => servers.find((s) => s.detail.id === id)!
/** ?mock=many: three hundred servers, to see how the panel holds up. */
export function addCrowd() {
  for (let i = 0; i < 285; i++) {
    const seed = pick(seeds.filter((s) => s.state === 'running' || s.state === 'offline'))
    servers.push(makeServer({ ...seed, id: `crowd-${i}`, name: `${seed.name} ${i + 2}`, port: undefined, online: [0, seed.online?.[1] ?? 0], more: {} }))
  }
}

export const webhooks: Webhook[] = [
  { id: 'w-1', name: 'Staff channel', url: 'https://discord.com/api/webhooks/118/…', format: 'discord', events: ['server.crash', 'server.install_failed', 'node.offline'], enabled: true, last_status: '204 No Content', last_sent_at: ago(12), created_at: ago(70 * 1440) },
  { id: 'w-3', name: 'Phone', url: '', format: 'telegram', chat_id: '-1002045512873', events: ['server.crash', 'server.install_failed', 'backup.failed', 'backup.restore_failed', 'node.offline'], enabled: true, last_status: '200 OK', last_sent_at: ago(12), created_at: ago(12 * 1440) },
  { id: 'w-2', name: 'Status page', url: 'https://status.gapura.example/hook', format: 'json', events: ['server.*', 'node.offline', 'node.online'], enabled: true, last_status: 'Failed: connection refused', last_sent_at: ago(12), created_at: ago(50 * 1440) },
]
