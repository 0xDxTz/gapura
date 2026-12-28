/** What each kind of game prints: enough to make a console look alive and answer commands. */
import { int, pick } from './random'

export interface Voice {
  boot: string[]
  /** Everyday lines while running. `players` are the names online. */
  chatter: (players: string[]) => string
  /** The answer to a console command. */
  reply: (command: string, players: string[], max: number) => string[]
  stop: string[]
  crash?: string[]
}

const G = '\x1b[32m'
const Y = '\x1b[33m'
const R = '\x1b[31m'
const C = '\x1b[36m'
const D = '\x1b[90m'
const B = '\x1b[1m'
const X = '\x1b[0m'

const stamp = () => new Date().toTimeString().slice(0, 8)
const who = (players: string[]) => pick(players.length ? players : ['Server'])
const info = (text: string) => `[${stamp()} INFO]: ${text}`
const warn = (text: string) => `${Y}[${stamp()} WARN]: ${text}${X}`

const SAY = ['ada yang punya diamond lebih?', 'gg', 'come to spawn', 'who built this??', 'brb makan dulu', 'nice base', 'lag sebentar tadi', 'need help at the farm', 'sheep farm is done', 'tp please']

const minecraft: Voice = {
  boot: [
    `Starting org.bukkit.craftbukkit.Main`,
    `[bootstrap] Running Java 21 (OpenJDK 64-Bit Server VM 21.0.9+10-LTS; Eclipse Adoptium Temurin-21.0.9+10) on Linux`,
    `[bootstrap] Loading Paper 1.21.11-47-main@${D}4a5b1c0${X} for Minecraft 1.21.11`,
    info('[PluginInitializerManager] Initializing plugins...'),
    info(`[PluginInitializerManager] Bukkit plugins (6):`),
    info(` - ${G}CoreProtect (23.0)${X}, ${G}EssentialsX (2.22.0)${X}, ${G}LuckPerms (5.5.17)${X}, ${G}spark (1.10.152)${X}, ${G}Vault (1.7.3)${X}, ${G}WorldEdit (7.3.17)${X}`),
    info('Environment: Environment[sessionHost=https://sessionserver.mojang.com, name=PROD]'),
    info('Loaded 1451 recipes'),
    info('Loaded 1564 advancements'),
    info('Starting minecraft server version 1.21.11'),
    info('Loading properties'),
    info('Default game type: SURVIVAL'),
    info('Generating keypair'),
    info('Starting Minecraft server on *:25565'),
    info(`[LuckPerms] Enabling LuckPerms v5.5.17`),
    info(`${C}        __    ${X}`),
    info(`${C}  |    |__)   ${G}LuckPerms${X} ${C}v5.5.17${X}`),
    info(`${C}  |___ |      ${D}Running on Bukkit - Paper${X}`),
    warn('[EssentialsX] No worth.yml found, using defaults'),
    info('Preparing level "world"'),
    info('Preparing spawn area: 0%'),
    info('Preparing spawn area: 47%'),
    info('Time elapsed: 1846 ms'),
    info('Running delayed init tasks'),
    info(`Done (${G}14.382s${X})! For help, type "help"`),
  ],
  chatter: (players) => {
    const p = who(players)
    return pick([
      () => info(`<${p}> ${pick(SAY)}`),
      () => info(`<${p}> ${pick(SAY)}`),
      () => info(`${Y}${p} joined the game${X}`),
      () => info(`${p}[/103.28.${int(1, 250)}.${int(1, 250)}:${int(40000, 60000)}] logged in with entity id ${int(100, 99999)} at ([world]${int(-900, 900)}.5, 71.0, ${int(-900, 900)}.3)`),
      () => info(`${p} has made the advancement ${G}[${pick(['Hot Stuff', 'Diamonds!', 'We Need to Go Deeper', 'Sniper Duel', 'Bullseye'])}]${X}`),
      () => info(`${p} ${pick(['was slain by Zombie', 'fell from a high place', 'tried to swim in lava', 'was blown up by Creeper'])}`),
      () => info(`[CoreProtect] ${D}Logged ${int(200, 4000)} block changes${X}`),
      () => warn(`Can't keep up! Is the server overloaded? Running ${int(2010, 3800)}ms or ${int(40, 76)} ticks behind`),
      () => info('Automatic saving is now enabled'),
    ])()
  },
  reply: (command, players, max) => {
    const [name = '', ...rest] = command.replace(/^\//, '').split(' ')
    switch (name.toLowerCase()) {
      case 'list':
        return [info(`There are ${G}${players.length}${X} of a max of ${G}${max}${X} players online: ${players.join(', ')}`)]
      case 'say':
        return [info(`${B}[Server]${X} ${rest.join(' ')}`)]
      case 'tps':
        return [info(`${Y}TPS from last 1m, 5m, 15m:${X} ${G}20.0${X}, ${G}19.97${X}, ${G}19.99${X}`)]
      case 'save-all':
        return [info('Saving the game (this may take a moment!)'), info('Saved the game')]
      case 'whitelist':
        return [info(`Added ${rest[1] ?? 'player'} to the whitelist`)]
      case 'help':
        return [info(`${Y}--------- ${X}Help: Index (1/8)${Y} --------------------${X}`), info(`${Y}/list:${X} Lists players on the server`), info(`${Y}/say:${X} Broadcasts a message`), info(`${Y}/tps:${X} Shows server performance`), info(`${Y}/save-all:${X} Saves the server to disk`), info(`${Y}/whitelist:${X} Manages the whitelist`)]
      default:
        return [`${R}Unknown or incomplete command, see below for error${X}`, `${R}${command}${B}<--[HERE]${X}`]
    }
  },
  stop: [info('Stopping the server'), info('Stopping server'), info('Saving players'), info('Saving worlds'), info("Saving chunks for level 'ServerLevel[world]'/minecraft:overworld"), info('ThreadedAnvilChunkStorage: All dimensions are saved')],
}

/** Source and Unity style servers share a plain voice with their own lines. */
const simple = (boot: string[], lines: ((p: string) => string)[], stop: string[], crash?: string[]): Voice => ({
  boot,
  chatter: (players) => pick(lines)(who(players)),
  reply: (command, players, max) => {
    const [name = '', ...rest] = command.split(' ')
    if (/^(status|players|list)$/i.test(name)) return [`players : ${players.length} humans (${max} max)`, ...players.map((p, i) => `#  ${i + 2} "${p}" ${int(3, 180)}:${String(int(0, 59)).padStart(2, '0')} ${int(12, 90)} 0 active`)]
    if (/^say$/i.test(name)) return [`Console: ${rest.join(' ')}`]
    return [`Unknown command "${name}"`]
  },
  stop,
  crash,
})

export const voices: Record<string, Voice> = {
  'minecraft-paper': minecraft,
  'minecraft-fabric': minecraft,
  valheim: simple(
    ['Setting breakpad minidump AppID = 892970', `[S_API] SteamAPI_Init(): Loaded local 'steamclient.so' OK.`, 'Mono path[0] = valheim_server_Data/Managed', 'Initialize engine version: 6000.0.61f1', 'Load world: Midgard (Midgard)', 'Loading 184322 zdos, my id: 0, data version: 36', `${G}Game server connected${X}`],
    [(p) => `Got character ZDOID from ${p} : ${int(-9e8, 9e8)}:1`, () => `World saved ( ${int(40, 300)}.${int(100, 999)}ms )`, () => ` Connections ${int(1, 6)} ZDOS:${int(180000, 200000)}  sent:0 recv:${int(100, 900)}`, () => 'Random event set:army_eikthyr', () => `RPC_ClientHandshake 76561198${int(10000000, 99999999)}`],
    ['OnApplicationQuit', 'World saved ( 211.402ms )', 'Net scene destroyed', 'Steam manager on destroy'],
  ),
  rust: simple(
    ['Loading Prefab Bundle', `${Y}Server Config Loaded${X}`, 'Generating procedural map of size 3500 with seed 918233', 'Spawning World', `${G}Server startup complete${X}`],
    [(p) => `${p}[${int(1e8, 9e8)}/76561198${int(10000000, 99999999)}] joined [linux/76561198${int(10000000, 99999999)}]`, (p) => `${R}${p}${X} was killed by ${Y}${pick(['a bear', 'a landmine', 'Hendra', 'drowning'])}${X}`, () => `Saved ${int(90000, 140000)} ents, cache(0.0${int(1, 9)}), write(0.0${int(1, 9)}), disk(0.0${int(1, 9)}).`, () => `[event] assets/prefabs/npc/${pick(['cargo plane/cargo_plane', 'patrol helicopter/patrolhelicopter', 'ch47/ch47scientists.entity'])}.prefab`, (p) => `[CHAT] ${p}: ${pick(SAY)}`],
    ['Server is shutting down', 'Saving complete'],
  ),
  cs2: simple(
    ['Console initialized.', `${C}Loaded gameinfo.gi${X}`, "Host_WriteConfiguration: Wrote cfg/config.cfg", 'GameTypes: set convars for game type 0 mode 1', `${G}GC Connection established for server version 2000511${X}`, 'Host activate: Loading (de_mirage)'],
    [(p) => `"${p}<${int(2, 20)}><[U:1:${int(1e6, 9e7)}]><${pick(['CT', 'TERRORIST'])}>" killed "${pick(['Wira', 'Hendra', 'sn0wfall', 'Tigor'])}<9><BOT><CT>" with "${pick(['ak47', 'awp', 'deagle', 'm4a1_silencer'])}"${pick(['', ' (headshot)'])}`, () => `World triggered "Round_Start"`, () => `Team "${pick(['CT', 'TERRORIST'])}" triggered "SFUI_Notice_${pick(['CTs', 'Terrorists'])}_Win" (CT "${int(0, 12)}") (T "${int(0, 12)}")`, (p) => `"${p}" say "${pick(SAY)}"`],
    ['Server shutting down', 'Steam disconnected'],
  ),
  factorio: simple(
    ['   0.000 2026-12-28 Factorio 2.0.72 (build 84292, linux64, headless, space-age)', '   0.112 Read data path: /server/data', '   1.204 Loading mod core 0.0.0 (data.lua)', '   2.881 Loading mod base 2.0.72 (data.lua)', '   6.330 Loading map /server/saves/megabase.zip: 214938112 bytes.', '  11.870 Info ServerMultiplayerManager.cpp:806: changing state from(CreatingGame) to(InGame)'],
    [(p) => `${stamp()} [CHAT] ${p}: ${pick(SAY)}`, () => ` ${int(100, 900)}.${int(100, 999)} Info AppManagerStates.cpp:1802: Saving finished`, (p) => `${stamp()} [JOIN] ${p} joined the game`],
    ['Info ServerMultiplayerManager.cpp:806: changing state from(InGame) to(DisconnectingScheduled)', 'Goodbye'],
  ),
  palworld: simple(
    ['Shutdown handler: initialize.', '[S_API FAIL] Tried to access Steam interface SteamUser023 before SteamAPI_Init succeeded.', 'Setting breakpad minidump AppID = 2394010', `${G}Running Palworld dedicated server on :8211${X}`, 'Game version is v0.7.2'],
    [(p) => `[LOG] ${p} joined the server. (User id: steam_76561198${int(10000000, 99999999)})`, () => '[LOG] Autosave finished', (p) => `[CHAT] <${p}> ${pick(SAY)}`],
    ['[LOG] Shutting down the server'],
    ['[LOG] Autosave finished', `${Y}LowLevelFatalError [File:Unknown] [Line: 2137]${X}`, `${R}Out of memory allocating 268435456 bytes with alignment 16${X}`, 'Signal 6 caught.', 'Malloc Size=262146 LargeMemoryPoolOffset=262162', `${R}CommonUnixCrashHandler: Signal=6${X}`, 'Engine crash handling finished; re-raising signal 6 for the default handler. Good bye.'],
  ),
  terraria: simple(['Terraria Server v1.4.5.3', 'Listening on port 7777', "Type 'help' for a list of commands.", 'Server started'], [(p) => `<${p}> ${pick(SAY)}`, () => 'Saving world data: 100%', () => 'Backing up world file'], ['Saving world data: 100%', 'Validating world save: 100%']),
}
voices.generic = simple(['Server started'], [() => `tick ${int(1000, 90000)}`], ['Bye'])

export const voiceOf = (template: string): Voice => voices[template] ?? voices.generic!

export const installLog = (game: string) => [
  `Preparing ${game}`,
  'Fetching steamcmd (runtime is shared, already present)',
  'Redirecting stderr to /server/logs/stderr.txt',
  `${G}[  0%]${X} Checking for available updates...`,
  `${G}[----]${X} Verifying installation...`,
  'Steam Console Client (c) Valve Corporation - version 1762368012',
  'Connecting anonymously to Steam Public...OK',
  'Waiting for user info...OK',
  ...Array.from({ length: 24 }, (_, i) => ` Update state (0x61) downloading, progress: ${((i + 1) * 4.1).toFixed(2)} (${Math.round(((i + 1) * 4.1 * 14213.2) / 100)}.${int(10, 99)} MB / 14213.20 MB)`),
  ` Update state (0x81) verifying update, progress: 71.20`,
  `${G}Success! App fully installed.${X}`,
]

export const failedInstall = [
  'Preparing Project Zomboid',
  'Steam Console Client (c) Valve Corporation - version 1762368012',
  'Connecting anonymously to Steam Public...OK',
  ' Update state (0x3) reconfiguring, progress: 0.00 (0 / 0)',
  ' Update state (0x61) downloading, progress: 31.77 (1964201543 / 6182733841)',
  `${R}Error! App '380870' state is 0x202 after update job.${X}`,
  '+ exit 8',
]
