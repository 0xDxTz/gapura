/** The world the demo starts in. */
import type { Activity, Backup, FileEntry, Member, Node, Quota, Schedule, Server, ServerDetail, State, Template, TemplateSummary, User, Variable, Webhook } from '$lib/api'
import { ago, int, newId, pick } from './random'

const NONE: Quota = { servers: 0, memory_mb: 0, cpu_percent: 0, disk_mb: 0, databases: 0 }
const person = (id: string, username: string, role: string, days: number, seen: number, more: Partial<User> = {}): User => ({
  id, username, email: `${username}@example.com`, role, totp_enabled: false, suspended: false, quota: NONE, usage: NONE,
  created_at: ago(days * 1440), last_login_at: ago(seen), ...more,
})

export const users: User[] = [
  person('u-raka', 'raka', 'admin', 412, 2),
  person('u-sekar', 'sekar', 'user', 301, 47, { totp_enabled: true, quota: { servers: 4, memory_mb: 16384, cpu_percent: 600, disk_mb: 122880, databases: 3 } }),
  person('u-bima', 'bima', 'user', 188, 1220, { quota: { servers: 2, memory_mb: 8192, cpu_percent: 0, disk_mb: 0, databases: 0 } }),
  person('u-ayu', 'ayu.lestari', 'user', 96, 9400),
  person('u-gilang', 'gilang', 'admin', 390, 310, { totp_enabled: true }),
  person('u-tomas', 'tomas', 'user', 31, 41000, { suspended: true }),
]

const node = (id: string, name: string, host: string, more: Partial<Node>): Node => ({
  id, name, local: false, public_host: host, port_start: 25500, port_end: 27999, memory_mb: 0, disk_mb: 0, online: true,
  last_seen_at: ago(0), reserved: NONE, server_count: 0, created_at: ago(400 * 1440), ...more,
})

export const nodes: Node[] = [
  node('n-jkt', 'jakarta-1', 'play.gapura.example', {
    local: true,
    info: { version: 'v2.0.0', hostname: 'jkt1', os: 'Ubuntu 24.04', kernel: '6.8.0-90-generic', arch: 'amd64', cpu_model: 'AMD Ryzen 9 7950X', cpu_cores: 32, memory_mb: 65536, disk_mb: 1907348, driver: 'systemd-system', isolation: 'strong', warnings: [] },
    stats: { cpu_percent: 31, memory_used_mb: 38210, disk_used_mb: 612000, load1: 6.2, uptime_seconds: 3921000, at: ago(0) },
  }),
  node('n-sgp', 'singapore-1', 'sgp.gapura.example', {
    info: { version: 'v2.0.0', hostname: 'sgp1', os: 'Debian 13', kernel: '6.12.57', arch: 'amd64', cpu_model: 'Intel Xeon E-2388G', cpu_cores: 16, memory_mb: 65536, disk_mb: 953674, driver: 'systemd-system', isolation: 'strong', warnings: [] },
    stats: { cpu_percent: 44, memory_used_mb: 29800, disk_used_mb: 341000, load1: 4.8, uptime_seconds: 8112000, at: ago(0) },
  }),
  node('n-lab', 'basement', '192.168.1.40', {
    online: false,
    last_seen_at: ago(23),
    memory_mb: 12288,
    info: { version: 'v2.0.0', hostname: 'nuc', os: 'Fedora 43', kernel: '6.17.8', arch: 'amd64', cpu_model: 'Intel Core i5-1240P', cpu_cores: 16, memory_mb: 15820, disk_mb: 476837, driver: 'systemd-user', isolation: 'sandbox', warnings: [
      'Servers stop when bagas logs out and do not start at boot. To fix it run: sudo loginctl enable-linger bagas',
      "CPU limits are not enforced because systemd does not delegate them to users here. To fix it run: sudo mkdir -p /etc/systemd/system/user@.service.d && printf '[Service]\\nDelegate=cpu memory pids\\n' | sudo tee /etc/systemd/system/user@.service.d/delegate.conf && sudo systemctl daemon-reload, then log in again.",
    ] },
  }),
]

const variable = (key: string, name: string, type: string, value: string, more: Partial<Variable> = {}): Variable => ({
  key, name, type, default: value, required: false, admin_only: false, reinstall: false, ...more,
})

const template = (id: string, name: string, game: string, category: string, color: string, description: string, more: Partial<Template> = {}): Template => ({
  id, name, game, category, color, description, version: 1, verified: true, runtime: {}, variables: [],
  ports: [{ name: 'game', protocol: 'both', default: 27015 }],
  limits: { memory_mb: 4096, cpu_percent: 200, disk_mb: 20480 },
  install: { script: 'curl -fsSLo server.jar "$DOWNLOAD_URL"' }, start: './start.sh', tty: false, stop: { signal: 'SIGINT', timeout_seconds: 30 }, ready: {}, files: [], ...more,
})

const minecraft: Partial<Template> = {
  runtime: { java: '{{JAVA_VERSION}}' },
  ports: [{ name: 'game', protocol: 'tcp', default: 25565 }, { name: 'query', protocol: 'udp', default: 25566 }],
  variables: [
    variable('VERSION', 'Minecraft version', 'string', 'latest', { required: true, reinstall: true, description: 'A version such as 1.21.11, or latest.' }),
    variable('JAVA_VERSION', 'Java version', 'select', '21', { options: ['17', '21', '25'] }),
    variable('MOTD', 'Message of the day', 'string', 'A Gapura server'),
    variable('MAX_PLAYERS', 'Player slots', 'int', '20', { min: 1, max: 500 }),
    variable('EULA', 'I accept the Minecraft EULA', 'bool', 'false', { required: true }),
  ],
  start: 'java -Xms128M -Xmx{{MEMORY_MB}}M -jar server.jar nogui',
  stop: { command: 'stop', timeout_seconds: 60 },
  ready: { regex: 'Done \\(' },
  query: { type: 'minecraft', port: 'query' },
  notices: ['You must accept the Minecraft EULA (https://aka.ms/MinecraftEULA) before the server starts.'],
}
const steam = (port: number, extra: Variable[] = []): Partial<Template> => ({
  verified: false, // as in templates/: no Steam game has been booted by the project yet
  runtime: { steamcmd: true },
  ports: [{ name: 'game', protocol: 'udp', default: port }, { name: 'query', protocol: 'udp', default: port + 1 }],
  variables: [
    variable('SERVER_TITLE', 'Name in the server list', 'string', 'Gapura'),
    variable('SERVER_PASSWORD', 'Password', 'secret', ''),
    variable('MAX_PLAYERS', 'Player slots', 'int', '16', { min: 1, max: 300 }),
    ...extra,
  ],
  query: { type: 'source', port: 'query' },
})

export const templates: Template[] = [
  template('minecraft-paper', 'Paper', 'Minecraft: Java Edition', 'minecraft', '#4f9d5b', 'Fast Minecraft server that runs Bukkit, Spigot and Paper plugins.', { ...minecraft, addons: { kind: 'plugin', dir: 'plugins', loaders: ['paper', 'spigot', 'bukkit'], hangar: 'PAPER' } }),
  template('minecraft-fabric', 'Fabric', 'Minecraft: Java Edition', 'minecraft', '#b8935a', 'Light mod loader for Minecraft.', { ...minecraft, addons: { kind: 'mod', dir: 'mods', loaders: ['fabric'] } }),
  template('minecraft-bedrock', 'Bedrock', 'Minecraft: Bedrock Edition', 'minecraft', '#5d7f99', 'For players on phones, consoles and Windows.', { ...minecraft, runtime: {}, query: { type: 'bedrock', port: 'game' } }),
  template('valheim', 'Valheim', 'Valheim', 'survival', '#4a78b8', 'Viking survival for up to ten friends.', {
    ...steam(2456, [
      variable('WORLD', 'World name', 'string', 'Midgard', { required: true }),
      variable('JOIN_PASSWORD', 'Join password', 'secret', '', { required: true, description: 'At least five characters. The game does not start without one.' }),
      variable('PRESET', 'Difficulty', 'select', 'normal', { required: true, options: ['easy', 'normal', 'hard'], labels: { easy: 'Easy', normal: 'Normal', hard: 'Hard' } }),
    ]),
    ports: [{ name: 'game', protocol: 'udp', default: 2456 }, { name: 'query', protocol: 'udp', default: 2457, offset: 1 }, { name: 'crossplay', protocol: 'udp', default: 2458, offset: 2 }],
  }),
  template('rust', 'Rust', 'Rust', 'survival', '#c4492d', 'Survival with raids and wipes. Needs a lot of memory.', { ...steam(28015), limits: { memory_mb: 12288, cpu_percent: 400, disk_mb: 40960 } }),
  template('cs2', 'Counter-Strike 2', 'Counter-Strike 2', 'shooter', '#dc9a2e', 'Competitive, casual and community modes.', { ...steam(27015, [variable('GSLT', 'Game server login token', 'secret', '', { description: 'From steamcommunity.com/dev/managegameservers.' })]), notices: ['A public server needs a Steam game server login token.'] }),
  template('factorio', 'Factorio', 'Factorio', 'sandbox', '#c9762b', 'The factory must grow.', { stop: { signal: 'SIGINT', timeout_seconds: 90 } }),
  template('palworld', 'Palworld', 'Palworld', 'survival', '#2f9fc0', 'Creature collecting survival for up to 32 players.', steam(8211)),
  template('project-zomboid', 'Project Zomboid', 'Project Zomboid', 'survival', '#8c5a4a', 'This is how you died.', steam(16261)),
  template('satisfactory', 'Satisfactory', 'Satisfactory', 'sandbox', '#d2773c', 'Build factories on an alien planet.', steam(7777)),
  template('assetto-corsa', 'Assetto Corsa', 'Assetto Corsa', 'racing', '#b8324a', 'Track days and races.', steam(9600)),
  template('terraria', 'Terraria', 'Terraria', 'sandbox', '#7a5cc0', 'Dig, fight, explore, build.', { tty: true, ports: [{ name: 'game', protocol: 'tcp', default: 7777 }] }),
  template('mumble', 'Mumble', 'Mumble', 'voice', '#5f73b5', 'Low-latency voice chat.', { ports: [{ name: 'voice', protocol: 'both', default: 64738 }], limits: { memory_mb: 256, cpu_percent: 50, disk_mb: 1024 } }),
  template('generic', 'Custom command', 'Anything', 'generic', '#8a9a90', 'Runs any program you upload. Start here when there is no template for your game.'),
]
const IMPORTED = new Set<string>()
export const summary = (t: Template, count: number): TemplateSummary => ({
  id: t.id, name: t.name, game: t.game, category: t.category, description: t.description, color: t.color ?? '', verified: t.verified,
  builtin: !IMPORTED.has(t.id), limits: t.limits, server_count: count,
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

export const NAMES = ['Wira', 'Tigor', 'nara_', 'Hendra', 'sn0wfall', 'Laras', 'PakDhe', 'kopi_susu', 'Adit77', 'Mei', 'Bagas', 'zephyr', 'Intan', 'Yoga', 'RizkyOne', 'dimsum', 'Joko', 'Putri', 'velvet', 'Oka']

/** A server plus what only the mock knows about it. */
export interface MockServer {
  detail: ServerDetail
  players: string[]
  max: number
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
  port: number
  mem: number
  cpuLimit: number
  disk: number
  load?: [cpu: number, memory: number, disk: number]
  online?: [now: number, max: number]
  upMinutes?: number
  description?: string
  more?: Partial<ServerDetail>
}

const seeds: Seed[] = [
  { id: 'survival', name: 'Survival', template: 'minecraft-paper', node: 'n-jkt', owner: 'u-raka', state: 'running', port: 25565, mem: 8192, cpuLimit: 400, disk: 40960, load: [118, 5480, 18420], online: [14, 60], upMinutes: 6180, description: 'The main world. Whitelist on.', more: { sleep_minutes: 0, public_status: { slug: 'survival', show_players: true, url: `${location.origin}${import.meta.env.BASE_URL}status/survival` } } },
  { id: 'plots-2', name: 'Creative plots', template: 'minecraft-paper', node: 'n-jkt', owner: 'u-raka', state: 'running', port: 25570, mem: 4096, cpuLimit: 200, disk: 20480, load: [34, 2210, 6100], online: [3, 40], upMinutes: 1490 },
  { id: 'kampung', name: 'Kampung modded', template: 'minecraft-fabric', node: 'n-jkt', owner: 'u-raka', state: 'running', port: 25575, mem: 12288, cpuLimit: 400, disk: 61440, load: [186, 9870, 31200], online: [7, 20], upMinutes: 312, more: { restart_needed: true } },
  { id: 'pocket', name: 'Pocket realm', template: 'minecraft-bedrock', node: 'n-jkt', owner: 'u-raka', state: 'offline', port: 19132, mem: 2048, cpuLimit: 100, disk: 10240, load: [20, 700, 1240], online: [0, 10] },
  { id: 'midgard-3', name: 'Midgard', template: 'valheim', node: 'n-jkt', owner: 'u-raka', state: 'running', port: 2456, mem: 6144, cpuLimit: 200, disk: 10240, load: [61, 3320, 2210], online: [4, 10], upMinutes: 4350 },
  { id: 'megabase', name: 'Megabase', template: 'factorio', node: 'n-jkt', owner: 'u-raka', state: 'starting', port: 34197, mem: 8192, cpuLimit: 200, disk: 10240, load: [95, 4900, 3890], online: [2, 12], upMinutes: 0 },
  { id: 'rust-main', name: 'Rust Nusantara', template: 'rust', node: 'n-sgp', owner: 'u-raka', state: 'running', port: 28015, mem: 16384, cpuLimit: 600, disk: 81920, load: [322, 13950, 36800], online: [87, 150], upMinutes: 9940 },
  { id: 'retakes-4', name: 'Retakes', template: 'cs2', node: 'n-sgp', owner: 'u-raka', state: 'running', port: 27015, mem: 4096, cpuLimit: 200, disk: 61440, load: [88, 2480, 41200], online: [9, 10], upMinutes: 720 },
  { id: 'palpagos', name: 'Palpagos', template: 'palworld', node: 'n-sgp', owner: 'u-raka', state: 'crashed', port: 8211, mem: 8192, cpuLimit: 400, disk: 20480, load: [140, 7900, 9200], online: [6, 32] },
  { id: 'riverside', name: 'Riverside', template: 'project-zomboid', node: 'n-sgp', owner: 'u-raka', state: 'install_failed', port: 16261, mem: 6144, cpuLimit: 200, disk: 10240, load: [70, 3900, 1890], online: [0, 16], more: { install_error: "The install script ended with exit code 8: App '380870' state is 0x202 after update job. The disk limit of 10 GB is too small for this download." } },
  { id: 'ficsit-1', name: 'Ficsit site 9', template: 'satisfactory', node: 'n-sgp', owner: 'u-raka', state: 'installing', port: 7777, mem: 12288, cpuLimit: 400, disk: 30720, load: [150, 7100, 4210], online: [0, 4] },
  { id: 'nordschleife', name: 'Nordschleife', template: 'assetto-corsa', node: 'n-sgp', owner: 'u-raka', state: 'offline', port: 9600, mem: 2048, cpuLimit: 100, disk: 10240, load: [30, 600, 5400], online: [0, 24], more: { suspended: true } },
  { id: 'voice', name: 'Community voice', template: 'mumble', node: 'n-lab', owner: 'u-raka', state: 'unknown', port: 64738, mem: 256, cpuLimit: 50, disk: 1024, load: [2, 60, 90], online: [5, 100] },
  { id: 'journey-7', name: 'Journey', template: 'terraria', node: 'n-jkt', owner: 'u-sekar', state: 'running', port: 7780, mem: 2048, cpuLimit: 100, disk: 5120, load: [18, 740, 310], online: [2, 8], upMinutes: 95 },
  { id: 'sekar-smp', name: 'Sekar SMP', template: 'minecraft-paper', node: 'n-jkt', owner: 'u-sekar', state: 'sleeping', port: 25580, mem: 6144, cpuLimit: 200, disk: 20480, load: [60, 3100, 4200], online: [0, 30], more: { sleep_minutes: 15 } },
]

export function makeServer(seed: Seed): MockServer {
  const t = templates.find((x) => x.id === seed.template)!
  const n = nodes.find((x) => x.id === seed.node)!
  const server: Server = {
    id: seed.id, emblem: seed.emblem || seed.id, name: seed.name, description: seed.description ?? '', owner_id: seed.owner,
    owner_name: users.find((u) => u.id === seed.owner)!.username, node_id: n.id, node_name: n.name,
    template_id: t.id, template_name: t.name, game: t.game, color: t.color ?? '', state: seed.state, busy: '', suspended: false,
    address: `${n.public_host}:${seed.port}`, ports: t.ports.map((p, i) => ({ name: p.name, protocol: p.protocol, port: seed.port + i })),
    limits: { memory_mb: seed.mem, cpu_percent: seed.cpuLimit, disk_mb: seed.disk }, permissions: PERMISSIONS, created_at: ago(int(20, 390) * 1440),
  }
  const [cpu, memory, disk] = seed.load ?? [40, seed.mem * 0.6, seed.disk * 0.3]
  const [online, max] = seed.online ?? [0, 16]
  return {
    detail: {
      ...server, start: '', start_default: t.start, variables: Object.fromEntries(t.variables.map((v) => [v.key, v.type === 'bool' && v.required ? 'true' : v.default])), template: t,
      auto_start: true, crash_restart: true, sftp: { enabled: true, host: 'panel.gapura.example', port: 2022, username: `raka.${seed.id}` },
      restart_needed: false, sleep_minutes: 0, sleep_supported: t.query?.type === 'minecraft', public_status: { slug: '', show_players: false, url: '' }, backup_storage: 'node', ...seed.more,
    },
    players: Array.from({ length: online }, (_, i) => NAMES[i % NAMES.length]! + (i >= NAMES.length ? Math.floor(i / NAMES.length) : '')),
    max, cpu, memory, disk, since: Date.now() - (seed.upMinutes ?? 0) * 60_000,
  }
}
export type { Seed }
export const servers: MockServer[] = seeds.map(makeServer)
/** ?mock=many: three hundred servers, to see how the panel holds up. */
export function addCrowd() {
  for (let i = 0; i < 285; i++) {
    const seed = pick(seeds.filter((s) => s.state === 'running' || s.state === 'offline'))
    servers.push(makeServer({ ...seed, id: `crowd-${i}`, name: `${seed.name} ${i + 2}`, port: 30000 + i }))
  }
}

// ---------- files ----------

/** Path -> file. Directories are entries of their own; content is text or a size. */
export interface MockFile {
  type: 'file' | 'dir'
  content?: string
  size: number
  mode: string
  modified: string
}
const dir = (): MockFile => ({ type: 'dir', size: 0, mode: '0755', modified: ago(int(10, 9000)) })
const text = (content: string): MockFile => ({ type: 'file', content, size: content.length, mode: '0644', modified: ago(int(10, 9000)) })
const blob = (size: number): MockFile => ({ type: 'file', size, mode: '0644', modified: ago(int(10, 90000)) })

const PROPERTIES = `#Minecraft server properties
allow-flight=false
difficulty=hard
enable-query=true
enforce-secure-profile=true
gamemode=survival
level-name=world
max-players=60
motd=\\u00A76Survival \\u00A77\\u2014 whitelist on
online-mode=true
pvp=true
query.port=25566
server-port=25565
simulation-distance=8
spawn-protection=16
view-distance=10
white-list=true
`
const PAPER = `# This is the global configuration file for Paper.
_version: 31
block-updates:
  disable-chorus-plant-updates: false
  disable-noteblock-updates: false
chunk-loading-basic:
  autoconfig-send-distance: true
  player-max-chunk-generate-rate: -1.0
  player-max-chunk-load-rate: 100.0
proxies:
  velocity:
    enabled: false
    online-mode: true
    secret: ''
`

export function makeFiles(templateId: string): Map<string, MockFile> {
  const entries: [string, MockFile][] = templateId.startsWith('minecraft')
    ? [
        ['/server.jar', blob(54_120_331)], ['/server.properties', text(PROPERTIES)], ['/eula.txt', text('eula=true\n')],
        ['/ops.json', text('[\n  {\n    "uuid": "0f7b7c2e-7b1e-4c43-9f0e-2f1a4d1a9b10",\n    "name": "Wira",\n    "level": 4,\n    "bypassesPlayerLimit": false\n  }\n]\n')],
        ['/whitelist.json', text('[]\n')], ['/bukkit.yml', text('settings:\n  allow-end: true\n  warn-on-overload: true\n')], ['/icon.png', blob(8_410)],
        ['/config', dir()], ['/config/paper-global.yml', text(PAPER)],
        ['/logs', dir()], ['/logs/latest.log', text('[00:00:01 INFO]: Starting minecraft server\n')], ['/logs/2026-12-27-1.log.gz', blob(181_200)],
        ['/plugins', dir()], ['/plugins/EssentialsX-2.22.0.jar', blob(3_120_044)], ['/plugins/LuckPerms-Bukkit-5.5.17.jar', blob(1_502_110)], ['/plugins/WorldEdit-7.3.17.jar', blob(6_992_004)],
        ['/plugins/Essentials', dir()], ['/plugins/Essentials/config.yml', text('ops-name-color: \'4\'\nnickname-prefix: \'~\'\nteleport-cooldown: 0\n')],
        ['/world', dir()], ['/world/level.dat', blob(4_310)], ['/world/region', dir()],
        ...Array.from({ length: 24 }, (_, i): [string, MockFile] => [`/world/region/r.${(i % 6) - 3}.${Math.floor(i / 6) - 2}.mca`, blob(int(400_000, 9_000_000))]),
      ]
    : [
        ['/start.sh', text('#!/bin/sh\nset -e\nexec ./server --port "$PORT"\n')], ['/server', blob(88_200_120)],
        ['/config.ini', text('[server]\nname = Gapura\nmax_players = 16\n\n[network]\ntickrate = 64\n')],
        ['/saves', dir()], ['/saves/autosave-1.sav', blob(21_004_000)], ['/saves/autosave-2.sav', blob(20_880_120)],
        ['/logs', dir()], ['/logs/server.log', text('started\n')],
      ]
  return new Map([['/', dir()], ...entries])
}

export const entry = (path: string, f: MockFile): FileEntry => ({
  name: path.split('/').pop()!, path, type: f.type, size: f.size, mode: f.mode, modified: f.modified,
  editable: f.type === 'file' && f.content !== undefined,
})

// ---------- the rest ----------

export const makeBackups = (size: number): Backup[] =>
  ([['Before 1.21.11 update', 2900, true, 'raka'], ['Nightly', 1900, false, 'schedule: Nightly backup'], ['Nightly', 460, false, 'schedule: Nightly backup']] as const).map(
    ([name, minutes, locked, by]) => ({
      id: newId(), name, state: 'ready', size_bytes: Math.round(size * 1024 * 1024 * (0.4 + int(0, 10) / 100)), sha256: Array.from({ length: 64 }, () => pick([...'0123456789abcdef'])).join(''),
      location: locked ? 's3' : 'node', locked, created_by: by, created_at: ago(minutes), completed_at: ago(minutes - 3),
    }),
  )

export const makeSchedules = (): Schedule[] => [
  { id: newId(), name: 'Nightly backup', cron: '0 4 * * *', timezone: 'Asia/Jakarta', enabled: true, only_online: false, steps: [{ action: 'command', payload: 'say Backup in one minute', delay_seconds: 0 }, { action: 'backup', payload: '7', delay_seconds: 60 }], next_run_at: ago(-540), last_run_at: ago(900), last_result: 'ok' },
  { id: newId(), name: 'Morning restart', cron: '30 5 * * 1', timezone: 'Asia/Jakarta', enabled: false, only_online: true, steps: [{ action: 'power', payload: 'restart', delay_seconds: 0 }], last_run_at: ago(8900), last_result: 'skipped' },
]

export const makeMembers = (): Member[] => [
  { user_id: 'u-sekar', username: 'sekar', email: 'sekar@example.com', permissions: ['console.read', 'console.write', 'power', 'backups.read', 'schedules.read', 'activity.read'], created_at: ago(120 * 1440) },
  { user_id: 'u-bima', username: 'bima', email: 'bima@example.com', permissions: ['console.read', 'files.read', 'activity.read'], created_at: ago(14 * 1440) },
]

export const webhooks: Webhook[] = [
  { id: 'w-1', name: 'Staff channel', url: 'https://discord.com/api/webhooks/118/…', format: 'discord', events: ['server.crash', 'server.install_failed', 'node.offline'], enabled: true, last_status: '204 No Content', last_sent_at: ago(23), created_at: ago(200 * 1440) },
  { id: 'w-3', name: 'Phone', url: '', format: 'telegram', chat_id: '-1002045512873', events: ['server.crash', 'server.install_failed', 'backup.failed', 'backup.restore_failed', 'node.offline'], enabled: true, last_status: '200 OK', last_sent_at: ago(23), created_at: ago(12 * 1440) },
  { id: 'w-2', name: 'Status page', url: 'https://status.gapura.example/hook', format: 'json', events: ['server.*', 'node.offline', 'node.online'], enabled: true, last_status: 'Failed: connection refused', last_sent_at: ago(16000), created_at: ago(90 * 1440) },
]

let sequence = 1000
export const record = (event: string, actor: string, minutes: number, server?: MockServer, data?: Record<string, unknown>): Activity => ({
  id: String(++sequence), event, actor_id: users.find((u) => u.username === actor)?.id, actor_name: actor,
  server_id: server?.detail.id, server_name: server?.detail.name, ip: users.some((u) => u.username === actor) ? '103.28.12.7' : undefined, data, at: ago(minutes),
})
export const at = (id: string) => servers.find((s) => s.detail.id === id)!
export const activity: Activity[] = [
  record('auth.login', 'raka', 9400, undefined, { method: 'password' }),
  record('server.create', 'raka', 9000, at('ficsit-1'), { template_id: 'satisfactory', node_id: 'n-sgp', owner_id: 'u-raka' }),
  record('member.add', 'raka', 8000, at('survival'), { user_id: 'u-bima', username: 'bima', permissions: ['console.read'] }),
  record('file.write', 'sekar', 2950, at('survival'), { path: '/server.properties' }),
  record('backup.create', 'raka', 2900, at('survival'), { backup_id: 'b1', name: 'Before 1.21.11 update' }),
  record('server.settings', 'raka', 400, at('kampung'), { changed: ['limits'], variables: ['VIEW_DISTANCE'] }),
  record('server.power', 'raka', 312, at('kampung'), { action: 'restart' }),
  record('schedule.run', 'schedule: Nightly backup', 460, at('survival'), { schedule_id: 's1', name: 'Nightly backup', result: 'ok' }),
  record('server.command', 'sekar', 55, at('survival'), { command: 'whitelist add Laras' }),
  record('server.power', 'raka', 6180, at('survival'), { action: 'start' }),
  record('server.settings', 'raka', 6190, at('survival'), { changed: ['limits', 'variables'], variables: ['MAX_PLAYERS', 'MOTD'] }),
  record('schedule.run', 'schedule: Morning restart', 8900, at('survival'), { schedule_id: 's2', name: 'Morning restart', result: 'error: step 1: Node "jakarta-1" is not connected.' }),
  record('backup.done', 'system', 2897, at('survival'), { backup_id: 'b1', name: 'Before 1.21.11 update', size_bytes: 7_940_000_000 }),
  record('backup.failed', 'system', 1890, at('survival'), { backup_id: 'b2', name: 'Nightly', error: 'There is not enough free space for the backup.' }),
  record('sftp.login', 'raka', 1465, at('survival'), { read_only: false }),
  ...['EssentialsX-2.22.0.jar', 'LuckPerms-Bukkit-5.5.17.jar', 'WorldEdit-7.3.17.jar', 'CoreProtect-23.1.jar', 'Chunky-1.4.40.jar'].map((name) =>
    record('file.write', 'raka', 1460, at('survival'), { path: `/plugins/${name}` }),
  ),
  record('file.rename', 'raka', 1458, at('survival'), { path: '/plugins/old', to: '/plugins/disabled' }),
  record('file.delete', 'raka', 1455, at('survival'), { paths: ['/logs/2026-12-20-1.log.gz', '/logs/2026-12-21-1.log.gz'] }),
  record('member.update', 'raka', 310, at('survival'), { user_id: 'u-sekar', username: 'sekar', permissions: ['console.read', 'console.write', 'power', 'backups.read', 'schedules.read', 'activity.read'] }),
  record('auth.login', 'sekar', 47, undefined, { method: 'totp' }),
  record('node.offline', 'system', 23, undefined, { node_id: 'n-lab', name: 'basement' }),
  record('server.crash', 'system', 12, at('palpagos')),
  record('server.wake', 'system', 205, at('sekar-smp'), { player: 'Ayu' }),
  record('server.sleep', 'system', 74, at('sekar-smp'), { minutes: 15 }),
  record('server.install_failed', 'system', 8, at('riverside'), { error: 'The install script ended with exit code 8.' }),
].sort((a, b) => (a.at < b.at ? 1 : -1))
