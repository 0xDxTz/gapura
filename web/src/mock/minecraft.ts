/** Java Edition: Paper with its plugins, Fabric with its mods, and the plain ones. */
import type { ServerDetail } from '$lib/api'
import { hash, int, pick } from './random'
import { ipOf, uuidOf } from './people'
import { CREATIVE, MINECRAFT, MODDED, talk } from './talk'
import { C, D, G, R, TIME, UPTIME, X, Y, type Beat, type Cast, type Voice } from './voice'

/** What "latest" gives today. */
const LATEST = '26.3'
export const gameOf = (d: ServerDetail) => (/^\d/.test(d.variables.VERSION ?? '') ? d.variables.VERSION! : LATEST)
export const buildOf = (version: string) => (version.startsWith('1.') ? 69 : 41)

type Flavour = 'paper' | 'fabric' | 'plain'
const flavourOf = (c: Cast): Flavour => (/paper|purpur/.test(c.detail.template_id) ? 'paper' : /fabric/.test(c.detail.template_id) ? 'fabric' : 'plain')
const versionOf = (c: Cast) => gameOf(c.detail)
const paperOf = (c: Cast) => `${c.detail.template_name} version ${versionOf(c)}-${buildOf(versionOf(c))}-main`
const info = (c: Cast, text: string) => (flavourOf(c) === 'paper' ? `[${TIME} INFO]: ${text}` : `[${TIME}] [Server thread/INFO]: ${text}`)
const warn = (c: Cast, text: string) => `${Y}${flavourOf(c) === 'paper' ? `[${TIME} WARN]` : `[${TIME}] [Server thread/WARN]`}: ${text}${X}`
const has = (c: Cast, plugin: string) => c.addons.some((a) => a.name === plugin)
const port = (c: Cast) => c.detail.ports[0]!.port

const PLACES = ['rumah', 'base', 'farm', 'gudang', 'nether', 'tambang', 'tower']
const WARPS = ['pasar', 'spawn', 'hub', 'arena', 'pelabuhan']
const DEATHS = ['was slain by Zombie', 'was shot by Skeleton', 'was blown up by Creeper', 'fell from a high place', 'tried to swim in lava', 'was slain by Enderman', 'drowned', 'hit the ground too hard', 'was pricked to death']
const ADVANCEMENTS = ['Acquire Hardware', 'Hot Stuff', 'Diamonds!', 'We Need to Go Deeper', 'Ice Bucket Challenge', 'Sniper Duel', 'Bullseye', 'Cover Me with Debris', 'Sweet Dreams', 'A Seedy Place', 'Star Trader', 'Take Aim', 'Hidden in the Depths', 'Local Brewery', 'Eye Spy', 'Best Friends Forever', 'Caves & Cliffs', 'Fishy Business', 'Enchanter']

/** What people type into the chat with a slash, by the plugins there are. */
function command(c: Cast, me: string): string {
  const other = pick(c.players.filter((p) => p !== me)) ?? me
  const all = ['/list']
  if (has(c, 'EssentialsX')) all.push(`/home ${pick(PLACES)}`, `/home ${pick(PLACES)}`, `/tpa ${other}`, '/tpaccept', `/warp ${pick(WARPS)}`, `/warp ${pick(WARPS)}`, '/back', '/balance', `/pay ${other} ${int(2, 40) * 25}`, `/sethome ${pick(PLACES)}`)
  if (has(c, 'CoreProtect')) all.push('/co inspect')
  if (has(c, 'WorldEdit') && c.detail.id !== 'survival') all.push('//wand', `//set ${pick(['stone_bricks', 'white_concrete', 'spruce_planks'])}`, '//copy', '//paste -a', '//undo', `//replace dirt ${pick(['moss_block', 'grass_block'])}`)
  return pick(all)
}

function live(c: Cast): Beat[] {
  if (!c.players.length) return []
  // Not always about the same few people.
  const recent: string[] = (c.memo.recent ??= [])
  const p = pick(c.players.filter((x) => !recent.includes(x)).concat(c.players.length < 5 ? c.players : []))
  recent.push(p)
  if (recent.length > Math.min(4, c.players.length - 1)) recent.shift()
  const roll = int(1, 100)
  if (roll <= 26) return talk(c, c.detail.variables.GAMEMODE === 'creative' ? CREATIVE : flavourOf(c) === 'fabric' ? MODDED : MINECRAFT, (who, text) => info(c, `<${who}> ${text}`))
  if (roll <= 66) return flavourOf(c) === 'paper' ? [[0, info(c, `${p} issued server command: ${command(c, p)}`)]] : feats(c, p)
  return feats(c, p)
}
/** What the game itself tells of somebody. */
function feats(c: Cast, p: string): Beat[] {
  if (c.detail.variables.GAMEMODE === 'creative') return []
  const roll = int(1, 100)
  if (roll <= 60) {
    const done: Set<string> = (c.memo.done ??= new Set())
    const name = pick(ADVANCEMENTS)
    if (done.has(p + name)) return []
    done.add(p + name)
    return [[0, info(c, `${p} has made the advancement ${G}[${name}]${X}`)]]
  }
  if (roll <= 92 || c.memo.slow) return [[0, info(c, `${p} ${pick(DEATHS)}`)]]
  c.memo.slow = true // once is life, twice is a problem
  const ms = int(2010, 2990)
  return [[0, warn(c, `Can't keep up! Is the server overloaded? Running ${ms}ms or ${Math.floor(ms / 50)} ticks behind`)]]
}

const join = (c: Cast, p: string): Beat[] => [
  [0, info(c, `UUID of player ${p} is ${uuidOf(p)}`)],
  [0.7, info(c, `${p}[/${ipOf(p)}:${int(40000, 60000)}] logged in with entity id ${int(200, 99999)} at (${flavourOf(c) === 'paper' ? '[world]' : ''}${int(-900, 900)}.5, ${int(63, 92)}.0, ${int(-900, 900)}.5)`)],
  [0, info(c, `${Y}${p} joined the game${X}`)],
]
const leave = (c: Cast, p: string, why = 'Disconnected'): Beat[] => [
  [0, info(c, `${p} lost connection: ${why}`)],
  [0, info(c, `${Y}${p} left the game${X}`)],
]

function boot(c: Cast): string[] {
  const version = versionOf(c)
  const java = c.detail.variables.JAVA_VERSION || '25'
  const patch = { '25': '25.0.1+8', '21': '21.0.9+10', '17': '17.0.17+10' }[java] ?? `${java}.0`
  const mode = (c.detail.variables.GAMEMODE || 'survival').toUpperCase()
  const paper = flavourOf(c) === 'paper'
  const start = [
    info(c, `Starting minecraft server version ${version}`),
    info(c, 'Loading properties'),
    ...(paper ? [info(c, `This server is running ${paperOf(c)}`)] : []),
    info(c, `Default game type: ${mode}`),
    info(c, 'Generating keypair'),
    info(c, `Starting Minecraft server on *:${port(c)}`),
    ...(paper ? [info(c, 'Using epoll channel type')] : []),
  ]
  const world = [
    info(c, 'Preparing level "world"'),
    info(c, 'Preparing spawn area: 0%'),
    info(c, 'Preparing spawn area: 58%'),
    info(c, 'Preparing spawn area: 100%'),
    info(c, `Done (${G}${UPTIME}s${X})! For help, type "help"`),
  ]
  if (paper) {
    return [
      'Starting org.bukkit.craftbukkit.Main',
      `[bootstrap] Running Java ${java} (OpenJDK 64-Bit Server VM ${patch}-LTS; Eclipse Adoptium Temurin-${patch}) on Linux`,
      `[bootstrap] Loading ${paperOf(c).replace('version ', '')} for Minecraft ${version}`,
      info(c, '[PluginInitializerManager] Initializing plugins...'),
      info(c, `[PluginInitializerManager] Initialized ${c.addons.length} plugins`),
      ...(c.addons.length ? [info(c, `[PluginInitializerManager] Bukkit plugins (${c.addons.length}):`), info(c, ` - ${c.addons.map((a) => `${G}${a.name} (${a.version})${X}`).join(', ')}`)] : []),
      ...start,
      ...c.addons.map((a) => info(c, `[${a.name}] Loading server plugin ${a.name} v${a.version}`)),
      ...(has(c, 'LuckPerms') ? [info(c, `${C}        __    ${X}`), info(c, `${C}  |    |__)   ${G}LuckPerms${X} ${C}v${c.addons.find((a) => a.name === 'LuckPerms')!.version}${X}`), info(c, `${C}  |___ |      ${D}Running on Bukkit - Paper${X}`)] : []),
      ...world.slice(0, 1),
      ...c.addons.map((a) => info(c, `[${a.name}] Enabling ${a.name} v${a.version}`)),
      ...world.slice(1),
    ]
  }
  const main = (text: string) => `[${TIME}] [main/INFO]: ${text}`
  return [
    ...(flavourOf(c) === 'fabric'
      ? [main(`Loading Minecraft ${version} with Fabric Loader 0.18.2`), main(`Loading ${c.addons.length + 3} mods:`), ...[['fabricloader', '0.18.2'], ['java', java], ['minecraft', version]].map(([n, v]) => `\t- ${n} ${v}`), ...c.addons.map((a) => `\t- ${a.name.toLowerCase().replaceAll(' ', '-')} ${a.version}`)]
      : [main('Environment: Environment[sessionHost=https://sessionserver.mojang.com, name=PROD]')]),
    ...start,
    ...world,
  ]
}

// ---------- commands ----------

const text = (c: Cast, path: string) => c.files.get(path)?.content ?? ''
const put = (c: Cast, path: string, content: string) => c.files.set(path, { type: 'file', mode: '0644', ...c.files.get(path), content, size: content.length, modified: new Date().toISOString() })
const names = (c: Cast, path: string): string[] => {
  try {
    return (JSON.parse(text(c, path) || '[]') as { name: string }[]).map((x) => x.name)
  } catch {
    return []
  }
}
const list = (c: Cast, path: string, all: string[], more: object = {}) => put(c, path, `${JSON.stringify(all.map((name) => ({ uuid: uuidOf(name), name, ...more })), null, 2)}\n`)
const same = (a: string) => (b: string) => a.toLowerCase() === b.toLowerCase()
const OP = { level: 4, bypassesPlayerLimit: false }
const TIMES: Record<string, number> = { day: 1000, noon: 6000, night: 13000, midnight: 18000 }
const title = (word: string) => word.charAt(0).toUpperCase() + word.slice(1).toLowerCase()

function answer(c: Cast, typed: string): string[] {
  const [name = '', ...args] = typed.trim().replace(/^\//, '').split(/\s+/)
  const [a = '', b = ''] = args
  const online = (who: string) => c.players.find(same(who))
  const nobody = [`${R}No player was found${X}`]
  const unknown = [`${R}Unknown or incomplete command. See below for error${X}`, `${R}${typed}<--[HERE]${X}`]
  const properties = text(c, '/server.properties')
  const property = (key: string, to: string) => put(c, '/server.properties', properties.replace(new RegExp(`^${key}=.*$`, 'm'), `${key}=${to}`))

  switch (name.toLowerCase()) {
    case 'list':
      return [`There are ${G}${c.players.length}${X} of a max of ${G}${c.max}${X} players online: ${c.players.join(', ')}`]
    case 'help':
    case '?':
      return [
        `${Y}--------- ${X}Help: Index ${Y}--------------------${X}`,
        ...['ban: Bans a player', 'difficulty: Shows or sets the difficulty', 'gamemode: Sets the game mode of a player', 'give: Gives an item to a player', 'kick: Removes a player', 'list: Shows who is online', 'op: Makes a player an operator', 'save-all: Saves the server to disk', 'say: Broadcasts a message', 'stop: Stops the server', 'time: Shows or sets the time', 'weather: Sets the weather', 'whitelist: Manages the whitelist'].map((l) => `${Y}/${l.replace(':', `:${X}`)}`),
        ...(flavourOf(c) === 'paper' ? [`${Y}/plugins:${X} Lists the plugins`, `${Y}/tps:${X} Shows how well the server keeps up`] : []),
      ]
    case 'say':
      return args.length ? [`[Server] ${args.join(' ')}`] : unknown
    case 'me':
      return [`* Server ${args.join(' ')}`]
    case 'msg':
    case 'tell':
    case 'w':
      return online(a) ? [`${D}You whisper to ${online(a)}: ${args.slice(1).join(' ')}${X}`] : nobody
    case 'save-all':
      return ['Saving the game (this may take a moment!)', 'Saved the game']
    case 'save-off':
      return ['Automatic saving is now disabled']
    case 'save-on':
      return ['Automatic saving is now enabled']
    case 'whitelist': {
      const all = names(c, '/whitelist.json')
      const known = all.find(same(b))
      if (a === 'list') return [all.length ? `There are ${all.length} whitelisted player(s): ${all.join(', ')}` : 'There are no whitelisted players']
      if (a === 'reload') return ['Reloaded the whitelist']
      if (a === 'on' || a === 'off') {
        const is = /^white-list=true$/m.test(properties)
        if (is === (a === 'on')) return [`${R}Whitelist is already turned ${a}${X}`]
        property('white-list', String(a === 'on'))
        return [`Whitelist is now turned ${a}`]
      }
      if (a === 'add' && b) {
        if (known) return [`${R}Player is already whitelisted${X}`]
        list(c, '/whitelist.json', [...all, b])
        return [`Added ${b} to the whitelist`]
      }
      if (a === 'remove' && b) {
        if (!known) return [`${R}Player is not whitelisted${X}`]
        list(c, '/whitelist.json', all.filter((n) => n !== known))
        return [`Removed ${known} from the whitelist`]
      }
      return unknown
    }
    case 'op':
    case 'deop': {
      if (!a) return unknown
      const all = names(c, '/ops.json')
      const known = all.find(same(a))
      if (name === 'op') {
        if (known) return [`${R}Nothing changed. The player already is an operator${X}`]
        list(c, '/ops.json', [...all, a], OP)
        return [`Made ${online(a) ?? a} a server operator`]
      }
      if (!known) return [`${R}Nothing changed. The player is not an operator${X}`]
      list(c, '/ops.json', all.filter((n) => n !== known), OP)
      return [`Made ${known} no longer a server operator`]
    }
    case 'kick':
    case 'ban': {
      if (!a) return unknown
      const who = online(a)
      if (!who && name === 'kick') return nobody
      const why = args.slice(1).join(' ') || (name === 'kick' ? 'Kicked by an operator' : 'Banned by an operator')
      if (name === 'ban') list(c, '/banned-players.json', [...names(c, '/banned-players.json'), who ?? a])
      if (who) c.leave(who)
      return [...(who ? leave(c, who, name === 'kick' ? why : 'You are banned from this server').map(([, line]) => line) : []), `${name === 'kick' ? 'Kicked' : 'Banned'} ${who ?? a}: ${why}`]
    }
    case 'pardon': {
      const all = names(c, '/banned-players.json')
      const known = all.find(same(a))
      if (!known) return [`${R}Nothing changed. The player isn't banned${X}`]
      list(c, '/banned-players.json', all.filter((n) => n !== known))
      return [`Unbanned ${known}`]
    }
    case 'banlist': {
      const all = names(c, '/banned-players.json')
      return all.length ? [`There are ${all.length} ban(s):`, ...all.map((n) => `${n} was banned by Server`)] : ['There are no bans']
    }
    case 'gamemode':
      if (!/^(survival|creative|adventure|spectator)$/.test(a)) return unknown
      return online(b) ? [`Set ${online(b)}'s game mode to ${title(a)} Mode`] : nobody
    case 'difficulty':
      if (!a) return [`The difficulty is ${title(/^difficulty=(\w+)$/m.exec(properties)?.[1] ?? 'normal')}`]
      if (!/^(peaceful|easy|normal|hard)$/.test(a)) return unknown
      property('difficulty', a)
      return [`The difficulty has been set to ${title(a)}`]
    case 'time':
      if (a === 'query') return [`The time is ${int(1000, 23000)}`]
      if (a === 'set' && (b in TIMES || /^\d+$/.test(b))) return [`Set the time to ${TIMES[b] ?? b}`]
      return unknown
    case 'weather':
      return a === 'clear' ? ['Set the weather to clear'] : a === 'rain' ? ['Set the weather to rain'] : a === 'thunder' ? ['Set the weather to rain & thunder'] : unknown
    case 'gamerule':
      if (!a) return unknown
      return [b ? `Gamerule ${a} is now set to: ${b}` : `Gamerule ${a} is currently set to: ${/keepInventory/i.test(a) ? 'false' : 'true'}`]
    case 'give':
      return online(a) && b ? [`Gave ${args[2] ?? 1} [${b.replace('minecraft:', '').split('_').map(title).join(' ')}] to ${online(a)}`] : online(a) ? unknown : nobody
    case 'tp':
    case 'teleport':
      return !online(a) ? nobody : args.length === 2 && online(b) ? [`Teleported ${online(a)} to ${online(b)}`] : args.length === 4 ? [`Teleported ${online(a)} to ${args.slice(1).join(', ')}`] : nobody
    case 'seed':
      return [`Seed: [${G}${hash(c.detail.id)}${hash(c.detail.name) % 1_000_000_000}${X}]`]
    case 'xp':
    case 'effect':
    case 'title':
    case 'clear':
      return online(args.find((x) => online(x)) ?? '') ? [`Applied to ${online(args.find((x) => online(x))!)}`] : nobody
  }
  if (flavourOf(c) === 'paper') {
    switch (name.toLowerCase()) {
      case 'tps':
        return [`${Y}TPS from last 1m, 5m, 15m:${X} ${G}20.0${X}, ${G}19.98${X}, ${G}19.99${X}`]
      case 'mspt':
        return [`${Y}Server tick times (avg/min/max) from last 5s, 10s, 1m:${X}`, `${G}14.2${X}/9.8/31.5, ${G}13.9${X}/9.4/33.0, ${G}14.6${X}/9.1/48.7`]
      case 'plugins':
      case 'pl':
        return [`Server Plugins (${c.addons.length}):`, `Bukkit Plugins:`, ` - ${c.addons.map((p) => `${G}${p.name}${X}`).join(', ')}`]
      case 'version':
      case 'ver':
      case 'about': {
        const found = c.addons.find((p) => same(p.name)(a))
        return a ? [found ? `${G}${found.name}${X} version ${G}${found.version}${X}` : 'This server is not running any plugin by that name.'] : [`This server is running ${paperOf(c)}`]
      }
      case 'reload':
        return [`${R}Please restart the server instead. Reloading plugins while people play causes problems.${X}`]
      case 'lp':
        if (has(c, 'LuckPerms')) return [`[LP] Running LuckPerms v${c.addons.find((p) => p.name === 'LuckPerms')!.version}.`, '[LP] Use /lp help to view available commands.']
        break
      case 'co':
        if (has(c, 'CoreProtect')) return [`CoreProtect - Type "/co help" for the list of commands.`]
        break
      case 'warp':
      case 'warps':
        if (has(c, 'EssentialsX')) return [`Warps: ${WARPS.join(', ')}`]
        break
      case 'broadcast':
        if (has(c, 'EssentialsX')) return [`[Broadcast] ${args.join(' ')}`]
        break
    }
  }
  return unknown
}

export const minecraft: Voice = {
  pace: 26,
  boot,
  live,
  join,
  leave,
  reply: (c, typed) => answer(c, typed).map((line) => (line.startsWith('[\uE000') || line.startsWith(`${Y}[\uE000`) ? line : info(c, line))),
  stop: (c) => [
    info(c, 'Stopping the server'),
    info(c, 'Stopping server'),
    info(c, 'Saving players'),
    ...c.players.flatMap((p) => leave(c, p, 'Server closed').map(([, line]) => line)),
    info(c, 'Saving worlds'),
    ...['overworld', 'the_nether', 'the_end'].map((w) => info(c, `Saving chunks for level 'ServerLevel[world]'/minecraft:${w}`)),
    info(c, 'ThreadedAnvilChunkStorage: All dimensions are saved'),
  ],
}
