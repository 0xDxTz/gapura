/** The files a server of each game starts with. */
import type { FileEntry, ServerDetail } from '$lib/api'
import { gameOf } from './minecraft'
import { uuidOf } from './people'
import { ago, hash, int } from './random'

/** Path -> file. Directories are entries of their own; content is text or a size. */
export interface MockFile {
  type: 'file' | 'dir'
  content?: string
  /** What the console says is in here. */
  live?: boolean
  size: number
  mode: string
  modified: string
}
const dir = (minutes = int(10, 9000)): MockFile => ({ type: 'dir', size: 0, mode: '0755', modified: ago(minutes) })
const text = (content: string, minutes = int(3000, 60_000)): MockFile => ({ type: 'file', content, size: new Blob([content]).size, mode: '0644', modified: ago(minutes) })
const blob = (size: number, minutes = int(3000, 90_000)): MockFile => ({ type: 'file', size, mode: '0644', modified: ago(minutes) })
const live = (): MockFile => ({ type: 'file', live: true, size: 0, mode: '0644', modified: ago(0) })
/** 2026-12-27, so many days before today. */
const day = (back: number) => {
  const d = new Date(Date.now() - back * 864e5)
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`
}

type Files = [string, MockFile][]
/** A plugin or mod: its path, its size and since when it is there. */
export type Jar = [path: string, bytes: number, installed: string]
const json = (value: unknown) => `${JSON.stringify(value, null, 2)}\n`

const PAPER = `# This is the global configuration file for Paper.
# As you can see, there's a lot to configure. Some options may impact gameplay, so use
# with caution, and make sure you know what each option does before configuring.

_version: 31
block-updates:
  disable-chorus-plant-updates: false
  disable-mushroom-block-updates: false
  disable-noteblock-updates: false
  disable-tripwire-updates: false
chunk-loading-advanced:
  auto-config-send-distance: true
  player-max-concurrent-chunk-generates: 0
  player-max-concurrent-chunk-loads: 0
chunk-loading-basic:
  player-max-chunk-generate-rate: -1.0
  player-max-chunk-load-rate: 100.0
  player-max-chunk-send-rate: 75.0
commands:
  ride-command-allow-player-as-vehicle: false
  suggest-player-names-when-null-tab-completions: true
console:
  enable-brigadier-completions: true
  enable-brigadier-highlighting: true
  has-all-permissions: false
item-validation:
  book:
    author: 8192
    page: 16384
    title: 8192
proxies:
  bungee-cord:
    online-mode: true
  proxy-protocol: false
  velocity:
    enabled: false
    online-mode: true
    secret: ''
spam-limiter:
  incoming-packet-threshold: 300
timings:
  enabled: false
watchdog:
  early-warning-delay: 10000
  early-warning-every: 5000
`
const ESSENTIALS = `############################################################
# +------------------------------------------------------+ #
# |                       Notes                          | #
# +------------------------------------------------------+ #
############################################################

ops-name-color: '4'
nickname-prefix: '~'
max-nick-length: 15
change-displayname: true

# How long, in seconds, between uses of a teleport.
teleport-cooldown: 0
# How long to stand still before a teleport. Zero: at once.
teleport-delay: 3
teleport-invulnerability: 4

sethome-multiple:
  default: 3
  member: 5
  staff: 10

starting-balance: 500
currency-symbol: 'Rp'
max-money: 10000000000000

chat:
  radius: 0
  format: '<{DISPLAYNAME}> {MESSAGE}'
newbies:
  announce-format: '&dSelamat datang, {DISPLAYNAME}!'
  kit: tools
`
const LUCKPERMS = `# The name of the server, used for server specific permissions.
server: survival

# How the plugin should store data
storage-method: mysql
data:
  address: db.gapura.example:3306
  database: s_survival_luckperms
  username: u_survival_lp
  password: '********'
  pool-settings:
    maximum-pool-size: 10
    minimum-idle: 10
    maximum-lifetime: 1800000
primary-group-calculation: parents-by-weight
log-notify: true
`

const minecraft = (d: ServerDetail, players: string[], jars: Jar[]): Files => {
  const v = d.variables
  const survival = d.id === 'survival'
  const known = players.slice(0, 18)
  const folder = d.template.addons?.dir
  const world: Files = [
    ['/world', dir(2)], ['/world/level.dat', blob(4_310, 4)], ['/world/level.dat_old', blob(4_302, 9)], ['/world/session.lock', blob(3, 6100)],
    ['/world/region', dir(3)], ...Array.from({ length: 24 }, (_, i): [string, MockFile] => [`/world/region/r.${(i % 6) - 3}.${Math.floor(i / 6) - 2}.mca`, blob(int(400_000, 9_000_000), int(3, 4000))]),
    ['/world/playerdata', dir(4)], ...known.map((p): [string, MockFile] => [`/world/playerdata/${uuidOf(p)}.dat`, blob(int(4_000, 22_000), int(4, 9000))]),
    ['/world_nether', dir(12)], ['/world_nether/DIM-1', dir(12)], ['/world_the_end', dir(2100)], ['/world_the_end/DIM1', dir(2100)],
  ]
  return [
    ['/server.jar', blob(54_120_331, 24_000)], ['/eula.txt', text('#By changing the setting below to TRUE you are indicating your agreement to our EULA (https://aka.ms/MinecraftEULA).\neula=true\n')],
    ['/.game-version', text(`${gameOf(d)}\n`, 24_000)],
    ['/server.properties', text(`#Minecraft server properties
allow-flight=false
broadcast-console-to-ops=true
difficulty=${v.DIFFICULTY || 'easy'}
enable-command-block=false
enable-query=false
enable-rcon=false
enforce-secure-profile=true
entity-broadcast-range-percentage=100
gamemode=${v.GAMEMODE || 'survival'}
generate-structures=true
hardcore=false
level-name=world
level-type=minecraft\\:normal
max-players=${v.MAX_PLAYERS || 20}
max-tick-time=60000
motd=${v.MOTD || 'A Minecraft Server'}
network-compression-threshold=256
online-mode=${v.ONLINE_MODE || 'true'}
player-idle-timeout=0
pvp=true
server-ip=
server-port=${d.ports[0]!.port}
simulation-distance=8
spawn-protection=16
sync-chunk-writes=true
view-distance=10
white-list=${v.WHITELIST || 'false'}
`, 6190)],
    ['/ops.json', text(json(known.slice(0, 2).map((name) => ({ uuid: uuidOf(name), name, level: 4, bypassesPlayerLimit: false }))))],
    ['/whitelist.json', text(json(survival ? players.map((name) => ({ uuid: uuidOf(name), name })) : []), 55)],
    ['/banned-players.json', text('[]\n')], ['/banned-ips.json', text('[]\n')],
    ['/usercache.json', text(json(known.map((name) => ({ name, uuid: uuidOf(name), expiresOn: `${day(-30)} 12:00:00 +0700` }))), 6)],
    ...(survival ? ([['/server-icon.png', blob(8_410)]] as Files) : []),
    ['/logs', dir(1)], ['/logs/latest.log', live()], ...[1, 2, 3, 4, 5].map((n): [string, MockFile] => [`/logs/${day(n)}-1.log.gz`, blob(int(90_000, 260_000), n * 1440)]),
    ...world,
    ...(folder ? ([[`/${folder}`, dir(900)], ...jars.map(([name, size, modified]): [string, MockFile] => [name, { ...blob(size), modified }])] as Files) : []),
    ...(d.template_id === 'minecraft-paper' ? ([['/bukkit.yml', text('settings:\n  allow-end: true\n  warn-on-overload: true\n  permissions-file: permissions.yml\n  update-folder: update\n  shutdown-message: Server closed\nspawn-limits:\n  monsters: 70\n  animals: 10\n  water-animals: 5\n  ambient: 15\n')], ['/spigot.yml', text('world-settings:\n  default:\n    mob-spawn-range: 8\n    entity-activation-range:\n      animals: 32\n      monsters: 32\n    merge-radius:\n      item: 2.5\n      exp: 3.0\n')], ['/config', dir()], ['/config/paper-global.yml', text(PAPER)], ['/config/paper-world-defaults.yml', text('_version: 31\nchunks:\n  auto-save-interval: default\n  delay-chunk-unloads-by: 10s\nentities:\n  spawning:\n    per-player-mob-spawns: true\n')]] as Files) : []),
    ...(survival ? ([['/plugins/Essentials', dir()], ['/plugins/Essentials/config.yml', text(ESSENTIALS, 8000)], ['/plugins/Essentials/warps', dir()], ...['pasar', 'spawn', 'hub', 'arena', 'pelabuhan'].map((w): [string, MockFile] => [`/plugins/Essentials/warps/${w}.yml`, text(`world: world\nx: ${(hash(w) % 1200) - 600}.5\ny: 71.0\nz: ${(hash(`${w}z`) % 1200) - 600}.5\nyaw: 90.0\npitch: 0.0\nname: ${w}\n`)]), ['/plugins/LuckPerms', dir()], ['/plugins/LuckPerms/config.yml', text(LUCKPERMS, 41_000)], ['/plugins/WorldGuard', dir()], ['/plugins/WorldGuard/config.yml', text('regions:\n  enable: true\n  invincibility-removes-mobs: false\n  max-claim-volume: 30000\nprotection:\n  item-durability: true\nfire:\n  disable-lava-fire-spread: true\n')], ['/plugins/CoreProtect', dir()], ['/plugins/CoreProtect/config.yml', text('use-mysql: true\ntable-prefix: co_\ndefault-radius: 10\nmax-radius: 100\nrollback-items: true\nrollback-entities: true\n')]] as Files) : []),
    ...(d.template_id === 'minecraft-fabric' ? ([['/fabric-server.jar', blob(187_212)], ['/config', dir()], ['/config/lithium.properties', text('# This file is for Lithium. Every option is on unless it says otherwise here.\n')], ['/config/ferritecore.mixin.properties', text('replaceNeighborLookup = true\nreplacePropertyMap = true\ncacheMultipartPredicates = true\n')]] as Files) : []),
  ]
}

const STEAM: Files = [['/steamapps', dir()], ['/.steam', dir()], ['/steamapps/libraryfolders.vdf', text('"libraryfolders"\n{\n}\n')]]
const games: Record<string, (d: ServerDetail) => Files> = {
  valheim: (d) => [
    ['/valheim_server.x86_64', blob(14_760)], ['/valheim_server_Data', dir()], ['/UnityPlayer.so', blob(31_204_112)], ['/start_server.sh', text('#!/bin/bash\n# The panel starts the server with its own command, see Settings.\n')],
    ['/saves', dir(9)], ['/saves/adminlist.txt', text('// List admin players ID  ONE per line\n')], ['/saves/bannedlist.txt', text('// List banned players ID  ONE per line\n')], ['/saves/permittedlist.txt', text('// List permitted players ID  ONE per line\n')],
    ['/saves/worlds_local', dir(9)], [`/saves/worlds_local/${d.variables.WORLD_NAME}.db`, blob(48_310_022, 9)], [`/saves/worlds_local/${d.variables.WORLD_NAME}.fwl`, blob(62, 9)],
    ...[2, 14, 26, 38].map((h): [string, MockFile] => [`/saves/worlds_local/${d.variables.WORLD_NAME}_backup_auto-${day(h / 24).replaceAll('-', '')}${String(h).padStart(2, '0')}0000.db`, blob(48_000_000 - h * 40_100, h * 60)]),
    ...STEAM,
  ],
  rust: () => [
    ['/RustDedicated', blob(14_904)], ['/RustDedicated_Data', dir()], ['/random-seed.txt', text('918233\n')], ['/server', dir()], ['/server/main', dir(5)], ['/server/main/cfg', dir()],
    ['/server/main/cfg/serverauto.cfg', text('ai.think "True"\nbradley.enabled "True"\nserver.maxplayers "100"\nserver.saveinterval "600"\nserver.stability "True"\n')], ['/server/main/cfg/users.cfg', text('ownerid 76561201960265729 "raka" "owner"\n')],
    ['/server/main/proceduralmap.3500.918233.279.map', blob(41_220_112)], ['/server/main/proceduralmap.3500.918233.279.sav', blob(88_410_233, 5)], ['/server/main/player.blueprints.8.db', blob(12_304_384, 5)], ...STEAM,
  ],
  'counter-strike-2': () => [['/game', dir()], ['/game/bin', dir()], ['/game/csgo', dir()], ['/game/csgo/cfg', dir()], ['/game/csgo/cfg/server.cfg', text('sv_cheats 0\nsv_lan 0\nmp_friendlyfire 1\nmp_freezetime 4\nmp_round_restart_delay 4\nlog on\n')], ['/game/csgo/cfg/gamemode_competitive_server.cfg', text('mp_maxrounds 24\nmp_overtime_enable 1\nmp_roundtime_defuse 1.92\n')], ['/game/csgo/maps', dir()], ...STEAM],
  factorio: (d) => [
    ['/bin', dir()], ['/data', dir()], ['/mods', dir()], ['/mods/mod-list.json', text(json({ mods: [{ name: 'base', enabled: true }, { name: 'space-age', enabled: false }] }))],
    ['/saves', dir(6)], ['/saves/world.zip', blob(214_938_112, 1900)], ...[1, 2, 3, 4, 5].map((n): [string, MockFile] => [`/saves/_autosave${n}.zip`, blob(214_000_000 + n * 91_003, 6 + (5 - n) * 10)]),
    ['/server-settings.json', text(json({ name: d.name, description: 'Pabrik harus tumbuh.', max_players: Number(d.variables.MAX_PLAYERS) || 0, visibility: { public: false, lan: false }, autosave_interval: 10, autosave_slots: 5, auto_pause: true }))],
  ],
  palworld: () => [['/PalServer.sh', text('#!/bin/sh\nexec ./Pal/Binaries/Linux/PalServer-Linux-Shipping Pal "$@"\n')], ['/Pal', dir()], ['/Pal/Saved', dir(12)], ['/Pal/Saved/Config', dir()], ['/Pal/Saved/Config/LinuxServer', dir()], ['/Pal/Saved/Config/LinuxServer/PalWorldSettings.ini', text('[/Script/Pal.PalGameWorldSettings]\nOptionSettings=(Difficulty=None,DayTimeSpeedRate=1.000000,NightTimeSpeedRate=1.000000,ExpRate=1.500000,ServerName="Palpagos",ServerPlayerMaxNum=32,bIsPvP=False)\n')], ['/Pal/Saved/SaveGames', dir(12)], ...STEAM],
  terraria: (d) => [['/server', dir()], ['/server/TerrariaServer.bin.x86_64', blob(3_120_884)], ['/serverconfig.txt', text(`port=${d.ports[0]!.port}\nmaxplayers=${d.variables.MAX_PLAYERS}\nmotd=${d.variables.MOTD}\nworld=../worlds/${d.variables.WORLD_NAME}.wld\nworldname=${d.variables.WORLD_NAME}\nautocreate=2\ndifficulty=3\nsecure=1\nupnp=0\n`)], ['/worlds', dir(8)], [`/worlds/${d.variables.WORLD_NAME}.wld`, blob(9_204_113, 8)], [`/worlds/${d.variables.WORLD_NAME}.wld.bak`, blob(9_201_440, 18)]],
  'minecraft-bedrock': (d) => [['/bedrock_server', blob(198_330_112)], ['/server.properties', text(`server-name=${d.name}\ngamemode=survival\ndifficulty=easy\nallow-cheats=false\nmax-players=${d.variables.MAX_PLAYERS}\nonline-mode=true\nallow-list=false\nserver-port=${d.ports[0]!.port}\nview-distance=32\ntick-distance=4\nlevel-name=${d.variables.LEVEL_NAME}\n`)], ['/allowlist.json', text('[]\n')], ['/permissions.json', text('[]\n')], ['/behavior_packs', dir()], ['/resource_packs', dir()], ['/worlds', dir(6)], [`/worlds/${d.variables.LEVEL_NAME}`, dir(6)], [`/worlds/${d.variables.LEVEL_NAME}/level.dat`, blob(2_904, 6)]],
  mumble: () => [['/server', dir()], ['/mumble-server.ini', text('port=64738\nusers=100\nbandwidth=558000\nwelcometext="Selamat datang. Jangan lupa push-to-talk."\ndatabase=mumble-server.sqlite\n')], ['/mumble-server.sqlite', blob(94_208, 40)]],
  'project-zomboid': () => [['/start-server.sh', text('#!/bin/bash\nexec ./ProjectZomboid64 "$@"\n')], ...STEAM],
  generic: () => [['/start.sh', text('#!/bin/sh\nset -e\nexec ./server --port "$PORT"\n')]],
}

export function makeFiles(d: ServerDetail, players: string[], jars: Jar[]): Map<string, MockFile> {
  const java = d.template_id.startsWith('minecraft-') && !/bedrock|velocity/.test(d.template_id)
  const entries = java ? minecraft(d, players, jars) : (games[d.template_id]?.(d) ?? STEAM)
  return new Map([['/', dir(1)], ...entries])
}

export const entry = (path: string, f: MockFile): FileEntry => ({
  name: path.split('/').pop()!, path, type: f.type, size: f.size, mode: f.mode, modified: f.modified,
  editable: f.type === 'file' && (f.live || f.content !== undefined),
})
