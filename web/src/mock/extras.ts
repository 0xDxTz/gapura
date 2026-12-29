/** Add-ons, databases and moves to another node, for the servers of the mock. */
import type * as T from '$lib/api'
import * as db from './data'
import { addActivity, type Runner } from './engine'
import type { Jar } from './files'
import { gameOf } from './minecraft'
import { record } from './past'
import { ago, int, newId, nowIso, pick } from './random'
import { accepted, admin, both, conflict, find, invalid, json, log, missing, need, Problem, server, type Handler } from './routes'

// ---------- add-ons ----------

interface Project {
  source: 'modrinth' | 'hangar'
  slug: string
  name: string
  summary: string
  author: string
  downloads: number
  /** "letter colour"; without one there is no icon. */
  icon?: string
  categories: string[]
  versions: string[]
  needs?: string[]
  /** Newer game versions this one has not caught up with. */
  behind?: boolean
}

const plugin = (slug: string, name: string, author: string, downloads: number, icon: string | undefined, summary: string, versions: string[], more: Partial<Project> = {}): Project => ({
  source: 'modrinth', slug, name, author, downloads, icon, summary, versions, categories: [], ...more,
})

const PLUGINS: Project[] = [
  plugin('luckperms', 'LuckPerms', 'lucko', 9_410_000, 'L #5a9bd4', 'A permissions plugin for Minecraft servers.', ['5.5.21', '5.5.17', '5.5.0'], { categories: ['management'] }),
  plugin('worldedit', 'WorldEdit', 'EngineHub', 14_200_000, 'W #c98b3a', 'A Minecraft map editor that runs in the game. Build, repair and shape land with brushes and selections.', ['7.3.17', '7.3.16'], { categories: ['utility'] }),
  plugin('essentialsx', 'EssentialsX', 'EssentialsX', 6_120_000, 'E #d15b47', 'Over 130 commands every server ends up needing: homes, warps, kits, economy and moderation.', ['2.22.0', '2.21.2'], { categories: ['economy', 'management'] }),
  plugin('viaversion', 'ViaVersion', 'ViaVersion', 11_800_000, 'V #4d9a68', 'Lets players with newer versions of the game join older servers.', ['5.6.0', '5.5.1'], { categories: ['utility'] }),
  plugin('viabackwards', 'ViaBackwards', 'ViaVersion', 7_300_000, 'B #7a6bc2', 'Lets players with older versions of the game join newer servers.', ['5.6.0', '5.5.1'], { categories: ['utility'], needs: ['viaversion'] }),
  plugin('chunky', 'Chunky', 'pop4959', 8_900_000, 'C #69a353', 'Pre-generates chunks, quickly and without the server lagging behind.', ['1.4.40'], { categories: ['worldgen', 'optimization'] }),
  plugin('coreprotect', 'CoreProtect', 'PlayPro', 3_450_000, 'C #3f7fb0', 'Logs who placed, broke and took what, and rolls it back.', ['23.1', '23.0'], { categories: ['management'] }),
  plugin('spark', 'spark', 'lucko', 5_640_000, 'S #e0a53a', 'A profiler that shows what makes a server lag.', ['1.10.142'], { categories: ['optimization'] }),
  plugin('bluemap', 'BlueMap', 'Blue', 2_870_000, 'M #3c8fd1', 'Renders your world as a map in 3D that you open in the browser.', ['5.13', '5.12'], { categories: ['utility'] }),
  plugin('simple-voice-chat', 'Simple Voice Chat', 'henkelmax', 21_500_000, 'V #38a3a5', 'Talk to players near you, louder the closer they are.', ['2.6.7', '2.6.6'], { categories: ['social'] }),
  plugin('tab-was-taken', 'TAB', 'NEZNAMY', 1_980_000, undefined, 'Shows what you want in the player list and above heads.', ['5.4.0'], { categories: ['decoration'] }),
  plugin('worldguard', 'WorldGuard', 'EngineHub', 4_760_000, 'G #b04f6f', 'Protects regions and sets rules for what may happen in them.', ['7.0.15'], { categories: ['management'], needs: ['worldedit'] }),
  plugin('grim', 'GrimAC', 'GrimAnticheat', 512_000, 'G #6d6d75', 'An anticheat that predicts what a player can do.', ['2.3.73'], { categories: ['management'], behind: true }),
  { ...plugin('Geyser', 'Geyser', 'GeyserMC', 3_900_000, 'G #57a9d9', 'Lets Bedrock players join a Java server.', ['2.9.2', '2.9.1']), source: 'hangar', categories: ['protocol'] },
  { ...plugin('PlaceholderAPI', 'PlaceholderAPI', 'HelpChat', 1_240_000, 'P #cf6da0', 'One place for the values other plugins want to show.', ['2.11.7']), source: 'hangar', categories: ['dev_tools'] },
]

const MODS: Project[] = [
  plugin('fabric-api', 'Fabric API', 'FabricMC', 98_000_000, 'F #c9b38a', 'What most Fabric mods build on.', ['0.140.2', '0.139.0'], { categories: ['library'] }),
  plugin('lithium', 'Lithium', 'CaffeineMC', 62_000_000, 'L #7d9fd6', 'Makes the game’s own logic faster without changing how it plays.', ['0.21.2', '0.21.1'], { categories: ['optimization'] }),
  plugin('ferrite-core', 'FerriteCore', 'malte0811', 51_000_000, 'F #9a6a4f', 'Uses less memory.', ['8.0.3'], { categories: ['optimization'] }),
  plugin('c2me-fabric', 'Concurrent Chunk Management Engine', 'ishland', 17_300_000, 'C #5f9f8f', 'Loads and generates chunks on several cores at once.', ['0.3.6-beta', '0.3.5'], { categories: ['optimization', 'worldgen'] }),
  plugin('carpet', 'Carpet', 'gnembon', 6_100_000, 'C #c76b5a', 'Shows and changes what happens inside the game.', ['1.4.193'], { categories: ['utility'] }),
  plugin('create-fabric', 'Create Fabric', 'Fabricators of Create', 9_800_000, 'C #b58a3e', 'Building and decoration with moving machines.', ['6.0.8'], { categories: ['technology'], needs: ['fabric-api'], behind: true }),
  plugin('distanthorizons', 'Distant Horizons', 'James_Seibel', 13_700_000, 'D #4c7fae', 'Shows land far beyond the render distance.', ['2.4.3-b'], { categories: ['optimization'], needs: ['fabric-api'] }),
]

const kindOf = (d: T.ServerDetail) => d.template.addons?.kind
const catalog = (r: Runner) => (kindOf(r.s.detail) === 'mod' ? MODS : PLUGINS)
const projectId = (p: Project) => `${p.source}-${p.slug.toLowerCase()}`

function icon({ icon: text }: Project): string | undefined {
  if (!text) return undefined
  const [letter, colour] = text.split(' ')
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 48 48"><rect width="48" height="48" fill="${colour}"/><path d="M0 48 48 0v48z" fill="#000" opacity=".14"/><text x="24" y="33" font-family="sans-serif" font-size="26" font-weight="800" fill="#fff" text-anchor="middle">${letter}</text></svg>`
  return `data:image/svg+xml,${encodeURIComponent(svg)}`
}
const page = (p: Project) => (p.source === 'hangar' ? `https://hangar.papermc.io/${p.author}/${p.slug}` : `https://modrinth.com/plugin/${p.slug}`)

const RELEASES = ['26.3', '26.2', '26.1', '1.21.11', '1.21.10', '1.21.9', '1.21.8', '1.21.7']
const sizeOf = (p: Project) => 420_000 + p.slug.length * 173_111
function versions(p: Project, d: T.ServerDetail): T.AddonVersion[] {
  return p.versions.map((version, i) => {
    const game_versions = p.behind ? RELEASES.slice(-2) : i ? RELEASES.slice(4) : RELEASES.slice(0, 6)
    return {
      id: `${p.slug}-${version}`, version, channel: /beta|-b$/.test(version) ? 'beta' : 'release',
      game_versions, compatible: game_versions.includes(gameOf(d)), size_bytes: sizeOf(p), published_at: ago(6000 + i * 52_000),
    }
  })
}

const made = (p: Project, version = p.versions[0]!, more: Partial<T.Addon> = {}, dir = 'plugins'): T.Addon => ({
  id: newId(), source: p.source, project_id: projectId(p), slug: p.slug, name: p.name, icon: icon(p), url: page(p), version_id: `${p.slug}-${version}`,
  version, file: `/${dir}/${p.name.replaceAll(' ', '')}-${version}.jar`, enabled: true, dependency: false, needed_by: [], missing: false, installed_at: nowIso(), ...more,
})

export function makeAddons(d: T.ServerDetail): T.Addon[] {
  const from = (list: Project[], slug: string, version?: string, more?: Partial<T.Addon>) =>
    made(list.find((p) => p.slug === slug)!, version, { installed_at: ago(int(9000, 90_000)), ...more }, kindOf(d) === 'mod' ? 'mods' : 'plugins')
  switch (d.id) {
    case 'kampung':
      return [from(MODS, 'fabric-api', '0.139.0'), from(MODS, 'lithium'), from(MODS, 'ferrite-core'), from(MODS, 'c2me-fabric', '0.3.5')]
    case 'survival':
      return [
        from(PLUGINS, 'luckperms', '5.5.17', { installed_at: ago(2 * 1440 + 305) }), from(PLUGINS, 'essentialsx'), from(PLUGINS, 'worldedit', undefined, { dependency: true }), from(PLUGINS, 'worldguard'),
        from(PLUGINS, 'coreprotect', '23.0'), from(PLUGINS, 'chunky'), from(PLUGINS, 'spark', undefined, { enabled: false }),
      ]
    case 'plots-2':
      return [from(PLUGINS, 'worldedit'), from(PLUGINS, 'luckperms')]
    case 'sekar-smp':
      return [from(PLUGINS, 'essentialsx', '2.21.2'), from(PLUGINS, 'simple-voice-chat')]
  }
  return []
}

const OFF = '.disabled'
/** Where the file of an add-on is now; the game does not load one that ends differently. */
const fileOf = (a: T.Addon) => a.file + (a.enabled ? '' : OFF)
export const jarsOf = (d: T.ServerDetail, addons: T.Addon[]): Jar[] => [
  ...addons.map((a): Jar => [fileOf(a), 420_000 + a.slug.length * 173_111, a.installed_at]),
  ...(d.id === 'survival' ? ([['/plugins/VillageTax.jar', 48_120, ago(41_300)], ['/plugins/JoinMessages-1.3.jar', 21_904, ago(77_040)]] as Jar[]) : []),
]
const putFile = (s: Runner, a: T.Addon, p: Project) => s.files.set(fileOf(a), { type: 'file', size: sizeOf(p), mode: '0644', modified: nowIso() })

function project(p: Project, s: Runner): T.AddonProject {
  return {
    source: p.source, id: projectId(p), slug: p.slug, name: p.name, summary: p.summary, author: p.author, downloads: p.downloads, icon: icon(p), url: page(p),
    categories: p.categories, updated_at: ago(6000 + p.name.length * 900), installed_id: s.addons.find((a) => a.project_id === projectId(p))?.id,
  }
}

function supported(s: Runner): T.Addons {
  const { addons } = s.s.detail.template
  if (!addons) throw conflict(both('This game has no add-ons the panel can install.', 'Game ini tidak punya add-on yang bisa dipasang panel.'))
  if (s.s.detail.state === 'unknown') throw new Problem(503, 'node_offline', `Node "${s.s.detail.node_name}" is not connected.`)
  return addons
}

function changed(s: Runner) {
  s.addonsAt = Date.now()
  s.tellAddons()
}

function install(s: Runner, p: Project, version: string | undefined, dependency = false): T.Addon[] {
  const fit = versions(p, s.s.detail).find((v) => (version ? v.id === version : v.compatible))
  if (!fit) throw conflict(`${p.name} has no version for Minecraft ${gameOf(s.s.detail)} on ${s.s.detail.template_name}.`)
  const old = s.addons.find((a) => a.project_id === projectId(p))
  const others = (p.needs ?? [])
    .map((slug) => catalog(s).find((x) => x.slug === slug)!)
    .filter((x) => !s.addons.some((a) => a.project_id === projectId(x)))
    .flatMap((x) => install(s, x, undefined, true))
  if (old && dependency) return []
  const addon = made(p, fit.version, old ? { id: old.id, enabled: old.enabled } : { dependency }, supported(s).dir)
  s.addons = [...s.addons.filter((a) => a !== old), addon]
  if (old) s.files.delete(fileOf(old))
  putFile(s, addon, p)
  return [addon, ...others]
}

// ---------- databases ----------

const hosts = (): T.Named[] => db.databaseHosts.map(({ id, name }) => ({ id, name }))
const password = () => Array.from({ length: 24 }, () => pick([...'abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789'])).join('')
const database = (d: T.ServerDetail, name: string, host: T.Named, at = nowIso()): T.Database => ({
  id: newId(), name: `s_${d.id.replace(/\W/g, '')}_${name}`, username: `u_${newId().slice(0, 10)}`, password: password(),
  host: db.databaseHosts.find((h) => h.id === host.id)?.public_host || 'db.gapura.example', port: 3306, host_id: host.id, host_name: host.name, created_at: at,
})
export const makeDatabases = (d: T.ServerDetail): T.Database[] =>
  d.id === 'survival' ? [database(d, 'luckperms', hosts()[0]!, ago(41_000)), database(d, 'coreprotect', hosts()[0]!, ago(15 * 1440))] : []

// ---------- moving to another node ----------

const moving = new Map<string, ReturnType<typeof setInterval>>()

function move(s: Runner, to: T.Node, ports: Record<string, number>) {
  const { detail } = s.s
  const steps = (['packing', 'copying', 'unpacking'] as const).flatMap((state) => [0, 20, 45, 70, 95].map((percent) => ({ state, percent })))
  const from = { name: detail.node_name }
  const base = { to_node_id: to.id, to_node_name: to.name, started_at: nowIso() }
  let at = 0
  const tick = () => {
    const step = steps[at++]
    if (step && (to.online || step.state !== 'copying')) {
      detail.transfer = { ...base, ...step }
      return s.tellTransfer()
    }
    clearInterval(moving.get(s.id))
    moving.delete(s.id)
    if (step) {
      detail.transfer = { ...base, state: 'failed', percent: -1, error: `Node "${to.name}" is not connected.` }
      addActivity(record('server.transfer_failed', 'system', 0, s.s, { to_node_id: to.id, to: to.name, error: detail.transfer.error }))
    } else {
      detail.transfer = undefined
      Object.assign(detail, { node_id: to.id, node_name: to.name, ports: detail.ports.map((p) => ({ ...p, port: ports[p.name] ?? p.port })) })
      detail.address = `${to.public_host}:${detail.ports[0]!.port}`
      addActivity(record('server.transfer_done', 'system', 0, s.s, { from: from.name, to: to.name, backups: s.backups.length }))
    }
    s.setBusy('')
    s.tellTransfer()
  }
  s.setBusy('transfer')
  tick()
  moving.set(s.id, setInterval(tick, 900))
}

// ---------- routes ----------

export const extraRoutes: Record<string, Handler> = {
  'GET /api/servers/:id/databases': (r): T.DatabaseList => {
    const s = server(r, 'databases.read')
    const owner = db.users.find((u) => u.id === s.s.detail.owner_id)!
    return {
      items: s.canWrite('databases.write') ? s.databases : s.databases.map(({ password: _, ...rest }) => rest),
      hosts: hosts(),
      remaining: owner.role === 'admin' ? -1 : Math.max(0, owner.quota.databases - s.databases.length),
    }
  },
  'POST /api/servers/:id/databases': (r) => {
    const s = server(r, 'databases.write')
    const { name = '', host_id } = r.body as T.CreateDatabaseRequest
    if (!/^[a-z0-9_]{1,16}$/.test(name)) throw invalid({ name: 'Use 1 to 16 lower-case letters, digits and underscores.' })
    const db1 = database(s.s.detail, name, hosts().find((h) => h.id === host_id) ?? hosts()[0]!)
    if (s.databases.some((d) => d.name === db1.name)) throw invalid({ name: 'This server already has a database of this name, or an old one is still being removed.' })
    s.databases = [...s.databases, db1]
    log('database.create', { database_id: db1.id, name: db1.name }, s)
    return json(201, db1)
  },
  'DELETE /api/servers/:id/databases/:did': (r) => {
    const s = server(r, 'databases.write')
    const target = find(s.databases, r.params.did!, 'Database')
    s.databases = s.databases.filter((d) => d !== target)
    log('database.delete', { database_id: target.id, name: target.name }, s)
  },
  'POST /api/servers/:id/databases/:did/password': (r) => {
    const s = server(r, 'databases.write')
    const target = Object.assign(find(s.databases, r.params.did!, 'Database'), { password: password() })
    log('database.password', { database_id: target.id, name: target.name }, s)
    return { ...target }
  },

  'GET /api/servers/:id/addons': (r): T.AddonList => {
    const s = server(r, 'files.read')
    const { addons } = s.s.detail.template
    if (!addons) return { supported: false, kind: '', game_version: '', sources: [], items: [], unmanaged: [], restart_needed: false }
    supported(s)
    const updates = r.query.get('updates') === '1'
    const known = new Set(s.addons.map(fileOf))
    const jar = (path: string) => new RegExp(`^/${addons.dir}/[^/]+\\.jar(\\.disabled)?$`).test(path)
    return {
      supported: true, kind: addons.kind, game_version: gameOf(s.s.detail), sources: addons.hangar ? ['modrinth', 'hangar'] : ['modrinth'],
      items: s.addons
        .map((a) => {
          const newest = versions(catalog(s).find((p) => projectId(p) === a.project_id)!, s.s.detail).find((v) => v.compatible)
          const needed_by = s.addons.filter((o) => catalog(s).find((p) => projectId(p) === o.project_id)?.needs?.some((slug) => a.slug === slug)).map((o) => o.name)
          return { ...a, needed_by, missing: !s.files.has(fileOf(a)), file: fileOf(a), update: updates && newest && newest.id !== a.version_id ? { version_id: newest.id, version: newest.version } : undefined }
        })
        .sort((a, b) => a.name.localeCompare(b.name)),
      restart_needed: s.s.detail.state === 'running' && s.addonsAt > s.s.since,
      unmanaged: [...s.files.keys()].filter((f) => jar(f) && !known.has(f)).map((f) => f.split('/').pop()!).sort(),
    }
  },
  'GET /api/servers/:id/addons/search': (r): T.Page<T.AddonProject> => {
    const s = server(r, 'files.read')
    supported(s)
    const q = (r.query.get('q') ?? '').toLowerCase()
    if (q === 'down') throw new Problem(503, 'internal', both('Modrinth does not answer right now. Try again in a few minutes.', 'Modrinth sedang tidak menjawab. Coba lagi beberapa menit lagi.'))
    const source = r.query.get('source')
    const sort = r.query.get('sort')
    const from = Number(r.query.get('cursor')) || 0
    const found = catalog(s)
      .filter((p) => p.source === (source || 'modrinth') && `${p.name} ${p.summary} ${p.author}`.toLowerCase().includes(q))
      .sort((a, b) => (sort === 'updated' ? a.name.length - b.name.length : b.downloads - a.downloads))
    return { items: found.slice(from, from + 10).map((p) => project(p, s)), next_cursor: found.length > from + 10 ? String(from + 10) : undefined }
  },
  'GET /api/servers/:id/addons/projects/:source/:pid': (r): T.AddonProjectDetail => {
    const s = server(r, 'files.read')
    const p = catalog(s).find((x) => projectId(x) === r.params.pid)
    if (!p) throw missing('Project')
    return { ...project(p, s), versions: versions(p, s.s.detail) }
  },
  'POST /api/servers/:id/addons': async (r) => {
    const s = server(r, 'files.write')
    supported(s)
    const { project_id, version_id } = r.body as T.InstallAddonRequest
    const p = catalog(s).find((x) => projectId(x) === project_id)
    if (!p) throw missing('Project')
    await new Promise((ok) => setTimeout(ok, 900))
    const items = install(s, p, version_id)
    changed(s)
    log('addon.install', { addon_id: items[0]!.id, name: p.name, version: items[0]!.version }, s)
    return json(201, { items, warnings: s.s.detail.state === 'running' ? ['Restart the server to load the change.'] : [] } satisfies T.AddonChange)
  },
  'PATCH /api/servers/:id/addons/:aid': async (r): Promise<T.AddonChange> => {
    const s = server(r, 'files.write')
    supported(s)
    const old = find(s.addons, r.params.aid!, 'Add-on')
    const { enabled, version_id } = r.body as T.UpdateAddonRequest
    let items: T.Addon[]
    if (version_id !== undefined) {
      await new Promise((ok) => setTimeout(ok, 700))
      items = install(s, catalog(s).find((p) => projectId(p) === old.project_id)!, version_id || undefined)
      log('addon.update', { addon_id: old.id, name: old.name, from: old.version, to: items[0]!.version }, s)
    } else {
      items = [{ ...old, enabled: enabled! }]
      s.addons = s.addons.map((a) => (a === old ? items[0]! : a))
      const file = s.files.get(fileOf(old))
      s.files.delete(fileOf(old))
      if (file) s.files.set(fileOf(items[0]!), file)
      log(enabled ? 'addon.enable' : 'addon.disable', { addon_id: old.id, name: old.name }, s)
    }
    changed(s)
    return { items, warnings: [] }
  },
  'DELETE /api/servers/:id/addons/:aid': (r) => {
    const s = server(r, 'files.write')
    supported(s)
    const target = find(s.addons, r.params.aid!, 'Add-on')
    s.addons = s.addons.filter((a) => a !== target)
    s.files.delete(fileOf(target))
    changed(s)
    log('addon.remove', { addon_id: target.id, name: target.name, version: target.version }, s)
  },

  'POST /api/servers/:id/transfer': (r) => {
    admin()
    const s = server(r)
    const { node_id, ports = {} } = r.body as T.TransferRequest
    need(node_id, 'node_id', 'This is required.')
    if (s.s.detail.state !== 'offline' && s.s.detail.state !== 'crashed') throw conflict('Stop the server before moving it.')
    const to = find(db.nodes, node_id, 'Node')
    log('server.transfer', { from: s.s.detail.node_name, to: to.name }, s)
    move(s, to, ports)
    return accepted()
  },
  'DELETE /api/servers/:id/transfer': (r) => {
    admin()
    const s = server(r)
    clearInterval(moving.get(s.id))
    moving.delete(s.id)
    const { transfer } = s.s.detail
    s.s.detail.transfer = undefined
    s.setBusy('')
    if (!transfer) return
    if (transfer.state === 'failed') return s.tellTransfer()
    log('server.transfer_cancel', { to_node_id: transfer.to_node_id, to: transfer.to_node_name }, s)
    s.tellTransfer({ ...transfer, state: 'cancelled' })
  },
}
