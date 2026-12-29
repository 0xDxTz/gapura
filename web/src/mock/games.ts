/** What each kind of game prints, and what the installer of each says. */
import type { ServerDetail } from '$lib/api'
import { hash, int, pick } from './random'
import { ipOf, steamId, steamShort } from './people'
import { buildOf, gameOf, minecraft } from './minecraft'
import { FACTORIO, RUST, talk, TERRARIA } from './talk'
import { C, D, DATE, G, MILLI, R, TIME, UPTIME, US_DATE, X, Y, type Beat, type Cast, type Voice } from './voice'

export * from './voice'

const port = (c: Cast, name?: string) => (c.detail.ports.find((p) => p.name === name) ?? c.detail.ports[0]!).port
const one = (text: string): Beat[] => [[0, text]]
/** [command, the rest] */
const split = (typed: string): [string, string] => {
  const [, name = '', rest = ''] = /^\/?(\S*)\s*(.*)$/.exec(typed.trim()) ?? []
  return [name.toLowerCase(), rest]
}
const find = (c: Cast, who: string) => c.players.find((p) => p.toLowerCase() === who.toLowerCase())
const clock = (minutes: number) => `${String(Math.floor(minutes / 60)).padStart(2, '0')}:${String(Math.floor(minutes % 60)).padStart(2, '0')}`

const valheim: Voice = {
  pace: 100,
  boot: (c) => [
    'Setting breakpad minidump AppID = 892970',
    `[S_API] SteamAPI_Init(): Loaded local 'steamclient.so' OK.`,
    `Mono path[0] = '/server/valheim_server_Data/Managed'`,
    'Initialize engine version: 6000.0.61f1',
    `${US_DATE} ${TIME}: Starting to load scene:start`,
    `${US_DATE} ${TIME}: Get create world ${c.detail.variables.WORLD_NAME}`,
    `${US_DATE} ${TIME}: Load world: ${c.detail.variables.WORLD_NAME} (${c.detail.variables.WORLD_NAME})`,
    `${US_DATE} ${TIME}: Loading 184322 zdos, my id: 0, data version: 36`,
    `${US_DATE} ${TIME}: Opened Steam server`,
    `${US_DATE} ${TIME}: ${G}Game server connected${X}`,
  ],
  live: (c) => {
    const line = (text: string) => `${US_DATE} ${TIME}: ${text}`
    if (c.every(30, 'save')) return [[0, line('World save writing started')], [0.3, line(`World saved ( ${int(180, 260)}.${int(100, 999)}ms )`)]]
    if (c.every(10, 'count')) return one(line(`Connections ${c.players.length} ZDOS:${184_300 + int(0, 400)}  sent:0 recv:${int(100, 900)}`))
    if (!c.players.length || int(1, 5) > 1) return []
    // A character arrives anew after every death.
    const p = pick(c.players)
    return int(1, 4) > 1 ? one(line(`Got character ZDOID from ${p} : 0:0`)).concat([[int(8, 14), line(`Got character ZDOID from ${p} : ${hash(p) % 90_000_000}:${int(200, 9000)}`)]]) : one(line(`Random event set:${pick(['army_eikthyr', 'foresttrolls', 'skeletons', 'wolves'])}`))
  },
  join: (_, p) => [
    [0, `${US_DATE} ${TIME}: Got connection SteamID ${steamId(p)}`],
    [1.4, `${US_DATE} ${TIME}: Got handshake from client ${steamId(p)}`],
    [6, `${US_DATE} ${TIME}: Got character ZDOID from ${p} : ${hash(p) % 90_000_000}:1`],
  ],
  leave: (_, p) => one(`${US_DATE} ${TIME}: Closing socket ${steamId(p)}`),
  reply: () => [`${D}Valheim does not read commands here. Admins type them in the game: press F5.${X}`],
  stop: () => [`${US_DATE} ${TIME}: OnApplicationQuit`, `${US_DATE} ${TIME}: World save writing started`, `${US_DATE} ${TIME}: World saved ( 211.402ms )`, `${US_DATE} ${TIME}: Net scene destroyed`, `${US_DATE} ${TIME}: Steam manager on destroy`],
}

const rust: Voice = {
  pace: 42,
  boot: (c) => [
    'Loading Prefab Bundle',
    'Loading Prefab Bundle 100%',
    'Asset Warmup (0/31000)',
    'Asset Warmup (31000/31000)',
    `${Y}Server Config Loaded${X}`,
    `Generating procedural map of size ${c.detail.variables.WORLD_SIZE || 3000} with seed ${c.detail.variables.MAP_SEED || 918233}`,
    'Loading world from cache',
    'Spawning World',
    'Loading save file: main/proceduralmap.sav',
    `Steam server started on port ${port(c)}`,
    `${G}Server startup complete${X}`,
  ],
  live: (c) => {
    const saved = () => one(`Saved ${int(100, 102)},${int(100, 999)} ents, cache(0.0${int(1, 5)}), write(0.0${int(1, 5)}), disk(0.0${int(1, 5)}).`)
    if (c.every(10, 'save')) return saved()
    if (!c.players.length) return []
    const [p, q] = [pick(c.players), pick(c.players)]
    const killed = () => (p === q ? [] : one(`${p}[${steamId(p)}] was killed by ${q}[${steamId(q)}] at (${int(-1700, 1700)}.${int(10, 99)}, ${int(1, 90)}.${int(10, 99)}, ${int(-1700, 1700)}.${int(10, 99)})`))
    const died = () => one(`${p}[${steamId(p)}] ${pick(['was killed by bear (Bear)', 'died (Cold)', 'died (Fall)', 'was killed by scientistnpc_roam (Scientist)', 'was killed by autoturret_deployed (Entity)'])}`)
    const roll = int(1, 100)
    if (roll <= 24) return talk(c, RUST, (who, text) => `[CHAT] ${who}[${steamId(who)}] : ${text}`)
    if (roll <= 66) return killed()
    if (roll <= 90) return died()
    // Now and then something flies over the island.
    return c.every(25, 'event') ? one(`[event] assets/prefabs/npc/${pick(['cargo plane/cargo_plane', 'patrol helicopter/patrolhelicopter', 'ch47/ch47scientists.entity', 'm2bradley/bradleyapc'])}.prefab`) : []
  },
  join: (_, p) => [
    [0, `${ipOf(p)}:${int(49152, 65000)}/${steamId(p)}/${p} joined [windows/${steamId(p)}]`],
    [int(4, 9), `${p}[${steamId(p)}] has entered the game`],
  ],
  leave: (_, p) => one(`${ipOf(p)}:${int(49152, 65000)}/${steamId(p)}/${p} disconnecting: ${pick(['closing', 'disconnect', 'timed out'])}`),
  reply: (c, typed) => {
    const [name, rest] = split(typed)
    if (/^(status|players|playerlist|users)$/.test(name))
      return [
        `hostname: ${c.detail.name}`, `version : 2620 secure (secure mode enabled, connected to Steam3)`, 'map     : Procedural Map',
        `players : ${c.players.length} (${c.max} max) (0 queued) (0 joining)`, 'id                name             ping connected addr',
        ...c.players.map((p) => `${steamId(p)} ${`"${p}"`.padEnd(16)} ${String(20 + (hash(p) % 90)).padEnd(4)} ${String(Math.round(c.played(p) * 60)).padStart(6)}s  ${ipOf(p)}`),
      ]
    if (name === 'say') return [`[CHAT] SERVER[0] : ${rest}`]
    if (name === 'fps') return [`${int(118, 140)} FPS`]
    if (/^(save|server\.save)$/.test(name)) return ['Saving...', `Saved 101,442 ents, cache(0.03), write(0.02), disk(0.05).`]
    if (name === 'version') return ['Protocol: 2620.279.1', 'Build Date: 12/03/2026 18:04:55', 'Unity Version: 6000.0.58f2']
    if (/^(kick|ban)$/.test(name)) {
      const who = find(c, rest.split(' ')[0] ?? '')
      if (!who) return ['Player not found']
      c.leave(who)
      return [`${ipOf(who)}:50122/${steamId(who)}/${who} disconnecting: ${name === 'kick' ? 'Kicked' : 'Banned'}`, `${name === 'kick' ? 'Kicked' : 'Banned'}: ${who}`]
    }
    if (/^(help|find)$/.test(name)) return ['status              Who is online', 'say <text>          Writes to everybody', 'kick <name>         Removes a player', 'server.save         Saves the world', 'fps                 How fast the server runs', 'quit                Saves and stops the server']
    return [`Command '${name}' not found`]
  },
  stop: () => ['Quitting', 'Saving...', 'Saved 101,442 ents, cache(0.03), write(0.02), disk(0.05).', 'Server is shutting down'],
}

const WEAPONS = ['ak47', 'm4a1_silencer', 'awp', 'deagle', 'mp9', 'galilar', 'usp_silencer', 'glock']
const cs = (text: string) => `L ${US_DATE} - ${TIME}: ${text}`
const side = (c: Cast, p: string) => ((c.memo.swap ? 1 : 0) + c.players.indexOf(p)) % 2 ? 'TERRORIST' : 'CT'
const tag = (c: Cast, p: string) => `"${p}<${2 + c.players.indexOf(p)}><${steamShort(p)}><${side(c, p)}>"`
const cs2: Voice = {
  pace: 34,
  boot: (c) => [
    'Console initialized.',
    `${C}Loaded gameinfo.gi${X}`,
    'Network System Initialized',
    `Host activate: Loading (${c.detail.variables.MAP || 'de_dust2'})`,
    `Server: port ${port(c)}, max players ${c.max}`,
    'SV:  Spawn Server: ' + (c.detail.variables.MAP || 'de_dust2'),
    'GC Connection established for server version 2000511',
    `${G}Connection to Steam servers successful.${X}`,
  ],
  live: (c) => {
    if (c.players.length < 4) return []
    const m = c.memo
    m.CT ??= int(2, 6)
    m.TERRORIST ??= int(2, 6)
    const won = pick(['CT', 'TERRORIST'])
    const kills: Beat[] = []
    const loser = c.players.filter((p) => side(c, p) !== won)
    const winner = c.players.filter((p) => side(c, p) === won)
    for (const victim of loser) {
      const by = pick(winner)
      const [weapon, head] = [pick(WEAPONS), int(0, 1)]
      kills.push([int(3, 9), cs(`${tag(c, by)} killed ${tag(c, victim)} with "${weapon}"${head ? ' (headshot)' : ''}`)])
    }
    m[won]++
    const over = m[won] >= 13
    const beats: Beat[] = [
      [0, cs('World triggered "Round_Start"')],
      ...kills,
      [0, cs(`Team "${won}" triggered "SFUI_Notice_${won === 'CT' ? 'CTs' : 'Terrorists'}_Win" (CT "${m.CT}") (T "${m.TERRORIST}")`)],
      [0, cs('World triggered "Round_End"')],
    ]
    if (over) {
      beats.push([2, cs(`Game Over: competitive ${c.detail.variables.MAP} score ${m.CT}:${m.TERRORIST}`)])
      Object.assign(m, { CT: 0, TERRORIST: 0, swap: !m.swap })
    }
    return beats
  },
  join: (_, p) => [
    [0, cs(`"${p}<9><${steamShort(p)}><>" connected, address "${ipOf(p)}:${int(27005, 27500)}"`)],
    [5, cs(`"${p}<9><${steamShort(p)}><>" entered the game`)],
  ],
  leave: (_, p) => one(cs(`"${p}<9><${steamShort(p)}>" disconnected (reason "NETWORK_DISCONNECT_DISCONNECT_BY_USER")`)),
  reply: (c, typed) => {
    const [name, rest] = split(typed)
    if (/^(status|users|players)$/.test(name))
      return [
        `hostname : ${c.detail.name}`, `spawn    : 1`, `map      : ${c.detail.variables.MAP}`, `players  : ${c.players.length} humans, 0 bots (${c.max} max)`,
        '  id     time ping loss      state   rate adr name', ...c.players.map((p, i) => `${String(i + 2).padStart(4)} ${clock(c.played(p)).padStart(8)} ${String(12 + (hash(p) % 60)).padStart(4)}    0     active 786432 ${ipOf(p)} '${p}'`),
      ]
    if (name === 'say') return [cs(`"Console<0><Console><Console>" say "${rest}"`)]
    if (/^(changelevel|map)$/.test(name) && rest) {
      c.detail.variables.MAP = rest
      Object.assign(c.memo, { CT: 0, TERRORIST: 0 })
      return [`Host activate: Changelevel (${rest})`, `SV:  Spawn Server: ${rest}`]
    }
    if (name === 'mp_restartgame') return [cs('World triggered "Restart_Round_(1_second)"')]
    if (name === 'help') return ['status                 Who is online', 'say <text>             Writes to everybody', 'changelevel <map>      Loads another map', 'mp_restartgame 1       Starts the match again', 'quit                   Stops the server']
    return [`Unknown command '${name}'!`]
  },
  stop: () => ['Host_ShutdownServer', 'Steam disconnected', cs('Log file closed.')],
}

const factorio: Voice = {
  pace: 62,
  boot: () => [
    `   ${UPTIME} ${DATE} ${TIME}; Factorio 2.0.76 (build 84451, linux64, headless)`,
    `   ${UPTIME} Read data path: /server/data`,
    `   ${UPTIME} Write data path: /server`,
    `   ${UPTIME} Loading mod core 0.0.0 (data.lua)`,
    `   ${UPTIME} Loading mod base 2.0.76 (data.lua)`,
    `   ${UPTIME} Checksum for core: 3612988491`,
    `   ${UPTIME} Factorio initialised`,
    `   ${UPTIME} Info ServerSynchronizer.cpp:29: nextHeartbeatSequenceNumber(0) initialized Synchronizer nextTickClosureTick(0).`,
    `   ${UPTIME} Loading map /server/saves/world.zip: 214938112 bytes.`,
    `   ${UPTIME} ${G}Info ServerMultiplayerManager.cpp:806: changing state from(CreatingGame) to(InGame)${X}`,
  ],
  live: (c) => (c.every(10, 'save')
    ? [[0, `${UPTIME} Info AppManager.cpp:330: Saving to _autosave${(c.memo.save = ((c.memo.save ?? 0) % 5) + 1)} (blocking).`], [2, `${UPTIME} Info AppManagerStates.cpp:1802: Saving finished`]]
    : int(1, 4) > 1 ? [] : talk(c, FACTORIO, (who, text) => `${DATE} ${TIME} [CHAT] ${who}: ${text}`)),
  join: (_, p) => [[0, `${UPTIME} Info ServerMultiplayerManager.cpp:1121: updateTick(${int(4e6, 9e6)}) received stateChanged peerID(${int(2, 40)}) oldState(ConnectedLoadingMap) newState(TryingToCatchUp)`], [2, `${DATE} ${TIME} [JOIN] ${p} joined the game`]],
  leave: (_, p) => one(`${DATE} ${TIME} [LEAVE] ${p} left the game`),
  reply: (c, typed) => {
    const [name, rest] = split(typed)
    if (!typed.startsWith('/')) return [`${DATE} ${TIME} [CHAT] <server>: ${typed}`]
    if (/^(players|p|o)$/.test(name)) return [`Online players (${c.players.length}):`, ...c.players.map((p) => `  ${p} (online)`)]
    if (name === 'time') return ['212 hours, 14 minutes and 3 seconds']
    if (name === 'evolution') return ['Nauvis - Evolution factor: 0.7412. (Time 21%) (Pollution 64%) (Spawner kills 14%)']
    if (name === 'server-save') return ['Saving map to /server/saves/world.zip', 'Map saved.']
    if (name === 'version') return ['2.0.76']
    if (/^(kick|ban)$/.test(name)) {
      const who = find(c, rest.split(' ')[0] ?? '')
      if (!who) return [`Player ${rest} doesn't exist.`]
      c.leave(who)
      return [`${DATE} ${TIME} [${name.toUpperCase()}] ${who} was ${name === 'kick' ? 'kicked' : 'banned'} by <server>. Reason: unspecified.`]
    }
    if (/^(help|h)$/.test(name)) return ['Available commands: /ban, /evolution, /kick, /players, /server-save, /time, /version, /quit.', 'Everything without a slash goes to the chat.']
    return [`Unknown command "${name}". Try /help to get list of possible commands.`]
  },
  stop: () => [`${UPTIME} Info ServerMultiplayerManager.cpp:138: Quitting multiplayer connection.`, `${UPTIME} Info MainLoop.cpp:453: Saving map as /server/saves/world.zip`, `${UPTIME} Info ServerMultiplayerManager.cpp:806: changing state from(InGame) to(DisconnectingScheduled)`, `${UPTIME} Goodbye`],
}

const palworld: Voice = {
  pace: 70,
  boot: (c) => [
    'Shutdown handler: initialize.',
    `Increasing per-process limit of core file size to infinity.`,
    '[S_API] SteamAPI_Init(): Loaded local \'steamclient.so\' OK.',
    'Setting breakpad minidump AppID = 2394010',
    `[${DATE} ${TIME}] [LOG] REST API started on port ${port(c, 'rest')}`,
    `Game version is v0.7.3.84032`,
    `${G}Running Palworld dedicated server on :${port(c)}${X}`,
  ],
  live: (c) => (c.every(10, 'save') ? one(`[${DATE} ${TIME}] [LOG] Autosave finished`) : []),
  join: (_, p) => one(`[${DATE} ${TIME}] [LOG] ${p} ${ipOf(p)} connected the server. (User id: steam_${steamId(p)})`),
  leave: (_, p) => one(`[${DATE} ${TIME}] [LOG] ${p} left the server. (User id: steam_${steamId(p)})`),
  reply: (c, typed) => {
    const [name, rest] = split(typed)
    if (name === 'players') return [JSON.stringify({ players: c.players.map((p) => ({ name: p, userId: `steam_${steamId(p)}` })) })]
    if (name === 'save') return ['OK']
    if (name === 'announce') return rest ? ['OK'] : ['Commands: save, players, announce TEXT, stop.']
    return ['Commands: save, players, announce TEXT, stop.']
  },
  stop: () => [`[${DATE} ${TIME}] [LOG] The world is saved.`, `[${DATE} ${TIME}] [LOG] Shutting down the server`],
  crash: [`[${DATE} ${TIME}] [LOG] Autosave finished`, `${Y}LowLevelFatalError [File:Unknown] [Line: 2137]${X}`, `${R}Ran out of memory allocating 268435456 bytes with alignment 16${X}`, 'Signal 6 caught.', 'Malloc Size=262146 LargeMemoryPoolOffset=262162', `${R}CommonUnixCrashHandler: Signal=6${X}`, 'Engine crash handling finished; re-raising signal 6 for the default handler. Good bye.'],
}

const terraria: Voice = {
  pace: 80,
  boot: (c) => [`Terraria Server v1.4.5.3`, '', 'Resetting game objects: 100%', 'Loading world data: 47%', 'Loading world data: 100%', 'Settling liquids: 100%', `Listening on port ${port(c)}`, `Type 'help' for a list of commands.`, '', `${G}: Server started${X}`],
  live: (c) => (c.every(12, 'save') ? [[0, 'Saving world data: 100%'], [0.6, 'Validating world save: 100%'], [0.4, 'Backing up world file']] : int(1, 4) > 1 ? [] : talk(c, TERRARIA, (who, text) => `<${who}> ${text}`)),
  join: (_, p) => [[0, `${ipOf(p)}:${int(49152, 65000)} is connecting...`], [2, `${p} has joined.`]],
  leave: (_, p) => one(`${p} has left.`),
  reply: (c, typed) => {
    const [name, rest] = split(typed)
    if (name === 'playing') return [...c.players.map((p) => `${p} (${ipOf(p)})`), c.players.length ? `${c.players.length} players connected.` : 'No players connected.']
    if (name === 'say') return [`<Server> ${rest}`]
    if (name === 'time') return ['Time: 7:42 PM']
    if (/^(dawn|noon|dusk|midnight)$/.test(name)) return [`Time set to ${name}.`]
    if (name === 'save') return ['Saving world data: 100%', 'Validating world save: 100%', 'Backing up world file']
    if (name === 'version') return ['Terraria Server v1.4.5.3']
    if (name === 'help') return ['Available commands:', '', ...['help            Displays a list of commands.', 'playing         Shows the list of players.', 'say <words>     Sends a message.', 'time            Displays the time in the game.', 'dawn, noon, dusk, midnight', 'save            Saves the world.', 'exit            Saves and shuts down.']]
    return ['Invalid command.']
  },
  stop: () => ['Saving world data: 100%', 'Validating world save: 100%', 'Backing up world file'],
}

const bed = (text: string) => `[${DATE} ${TIME}:${MILLI} INFO] ${text}`
const bedrock: Voice = {
  pace: 90,
  boot: (c) => ['NO LOG FILE! - setting up server logging...', bed('Starting Server'), bed('Version: 1.26.71.1'), bed(`Session ID ${'8d1f2c5e-3a61-4c0f-9f1b-5f2a7d5f61b3'}`), bed(`Level Name: ${c.detail.variables.LEVEL_NAME}`), bed(`Game mode: 0 Survival`), bed('Difficulty: 1 EASY'), bed(`opening worlds/${c.detail.variables.LEVEL_NAME}/db`), bed(`IPv4 supported, port: ${port(c)}: Used for gameplay and LAN discovery`), `${G}${bed('Server started.')}${X}`],
  live: (c) => (c.every(40, 'compact') ? [[0, bed('Running AutoCompaction...')]] : []),
  join: (_, p) => [[0, bed(`Player connected: ${p}, xuid: ${1e15 + (hash(p) % 1e6)}`)], [4, bed(`Player Spawned: ${p} xuid: ${1e15 + (hash(p) % 1e6)}, pfid: ${hash(p).toString(16)}`)]],
  leave: (_, p) => one(bed(`Player disconnected: ${p}, xuid: ${1e15 + (hash(p) % 1e6)}, pfid: ${hash(p).toString(16)}`)),
  reply: (c, typed) => {
    const [name, rest] = split(typed)
    if (name === 'list') return [bed(`There are ${c.players.length}/${c.max} players online:`), bed(c.players.join(', '))]
    if (name === 'say') return [bed(`[Server] ${rest}`)]
    if (name === 'help') return [bed('--- Showing help page 1 of 1 ---'), ...['/kick <name>', '/list', '/say <message>', '/save <hold|resume|query>', '/stop', '/time set <day|night>', '/weather <clear|rain|thunder>'].map(bed)]
    if (name === 'time' && rest) return [bed(`Set the time to ${{ day: 1000, night: 13000 }[rest.split(' ')[1] ?? ''] ?? (rest.split(' ')[1] || 0)}`)]
    if (name === 'weather' && rest) return [bed(`Changing to ${rest} weather`)]
    if (name === 'kick') {
      const who = find(c, rest)
      if (!who) return [bed('No targets matched selector')]
      c.leave(who)
      return [bed(`Kicked ${who} from the game`)]
    }
    return [`${R}${bed(`Unknown command: ${name}. Please check that the command exists and that you have permission to use it.`)}${X}`]
  },
  stop: () => [bed('Server stop requested.'), bed('Stopping server...'), 'Quit correctly'],
}

const mumbleLine = (text: string) => `<W>${DATE} ${TIME}.${MILLI} ${text}`
const mumble: Voice = {
  pace: 240,
  boot: (c) => [mumbleLine('Initializing settings from /server/mumble-server.ini (basepath /server)'), mumbleLine('SSL: OpenSSL version is \'OpenSSL 3.0.18\''), mumbleLine('Mumble server 1.5.857 running on X11: Linux: Booting servers'), `${G}${mumbleLine(`1 => Server listening on [::]:${port(c)}`)}${X}`],
  live: () => [],
  join: (_, p) => [[0, mumbleLine(`1 => <${hash(p) % 40}:(-1)> New connection: ${ipOf(p)}:${int(49152, 65000)}`)], [0.4, mumbleLine(`1 => <${hash(p) % 40}:${p}(-1)> Authenticated`)], [0, mumbleLine(`1 => <${hash(p) % 40}:${p}(-1)> Moved ${p}:${hash(p) % 40}(-1) to ${pick(['Lobi[2:0]', 'Minecraft[3:0]', 'Rust[4:0]', 'AFK[7:0]'])}`)]],
  leave: (_, p) => one(mumbleLine(`1 => <${hash(p) % 40}:${p}(-1)> Connection closed: The remote host closed the connection [1]`)),
  reply: () => [`${D}Mumble does not read commands here. Sign in as SuperUser with a client instead.${X}`],
  stop: () => [mumbleLine('Caught SIGTERM, exiting'), mumbleLine('Killing running servers'), mumbleLine('Shutting down')],
}

/** Games with less to say: how they start, and a few commands. */
const plain = (boot: (c: Cast) => string[], commands: Record<string, (c: Cast, rest: string) => string[]>, unknown: (name: string) => string): Voice => ({
  pace: 0,
  boot,
  live: () => [],
  join: (_, p) => one(`${p} connected (${ipOf(p)})`),
  leave: (_, p) => one(`${p} disconnected`),
  reply: (c, typed) => {
    const [name, rest] = split(typed)
    return commands[name]?.(c, rest) ?? (name === 'help' && Object.keys(commands).length ? [`Commands: ${Object.keys(commands).join(', ')}`] : [unknown(name)])
  },
  stop: () => ['Shutting down'],
})
const players = (c: Cast) => [`Players connected (${c.players.length}):`, ...c.players.map((p) => `-${p}`)]
const log = (text: string) => `[${DATE} ${TIME}] ${text}`
/** The line their templates wait for. */
const READY: Record<string, (c: Cast) => string> = {
  'seven-days-to-die': () => `${DATE}T${TIME} ${UPTIME} INF StartGame done`,
  'ark-survival-evolved': () => 'The server answers players.',
  'garrys-mod': () => 'Connection to Steam servers successful.',
  luanti: (c) => `${DATE} ${TIME}: ACTION[Main]: Server for gameid="minetest" listening on [::]:${port(c)}.`,
  'minecraft-velocity': () => `[${TIME} INFO]: Done (1.21s)!`,
  teamspeak: (c) => `${DATE} ${TIME}|INFO    |VirtualServer |1  |listening on 0.0.0.0:${port(c)}, [::]:${port(c)}`,
  'terraria-tshock': (c) => `Listening on port ${port(c)}`,
}

const voices: Record<string, Voice> = {
  valheim, rust, factorio, palworld, terraria, mumble,
  'counter-strike-2': cs2,
  'minecraft-bedrock': bedrock,
  'project-zomboid': plain(
    (c) => ['LOG  : General     , 0> cachedir set to "/server/Zomboid"', 'LOG  : General     , 0> versionNumber=42.13.1 demo=false', 'LOG  : Network     , 0> server is listening on port ' + port(c), 'LOG  : General     , 0> Loading world...', 'LOG  : General     , 0> LOADING ASSETS: FINISH', `${G}LOG  : Network     , 0> *** SERVER STARTED ****${X}`],
    { players, save: () => ['World saved'], servermsg: () => ['Message sent.'] },
    (name) => `Unknown command ${name}`,
  ),
  satisfactory: plain(
    (c) => [`[${DATE}-${TIME}:${MILLI}][  0]LogInit: Build: ++FactoryGame+rel-main-1.1.0-CL-431571`, `[${DATE}-${TIME}:${MILLI}][  0]LogInit: Command Line: FactoryGame -Port=${port(c)}`, `[${DATE}-${TIME}:${MILLI}][  0]LogServer: Display: Server API listening on 0.0.0.0:${port(c)}`, `${G}[${DATE}-${TIME}:${MILLI}][  0]LogInit: Display: Engine Initialization complete. Factory Server is ready.${X}`],
    { save: () => ['The world is saved.'] },
    () => "Commands: save, stop. Everything else is in the game's Server Manager.",
  ),
  generic: plain(() => ['Listening', `${G}Ready${X}`], {}, (name) => `${name}: not a command of this program`),
}
const other = plain(
  (c) => [log(`Starting ${c.detail.game}`), log('Reading the configuration'), log('Loading the world'), `${G}${READY[c.detail.template_id]?.(c) ?? log('Server started')}${X}`],
  { players, status: players, say: (_, rest) => [`Server: ${rest}`] },
  (name) => `Unknown command: ${name}`,
)

export const voiceOf = (template: string): Voice => (template.startsWith('minecraft-') && !/bedrock|velocity/.test(template) ? minecraft : (voices[template] ?? other))

// ---------- installing ----------

/** The size of what SteamCMD fetches, in MB. */
const STEAM: Record<string, [app: number, mb: number]> = {
  valheim: [896660, 1742], rust: [258550, 9310], 'counter-strike-2': [730, 61240], palworld: [2394010, 5120], 'project-zomboid': [380870, 7204],
  satisfactory: [1690800, 8954], 'garrys-mod': [4020, 5630], 'ark-survival-evolved': [376030, 17800], 'seven-days-to-die': [294420, 14330],
}
/** What a server of this game takes on disk, in MB. */
export const downloadOf = (template: string) => STEAM[template]?.[1] ?? 480
/** What an installer prints. When the disk limit is too small for the game, `failed` says why it ends. */
export function installLog(d: ServerDetail): { lines: string[]; failed?: string } {
  const steam = STEAM[d.template_id]
  if (steam) {
    const [app, mb] = steam
    const bytes = mb * 1_048_576
    const room = d.limits.disk_mb ? Math.min(1, (d.limits.disk_mb * 0.9) / mb) : 1
    const steps = Array.from({ length: 16 }, (_, i) => ((i + 1) / 16) * 99.4).filter((p) => p / 100 <= room)
    const head = ['Redirecting stderr to \'/server/.steam/logs/stderr.txt\'', `${G}[  0%]${X} Checking for available updates...`, `${G}[----]${X} Verifying installation...`, 'Steam Console Client (c) Valve Corporation - version 1782413706', '-- type \'quit\' to exit --', 'Loading Steam API...OK', 'Connecting anonymously to Steam Public...OK', 'Waiting for user info...OK']
    const loading = steps.map((p) => ` Update state (0x61) downloading, progress: ${p.toFixed(2)} (${Math.round((bytes * p) / 100)} / ${bytes})`)
    if (room < 1) return { lines: [...head, ...loading, `${R}Error! App '${app}' state is 0x202 after update job.${X}`, `${R}ERROR! Failed to install app '${app}' (Not enough disk space)${X}`], failed: `ERROR! Failed to install app '${app}' (Not enough disk space)` }
    return { lines: [...head, ...loading, ` Update state (0x81) verifying update, progress: 61.20 (${Math.round(bytes * 0.612)} / ${bytes})`, `${G}Success! App '${app}' fully installed.${X}`] }
  }
  const version = gameOf(d)
  const java = d.template.runtime.java ? [`Java ${d.variables.JAVA_VERSION || '25'}: 34% of 52 MB.`, `Java ${d.variables.JAVA_VERSION || '25'}: 100% of 52 MB.`] : []
  const file: Record<string, string> = { 'minecraft-paper': `paper-${version}-${buildOf(version)}.jar`, 'minecraft-purpur': `purpur-${version}.jar`, 'minecraft-vanilla': `Minecraft ${version}`, 'minecraft-fabric': `Fabric for Minecraft ${version}`, factorio: 'Factorio 2.0.76', terraria: 'terraria-server-1453.zip', 'minecraft-bedrock': 'bedrock-server-1.26.71.1.zip', mumble: 'Mumble 1.5.857' }
  if (d.template_id === 'generic') return { lines: ['Nothing to download. Upload your program under Files.'] }
  return { lines: [...java, `Downloading ${file[d.template_id] ?? d.template_name}.`, 'Checking the download.', 'Unpacking.', ...(d.template_id === 'factorio' ? ['Creating the map.'] : [])] }
}
